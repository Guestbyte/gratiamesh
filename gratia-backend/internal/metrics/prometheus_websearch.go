package metrics

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

var (
	webSearchMu    sync.Mutex
	webSearchByKey = map[string]*atomic.Uint64{}
)

// IncWebSearch counts one web_search tool outcome (provider + result).
// result: ok | error | quota_exceeded
func IncWebSearch(provider, result string) {
	if provider == "" {
		provider = "unknown"
	}
	if result == "" {
		result = "error"
	}
	addLabeledCounter(&webSearchMu, webSearchByKey, provider+"|"+result, 1)
}

// WriteWebSearchPrometheus emits gratiamesh_web_search_total{provider,result}.
func WriteWebSearchPrometheus(w io.Writer) {
	webSearchMu.Lock()
	defer webSearchMu.Unlock()
	fmt.Fprintf(w, "# HELP gratiamesh_web_search_total Web search tool calls by provider and result\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_web_search_total counter\n")
	for k, c := range webSearchByKey {
		provider, result, _ := splitTwo(k)
		fmt.Fprintf(w, "gratiamesh_web_search_total{provider=%q,result=%q} %d\n", provider, result, c.Load())
	}
}

func splitTwo(k string) (a, b string, ok bool) {
	for i := 0; i < len(k); i++ {
		if k[i] == '|' {
			return k[:i], k[i+1:], true
		}
	}
	return k, "", false
}
