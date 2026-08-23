package output_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/gratiamesh/cli/internal/output"
)

func TestPrintJSON(t *testing.T) {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := output.PrintJSON(map[string]any{"a": 1})
	_ = w.Close()
	os.Stdout = old
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	var m map[string]any
	if json.Unmarshal(buf.Bytes(), &m) != nil || m["a"].(float64) != 1 {
		t.Fatalf("out=%s", buf.String())
	}
}

func TestPrintTable(t *testing.T) {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	output.PrintTable([]string{"ID", "Name"}, [][]string{{"1", "a"}, {"2", "b"}})
	_ = w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	s := buf.String()
	if !strings.Contains(s, "ID") || !strings.Contains(s, "a") {
		t.Fatalf("table=%q", s)
	}
}
