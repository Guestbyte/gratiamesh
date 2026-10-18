package knowledgesvc

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrEmbeddingUnavailable(t *testing.T) {
	wrapped := fmt.Errorf("%w: bifrost down", ErrEmbeddingUnavailable)
	if !errors.Is(wrapped, ErrEmbeddingUnavailable) {
		t.Fatal("handlers should detect ErrEmbeddingUnavailable with errors.Is")
	}
}
