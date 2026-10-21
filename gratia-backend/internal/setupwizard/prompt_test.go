package setupwizard

import "testing"

func TestWithFirstRunKeepsBaseAndLanguageRule(t *testing.T) {
	out := WithFirstRun("You are the assistant.")
	if !stringsHas(out, "You are the assistant.") || !stringsHas(out, "Start in English.") {
		t.Fatalf("prompt missing pieces: %s", out)
	}
	if !stringsHas(out, "another language") {
		t.Fatal("prompt must follow the admin language")
	}
	if stringsHas(out, "import eval datasets or start eval runs in this interview.") && !stringsHas(out, "Do not import") {
		t.Fatal("eval must stay out of the interview")
	}
}

func stringsHas(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (s == sub || indexHas(s, sub)))
}

func indexHas(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
