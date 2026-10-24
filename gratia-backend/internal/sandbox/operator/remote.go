package operator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type remoteOperator struct {
	baseURL string
	token   string
	client  *http.Client
}

func newRemoteOperatorFromEnv() (Operator, error) {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR_URL")), "/")
	if base == "" {
		return nil, fmt.Errorf("GRATIA_SANDBOX_OPERATOR_URL is required for docker operator mode")
	}
	token := strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR_TOKEN"))
	if token == "" {
		return nil, fmt.Errorf("GRATIA_SANDBOX_OPERATOR_TOKEN is required for docker operator mode")
	}
	return &remoteOperator{
		baseURL: base,
		token:   token,
		client:  &http.Client{Timeout: 120 * time.Second},
	}, nil
}

func (r *remoteOperator) Enabled() bool { return true }

func (r *remoteOperator) Deploy(ctx context.Context, in DeployInput) (DeployResult, error) {
	var out DeployResult
	if err := r.post(ctx, "/v1/deploy", in, &out); err != nil {
		return DeployResult{}, err
	}
	return out, nil
}

func (r *remoteOperator) Stop(ctx context.Context, k8sName string) error {
	return r.post(ctx, "/v1/stop", nameBody(k8sName), nil)
}

func (r *remoteOperator) Scale(ctx context.Context, k8sName string, replicas int32) error {
	return r.post(ctx, "/v1/scale", map[string]interface{}{"k8sName": k8sName, "replicas": replicas}, nil)
}

func (r *remoteOperator) GetReplicas(ctx context.Context, k8sName string) (int32, error) {
	var out struct {
		Replicas int32 `json:"replicas"`
	}
	if err := r.get(ctx, "/v1/replicas?k8sName="+urlQuery(k8sName), &out); err != nil {
		return 0, err
	}
	return out.Replicas, nil
}

func (r *remoteOperator) Undeploy(ctx context.Context, k8sName string) error {
	return r.post(ctx, "/v1/undeploy", nameBody(k8sName), nil)
}

func (r *remoteOperator) Restart(ctx context.Context, k8sName string) error {
	return r.post(ctx, "/v1/restart", nameBody(k8sName), nil)
}

func (r *remoteOperator) Logs(ctx context.Context, k8sName string, tail int64) (string, error) {
	var out struct {
		Logs string `json:"logs"`
	}
	path := fmt.Sprintf("/v1/logs?k8sName=%s&tail=%d", urlQuery(k8sName), tail)
	if err := r.get(ctx, path, &out); err != nil {
		return "", err
	}
	return out.Logs, nil
}

func (r *remoteOperator) RuntimeStats(ctx context.Context, k8sName string) (RuntimeStats, error) {
	var out RuntimeStats
	path := "/v1/runtime-stats?k8sName=" + urlQuery(k8sName)
	if err := r.get(ctx, path, &out); err != nil {
		return RuntimeStats{K8sName: k8sName}, nil
	}
	return out, nil
}

func nameBody(k8sName string) map[string]string {
	return map[string]string{"k8sName": k8sName}
}

func urlQuery(s string) string {
	return strings.ReplaceAll(s, " ", "%20")
}

func (r *remoteOperator) post(ctx context.Context, path string, body interface{}, out interface{}) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.baseURL+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+r.token)
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("operator %s: %s", path, strings.TrimSpace(string(msg)))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (r *remoteOperator) get(ctx context.Context, path string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.token)
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("operator %s: %s", path, strings.TrimSpace(string(msg)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
