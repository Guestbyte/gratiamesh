package guardrails

import "testing"

func TestExtractQuotedSpans(t *testing.T) {
	spans := ExtractQuotedSpans(`See "Hemoglobina glicosilada en rango" and «otro pasaje clinico» here.`)
	if len(spans) != 2 {
		t.Fatalf("spans=%v", spans)
	}
	short := ExtractQuotedSpans(`He said "OK" only.`)
	if len(short) != 0 {
		t.Fatalf("expected short filtered, got %v", short)
	}
}

func TestVerifyLiteralQuotesCaseFold(t *testing.T) {
	passages := []KnowledgePassage{{
		ChunkID: "c1", KnowledgeID: "k1",
		Snippet: "Patient has Hemoglobina glicosilada en rango normal.",
	}}
	answer := `The note says "hemoglobina glicosilada en rango".`
	claims := VerifyLiteralQuotes(answer, passages)
	if len(claims) != 1 || !claims[0].Verified || claims[0].ChunkID != "c1" {
		t.Fatalf("claims=%#v", claims)
	}
	if claims[0].CharStart == nil || claims[0].CharEnd == nil {
		t.Fatal("expected offsets")
	}
}

func TestVerifyLiteralQuotesUnverified(t *testing.T) {
	passages := []KnowledgePassage{{ChunkID: "c1", Snippet: "totally different corpus text here"}}
	claims := VerifyLiteralQuotes(`Claim: "this quote is not in the source"`, passages)
	if len(claims) != 1 || claims[0].Verified {
		t.Fatalf("claims=%#v", claims)
	}
}
