package agentmemory

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// EnsureSidecarViaOperator asks the Docker sandbox-operator to start ai-memory.
func EnsureSidecarViaOperator(ctx context.Context) error {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR_URL")), "/")
	if base == "" {
		return fmt.Errorf("GRATIA_SANDBOX_OPERATOR_URL not set")
	}
	token := strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR_TOKEN"))
	if token == "" {
		return fmt.Errorf("GRATIA_SANDBOX_OPERATOR_TOKEN not set")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/memory-sidecar/ensure", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 3 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if msg == "" {
			msg = resp.Status
		}
		return fmt.Errorf("operator: %s", msg)
	}
	return nil
}
