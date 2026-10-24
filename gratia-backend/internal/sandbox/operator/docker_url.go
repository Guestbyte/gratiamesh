package operator

import "fmt"

// DockerMCPURL is the in-compose DNS name for a managed MCP runner container.
func DockerMCPURL(containerName string) string {
	return fmt.Sprintf("http://%s:8080/mcp", containerName)
}
