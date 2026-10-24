package main

import (
	"os"
	"strings"

	"gratia/internal/sandbox/operatorsidecar"
	"gratia/internal/server"
)

func main() {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("GRATIA_ROLE")), "sandbox-operator") {
		operatorsidecar.Run()
		return
	}
	server.New().Run()
}
