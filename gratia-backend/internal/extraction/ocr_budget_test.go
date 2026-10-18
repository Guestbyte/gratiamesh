package extraction

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPathMatchesSkipGlob(t *testing.T) {
	globs := []string{"*.gif", "**/screenshots/**", "temp/*"}
	require.True(t, PathMatchesSkipGlob("photo.gif", globs))
	require.True(t, PathMatchesSkipGlob("s3:bucket/screenshots/a.png", globs))
	require.True(t, PathMatchesSkipGlob("temp/x.png", globs))
	require.False(t, PathMatchesSkipGlob("docs/readme.pdf", globs))
	require.False(t, PathMatchesSkipGlob("", globs))
}

func TestTryConsumeOCRDayBudget(t *testing.T) {
	ResetOCRDayBudgetForTest()
	require.True(t, TryConsumeOCRDayBudget(2, 3))
	require.Equal(t, int64(2), OCRDayBudgetUsed())
	require.False(t, TryConsumeOCRDayBudget(2, 3))
	require.Equal(t, int64(2), OCRDayBudgetUsed())
	require.True(t, TryConsumeOCRDayBudget(1, 3))
	require.Equal(t, int64(3), OCRDayBudgetUsed())
	ResetOCRDayBudgetForTest()
	require.True(t, TryConsumeOCRDayBudget(100, 0)) // unlimited
}

func TestShouldSkipOCRForSyncKey(t *testing.T) {
	cfg := DefaultOCRConfig(OCRConfig{MaxImagesPerSync: 2})
	c := &SyncOCRCounter{}
	require.False(t, ShouldSkipOCRForSyncKey("a.png", c, cfg))
	NoteSyncOCRImage("a.png", c)
	NoteSyncOCRImage("b.jpg", c)
	require.Equal(t, 2, c.Enqueued)
	require.True(t, ShouldSkipOCRForSyncKey("c.webp", c, cfg))
	require.False(t, ShouldSkipOCRForSyncKey("doc.pdf", c, cfg))
}

func TestParseOCRConfigJSON_CostCaps(t *testing.T) {
	cfg := ParseOCRConfigJSON([]byte(`{"max_images_per_sync":10,"max_images_per_day":20,"skip_globs":["*.gif"]}`))
	require.Equal(t, 10, cfg.MaxImagesPerSync)
	require.Equal(t, 20, cfg.MaxImagesPerDay)
	require.Equal(t, []string{"*.gif"}, cfg.SkipGlobs)

	defaults := ParseOCRConfigJSON([]byte(`{}`))
	require.Equal(t, defaultOCRMaxImagesPerSync, defaults.MaxImagesPerSync)
	require.Equal(t, defaultOCRMaxImagesPerDay, defaults.MaxImagesPerDay)
}
