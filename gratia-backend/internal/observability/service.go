package observability

import (
	"os"
	"strings"
)

const defaultServiceName = "gratiamesh"

// ServiceName is the OTEL/Langfuse service.name (override via OTEL_SERVICE_NAME).
func ServiceName() string {
	if v := strings.TrimSpace(os.Getenv("OTEL_SERVICE_NAME")); v != "" {
		return v
	}
	return defaultServiceName
}
