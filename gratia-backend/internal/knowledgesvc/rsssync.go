package knowledgesvc

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/ssrf"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const jobKindSyncKnowledgeRSS = "SyncKnowledgeRSSJob"

const defaultRSSUserAgent = "GratiaMesh-RSS/2.0"
const rssMaxBodyBytes = 10 * 1024 * 1024

// ValidateRSSCreateInput validates rss collection create payload.
func ValidateRSSCreateInput(feedURL string) error {
	u := strings.TrimSpace(feedURL)
	if u == "" {
		return fmt.Errorf("feed_url is required")
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("feed_url must be an HTTP(S) URL")
	}
	return ssrf.AssertSafeHTTPURL(u)
}

// RSSSyncResult is the outcome of syncing a single RSS feed.
type RSSSyncResult struct {
	EntriesDiscovered int      `json:"entries_discovered"`
	EntriesNew        int      `json:"entries_new"`
	Errors            []string `json:"errors,omitempty"`
}

// SyncFromRSS fetches an RSS/Atom feed, creates documents for each entry,
// and returns the result.
func SyncFromRSS(ctx context.Context, queries *db.Queries, knowledgeID uuid.UUID, trigger string) (*RSSSyncResult, error) {
	k, err := queries.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return nil, fmt.Errorf("knowledge not found: %w", err)
	}
	if k.SourceType != "rss" {
		return nil, fmt.Errorf("knowledge is not an rss source")
	}

	feedURL := rssFeedURLFromMetadata(k.Metadata)
	if feedURL == "" {
		return nil, fmt.Errorf("rss feed_url is empty in metadata")
	}

	// Acquire index lock.
	owner := pgtype.Text{String: fmt.Sprintf("rss-sync-%s", knowledgeID.String()), Valid: true}
	if _, err := queries.TryAcquireKnowledgeIndexLock(ctx, db.TryAcquireKnowledgeIndexLockParams{
		ID:        knowledgeID,
		Owner:     owner,
		StaleSecs: 300,
	}); err != nil {
		return nil, ErrIndexInProgress
	}
	defer func() {
		_ = queries.ReleaseKnowledgeIndexLock(ctx, db.ReleaseKnowledgeIndexLockParams{
			ID:           knowledgeID,
			Owner:        owner,
			DurationSecs: 0,
		})
	}()

	res, err := syncRSSFeedImpl(ctx, queries, k, feedURL)
	if err != nil {
		_ = queries.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
			ID:        knowledgeID,
			LastError: pgtype.Text{String: err.Error(), Valid: true},
		})
		return nil, err
	}

	_ = queries.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{
		ID:     knowledgeID,
		Status: "ready",
	})
	_ = queries.ClearKnowledgeLastError(ctx, knowledgeID)

	now := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	next := ComputeNextSyncAtAfterIndex(pgText(k.SyncSchedule), k.LastIndexDurationSecs)
	_ = queries.UpdateKnowledgeSyncState(ctx, db.UpdateKnowledgeSyncStateParams{
		ID:           knowledgeID,
		LastSyncedAt: now,
		NextSyncAt:   next,
	})

	return res, nil
}

func rssFeedURLFromMetadata(md json.RawMessage) string {
	if len(md) == 0 {
		return ""
	}
	var m map[string]interface{}
	if err := json.Unmarshal(md, &m); err != nil {
		return ""
	}
	if v, ok := m["rss_feed_url"].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func syncRSSFeedImpl(ctx context.Context, queries *db.Queries, k db.GratiaKnowledge, feedURL string) (*RSSSyncResult, error) {
	res := &RSSSyncResult{}

	if err := ssrf.AssertSafeHTTPURL(feedURL); err != nil {
		return nil, fmt.Errorf("unsafe feed_url: %w", err)
	}

	// Fetch feed via HTTP.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", defaultRSSUserAgent)
	req.Header.Set("Accept", "application/rss+xml,application/atom+xml,text/xml,*/*")
	client := ssrf.SafeHTTPClient(30 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch feed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("feed returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, rssMaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read feed: %w", err)
	}
	if len(body) > rssMaxBodyBytes {
		return nil, fmt.Errorf("feed too large")
	}

	entries, err := parseRSSEntries(body, feedURL)
	if err != nil {
		return nil, fmt.Errorf("parse feed: %w", err)
	}
	res.EntriesDiscovered = len(entries)
	if len(entries) == 0 {
		return res, nil
	}

	for _, entry := range entries {
		docID, err := upsertRSSDocument(ctx, queries, k.ID, entry)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", entry.Link, err))
			continue
		}
		if err := enqueueIngestDocumentJob(ctx, queries, docID); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s ingest job: %v", entry.Link, err))
			continue
		}
		res.EntriesNew++
	}

	return res, nil
}

type rssEntry struct {
	Title       string
	Link        string
	Description string
	PubDate     string
	GUID        string
}

