package operator

import _ "embed"

//go:embed assets/main.py
var embeddedRunnerPython []byte

//go:embed assets/main.js
var embeddedRunnerNode []byte

//go:embed assets/main.go
var embeddedRunnerGo []byte

//go:embed assets/gratia_client.py
var embeddedGratiaClientPython []byte

// EmbeddedGratiaClient returns the Python SDK for sandbox Execute helpers.
func EmbeddedGratiaClient() []byte { return embeddedGratiaClientPython }
