package metrics

import (
	"fmt"
	"io"
	"sync/atomic"
)

var (
	ocrImagesOK      atomic.Uint64
	ocrImagesError   atomic.Uint64
	ocrImagesSkipped atomic.Uint64
)

// AddOCRImage records one OCR image attempt outcome (ok|error|skipped_*).
func AddOCRImage(status string) {
	switch status {
	case "ok":
		ocrImagesOK.Add(1)
	case "error":
		ocrImagesError.Add(1)
	default:
		ocrImagesSkipped.Add(1)
	}
}

// WriteExtractionPrometheus emits OCR counters in Prometheus text format.
func WriteExtractionPrometheus(w io.Writer) {
	fmt.Fprintf(w, "# HELP gratia_extraction_ocr_images_total Vision OCR images processed by status\n")
	fmt.Fprintf(w, "# TYPE gratia_extraction_ocr_images_total counter\n")
	fmt.Fprintf(w, "gratia_extraction_ocr_images_total{status=\"ok\"} %d\n", ocrImagesOK.Load())
	fmt.Fprintf(w, "gratia_extraction_ocr_images_total{status=\"error\"} %d\n", ocrImagesError.Load())
	fmt.Fprintf(w, "gratia_extraction_ocr_images_total{status=\"skipped\"} %d\n", ocrImagesSkipped.Load())
}
