package handlers

import (
	"io"
	"net/http"
)

func ChatCompletions(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	resp, err := bifrostAPI(http.MethodPost, "/v1/chat/completions", body)
	writeProxy(w, resp, err)
}
