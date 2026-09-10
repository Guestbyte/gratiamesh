package dataagent

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// MemoryBackend is a tiny in-memory Backend used in V1 and in unit
// tests. It serves a single hard-coded table named 'data' with three
// columns (id, name, amount) and three rows. It supports the only
// statement the V1 stub generator emits: 'SELECT * FROM data LIMIT N',
// optionally with a WHERE name = '...' clause.
type MemoryBackend struct {
	mu sync.Mutex
}

// NewMemoryBackend returns a ready-to-use in-memory backend.
func NewMemoryBackend() *MemoryBackend { return &MemoryBackend{} }

func (m *MemoryBackend) Name() string { return "memory" }
func (m *MemoryBackend) Close() error  { return nil }

// dataTable is the entire dataset served by the V1 stub. Three rows,
// three columns. Keep it tiny: every Answer call hits this slice.
var dataTable = []struct {
	ID     int64
	Name   string
	Amount int64
}{
	{1, "alpha", 100},
	{2, "beta", 250},
	{3, "gamma", 175},
}

// Query implements Backend. Only 'SELECT * FROM data [WHERE name = '...']'
// is supported. Any other statement returns an error so the unit tests
// fail loudly if the validator is bypassed.
func (m *MemoryBackend) Query(ctx context.Context, sql string) (Rows, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	upper := strings.ToUpper(strings.TrimSpace(sql))
	if !strings.HasPrefix(upper, "SELECT") {
		return nil, fmt.Errorf("memory: only SELECT is supported")
	}
	if !strings.Contains(upper, "FROM DATA") {
		return nil, fmt.Errorf("memory: only 'FROM data' is supported")
	}

	filterName := ""
	if idx := strings.Index(upper, "WHERE"); idx != -1 {
		// Very narrow parser: WHERE NAME = '...'
		rest := sql[idx+len("WHERE"):]
		if eq := strings.Index(rest, "="); eq != -1 {
			val := strings.TrimSpace(rest[eq+1:])
			val = strings.Trim(val, "';")
			filterName = val
		}
	}

	limit := len(dataTable)
	if idx := strings.LastIndex(upper, "LIMIT"); idx != -1 {
		rest := strings.TrimSpace(upper[idx+len("LIMIT"):])
		end := 0
		for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
			end++
		}
		if end > 0 {
			n := 0
			for i := 0; i < end; i++ {
				n = n*10 + int(rest[i]-'0')
			}
			limit = n
		}
	}

	out := make([]struct {
		ID     int64
		Name   string
		Amount int64
	}, 0, limit)
	for _, row := range dataTable {
		if filterName != "" && !strings.EqualFold(row.Name, filterName) {
			continue
		}
		if len(out) >= limit {
			break
		}
		out = append(out, row)
	}
	return &memoryRows{cols: []string{"id", "name", "amount"}, data: out}, nil
}

type memoryRows struct {
	cols []string
	data []struct {
		ID     int64
		Name   string
		Amount int64
	}
	cur  int
	done bool
}

func (r *memoryRows) Columns() []string { return r.cols }

func (r *memoryRows) Next() bool {
	if r.cur >= len(r.data) {
		r.done = true
		return false
	}
	r.cur++
	return true
}

func (r *memoryRows) Scan() (map[string]any, error) {
	row := r.data[r.cur-1]
	return map[string]any{
		"id":     row.ID,
		"name":   row.Name,
		"amount": row.Amount,
	}, nil
}

func (r *memoryRows) Err() error { return nil }
func (r *memoryRows) Close() error {
	r.data = nil
	return nil
}
