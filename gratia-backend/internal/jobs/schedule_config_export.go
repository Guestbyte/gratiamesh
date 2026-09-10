package jobs

import (
	"context"
	"encoding/json"
	"log"
	"runtime/debug"
	"time"

	"gratia/internal/configbundle"
	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
	"gratia/internal/observability"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ScheduleConfigExportEvery ticks due config_export_schedules and enqueues exports.
func ScheduleConfigExportEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleConfigExportEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "config_export_schedules", func(ctx context.Context) error {
					tickConfigExportSchedules(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickConfigExportSchedules(ctx context.Context, q *db.Queries) {
	rows, err := q.ListDueConfigExportSchedules(ctx, 16)
	if err != nil {
		log.Printf("[ScheduleConfigExportEvery] list: %v", err)
		return
	}
	for _, sched := range rows {
		if err := enqueueScheduledConfigExport(ctx, q, sched); err != nil {
			log.Printf("[ScheduleConfigExportEvery] schedule %s: %v", sched.ID, err)
			next := knowledgesvc.ComputeNextSyncAt(sched.SchedulePreset)
			_, _ = q.MarkConfigExportScheduleError(ctx, db.MarkConfigExportScheduleErrorParams{
				ID:        sched.ID,
				LastError: pgtype.Text{String: err.Error(), Valid: true},
				NextRunAt: next,
			})
		}
	}
}

func enqueueScheduledConfigExport(ctx context.Context, q *db.Queries, sched db.GratiaConfigExportSchedule) error {
	pending, err := q.CountPendingExportsForSchedule(ctx, sched.ID.String())
	if err != nil {
		return err
	}
	if pending > 0 {
		log.Printf("[ScheduleConfigExportEvery] skip %s: pending export already queued", sched.ID)
		return nil
	}

	mode := configbundle.SecretsMode(sched.SecretsMode)
	if mode == configbundle.SecretsEncrypted {
		if configbundle.ScheduleEncryptionPassphrase() == "" {
			return errScheduledEncryptedNoKey
		}
	}

	scope := sched.Scope
	// Embed schedule_id for dedupe queries.
	var scopeMap map[string]interface{}
	if err := json.Unmarshal(scope, &scopeMap); err != nil || scopeMap == nil {
		scopeMap = map[string]interface{}{}
	}
	scopeMap["schedule_id"] = sched.ID.String()
	scopeJSON, _ := json.Marshal(scopeMap)

	mirrorMeta := configbundle.MarshalMirrorMeta(configbundle.MirrorMeta{
		Requested: parseScheduleMirror(sched.Mirror),
		Status:    "pending",
	})

	row, err := q.CreateConfigExport(ctx, db.CreateConfigExportParams{
		ActorUserID: sched.ActorUserID,
		SecretsMode: string(mode),
		Scope:       scopeJSON,
		MirrorMeta:  mirrorMeta,
	})
	if err != nil {
		return err
	}

	if mode == configbundle.SecretsEncrypted {
		configbundle.RememberPassphrase(row.ID.String(), configbundle.ScheduleEncryptionPassphrase())
		// Encrypted must run on a process that holds the passphrase — enqueue still works if worker
		// and API share the in-memory map only on same pod; for scheduled C we run inline here then mark.
		if _, err := q.UpdateConfigExportRunning(ctx, db.UpdateConfigExportRunningParams{ID: row.ID}); err != nil {
			return err
		}
		if err := RunConfigExport(ctx, q, row); err != nil {
			_, _ = q.UpdateConfigExportFailed(ctx, db.UpdateConfigExportFailedParams{
				ID:           row.ID,
				ErrorMessage: pgtype.Text{String: err.Error(), Valid: true},
			})
			return err
		}
	} else {
		if err := Enqueue(ctx, q, KindExportConfig, ExportConfigJobArgs{ExportID: row.ID.String()}, 3); err != nil {
			return err
		}
	}

	next := knowledgesvc.ComputeNextSyncAt(sched.SchedulePreset)
	_, err = q.MarkConfigExportScheduleRunning(ctx, db.MarkConfigExportScheduleRunningParams{
		ID:           sched.ID,
		LastExportID: uuid.NullUUID{UUID: row.ID, Valid: true},
		NextRunAt:    next,
	})
	return err
}

var errScheduledEncryptedNoKey = errString("encrypted schedule requires GRATIA_EXPORT_PASSPHRASE")

type errString string

func (e errString) Error() string { return string(e) }

func parseScheduleMirror(raw []byte) configbundle.MirrorSpec {
	var m configbundle.MirrorSpec
	if len(raw) == 0 {
		return m
	}
	_ = json.Unmarshal(raw, &m)
	return m
}
