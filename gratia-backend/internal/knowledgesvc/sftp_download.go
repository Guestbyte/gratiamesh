package knowledgesvc

import (
	"context"
	"fmt"
	"log"
	"strings"

	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/storage"
)

// LoadDocumentBytesFromSFTP downloads remote bytes for ingest.
// Mode remote: no Seaweed Put. Mode mirror: Put then ack remote.
func LoadDocumentBytesFromSFTP(ctx context.Context, doc db.GratiaKnowledgeDocument, remotePath string) ([]byte, string, error) {
	q := db.New(db.Pool)
	k, err := q.GetKnowledgeByID(ctx, doc.KnowledgeID)
	if err != nil {
		return nil, "", err
	}
	conn, err := ResolveSFTPConnection(ctx, q, k)
	if err != nil {
		return nil, "", err
	}
	defer conn.Close()

	remotePath = strings.TrimSpace(remotePath)
	if remotePath == "" {
		return nil, "", fmt.Errorf("empty sftp remote path")
	}
	data, err := DownloadSFTPFile(ctx, conn.Client, remotePath)
	if err != nil {
		return nil, "", err
	}
	ct := resolveContentType("", doc.FileName, data)

	if conn.Config.BlobMode == SFTPBlobMirror {
		if !(doc.StorageKey.Valid && doc.StorageKey.String != "") {
			return nil, "", fmt.Errorf("mirror mode requires storage_key")
		}
		if !storage.Default().Enabled() {
			return nil, "", fmt.Errorf("object storage not enabled")
		}
		if err := storage.Default().Put(ctx, doc.StorageKey.String, ct, data); err != nil {
			return nil, "", fmt.Errorf("seaweed put: %w", err)
		}
		if err := AckSFTPFile(conn.Client, conn.Config, remotePath); err != nil {
			metrics.AddSFTPAck(false)
			log.Printf("[sftp] ack failed knowledge=%s path=%s: %v", k.ID, remotePath, err)
			// Blob is durable; surface as soft fail — ingest continues; ops see metric/log.
			// Re-ack on reindex is noop if file already gone.
		} else {
			metrics.AddSFTPAck(true)
		}
	}
	return data, ct, nil
}
