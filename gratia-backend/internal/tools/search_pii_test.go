package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
)

type stubRetriever struct {
	docs []*schema.Document
}

func (s stubRetriever) Retrieve(_ context.Context, _ string, _ ...retriever.Option) ([]*schema.Document, error) {
	return s.docs, nil
}

func TestDefaultSearchToolWithPII_MasksCodiceFiscaleWhenDeny(t *testing.T) {
	ret := stubRetriever{
		docs: []*schema.Document{{
			ID:      "doc-1",
			Content: "Codice Fiscale (national identifier) OBRHDO27Z88T579X for PH-00041",
		}},
	}
	denyTool := DefaultSearchToolWithPII(nil, ret, "deny")
	out, err := denyTool.Run(context.Background(), json.RawMessage(`{"query":"PH-00041"}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "OBRHDO27Z88T579X") {
		t.Fatalf("expected codice fiscale to be masked under pii_policy=deny, got: %s", out)
	}
	if !strings.Contains(out, "***579X") {
		t.Fatalf("expected ***579X in masked output, got: %s", out)
	}

	allowTool := DefaultSearchToolWithPII(nil, ret, "allow")
	outAllow, err := allowTool.Run(context.Background(), json.RawMessage(`{"query":"PH-00041"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(outAllow, "OBRHDO27Z88T579X") {
		t.Fatalf("expected unmasked value under pii_policy=allow, got: %s", outAllow)
	}
}
