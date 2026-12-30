package llmgateway

import (
	"io"
	"strings"
	"testing"
)

func TestPIIScrubber_RoundTripAllCategories(t *testing.T) {
	s := NewPIIScrubber()
	orig := "Email fernando@example.com, phone +34 612 345 678, IBAN ES9121000418450200051332, DNI 12345678Z, key sk-1234567890abcdef123456, pass password=SuperSecret99!"
	masked := s.Mask(orig)

	for _, secret := range []string{"fernando@example.com", "+34 612 345 678", "ES9121000418450200051332", "12345678Z", "sk-1234567890abcdef123456", "SuperSecret99!"} {
		if strings.Contains(masked, secret) {
			t.Fatalf("expected %q to be masked, got %q", secret, masked)
		}
	}
	if s.Count() != 6 {
		t.Fatalf("expected 6 redactions, got %d (%q)", s.Count(), masked)
	}
	restored := s.Unmask(masked)
	if restored != orig {
		t.Fatalf("round-trip mismatch:\ngot:  %q\nwant: %q", restored, orig)
	}
}

func TestStreamUnmasker_SplitPlaceholder(t *testing.T) {
	s := NewPIIScrubber()
	masked := s.Mask("Contact alice@example.com now")
	if !strings.Contains(masked, "<<PII_EMAIL_1>>") {
		t.Fatalf("unexpected mask: %q", masked)
	}
	u := NewStreamUnmasker(s)
	chunks := []string{"Contact ", "<<PII_EM", "AIL_1>", "> now"}
	var out strings.Builder
	for _, c := range chunks {
		out.WriteString(u.Feed(c))
	}
	out.WriteString(u.Flush())
	if out.String() != "Contact alice@example.com now" {
		t.Fatalf("stream unmask mismatch: %q", out.String())
	}
}

func TestRewriteSSEStream_CapturesModelAndRehydrates(t *testing.T) {
	s := NewPIIScrubber()
	_ = s.Mask("alice@example.com")
	sse := "data: {\"model\":\"gpt-4o-2024-11-20\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"Hi <<PII_EM\"}}]}\n" +
		"data: {\"model\":\"gpt-4o-2024-11-20\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"AIL_1>>!\"}}]}\n" +
		"data: [DONE]\n"
	var gotModel string
	rc := rewriteSSEStream(io.NopCloser(strings.NewReader(sse)), s, func(m string) { gotModel = m })
	raw, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if gotModel != "gpt-4o-2024-11-20" {
		t.Fatalf("expected model gpt-4o-2024-11-20, got %q", gotModel)
	}
	if !strings.Contains(string(raw), "alice@example.com") {
		t.Fatalf("expected rehydrated email in SSE output, got: %s", string(raw))
	}
}
