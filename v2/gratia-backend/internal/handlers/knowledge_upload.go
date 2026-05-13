package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"gratia/internal/db"
	"gratia/internal/extraction"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type UploadKnowledgeResponse struct {
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	Status      string    `json:"status"`
	Extracted   bool      `json:"extracted"`
	Chunks      int       `json:"chunks"`
}

func UploadKnowledge(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(50 << 20); err != nil {
		http.Error(w, `{"error":"failed to parse form"}`, http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, `{"error":"file required"}`, http.StatusBadRequest)
		return
	}
	defer file.Close()

	name := r.FormValue("name")
	if name == "" {
		name = header.Filename
	}
	description := r.FormValue("description")

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		ext := strings.ToLower(filepath.Ext(header.Filename))
		switch ext {
		case ".txt":
			contentType = "text/plain"
		case ".pdf":
			contentType = "application/pdf"
		case ".docx":
			contentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		case ".doc":
			contentType = "application/msword"
		case ".html", ".htm":
			contentType = "text/html"
		case ".md":
			contentType = "text/markdown"
		default:
			contentType = "application/octet-stream"
		}
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	k, err := queries.CreateKnowledge(ctx, db.CreateKnowledgeParams{
		Name:        name,
		Description: pgtype.Text{String: description, Valid: description != ""},
		ContentType: pgtype.Text{String: contentType, Valid: contentType != ""},
		FileName:    pgtype.Text{String: header.Filename, Valid: header.Filename != ""},
		FileSize:    pgtype.Int8{Int64: header.Size, Valid: header.Size > 0},
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	var extractedText string
	if contentType == "text/plain" || contentType == "text/markdown" || strings.HasSuffix(header.Filename, ".txt") || strings.HasSuffix(header.Filename, ".md") {
		b, err := io.ReadAll(file)
		if err != nil {
			_ = queries.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
				ID:        k.ID,
				LastError: pgtype.Text{String: "read file: " + err.Error(), Valid: true},
			})
			http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
			return
		}
		extractedText = string(b)
	} else {
		tika := extraction.NewTikaClient()
		extractedText, err = tika.Extract(ctx, contentType, file)
		if err != nil {
			_ = queries.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
				ID:        k.ID,
				LastError: pgtype.Text{String: "tika extraction: " + err.Error(), Valid: true},
			})
			http.Error(w, `{"error":"extraction failed: `+err.Error()+`"}`, http.StatusUnprocessableEntity)
			return
		}
	}

	_, err = queries.UpdateKnowledge(ctx, db.UpdateKnowledgeParams{
		ID:            k.ID,
		Name:          name,
		Description:   pgtype.Text{String: description, Valid: description != ""},
		Status:        "extracted",
		ExtractedText: pgtype.Text{String: extractedText, Valid: true},
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	chunks := extraction.Chunk(extractedText, 800, 100)
	for i, chunkText := range chunks {
		_, err := queries.CreateChunk(ctx, db.CreateChunkParams{
			KnowledgeID: k.ID,
			Ord:         int32(i),
			Content:     chunkText,
			CharCount:   int32(len(chunkText)),
		})
		if err != nil {
			_ = queries.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
				ID:        k.ID,
				LastError: pgtype.Text{String: fmt.Sprintf("chunk %d: %v", i, err), Valid: true},
			})
			http.Error(w, `{"error":"chunking failed: `+err.Error()+`"}`, http.StatusInternalServerError)
			return
		}
	}

	_, err = queries.UpdateKnowledge(ctx, db.UpdateKnowledgeParams{
		ID:            k.ID,
		Name:          name,
		Description:   pgtype.Text{String: description, Valid: description != ""},
		Status:        "ready",
		ExtractedText: pgtype.Text{String: extractedText, Valid: true},
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(UploadKnowledgeResponse{
		KnowledgeID: k.ID,
		Status:      "ready",
		Extracted:   true,
		Chunks:      len(chunks),
	})
}

func ReindexKnowledge(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	k, err := queries.GetKnowledgeByID(ctx, id)
	if err != nil {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}

	if !k.ExtractedText.Valid || k.ExtractedText.String == "" {
		http.Error(w, `{"error":"no extracted text to reindex"}`, http.StatusBadRequest)
		return
	}

	if err := queries.DeleteChunksByKnowledgeID(ctx, id); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}
	if err := queries.DeleteEmbeddingsByKnowledgeID(ctx, id); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	chunks := extraction.Chunk(k.ExtractedText.String, 800, 100)
	for i, chunkText := range chunks {
		_, err := queries.CreateChunk(ctx, db.CreateChunkParams{
			KnowledgeID: id,
			Ord:         int32(i),
			Content:     chunkText,
			CharCount:   int32(len(chunkText)),
		})
		if err != nil {
			http.Error(w, `{"error":"chunking failed: `+err.Error()+`"}`, http.StatusInternalServerError)
			return
		}
	}

	_, err = queries.UpdateKnowledge(ctx, db.UpdateKnowledgeParams{
		ID:            id,
		Name:          k.Name,
		Description:   k.Description,
		Status:        "ready",
		ExtractedText: k.ExtractedText,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(UploadKnowledgeResponse{
		KnowledgeID: id,
		Status:      "ready",
		Extracted:   true,
		Chunks:      len(chunks),
	})
}
