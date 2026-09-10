package discovery

import "regexp"

var (
	emailRegex = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	phoneRegex = regexp.MustCompile(`\+?\d[\d\s\-()]{7,}\d`)
	dniRegex   = regexp.MustCompile(`\b\d{8}[A-Za-z]\b`)
)
