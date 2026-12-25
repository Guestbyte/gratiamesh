package contextpolicy

import (
	"encoding/json"
	"testing"
	"time"
)

func TestProgressNarrationParseAndValidate(t *testing.T) {
	t.Run("defaults off", func(t *testing.T) {
		p, err := Parse(nil)
		if err != nil {
			t.Fatalf("Parse(nil): %v", err)
		}
		if p.ProgressMode() != ProgressModeOff || p.ProgressEnabled() {
			t.Fatalf("expected off, got mode=%q enabled=%v", p.ProgressMode(), p.ProgressEnabled())
		}
		if p.ProgressStyle() != ProgressStyleChatBubbles {
			t.Fatalf("expected chat_bubbles default, got %q", p.ProgressStyle())
		}
	})

	t.Run("conversational defaults filled and round-trips", func(t *testing.T) {
		raw := []byte(`{"progress_narration":{"mode":"conversational"}}`)
		p, err := Parse(raw)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if !p.ProgressEnabled() || p.ProgressMode() != ProgressModeConversational {
			t.Fatalf("unexpected mode: %q", p.ProgressMode())
		}
		if p.ProgressStyle() != ProgressStyleChatBubbles {
			t.Fatalf("expected chat_bubbles, got %q", p.ProgressStyle())
		}
		if p.ProgressMinDelay() != 800*time.Millisecond {
			t.Fatalf("expected 800ms, got %v", p.ProgressMinDelay())
		}
		if p.ProgressMaxUpdates() != 4 {
			t.Fatalf("expected 4, got %d", p.ProgressMaxUpdates())
		}
		encoded, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		p2, err := Parse(encoded)
		if err != nil {
			t.Fatalf("re-Parse: %v", err)
		}
		if p2.ProgressMode() != ProgressModeConversational || p2.ProgressStyle() != ProgressStyleChatBubbles {
			t.Fatalf("round-trip lost fields: %+v", p2.ProgressNarration)
		}
	})

	t.Run("mode off strips progress_narration", func(t *testing.T) {
		p, err := Parse([]byte(`{"progress_narration":{"mode":"off","style":"timeline"}}`))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if p.ProgressNarration != nil || p.ProgressEnabled() {
			t.Fatalf("expected nil progress_narration when off, got %+v", p.ProgressNarration)
		}
	})

	t.Run("validation rejects invalid mode, style, bounds", func(t *testing.T) {
		cases := []string{
			`{"progress_narration":{"mode":"verbose"}}`,
			`{"progress_narration":{"mode":"deterministic","style":"toast"}}`,
			`{"progress_narration":{"mode":"conversational","min_delay_ms":-1}}`,
			`{"progress_narration":{"mode":"conversational","min_delay_ms":20000}}`,
			`{"progress_narration":{"mode":"conversational","max_updates":99}}`,
		}
		for _, tc := range cases {
			if _, err := Parse([]byte(tc)); err == nil {
				t.Errorf("expected error for %s", tc)
			}
		}
	})
}

func TestParsePartialJSONKeepsPruneDefault(t *testing.T) {
	p, err := Parse([]byte(`{"progress_narration":{"mode":"conversational"}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.PruneToolResultsAfterRounds != 2 {
		t.Fatalf("omitted prune_tool_results_after_rounds = %d, want default 2", p.PruneToolResultsAfterRounds)
	}
	explicit, err := Parse([]byte(`{"prune_tool_results_after_rounds":0,"progress_narration":{"mode":"conversational"}}`))
	if err != nil {
		t.Fatalf("Parse explicit 0: %v", err)
	}
	if explicit.PruneToolResultsAfterRounds != 0 {
		t.Fatalf("explicit prune 0 became %d", explicit.PruneToolResultsAfterRounds)
	}
}
