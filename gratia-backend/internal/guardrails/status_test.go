package guardrails

import (
	"testing"
	"time"
)

func TestSubjectStatusPercent(t *testing.T) {
	now := time.Date(2026, 8, 7, 15, 0, 0, 0, time.UTC)
	st, err := subjectStatus(nil, SubjectAgent,
		[]byte(`{"limit_tokens":1000,"period":"day","timezone":"UTC"}`),
		nil,
		"UTC",
		now,
		func(_ time.Time) (int64, error) { return 250, nil },
	)
	if err != nil {
		t.Fatal(err)
	}
	if st == nil || st.Percent != 25.0 || st.Used != 250 || st.Limit != 1000 || st.Exceeded {
		t.Fatalf("unexpected status: %+v", st)
	}

	st, err = subjectStatus(nil, SubjectAgent,
		[]byte(`{"limit_tokens":100,"period":"hour","timezone":"UTC"}`),
		nil,
		"UTC",
		now,
		func(_ time.Time) (int64, error) { return 100, nil },
	)
	if err != nil || st == nil || !st.Exceeded || st.Percent != 100 {
		t.Fatalf("want exceeded 100%%: %+v err=%v", st, err)
	}

	st, err = subjectStatus(nil, SubjectUser, nil, nil, "UTC", now, func(_ time.Time) (int64, error) { return 0, nil })
	if err != nil || st != nil {
		t.Fatalf("unlimited should omit status: %+v err=%v", st, err)
	}
}
