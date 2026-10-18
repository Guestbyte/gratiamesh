package knowledgesvc

import (
	"context"
	"encoding/json"
	"testing"

	"gratia/internal/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRSSFeedURLFromMetadata(t *testing.T) {
	tests := []struct {
		name     string
		metadata json.RawMessage
		want     string
	}{
		{
			name:     "empty",
			metadata: nil,
			want:     "",
		},
		{
			name:     "valid rss_feed_url",
			metadata: json.RawMessage(`{"rss_feed_url":"https://example.com/rss.xml"}`),
			want:     "https://example.com/rss.xml",
		},
		{
			name:     "invalid JSON",
			metadata: json.RawMessage(`{invalid`),
			want:     "",
		},
		{
			name:     "missing feed_url",
			metadata: json.RawMessage(`{"other":"value"}`),
			want:     "",
		},
		{
			name:     "empty string",
			metadata: json.RawMessage(`{"feed_url":""}`),
			want:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rssFeedURLFromMetadata(tt.metadata)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestValidateRSSCreateInput(t *testing.T) {
	tests := []struct {
		name    string
		feedURL string
		wantErr bool
	}{
		{
			name:    "valid https",
			feedURL: "https://example.com/rss.xml",
			wantErr: false,
		},
		{
			name:    "valid http",
			feedURL: "http://example.com/rss.xml",
			wantErr: false,
		},
		{
			name:    "empty",
			feedURL: "",
			wantErr: true,
		},
		{
			name:    "whitespace only",
			feedURL: "   ",
			wantErr: true,
		},
		{
			name:    "no scheme",
			feedURL: "example.com/rss.xml",
			wantErr: true,
		},
		{
			name:    "ftp scheme",
			feedURL: "ftp://example.com/rss.xml",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateRSSCreateInput(tt.feedURL)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestParseRSS2Entries(t *testing.T) {
	raw := []byte(`<?xml version="1.0"?>
<rss version="2.0">
  <channel>
    <item>
      <title>Test Article 1</title>
      <link>https://example.com/1</link>
      <description>Description 1</description>
      <pubDate>Mon, 01 Jan 2024 00:00:00 GMT</pubDate>
    </item>
    <item>
      <title>Test Article 2</title>
      <link>https://example.com/2</link>
      <description>Description 2</description>
    </item>
  </channel>
</rss>`)

	entries := parseRSS2Entries(raw)
	require.Len(t, entries, 2)
	assert.Equal(t, "Test Article 1", entries[0].Title)
	assert.Equal(t, "https://example.com/1", entries[0].Link)
	assert.Equal(t, "Description 1", entries[0].Description)
	assert.NotEmpty(t, entries[0].PubDate)
	assert.Equal(t, "Test Article 2", entries[1].Title)
	assert.Equal(t, "https://example.com/2", entries[1].Link)
}

func TestParseRSS2EntriesEmpty(t *testing.T) {
	raw := []byte(`<?xml version="1.0"?>
<rss version="2.0">
  <channel>
  </channel>
</rss>`)

	entries := parseRSS2Entries(raw)
	assert.Empty(t, entries)
}

func TestParseAtomEntries(t *testing.T) {
	raw := []byte(`<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Test Feed</title>
  <entry>
    <title>Atom Entry 1</title>
    <link href="https://example.com/atom/1"/>
    <summary>Summary 1</summary>
    <updated>2024-01-01T00:00:00Z</updated>
  </entry>
  <entry>
    <title>Atom Entry 2</title>
    <link href="https://example.com/atom/2"/>
    <content>Content 2</content>
  </entry>
</feed>`)

	entries := parseAtomEntries(raw)
	require.Len(t, entries, 2)
	assert.Equal(t, "Atom Entry 1", entries[0].Title)
	assert.Equal(t, "https://example.com/atom/1", entries[0].Link)
	assert.Equal(t, "Summary 1", entries[0].Description)
	assert.NotEmpty(t, entries[0].PubDate)
	assert.Equal(t, "Atom Entry 2", entries[1].Title)
	assert.Equal(t, "https://example.com/atom/2", entries[1].Link)
}

func TestParseAtomEntriesEmpty(t *testing.T) {
	raw := []byte(`<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Empty Feed</title>
</feed>`)

	entries := parseAtomEntries(raw)
	assert.Empty(t, entries)
}

func TestParseRSSEntries(t *testing.T) {
	t.Run("rss2", func(t *testing.T) {
		raw := []byte(`<?xml version="1.0"?>
<rss version="2.0"><channel>
<item><title>T1</title><link>https://example.com/1</link></item>
</channel></rss>`)
		entries, err := parseRSSEntries(raw, "https://example.com")
		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Equal(t, "T1", entries[0].Title)
	})

	t.Run("atom", func(t *testing.T) {
		raw := []byte(`<?xml version="1.0"?>
<feed xmlns="http://www.w3.org/2005/Atom">
<entry><title>T1</title><link href="https://example.com/1"/></entry>
</feed>`)
		entries, err := parseRSSEntries(raw, "https://example.com")
		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Equal(t, "T1", entries[0].Title)
	})

	t.Run("invalid xml", func(t *testing.T) {
		_, err := parseRSSEntries([]byte(`invalid xml`), "https://example.com")
		assert.Error(t, err)
	})
}

func TestProbeRSSFeedValidation(t *testing.T) {
	ctx := context.Background()

	t.Run("empty url", func(t *testing.T) {
		res, err := ProbeRSSFeed(ctx, "")
		require.NoError(t, err)
		assert.False(t, res.OK)
		assert.Contains(t, res.Message, "required")
	})

	t.Run("invalid scheme", func(t *testing.T) {
		res, err := ProbeRSSFeed(ctx, "ftp://example.com/rss.xml")
		require.NoError(t, err)
		assert.False(t, res.OK)
		assert.Contains(t, res.Message, "HTTP(S)")
	})

	t.Run("no scheme", func(t *testing.T) {
		res, err := ProbeRSSFeed(ctx, "example.com/rss.xml")
		require.NoError(t, err)
		assert.False(t, res.OK)
		assert.Contains(t, res.Message, "HTTP(S)")
	})
}

func TestMin(t *testing.T) {
	assert.Equal(t, 1, min(1, 2))
	assert.Equal(t, 1, min(2, 1))
	assert.Equal(t, 5, min(5, 5))
}

func TestRSSDisplayInfoFor(t *testing.T) {
	t.Run("with rss_feed_url", func(t *testing.T) {
		info := RSSDisplayInfoFor(db.GratiaKnowledge{
			Metadata: json.RawMessage(`{"rss_feed_url":"https://example.com/rss.xml"}`),
		})
		assert.Equal(t, "https://example.com/rss.xml", info.FeedURL)
	})

	t.Run("empty metadata", func(t *testing.T) {
		info := RSSDisplayInfoFor(db.GratiaKnowledge{})
		assert.Equal(t, "", info.FeedURL)
	})
}
