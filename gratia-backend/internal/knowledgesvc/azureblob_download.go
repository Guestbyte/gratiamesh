package knowledgesvc

import (
	"context"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"
)

// LoadDocumentBytesFromAzureBlob downloads blob bytes for ingest.
func LoadDocumentBytesFromAzureBlob(ctx context.Context, doc db.GratiaKnowledgeDocument, blobKey string) ([]byte, string, error) {
	q := db.New(db.Pool)
	k, err := q.GetKnowledgeByID(ctx, doc.KnowledgeID)
	if err != nil {
		return nil, "", err
	}
	conn, err := ResolveAzureBlobConnection(ctx, q, k)
	if err != nil {
		return nil, "", err
	}
	blobKey = strings.TrimPrefix(strings.TrimSpace(blobKey), "/")
	data, err := DownloadAzureBlob(ctx, conn.Client, conn.Container, blobKey)
	if err != nil {
		return nil, "", err
	}
	ct := resolveContentType("", doc.FileName, data)
	if doc.StorageKey.Valid && doc.StorageKey.String != "" && storage.Default().Enabled() {
		_ = storage.Default().Put(ctx, doc.StorageKey.String, ct, data)
	}
	return data, ct, nil
}
