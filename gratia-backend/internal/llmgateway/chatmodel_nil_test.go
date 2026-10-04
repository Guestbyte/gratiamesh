package llmgateway

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudwego/eino/schema"
)

// Regression: a nil *BifrostChatModel (agent with no enabled LLM linked)
// used to panic in toChatRequest dereferencing modelID; it must now
// return a clean error.
func TestNilChatModelReturnsCleanError(t *testing.T) {
	var nilModel *BifrostChatModel

	if _, err := nilModel.Generate(context.Background(), []*schema.Message{{Role: schema.User, Content: "hi"}}); !errors.Is(err, ErrNoChatModel) {
		t.Fatalf("Generate(nil) = %v, want ErrNoChatModel", err)
	}
	if _, err := nilModel.Stream(context.Background(), []*schema.Message{{Role: schema.User, Content: "hi"}}); !errors.Is(err, ErrNoChatModel) {
		t.Fatalf("Stream(nil) = %v, want ErrNoChatModel", err)
	}
	if req := nilModel.toChatRequest(nil, false); req.Model != "" {
		t.Fatalf("toChatRequest(nil) = %+v, want zero request", req)
	}
}
