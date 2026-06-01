package handlers

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
)

func ListProviders(w http.ResponseWriter, r *http.Request) {
	resp, err := bifrostAPI(http.MethodGet, "/api/providers", nil)
	writeProxy(w, resp, err)
}

func CreateProvider(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	resp, err := bifrostAPI(http.MethodPost, "/api/providers", body)
	writeProxy(w, resp, err)
}

func GetProvider(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	resp, err := bifrostAPI(http.MethodGet, "/api/providers/"+name, nil)
	writeProxy(w, resp, err)
}

func DeleteProvider(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	resp, err := bifrostAPI(http.MethodDelete, "/api/providers/"+name, nil)
	writeProxy(w, resp, err)
}

func UpdateProvider(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	body, _ := io.ReadAll(r.Body)
	resp, err := bifrostAPI(http.MethodPut, "/api/providers/"+name, body)
	writeProxy(w, resp, err)
}
