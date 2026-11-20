package azuresearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
)

const azureSearchTokenScope = "https://search.azure.com/.default"

// AzureSearchHit is a normalized document from index search or KB retrieve.
type AzureSearchHit struct {
	DocumentID string
	Title      string
	Content    string
	Score      float64
	IndexOrKB  string
}

// AzureSearchProbeResult is returned by TestQuery / probe handlers.
type AzureSearchProbeResult struct {
	OK       bool              `json:"ok"`
	Mode     string            `json:"mode"`
	Hits     int               `json:"hits"`
	Sample   []AzureSearchHit  `json:"sample,omitempty"`
	Error    string            `json:"error,omitempty"`
	Endpoint string            `json:"endpoint,omitempty"`
}

// AzureSearchClient calls Azure AI Search index search or KB retrieve.
type AzureSearchClient struct {
	conn       *AzureSearchConnection
	httpClient *http.Client
	tokenBase  string // override for tests

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
}

// NewAzureSearchClient builds a Search REST client.
func NewAzureSearchClient(conn *AzureSearchConnection) *AzureSearchClient {
	if conn == nil || conn.Config == nil {
		return nil
	}
	return &AzureSearchClient{
		conn:       conn,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
}

// TestQuery runs a lightweight query and returns sample hits.
func (c *AzureSearchClient) TestQuery(ctx context.Context, query string, top int) (*AzureSearchProbeResult, error) {
	if c == nil || c.conn == nil || c.conn.Config == nil {
		return nil, fmt.Errorf("azure search client not configured")
	}
	query = strings.TrimSpace(query)
	if query == "" {
		query = "test"
	}
	if top <= 0 {
		top = 3
	}
	hits, err := c.Search(ctx, query, top)
	out := &AzureSearchProbeResult{
		OK:       err == nil,
		Mode:     c.conn.Config.Mode,
		Endpoint: c.conn.Config.Endpoint,
		Hits:     len(hits),
		Sample:   hits,
	}
	if err != nil {
		out.Error = err.Error()
		return out, err
	}
	return out, nil
}

// Search queries the configured index or knowledge base.
func (c *AzureSearchClient) Search(ctx context.Context, query string, top int) ([]AzureSearchHit, error) {
	if c == nil || c.conn == nil || c.conn.Config == nil {
		return nil, fmt.Errorf("azure search client not configured")
	}
	cfg := c.conn.Config
	switch cfg.Mode {
	case AzureSearchModeIndex:
		return c.searchIndex(ctx, query, top)
	case AzureSearchModeKnowledgeBase:
		return c.retrieveKnowledgeBase(ctx, query, top)
	default:
		return nil, fmt.Errorf("unsupported mode %q", cfg.Mode)
	}
}

func (c *AzureSearchClient) searchIndex(ctx context.Context, query string, top int) ([]AzureSearchHit, error) {
	cfg := c.conn.Config
	apiVer := cfg.APIVersion
	if apiVer == "" {
		apiVer = "2024-07-01"
	}
	path := fmt.Sprintf("%s/indexes/%s/docs/search?api-version=%s",
		cfg.Endpoint, url.PathEscape(cfg.IndexName), url.QueryEscape(apiVer))

	selectFields := uniqueStrings(cfg.IDField, cfg.TitleField)
	selectFields = append(selectFields, cfg.ContentFields...)
	body := map[string]any{
		"search": query,
		"top":    top,
		"select": strings.Join(selectFields, ","),
	}
	raw, err := c.postJSON(ctx, path, body)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Value []map[string]any `json:"value"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode index search response: %w", err)
	}
	out := make([]AzureSearchHit, 0, len(resp.Value))
	for _, row := range resp.Value {
		score, _ := row["@search.score"].(float64)
		id := fieldString(row, cfg.IDField)
		title := fieldString(row, cfg.TitleField)
		content := joinContentFields(row, cfg.ContentFields)
		if id == "" && title == "" && content == "" {
			continue
		}
		out = append(out, AzureSearchHit{
			DocumentID: id,
			Title:      title,
			Content:    content,
			Score:      score,
			IndexOrKB:  cfg.IndexName,
		})
	}
	return out, nil
}

func (c *AzureSearchClient) retrieveKnowledgeBase(ctx context.Context, query string, top int) ([]AzureSearchHit, error) {
	cfg := c.conn.Config
	apiVer := cfg.APIVersion
	if apiVer == "" {
		apiVer = "2025-11-01-preview"
	}
	kbName := strings.ReplaceAll(cfg.KnowledgeBaseName, "'", "''")
	path := fmt.Sprintf("%s/knowledgebases('%s')/retrieve?api-version=%s",
		cfg.Endpoint, kbName, url.QueryEscape(apiVer))

	body := map[string]any{
		"messages": []map[string]any{
			{
				"role": "user",
				"content": []map[string]string{
					{"type": "text", "text": query},
				},
			},
		},
		"outputMode":                 "extractiveData",
		"retrievalReasoningEffort":  map[string]string{"kind": "minimal"},
		"includeActivity":           true,
		"maxRuntimeInSeconds":        30,
		"maxOutputDocuments":         top,
	}
	raw, err := c.postJSON(ctx, path, body)
	if err != nil {
		return nil, err
	}
	return parseKnowledgeBaseHits(raw, cfg, top)
}

func parseKnowledgeBaseHits(raw []byte, cfg *AzureSearchInlineConfig, top int) ([]AzureSearchHit, error) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decode kb retrieve response: %w", err)
	}
	refs := extractKBReferences(doc)
	if len(refs) == 0 {
		// Fallback: try activity output documents.
		refs = extractKBActivityDocs(doc)
	}
	out := make([]AzureSearchHit, 0, len(refs))
	for _, ref := range refs {
		id := fieldString(ref, "referenceId")
		if id == "" {
			id = fieldString(ref, "id")
		}
		if id == "" {
			id = fieldString(ref, cfg.IDField)
		}
		title := fieldString(ref, "title")
		if title == "" {
			title = fieldString(ref, cfg.TitleField)
		}
		content := fieldString(ref, "snippet")
		if content == "" {
			content = fieldString(ref, "content")
		}
		if content == "" {
			content = joinContentFields(ref, cfg.ContentFields)
		}
		score, _ := ref["score"].(float64)
		if score == 0 {
			score, _ = ref["rerankerScore"].(float64)
		}
		out = append(out, AzureSearchHit{
			DocumentID: id,
			Title:      title,
			Content:    content,
			Score:      score,
			IndexOrKB:  cfg.KnowledgeBaseName,
		})
		if top > 0 && len(out) >= top {
			break
		}
	}
	return out, nil
}

func extractKBReferences(doc map[string]any) []map[string]any {
	for _, key := range []string{"references", "referenceData"} {
		if refs, ok := doc[key].([]any); ok {
			return mapsFromAnySlice(refs)
		}
	}
	return nil
}

func extractKBActivityDocs(doc map[string]any) []map[string]any {
	act, _ := doc["activity"].(map[string]any)
	if act == nil {
		act, _ = doc["activityLog"].(map[string]any)
	}
	if act == nil {
		return nil
	}
	out := []map[string]any{}
	walkActivityDocs(act, &out)
	return out
}

func walkActivityDocs(node map[string]any, out *[]map[string]any) {
	for k, v := range node {
		switch x := v.(type) {
		case map[string]any:
			if strings.Contains(strings.ToLower(k), "document") || strings.Contains(strings.ToLower(k), "reference") {
				*out = append(*out, x)
			}
			walkActivityDocs(x, out)
		case []any:
			for _, item := range x {
				if m, ok := item.(map[string]any); ok {
					if strings.Contains(strings.ToLower(k), "document") || strings.Contains(strings.ToLower(k), "reference") {
						*out = append(*out, m)
					}
					walkActivityDocs(m, out)
				}
			}
		}
	}
}

func mapsFromAnySlice(in []any) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, item := range in {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func (c *AzureSearchClient) postJSON(ctx context.Context, apiURL string, body any) ([]byte, error) {
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if err := c.authorize(ctx, req); err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("azure search HTTP %d: %s", resp.StatusCode, truncateErrBody(raw))
	}
	return raw, nil
}

func (c *AzureSearchClient) authorize(ctx context.Context, req *http.Request) error {
	cfg := c.conn.Config
	switch cfg.AuthType {
	case AzureSearchAuthAPIKey:
		req.Header.Set("api-key", cfg.APIKey)
		return nil
	case AzureSearchAuthEntraClient, AzureSearchAuthManagedIdentity:
		token, err := c.token(ctx)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	default:
		return fmt.Errorf("unsupported auth_type %q", cfg.AuthType)
	}
}

func (c *AzureSearchClient) token(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.accessToken != "" && time.Now().Before(c.tokenExpiry.Add(-60*time.Second)) {
		return c.accessToken, nil
	}
	cfg := c.conn.Config
	var token string
	var expiresIn int
	var err error
	switch cfg.AuthType {
	case AzureSearchAuthEntraClient:
		token, expiresIn, err = c.clientCredentialsToken(ctx, cfg)
	case AzureSearchAuthManagedIdentity:
		token, expiresIn, err = c.managedIdentityToken(ctx, cfg.ClientID)
	default:
		return "", fmt.Errorf("token auth not configured")
	}
	if err != nil {
		return "", err
	}
	c.accessToken = token
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	c.tokenExpiry = time.Now().Add(time.Duration(expiresIn) * time.Second)
	return c.accessToken, nil
}

func (c *AzureSearchClient) clientCredentialsToken(ctx context.Context, cfg *AzureSearchInlineConfig) (string, int, error) {
	form := url.Values{}
	form.Set("client_id", cfg.ClientID)
	form.Set("client_secret", cfg.ClientSecret)
	form.Set("scope", azureSearchTokenScope)
	form.Set("grant_type", "client_credentials")
	tokenURL := c.tokenBase
	if tokenURL == "" {
		tokenURL = fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/token", url.PathEscape(cfg.TenantID))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", 0, fmt.Errorf("token HTTP %d: %s", resp.StatusCode, truncateErrBody(body))
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", 0, err
	}
	if out.AccessToken == "" {
		return "", 0, fmt.Errorf("empty access_token from Azure AD")
	}
	return out.AccessToken, out.ExpiresIn, nil
}

func (c *AzureSearchClient) managedIdentityToken(ctx context.Context, clientID string) (string, int, error) {
	q := url.Values{}
	q.Set("api-version", "2019-08-01")
	q.Set("resource", "https://search.azure.com")
	if strings.TrimSpace(clientID) != "" {
		q.Set("client_id", strings.TrimSpace(clientID))
	}
	tokenURL := c.tokenBase
	if tokenURL == "" {
		tokenURL = "http://169.254.169.254/metadata/identity/oauth2/token?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenURL, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Metadata", "true")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("managed identity token: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", 0, fmt.Errorf("managed identity HTTP %d: %s", resp.StatusCode, truncateErrBody(body))
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   string `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", 0, err
	}
	if out.AccessToken == "" {
		return "", 0, fmt.Errorf("empty access_token from managed identity")
	}
	exp := 3600
	if out.ExpiresIn != "" {
		if n, err := strconvAtoi(out.ExpiresIn); err == nil && n > 0 {
			exp = n
		}
	}
	return out.AccessToken, exp, nil
}

func strconvAtoi(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

func fieldString(row map[string]any, key string) string {
	if row == nil || key == "" {
		return ""
	}
	v, ok := row[key]
	if !ok {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strings.TrimSpace(fmt.Sprintf("%.0f", x))
	default:
		b, _ := json.Marshal(x)
		return strings.TrimSpace(string(b))
	}
}

func joinContentFields(row map[string]any, fields []string) string {
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		if s := fieldString(row, f); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

func uniqueStrings(vals ...string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func truncateErrBody(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 240 {
		return s[:240] + "…"
	}
	return s
}

// ProbeAzureSearchConnection validates connectivity (TestQuery with default text).
func ProbeAzureSearchConnection(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	query string,
) (*AzureSearchProbeResult, error) {
	conn, err := ResolveAzureSearchConnectionFromProbeInput(ctx, q, mode, datasourceID, inlineJSON)
	if err != nil {
		return nil, err
	}
	client := NewAzureSearchClient(conn)
	return client.TestQuery(ctx, query, 3)
}