package operator

import _ "embed"

//go:embed assets/main.py
var embeddedRunnerPython []byte

//go:embed assets/main.js
var embeddedRunnerNode []byte

//go:embed assets/main.go
var embeddedRunnerGo []byte
