package handlers

import (
	"net/http"
)

func ListModels(w http.ResponseWriter, r *http.Request) {
	resp, err := bifrostAPI(http.MethodGet, "/v1/models", nil)
	writeProxy(w, resp, err)
}

func ListBaseModels(w http.ResponseWriter, r *http.Request) {
	path := "/api/models/base"
	if raw := r.URL.RawQuery; raw != "" {
		path = path + "?" + raw
	}
	resp, err := bifrostAPI(http.MethodGet, path, nil)
	writeProxy(w, resp, err)
}
