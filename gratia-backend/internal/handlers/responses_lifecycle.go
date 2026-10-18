package handlers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/responses"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// GetResponse handles GET /v1/responses/{id}.
func GetResponse(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" {
		writeResponsesError(w, http.StatusBadRequest, "response id required")
		return
	}

	userID, ok := responsesUserID(w, r)
	if !ok {
		return
	}

	if responses.IsGratiaResponseID(id) {
		queries := db.New(db.Pool)
		rec, err := responses.GetRecordForUser(r.Context(), queries, id, userID)
		if err != nil {
			if errors.Is(err, responses.ErrResponseNotFound) {
				writeResponsesError(w, http.StatusNotFound, "response not found")
				return
			}
			if errors.Is(err, responses.ErrResponseExpired) {
				writeResponsesError(w, http.StatusNotFound, "response expired")
				return
			}
			writeResponsesError(w, http.StatusInternalServerError, err.Error())
			return
		}
		body, err := responses.RecordToResponseJSON(rec)
		if err != nil {
			writeResponsesError(w, http.StatusInternalServerError, "marshal failed")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
		return
	}

	resp, err := getResponsesFromBifrost(id)
	if err != nil {
		writeResponsesError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()
	writeProxy(w, resp, nil)
}

// DeleteResponse handles DELETE /v1/responses/{id}.
func DeleteResponse(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" {
		writeResponsesError(w, http.StatusBadRequest, "response id required")
		return
	}

	userID, ok := responsesUserID(w, r)
	if !ok {
		return
	}

	if responses.IsGratiaResponseID(id) {
		queries := db.New(db.Pool)
		if err := queries.DeleteResponseRecordByPublicIDForUser(r.Context(), db.DeleteResponseRecordByPublicIDForUserParams{
			PublicID: id,
			UserID:   userID,
		}); err != nil {
			writeResponsesError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"` + id + `","object":"response.deleted","deleted":true}`))
		return
	}

	resp, err := deleteResponsesFromBifrost(id)
	if err != nil {
		writeResponsesError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()
	writeProxy(w, resp, nil)
}

func responsesUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	uidStr, err := auth.CurrentUserID(r.Context())
	if err != nil {
		writeResponsesError(w, http.StatusUnauthorized, "Unauthorized")
		return uuid.Nil, false
	}
	userID, err := uuid.Parse(uidStr)
	if err != nil {
		writeResponsesError(w, http.StatusUnauthorized, "Unauthorized")
		return uuid.Nil, false
	}
	return userID, true
}

// silence import
var _ = context.Background
var _ = io.Discard
