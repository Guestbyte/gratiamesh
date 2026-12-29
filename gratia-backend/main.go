package main

import (
	"os"
	"strings"

	"gratia/internal/sandbox/egressproxy"
	"gratia/internal/sandbox/operatorsidecar"
	"gratia/internal/server"
)

func main() {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GRATIA_ROLE"))) {
	case "sandbox-operator":
		operatorsidecar.Run()
		return
	case "egress-proxy":
		egressproxy.Run()
		return
	}
	server.New().Run()
}
