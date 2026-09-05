package eval

import (
	"errors"
	"testing"
)

func TestErrRunNotCancellable(t *testing.T) {
	err := errors.Join(ErrRunNotCancellable, errors.New("status=completed"))
	if !errors.Is(err, ErrRunNotCancellable) {
		t.Fatalf("expected ErrRunNotCancellable in chain")
	}
}
