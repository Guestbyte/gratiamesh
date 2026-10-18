package agentmemory

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"gratia/internal/webhooks"
)

// RootToken returns the ai-memory root bearer for admin calls (env overrides DB).
func RootToken(cfg RuntimeConfig) (string, error) {
	if t := strings.TrimSpace(os.Getenv("AI_MEMORY_ROOT_TOKEN")); t != "" {
		return t, nil
	}
	encB64 := strings.TrimSpace(cfg.RootTokenEnc)
	if encB64 == "" {
		return "", fmt.Errorf("AI_MEMORY_ROOT_TOKEN or stored root token required for memory provision")
	}
	raw, err := base64.StdEncoding.DecodeString(encB64)
	if err != nil {
		return "", fmt.Errorf("decode root_token_enc: %w", err)
	}
	plain, err := webhooks.DecryptSecret(raw)
	if err != nil {
		return "", fmt.Errorf("decrypt root token: %w", err)
	}
	return strings.TrimSpace(string(plain)), nil
}
