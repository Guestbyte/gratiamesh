package webhooks

import (
	"net/http"
	"strings"
	"testing"
)

func TestRenderBodyAndHeader(t *testing.T) {
	h := http.Header{}
	h.Set("X-GitHub-Event", "push")
	msg, err := Render(
		"Event {{header:X-GitHub-Event}}.\n{{body}}",
		[]byte("hello"),
		h,
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "push") || !strings.Contains(msg, "hello") {
		t.Fatalf("unexpected render: %q", msg)
	}
}

func TestRenderBodyJSON(t *testing.T) {
	msg, err := Render("{{body_json}}", []byte(`{"a":1,"b":"x"}`), nil, "SYS")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(msg, "SYS\n\n") {
		t.Fatalf("missing prefix: %q", msg)
	}
	if !strings.Contains(msg, `"a":1`) {
		t.Fatalf("expected compact json: %q", msg)
	}
}

func TestRenderInvalidJSONBodyJSONEmpty(t *testing.T) {
	msg, err := Render("x={{body_json}}", []byte("not-json"), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if msg != "x=" {
		t.Fatalf("got %q", msg)
	}
}

func TestRenderBinaryBody(t *testing.T) {
	msg, err := Render("{{body}}", []byte{0xff, 0xfe, 0xfd}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if msg != "[binary]" {
		t.Fatalf("got %q", msg)
	}
}
