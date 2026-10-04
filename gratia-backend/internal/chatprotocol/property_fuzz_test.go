package chatprotocol

import (
	"math/rand"
	"testing"
	"testing/quick"

	"github.com/cloudwego/eino/schema"
)

func TestPropertySanitizeDropsNilAndIsDeterministic(t *testing.T) {
	property := func(content string, role uint8) bool {
		message := &schema.Message{Role: schema.RoleType([]string{"user", "assistant", "tool", "function"}[role%4]), Content: content}
		first := SanitizeOpenAIAgentMessages([]*schema.Message{nil, message})
		second := SanitizeOpenAIAgentMessages([]*schema.Message{nil, message})
		if len(first) != len(second) {
			return false
		}
		for i := range first {
			if first[i] == nil || second[i] == nil || first[i].Role != second[i].Role || first[i].Content != second[i].Content {
				return false
			}
		}
		return true
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 1000, Rand: rand.New(rand.NewSource(1))}); err != nil {
		t.Fatal(err)
	}
}

func FuzzSanitizeOpenAIAgentMessages(f *testing.F) {
	f.Add("user", "hello")
	f.Add("tool", "<user_message>follow up</user_message>")
	f.Add("tool", "{\"result\":true}")
	f.Add("assistant", "\xff\x00\n")
	f.Fuzz(func(t *testing.T, role, content string) {
		message := &schema.Message{Role: schema.RoleType(role), Content: content}
		got := SanitizeOpenAIAgentMessages([]*schema.Message{nil, message})
		for i, item := range got {
			if item == nil {
				t.Fatalf("result[%d] is nil", i)
			}
		}
	})
}
