package extraction

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPDFNeedsPageRasterOCR(t *testing.T) {
	require.True(t, PDFNeedsPageRasterOCR("", 1))
	require.True(t, PDFNeedsPageRasterOCR("hi", 3))
	long := make([]rune, 200)
	for i := range long {
		long[i] = 'a'
	}
	require.False(t, PDFNeedsPageRasterOCR(string(long), 1))
}

func TestRasterizePDFPages_MissingBinaryOrMinimal(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm not installed")
	}
	// Minimal valid-ish PDF may fail render; ensure API returns structured error not panic.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := RasterizePDFPages(ctx, []byte("%PDF-1.4\n"), 1, 72)
	require.Error(t, err)
}

func TestParsePdftoppmPage(t *testing.T) {
	require.Equal(t, 1, parsePdftoppmPage("page-1.png"))
	require.Equal(t, 12, parsePdftoppmPage("page-12.png"))
}
