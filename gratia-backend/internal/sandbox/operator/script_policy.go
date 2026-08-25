package operator

import (
	"fmt"
	"strings"
)

// ScriptPolicy is the static source validator level stored in sandboxes.config.script_policy.
type ScriptPolicy string

const (
	ScriptPolicyOpen     ScriptPolicy = "open"
	ScriptPolicyStandard ScriptPolicy = "standard"
	ScriptPolicyStrict   ScriptPolicy = "strict"
)

// EgressMode is sandboxes.config.egress: cluster-internal only vs HTTPS to the internet.
type EgressMode string

const (
	EgressInternal EgressMode = "internal"
	EgressWeb      EgressMode = "web"
)

func NormalizeScriptPolicy(raw string) ScriptPolicy {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(ScriptPolicyStandard):
		return ScriptPolicyStandard
	case string(ScriptPolicyStrict):
		return ScriptPolicyStrict
	default:
		return ScriptPolicyOpen
	}
}

func NormalizeEgressMode(raw string) EgressMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(EgressInternal), "none", "cluster", "api":
		return EgressInternal
	default:
		return EgressWeb
	}
}

// ValidateScriptPolicy rejects dangerous imports/calls for standard/strict.
// Open only requires the execute contract (checked by the caller).
func ValidateScriptPolicy(source, runtimeLanguage string, policy ScriptPolicy) error {
	p := NormalizeScriptPolicy(string(policy))
	if p == ScriptPolicyOpen {
		return nil
	}
	src := source
	lang := NormalizeLanguage(runtimeLanguage)
	denied := standardDenied(lang)
	if p == ScriptPolicyStrict {
		denied = append(denied, strictDenied(lang)...)
	}
	for _, token := range denied {
		if sourceHasDenied(src, token) {
			return fmt.Errorf("script_policy %s forbids %s", p, token)
		}
	}
	return nil
}

func standardDenied(lang string) []string {
	switch lang {
	case "nodejs":
		return []string{
			"child_process",
			"require('vm')", `require("vm")`,
			"require('dgram')", `require("dgram")`,
			"require('cluster')", `require("cluster")`,
			"worker_threads",
			"process.binding", "eval(", "new Function",
		}
	case "go":
		return []string{
			`"os/exec"`, `"syscall"`, `"unsafe"`, `"plugin"`,
		}
	default:
		return []string{
			"import subprocess", "from subprocess",
			"import ctypes", "from ctypes",
			"import importlib", "from importlib",
			"import pickle", "from pickle",
			"import pty", "from pty",
			"import multiprocessing", "from multiprocessing",
			"os.system", "os.popen", "os.exec", "os.spawn",
			"eval(", "exec(", "compile(", "__import__",
			"import socket", "from socket",
		}
	}
}

func strictDenied(lang string) []string {
	switch lang {
	case "nodejs":
		return []string{"require('http')", `require("http")`, "require('https')", `require("https")`, "require('net')", `require("net")`, "fetch("}
	case "go":
		return []string{`"net/http"`, `"net"`}
	default:
		return []string{
			"urllib", "http.client", "httpx", "aiohttp",
			"import requests", "from requests",
		}
	}
}

func sourceHasDenied(src, token string) bool {
	if token == "" {
		return false
	}
	return strings.Contains(src, token)
}
