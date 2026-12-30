package main

import (
	"os"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/sandbox/egressproxy"
	"gratia/internal/sandbox/operatorsidecar"
	"gratia/internal/server"
	"gratia/internal/tools"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "archive-chat-attachments":
			os.Exit(tools.RunArchiveChatAttachmentsCLI(os.Args[2:]))
		case "audit-verify":
			os.Exit(audit.RunVerifyCLI(os.Args[2:]))
		}
	}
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
