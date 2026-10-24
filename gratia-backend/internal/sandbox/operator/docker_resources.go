package operator

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"
)

// dockerNanoCPUs converts a Kubernetes CPU quantity to Docker NanoCPUs.
func dockerNanoCPUs(qty string) (int64, error) {
	qty = strings.TrimSpace(qty)
	if qty == "" {
		return 0, nil
	}
	q, err := resource.ParseQuantity(qty)
	if err != nil {
		return 0, fmt.Errorf("cpu limit %q: %w", qty, err)
	}
	milli := q.MilliValue()
	if milli <= 0 {
		return 0, nil
	}
	return milli * 1_000_000, nil
}

// dockerMemoryBytes converts a Kubernetes memory quantity to bytes.
func dockerMemoryBytes(qty string) (int64, error) {
	qty = strings.TrimSpace(qty)
	if qty == "" {
		return 0, nil
	}
	q, err := resource.ParseQuantity(qty)
	if err != nil {
		return 0, fmt.Errorf("memory limit %q: %w", qty, err)
	}
	return q.Value(), nil
}
