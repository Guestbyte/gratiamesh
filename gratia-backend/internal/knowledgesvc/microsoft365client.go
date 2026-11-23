package knowledgesvc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const microsoft365TokenScope = "https://graph.microsoft.com/.default"

// Microsoft365Client calls Microsoft Graph with client-credentials auth.
type Microsoft365Client struct {
	conn       *Microsoft365Connection
	httpClient *http.Client

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
}

// NewMicrosoft365Client builds a Graph REST client.
func NewMicrosoft365Client(conn *Microsoft365Connection) *Microsoft365Client {
	return &Microsoft365Client{
		conn:       conn,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
}

// Microsoft365DriveItem is a file or folder row from Graph.
type Microsoft365DriveItem struct {
	ID       string
	Name     string
	ETag     string
	Size     int64
	Mime     string
	IsFolder bool
}

// Microsoft365ListPage is one page of drive children.
type Microsoft365ListPage struct {
	Items    []Microsoft365DriveItem
	NextLink string
}

type graphDriveItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	ETag string `json:"eTag"`
	Size int64  `json:"size"`
	File *struct {
		MimeType string `json:"mimeType"`
	} `json:"file"`
	Folder *struct{} `json:"folder"`
}

type graphListResponse struct {
	Value    []graphDriveItem `json:"value"`
	NextLink string           `json:"@odata.nextLink"`
}

type graphErrorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// ResolveSite returns the Graph site ID for hostname + path.
func (c *Microsoft365Client) ResolveSite(ctx context.Context) (string, error) {
	siteKey := url.PathEscape(c.conn.SiteHostname + ":" + c.conn.SitePath)
	path := fmt.Sprintf("%s/sites/%s", graphBaseURL, siteKey)
	var out struct {
		ID string `json:"id"`
	}
	if err := c.getJSON(ctx, path, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("sharepoint site not found")
	}
	return out.ID, nil
}

// ResolveDefaultDrive returns the default document library drive ID for a site.
func (c *Microsoft365Client) ResolveDefaultDrive(ctx context.Context, siteID string) (string, error) {
	path := fmt.Sprintf("%s/sites/%s/drive", graphBaseURL, url.PathEscape(siteID))
	var out struct {
		ID string `json:"id"`
	}
	if err := c.getJSON(ctx, path, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("default drive not found for site")
	}
	return out.ID, nil
}

// ResolveFolder returns drive item ID for a folder path (root when empty).
func (c *Microsoft365Client) ResolveFolder(ctx context.Context, driveID, folderPath string) (string, error) {
	folderPath = strings.TrimSpace(folderPath)
	if folderPath == "" || folderPath == "/" || folderPath == "." || strings.EqualFold(folderPath, "root") {
		path := fmt.Sprintf("%s/drives/%s/root", graphBaseURL, url.PathEscape(driveID))
		var out struct {
			ID string `json:"id"`
		}
		if err := c.getJSON(ctx, path, &out); err != nil {
			return "", err
		}
		return out.ID, nil
	}
	folderPath = strings.Trim(folderPath, "/")
	seg := url.PathEscape(folderPath)
	apiPath := fmt.Sprintf("%s/drives/%s/root:/%s:", graphBaseURL, url.PathEscape(driveID), seg)
	var out struct {
		ID string `json:"id"`
	}
	if err := c.getJSON(ctx, apiPath, &out); err != nil {
		return "", fmt.Errorf("folder not found %q: %w", folderPath, err)
	}
	return out.ID, nil
}

