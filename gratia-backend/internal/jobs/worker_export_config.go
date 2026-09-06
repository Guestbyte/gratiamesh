package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"gratia/internal/alerts"
	"gratia/internal/audit"
	"gratia/internal/build"
	"gratia/internal/configbundle"
	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ExportConfigJobArgs is the JSON payload for ExportConfigJob.
type ExportConfigJobArgs struct {
	ExportID string `json:"export_id"`
}

// ExportConfigWorker builds a config bundle and stores it under exports/.
type ExportConfigWorker struct {
	Queries *db.Queries
}

func (w *ExportConfigWorker) Work(ctx context.Context, job *Job) error {
	var args ExportConfigJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: bad args: %v", ErrPermanent, err)
	}
	id, err := uuid.Parse(args.ExportID)
	if err != nil {
		return fmt.Errorf("%w: bad export_id: %v", ErrPermanent, err)
	}
	log.Printf("[ExportConfig] job_id=%d export_id=%s", job.ID, id)

	row, err := w.Queries.GetConfigExportByID(ctx, id)
	if err != nil {
		return fmt.Errorf("get config_export: %w", err)
	}
	if _, err := w.Queries.UpdateConfigExportRunning(ctx, db.UpdateConfigExportRunningParams{
		ID:    id,
		JobID: pgtype.Int8{Int64: job.ID, Valid: true},
	}); err != nil {
		return fmt.Errorf("mark running: %w", err)
	}

	if err := RunConfigExport(ctx, w.Queries, row); err != nil {
		_, _ = w.Queries.UpdateConfigExportFailed(ctx, db.UpdateConfigExportFailedParams{
			ID:           id,
			ErrorMessage: pgtype.Text{String: err.Error(), Valid: true},
		})
		alerts.MaybeConfigExportFailed(ctx, w.Queries, id, err.Error())
		return err
	}
	audit.Record(ctx, w.Queries, audit.Event{
		Action:       "config_export.completed",
		ResourceType: "config_export",
		ResourceID:   id.String(),
		Summary:      "config export completed",
	})
	return nil
}

// RunConfigExport performs the export for an existing config_exports row.
func RunConfigExport(ctx context.Context, q *db.Queries, row db.GratiaConfigExport) error {
	var scope configbundle.Scope
	if len(row.Scope) > 0 {
		if err := json.Unmarshal(row.Scope, &scope); err != nil {
			return fmt.Errorf("%w: invalid scope json: %v", ErrPermanent, err)
		}
	}
	mode := configbundle.SecretsMode(row.SecretsMode)
	if mode == "" {
		mode = configbundle.SecretsOmit
	}
	passphrase := ""
	if mode == configbundle.SecretsEncrypted {
		pp, ok := configbundle.TakePassphrase(row.ID.String())
		if !ok || pp == "" {
			return fmt.Errorf("%w: encrypted export missing passphrase (must run on API that accepted the request)", ErrPermanent)
		}
		passphrase = pp
	}

	exp := &configbundle.Exporter{Q: q}
	bundle, data, err := exp.Export(ctx, scope, mode, build.Version, passphrase)
	if err != nil {
		return fmt.Errorf("build bundle: %w", err)
	}

	ct := "application/gzip"
	filename := "bundle.tar.gz"
	if mode == configbundle.SecretsEncrypted {
		ct = "application/octet-stream"
		filename = "bundle.tar.gz.enc"
	}
	key := storage.Key(storage.PrefixExports, row.ID.String(), filename)
	store := storage.Default()
	if !store.Enabled() {
		return fmt.Errorf("%w: object storage disabled", ErrPermanent)
	}
	if err := store.Put(ctx, key, ct, data); err != nil {
		return fmt.Errorf("put export: %w", err)
	}

	sha := configbundle.SHA256Hex(data)
	if bundle != nil && bundle.Meta.SHA256 != "" {
		sha = bundle.Meta.SHA256
	}
	_, err = q.UpdateConfigExportCompleted(ctx, db.UpdateConfigExportCompletedParams{
		ID:          row.ID,
		S3Key:       pgtype.Text{String: key, Valid: true},
		ContentType: pgtype.Text{String: ct, Valid: true},
		ByteSize:    pgtype.Int8{Int64: int64(len(data)), Valid: true},
		Sha256:      pgtype.Text{String: sha, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("mark completed: %w", err)
	}
	log.Printf("[ExportConfig] completed export_id=%s key=%s bytes=%d", row.ID, key, len(data))

	// Optional external mirror (D11): failure does not roll back platform export.
	meta := configbundle.ParseMirrorMeta(row.MirrorMeta)
	if meta.Requested.DatasourceName != "" {
		objName := row.ID.String() + "/" + filename
		mKey, merr := configbundle.MirrorExportArtifact(ctx, q, meta.Requested.DatasourceName, meta.Requested.Prefix, objName, data, ct)
		if merr != nil {
			meta.Status = "failed"
			meta.Error = merr.Error()
			log.Printf("[ExportConfig] mirror failed export_id=%s: %v", row.ID, merr)
		} else {
			meta.Status = "ok"
			meta.Key = mKey
			meta.Error = ""
		}
		_, _ = q.UpdateConfigExportMirrorMeta(ctx, db.UpdateConfigExportMirrorMetaParams{
			ID:         row.ID,
			MirrorMeta: configbundle.MarshalMirrorMeta(meta),
		})
	}
	return nil
}
