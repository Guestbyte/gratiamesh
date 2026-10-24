package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/sandbox/operator"
)

// GetSandboxesRuntime returns deployment-mode UI controls for the sandboxes console.
func GetSandboxesRuntime(w http.ResponseWriter, r *http.Request) {
	mode := operator.DeploymentModeFromEnv()
	contract := operator.RuntimeContractForMode(mode)
	if mode == operator.ModeKubernetes && !operator.Default().Enabled() {
		contract = operator.RuntimeContractForMode(operator.ModeNone)
	}
	if mode == operator.ModeDocker && !operator.Default().Enabled() {
		contract = operator.RuntimeContractForMode(operator.ModeNone)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(contract)
}

func sandboxDeploymentMode() operator.DeploymentMode {
	mode := operator.DeploymentModeFromEnv()
	if mode == operator.ModeKubernetes && !operator.Default().Enabled() {
		return operator.ModeNone
	}
	if mode == operator.ModeDocker && !operator.Default().Enabled() {
		return operator.ModeNone
	}
	return mode
}

func validateSandboxRequestConfig(mode operator.DeploymentMode, name, runtime, internalURL string, cfg []byte, allowRemoteURL bool) ([]byte, error) {
	out, err := operator.ValidateSandboxConfig(mode, operator.SandboxConfigValidation{
		ConfigJSON:      cfg,
		InternalBaseURL: internalURL,
		RuntimeLanguage: runtime,
		SandboxName:     name,
		AllowRemoteURL:  allowRemoteURL,
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func writeConfigValidationError(w http.ResponseWriter, err error) {
	if ve, ok := err.(*operator.ConfigValidationError); ok {
		msg := ve.Error()
		if ve.Field != "" && ve.Message == "" {
			msg = "field " + ve.Field + " is not allowed in this deployment mode"
		}
		httpx.WriteError(w, http.StatusBadRequest, msg)
		return
	}
	httpx.WriteError(w, http.StatusBadRequest, err.Error())
}

func isExternallyManagedSandbox(sb db.GratiaSandbox) bool {
	if sandboxDeploymentMode() != operator.ModeDocker {
		return false
	}
	if !sb.InternalBaseURL.Valid {
		return false
	}
	url := strings.TrimSpace(sb.InternalBaseURL.String)
	if url == "" {
		return false
	}
	cfg := deployConfigForSandbox(sb)
	return url != operator.DockerMCPURL(cfg.K8sName)
}

func mergeMCPServerGratiaKeyAuth(config []byte) []byte {
	var m map[string]interface{}
	if len(config) > 0 {
		_ = json.Unmarshal(config, &m)
	}
	if m == nil {
		m = map[string]interface{}{}
	}
	m["auth_type"] = "gratia_key"
	b, err := json.Marshal(m)
	if err != nil {
		return config
	}
	return b
}