// ListChildrenPage lists one page of children for a folder item.
func (c *Microsoft365Client) ListChildrenPage(ctx context.Context, driveID, folderItemID, nextLink string, top int) (*Microsoft365ListPage, error) {
	if top <= 0 {
		top = 50
	}
	if top > 200 {
		top = 200
	}
	apiPath := nextLink
	if apiPath == "" {
		apiPath = fmt.Sprintf("%s/drives/%s/items/%s/children?$top=%d&$select=id,name,eTag,size,file,folder",
			graphBaseURL, url.PathEscape(driveID), url.PathEscape(folderItemID), top)
	}
	var raw graphListResponse
	if err := c.getJSON(ctx, apiPath, &raw); err != nil {
		return nil, err
	}
	page := &Microsoft365ListPage{NextLink: raw.NextLink}
	for _, it := range raw.Value {
		item := Microsoft365DriveItem{
			ID:   it.ID,
			Name: it.Name,
			ETag: it.ETag,
			Size: it.Size,
		}
		if it.Folder != nil {
			item.IsFolder = true
		}
		if it.File != nil {
			item.Mime = it.File.MimeType
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

// DownloadItemContent downloads file bytes with a size cap.
func (c *Microsoft365Client) DownloadItemContent(ctx context.Context, driveID, itemID string, maxBytes int64) ([]byte, string, error) {
	if maxBytes <= 0 {
		maxBytes = 50 * 1024 * 1024 // match appsettings.KnowledgeDownloadMaxBytesDefault
	}
	path := fmt.Sprintf("%s/drives/%s/items/%s/content", graphBaseURL, url.PathEscape(driveID), url.PathEscape(itemID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, "", err
	}
	token, err := c.token(ctx)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.doWithRetry(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", graphHTTPError(resp)
	}
	ct := resp.Header.Get("Content-Type")
	limited := io.LimitReader(resp.Body, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > maxBytes {
		return nil, "", fmt.Errorf("file exceeds max download size (%d bytes)", maxBytes)
	}
	return data, ct, nil
}

func (c *Microsoft365Client) getJSON(ctx context.Context, apiURL string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return err
	}
	token, err := c.token(ctx)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.doWithRetry(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return parseGraphError(resp.StatusCode, body)
	}
	if dest == nil {
		return nil
	}
	return json.Unmarshal(body, dest)
}

func (c *Microsoft365Client) token(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.accessToken != "" && time.Now().Before(c.tokenExpiry.Add(-60*time.Second)) {
		return c.accessToken, nil
	}
	form := url.Values{}
	form.Set("client_id", c.conn.ClientID)
	form.Set("client_secret", c.conn.ClientSecret)
	form.Set("scope", microsoft365TokenScope)
	form.Set("grant_type", "client_credentials")
	tokenURL := fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/token", url.PathEscape(c.conn.TenantID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", parseGraphError(resp.StatusCode, body)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", fmt.Errorf("empty access_token from Azure AD")
	}
	c.accessToken = out.AccessToken
	if out.ExpiresIn <= 0 {
		out.ExpiresIn = 3600
	}
	c.tokenExpiry = time.Now().Add(time.Duration(out.ExpiresIn) * time.Second)
	return c.accessToken, nil
}

func (c *Microsoft365Client) doWithRetry(req *http.Request) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusTooManyRequests {
			return resp, nil
		}
		delay := parseRetryAfter(resp.Header.Get("Retry-After"))
		_ = resp.Body.Close()
		if delay <= 0 {
			delay = time.Duration(1<<attempt) * time.Second
		}
		time.Sleep(delay)
		lastErr = fmt.Errorf("rate limited (429)")
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("max retries exceeded")
}

func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		d := time.Until(t)
		if d > 0 {
			return d
		}
	}
	return 0
}

func graphHTTPError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return parseGraphError(resp.StatusCode, body)
}

func parseGraphError(status int, body []byte) error {
	var ge graphErrorBody
	_ = json.Unmarshal(body, &ge)
	msg := strings.TrimSpace(ge.Error.Message)
	if msg == "" {
		msg = strings.TrimSpace(string(body))
	}
	switch status {
	case http.StatusUnauthorized:
		return fmt.Errorf("invalid credentials or expired secret: %s", msg)
	case http.StatusForbidden:
		return fmt.Errorf("insufficient permissions (grant admin consent for Sites.Read.All and Files.Read.All): %s", msg)
	case http.StatusNotFound:
		return fmt.Errorf("resource not found: %s", msg)
	case http.StatusTooManyRequests:
		return fmt.Errorf("rate limited: %s", msg)
	default:
		if msg == "" {
			return fmt.Errorf("microsoft graph error: HTTP %d", status)
		}
		return fmt.Errorf("microsoft graph error: %s", msg)
	}
}
