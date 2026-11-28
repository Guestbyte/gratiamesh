package discovery

import "testing"

func TestParseProposedDPs(t *testing.T) {
	raw := `{"products":[{"product_key":"invoices","name":"Invoices","kind":"tabular","confidence":0.9,"fields":[{"name":"amount","type":"number","description":"Total","pii_handling":""}]}]}`
	got, err := parseProposedDPs(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ProductKey != "invoices" || len(got[0].Fields) != 1 {
		t.Fatalf("got %#v", got)
	}
}

func TestCandidatesFromProposed(t *testing.T) {
	c := CandidatesFromProposed("doc1", "a.pdf", []ProposedDP{{
		ProductKey: "clientes",
		Name:       "Clientes",
		Kind:       "tabular",
		Confidence: 0.8,
		Fields:     []ProposedField{{Name: "email", Type: "text", PIIHandling: "mask"}},
	}})
	if len(c) != 1 || c[0].FindingType != FindingDataProductCandidate {
		t.Fatalf("got %#v", c)
	}
	if c[0].DetectedBy != DetectedLLM {
		t.Fatalf("detected_by=%q want %q", c[0].DetectedBy, DetectedLLM)
	}
}
