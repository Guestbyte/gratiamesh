package metrics

import (
	"fmt"
	"io"
	"sync/atomic"
)

var (
	literalQuotesVerified   atomic.Int64
	literalQuotesUnverified atomic.Int64
)

// IncLiteralQuoteVerified increments verified claim count.
func IncLiteralQuoteVerified(n int) {
	if n > 0 {
		literalQuotesVerified.Add(int64(n))
	}
}

// IncLiteralQuoteUnverified increments unverified claim count.
func IncLiteralQuoteUnverified(n int) {
	if n > 0 {
		literalQuotesUnverified.Add(int64(n))
	}
}

// WriteLiteralQuotesPrometheus emits gratiamesh_literal_quotes_total{result}.
func WriteLiteralQuotesPrometheus(w io.Writer) {
	fmt.Fprintf(w, "# HELP gratiamesh_literal_quotes_total Literal quote verification results\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_literal_quotes_total counter\n")
	fmt.Fprintf(w, "gratiamesh_literal_quotes_total{result=%q} %d\n", "verified", literalQuotesVerified.Load())
	fmt.Fprintf(w, "gratiamesh_literal_quotes_total{result=%q} %d\n", "unverified", literalQuotesUnverified.Load())
}
