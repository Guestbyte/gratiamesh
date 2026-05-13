package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"

	"gratia/internal/llmgateway"
)

func bifrostAPI(method, path string, body []byte) (*http.Response, error) {
	base := llmgateway.BifrostHTTPBase()
	var rd io.Reader
	if len(body) > 0 {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, base+path, rd)
	if err != nil {
		return nil, err
	}
	if key := os.Getenv("BIFROST_API_KEY"); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	return http.DefaultClient.Do(req)
}

func writeProxy(w http.ResponseWriter, resp *http.Response, err error) {
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		b, _ := json.Marshal(map[string]string{"error": err.Error()})
		_, _ = w.Write(b)
		return
	}
	if resp == nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for k, v := range resp.Header {
		for _, vv := range v {
			w.Header().Add(k, vv)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
