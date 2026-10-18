package jobs

import (
	"math/rand"
	"testing"
	"testing/quick"
)

func TestPropertyDefaultPriorityIsStableAndBounded(t *testing.T) {
	property := func(kind string) bool {
		first := DefaultPriority(kind)
		second := DefaultPriority(kind)
		return first == second && first >= -10 && first <= 10
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 1000, Rand: rand.New(rand.NewSource(3))}); err != nil {
		t.Fatal(err)
	}
}

func FuzzDefaultPriority(f *testing.F) {
	f.Add(KindReindexEmbeddings)
	f.Add(KindAgentRun)
	f.Add(KindReconcileBifrost)
	f.Add("unknown-job-kind")
	f.Fuzz(func(t *testing.T, kind string) {
		got := DefaultPriority(kind)
		if got < -10 || got > 10 {
			t.Fatalf("priority for %q = %d, outside [-10,10]", kind, got)
		}
		if again := DefaultPriority(kind); again != got {
			t.Fatalf("priority for %q changed: %d then %d", kind, got, again)
		}
	})
}
