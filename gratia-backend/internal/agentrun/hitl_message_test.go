package agentrun

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestHitlSystemMessageLocale(t *testing.T) {
	es := hitlSystemMessage([]*schema.Message{
		{Role: schema.User, Content: "Guarda esta factura del taller por favor"},
	})
	if es != "Hay una acción pendiente de tu aprobación." {
		t.Fatalf("expected Spanish system message, got %q", es)
	}
	en := hitlSystemMessage([]*schema.Message{
		{Role: schema.User, Content: "Please save this invoice to my table"},
	})
	if en != "An action is waiting for approval." {
		t.Fatalf("expected English system message, got %q", en)
	}
}