func parseRSSEntries(body []byte, baseURL string) ([]rssEntry, error) {
	if entries := parseRSS2Entries(body); len(entries) > 0 {
		return entries, nil
	}
	if entries := parseAtomEntries(body); len(entries) > 0 {
		return entries, nil
	}
	return nil, fmt.Errorf("unrecognized feed format")
}

func parseRSS2Entries(body []byte) []rssEntry {
	var doc struct {
		Channel struct {
			Items []struct {
				Title       string `xml:"title"`
				Link        string `xml:"link"`
				Description string `xml:"description"`
				PubDate     string `xml:"pubDate"`
				GUID        string `xml:"guid"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil
	}
	out := make([]rssEntry, 0, len(doc.Channel.Items))
	for _, it := range doc.Channel.Items {
		link := strings.TrimSpace(it.Link)
		if link == "" {
			link = strings.TrimSpace(it.GUID)
			if !strings.HasPrefix(link, "http") {
				continue
			}
		}
		out = append(out, rssEntry{
			Title:       strings.TrimSpace(it.Title),
			Link:        link,
			Description: strings.TrimSpace(it.Description),
			PubDate:     strings.TrimSpace(it.PubDate),
			GUID:        strings.TrimSpace(it.GUID),
		})
	}
	return out
}

func parseAtomEntries(body []byte) []rssEntry {
	var doc struct {
		Entries []struct {
			Title   string `xml:"title"`
			Links   []struct {
				Href string `xml:"href,attr"`
				Rel  string `xml:"rel,attr"`
			} `xml:"link"`
			Summary string `xml:"summary"`
			Content string `xml:"content"`
			Updated string `xml:"updated"`
			ID      string `xml:"id"`
		} `xml:"entry"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil
	}
	out := make([]rssEntry, 0, len(doc.Entries))
	for _, e := range doc.Entries {
		var link string
		for _, l := range e.Links {
			href := strings.TrimSpace(l.Href)
			if href == "" || !strings.HasPrefix(href, "http") {
				continue
			}
			rel := strings.TrimSpace(strings.ToLower(l.Rel))
			if rel == "" || rel == "alternate" {
				link = href
				break
			}
		}
		if link == "" {
			continue
		}
		desc := strings.TrimSpace(e.Summary)
		if desc == "" {
			desc = strings.TrimSpace(e.Content)
		}
		out = append(out, rssEntry{
			Title:       strings.TrimSpace(e.Title),
			Link:        link,
			Description: desc,
			PubDate:     strings.TrimSpace(e.Updated),
			GUID:        strings.TrimSpace(e.ID),
		})
	}
	return out
}

func upsertRSSDocument(ctx context.Context, queries *db.Queries, knowledgeID uuid.UUID, entry rssEntry) (uuid.UUID, error) {
	fileName := entry.Title
	if fileName == "" {
		fileName = entry.GUID
	}
	if fileName == "" {
		fileName = entry.Link
	}
	fileName = strings.ReplaceAll(fileName, "/", "-")
	fileName = strings.ReplaceAll(fileName, "\\", "-")
	if fileName == "" {
		fileName = "untitled"
	}

	sourceURI := entry.Link
	if sourceURI == "" {
		sourceURI = entry.GUID
	}

	extracted := fmt.Sprintf("Title: %s\nLink: %s\nPublished: %s\n\n%s",
		entry.Title, entry.Link, entry.PubDate, entry.Description)

	existing, err := queries.GetKnowledgeDocumentBySourceURI(ctx, db.GetKnowledgeDocumentBySourceURIParams{
		KnowledgeID: knowledgeID,
		SourceURI:   pgtype.Text{String: sourceURI, Valid: true},
	})
	if err == nil && existing.ID != uuid.Nil {
		_, _ = queries.UpdateKnowledgeDocument(ctx, db.UpdateKnowledgeDocumentParams{
			ID:            existing.ID,
			FileName:      fileName,
			ContentType:   pgtype.Text{String: "text/html", Valid: true},
			FileSize:      pgtype.Int8{Int64: int64(len(extracted)), Valid: true},
			StorageKey:    pgtype.Text{Valid: false},
			ExtractedText: pgtype.Text{String: extracted, Valid: true},
			Status:        "pending",
			LastError:     pgtype.Text{Valid: false},
		})
		return existing.ID, nil
	}

	doc, err := queries.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
		KnowledgeID:   knowledgeID,
		FileName:      fileName,
		ContentType:   pgtype.Text{String: "text/html", Valid: true},
		FileSize:      pgtype.Int8{Int64: int64(len(extracted)), Valid: true},
		StorageKey:    pgtype.Text{Valid: false},
		ExtractedText: pgtype.Text{String: extracted, Valid: true},
		Status:        "pending",
		SourceURI:     pgtype.Text{String: sourceURI, Valid: true},
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("create document: %w", err)
	}
	return doc.ID, nil
}

func enqueueIngestDocumentJob(ctx context.Context, queries *db.Queries, docID uuid.UUID) error {
	return enqueueBackgroundJob(ctx, queries, jobKindIngestKnowledgeDocument, map[string]uuid.UUID{
		"document_id": docID,
	}, ingestJobMaxAttempts, time.Time{})
}

// EnqueueKnowledgeRSSSync schedules a full sync for an RSS feed collection.
func EnqueueKnowledgeRSSSync(ctx context.Context, queries *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	ReconcileStaleKnowledgeIndex(ctx, queries, knowledgeID)
	active, err := KnowledgeIndexRunActive(ctx, queries, knowledgeID)
	if err != nil {
		return err
	}
	if active {
		RecordIndexRunSkipped(ctx, queries, knowledgeID, trigger, ErrIndexInProgress.Error())
		return ErrIndexInProgress
	}
	return finishEnqueueSync(ctx, knowledgeID, trigger, "rss", enqueueBackgroundJob(ctx, queries, jobKindSyncKnowledgeRSS, SyncRSSJobArgs{
		KnowledgeID: knowledgeID,
		Trigger:     trigger,
	}, 3, time.Time{}))
}

// SyncRSSJobArgs is stored on background_jobs for sync_knowledge_rss.
type SyncRSSJobArgs struct {
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	Trigger     string    `json:"trigger,omitempty"`
}

// RSSProbeResult is the outcome of probing an RSS feed.
type RSSProbeResult struct {
	OK        bool     `json:"ok"`
	Message   string   `json:"message,omitempty"`
	Sample    *rssSample `json:"sample,omitempty"`
}

type rssSample struct {
	Entries   []rssEntryPreview `json:"entries,omitempty"`
	Truncated bool              `json:"truncated,omitempty"`
}

type rssEntryPreview struct {
	Title string `json:"title,omitempty"`
	Link  string `json:"link,omitempty"`
}

// ProbeRSSFeed tests an RSS/Atom feed and returns a preview.
func ProbeRSSFeed(ctx context.Context, feedURL string) (*RSSProbeResult, error) {
	u := strings.TrimSpace(feedURL)
	if u == "" {
		return &RSSProbeResult{OK: false, Message: "feed_url is required"}, nil
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return &RSSProbeResult{OK: false, Message: "feed_url must be an HTTP(S) URL"}, nil
	}
	if err := ssrf.AssertSafeHTTPURL(u); err != nil {
		return &RSSProbeResult{OK: false, Message: err.Error()}, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return &RSSProbeResult{OK: false, Message: err.Error()}, nil
	}
	req.Header.Set("User-Agent", defaultRSSUserAgent)
	req.Header.Set("Accept", "application/rss+xml,application/atom+xml,text/xml,*/*")
	client := ssrf.SafeHTTPClient(30 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return &RSSProbeResult{OK: false, Message: err.Error()}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return &RSSProbeResult{OK: false, Message: fmt.Sprintf("feed returned HTTP %d", resp.StatusCode)}, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, rssMaxBodyBytes+1))
	if err != nil {
		return &RSSProbeResult{OK: false, Message: err.Error()}, nil
	}
	if len(body) > rssMaxBodyBytes {
		return &RSSProbeResult{OK: false, Message: "feed too large"}, nil
	}

	entries, err := parseRSSEntries(body, u)
	if err != nil {
		return &RSSProbeResult{OK: false, Message: err.Error()}, nil
	}

	out := &RSSProbeResult{
		OK:      true,
		Message: fmt.Sprintf("Feed valid — %d entries", len(entries)),
		Sample: &rssSample{
			Entries:   make([]rssEntryPreview, 0, min(len(entries), 5)),
			Truncated: len(entries) > 5,
		},
	}
	for i, e := range entries {
		if i >= 5 {
			break
		}
		out.Sample.Entries = append(out.Sample.Entries, rssEntryPreview{
			Title: e.Title,
			Link:  e.Link,
		})
	}
	return out, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// RSSDisplayInfo exposes RSS metadata for the frontend detail view.
type RSSDisplayInfo struct {
	FeedURL    string `json:"feed_url"`
	LastFeedAt string `json:"last_feed_at,omitempty"`
	EntryCount int    `json:"entry_count"`
}

// RSSDisplayInfoFor builds display info from a knowledge row.
func RSSDisplayInfoFor(k db.GratiaKnowledge) RSSDisplayInfo {
	info := RSSDisplayInfo{
		FeedURL: rssFeedURLFromMetadata(k.Metadata),
	}
	if k.Metadata != nil {
		var m map[string]interface{}
		if err := json.Unmarshal(k.Metadata, &m); err == nil {
			if v, ok := m["rss_entry_count"].(float64); ok {
				info.EntryCount = int(v)
			}
			if v, ok := m["rss_last_feed_at"].(string); ok {
				info.LastFeedAt = v
			}
		}
	}
	return info
}
