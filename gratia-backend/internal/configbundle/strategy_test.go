package configbundle

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestStrategyConstants(t *testing.T) {
	if StrategyMerge != "merge" || StrategyFailOnConflict != "fail_on_conflict" {
		t.Fatal(StrategyMerge, StrategyFailOnConflict)
	}
}

func TestErrImportSentinels(t *testing.T) {
	err := fmt.Errorf("%w (%d existing)", ErrImportConflict, 3)
	if !errors.Is(err, ErrImportConflict) {
		t.Fatal("wrap conflict")
	}
	err2 := fmt.Errorf("%w (watermark)", ErrImportPrecondition)
	if !errors.Is(err2, ErrImportPrecondition) {
		t.Fatal("wrap precondition")
	}
	_ = time.Now()
}
