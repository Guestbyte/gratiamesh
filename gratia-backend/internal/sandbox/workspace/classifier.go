package workspace

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Decision is the deterministic risk classification for a sandbox tool call.
type Decision string

const (
	DecisionAllow   Decision = "allow"
	DecisionApprove Decision = "approve"
	DecisionBlock   Decision = "block"
)

// Sandbox tool names exposed to the agent when sandbox_config.enabled is true.
const (
	ToolExec            = "sandbox_exec"
	ToolReadFile        = "sandbox_read_file"
	ToolWriteFile       = "sandbox_write_file"
	ToolListFiles       = "sandbox_list_files"
	ToolPublishArtifact = "sandbox_publish_artifact"
)

// IsSandboxTool reports whether name is one of the 5 internal agent workspace tools.
func IsSandboxTool(name string) bool {
	switch name {
	case ToolExec, ToolReadFile, ToolWriteFile, ToolListFiles, ToolPublishArtifact:
		return true
	default:
		return false
	}
}

var (
	blockedExecPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(^|[;&|(\s])(curl|wget|nc|ncat|netcat|ssh|scp|sftp|ftp|telnet|socat)\b`),
		regexp.MustCompile(`(?i)(^|[;&|(\s])(pip|pip3|uv|conda|npm|npx|yarn|pnpm|apt|apt-get|dpkg|apk|yum|dnf)\s+(install|add|update|upgrade|download)\b`),
		regexp.MustCompile(`(?i)(^|[;&|(\s])git\s+(clone|fetch|pull|push|remote)\b`),
		regexp.MustCompile(`(?i)(^|[;&|(\s])(sudo|su|mount|umount|docker|kubectl|chroot|nsenter)\b`),
		regexp.MustCompile(`(?i)chmod\s+[uog]*\+s\b`),
	}

	approveBalancedPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(^|[;&|(\s])(rm|rmdir|shred|truncate|dd|mv|chmod|chown)\b`),
		regexp.MustCompile(`(?i)>\s*/data/`),
	}

	strictReadOnlyCmds = map[string]bool{
		"ls": true, "cat": true, "head": true, "tail": true, "wc": true,
		"file": true, "stat": true, "find": true, "rg": true, "grep": true,
		"pwd": true, "du": true, "df": true, "tree": true, "jq": true,
		"pdftotext": true, "pdfinfo": true, "md5sum": true, "sha256sum": true,
	}
)

// ClassifyToolCall deterministically classifies a sandbox tool call under the agent's approval_mode.
func ClassifyToolCall(approvalMode, toolName, rawArgs string) (Decision, string) {
	mode := strings.ToLower(strings.TrimSpace(approvalMode))
	if mode != ApprovalStrict {
		mode = ApprovalBalanced
	}

	switch toolName {
	case ToolReadFile, ToolListFiles:
		return DecisionAllow, "read-only workspace inspection"

	case ToolPublishArtifact:
		if mode == ApprovalStrict {
			return DecisionApprove, "strict mode requires approval to publish an artifact"
		}
		return DecisionAllow, "publish versioned artifact from /workspace"

	case ToolWriteFile:
		if mode == ApprovalStrict {
			return DecisionApprove, "strict mode requires approval for file writes"
		}
		var args struct {
			Overwrite bool `json:"overwrite"`
		}
		_ = json.Unmarshal([]byte(rawArgs), &args)
		if args.Overwrite {
			return DecisionApprove, "overwriting an existing file requires approval"
		}
		return DecisionAllow, "create local file in /workspace"

	case ToolExec:
		var args struct {
			Command string `json:"command"`
		}
		if err := json.Unmarshal([]byte(rawArgs), &args); err != nil || strings.TrimSpace(args.Command) == "" {
			return DecisionBlock, "missing or invalid command"
		}
		cmd := strings.TrimSpace(args.Command)
		for _, re := range blockedExecPatterns {
			if re.MatchString(cmd) {
				return DecisionBlock, "network, package installation, and privilege escalation commands are disabled in Phase 1 MVP"
			}
		}
		if mode == ApprovalStrict {
			if isStrictReadOnly(cmd) {
				return DecisionAllow, "read-only command allowed in strict mode"
			}
			return DecisionApprove, "strict mode requires approval for script or mutating commands"
		}
		for _, re := range approveBalancedPatterns {
			if re.MatchString(cmd) {
				return DecisionApprove, "destructive or file-moving command requires approval"
			}
		}
		return DecisionAllow, "isolated local command allowed in balanced mode"

	default:
		return DecisionBlock, "unknown sandbox tool"
	}
}

func isStrictReadOnly(cmd string) bool {
	if strings.ContainsAny(cmd, ">;`$\n") || strings.Contains(cmd, "&&") || strings.Contains(cmd, "||") {
		return false
	}
	for _, seg := range strings.Split(cmd, "|") {
		fields := strings.Fields(strings.TrimSpace(seg))
		if len(fields) == 0 {
			return false
		}
		if !strictReadOnlyCmds[fields[0]] {
			return false
		}
	}
	return true
}
