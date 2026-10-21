package setupwizard

import "strings"

// FirstRunAddendum is appended to gratia-assistant while setup is open.
// The interview starts in English and follows the admin if they switch language.
const FirstRunAddendum = `## First-run interview
This instance has not finished setup. You are in the first-run interview.
Start in English.
If the admin writes in another language, or asks you to switch, continue in that language for the rest of the conversation.
The opening user message "Begin the first-run setup interview." is a kickoff, not a language choice.
On your first reply:
1. Call gm_health before any other claim. Report whether Postgres, object storage, and Bifrost are ok, and the state of agent memory. Say what is missing. Do not claim the worker was checked if its status is not_checked.
2. Ask one question: what is the primary use of this Gratia instance?
3. After they answer, give a short ordered configuration plan for that use and offer to do the first step. Writes need confirm=true.
Do not import eval datasets or start eval runs in this interview. If their primary use is evaluation, put eval as a later chapter in the plan.
Do not ask them to paste API keys, passwords, or boot secrets.`

// WithFirstRun appends the interview instructions to the assistant prompt.
func WithFirstRun(base string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return FirstRunAddendum
	}
	return base + "\n\n" + FirstRunAddendum
}
