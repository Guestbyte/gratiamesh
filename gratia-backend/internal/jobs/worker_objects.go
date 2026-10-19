package jobs

import (
	"context"
	"log"

	"gratia/internal/db"
	"gratia/internal/storage"
)

const orphanDeleteCap = 100

// ReconcileObjects reports storage keys whose object is missing and deletes
// a capped set of objects that no row references.
type ReconcileObjectsWorker struct {
	Queries *db.Queries
}

func (w *ReconcileObjectsWorker) Work(ctx context.Context, _ *Job) error {
	return ReconcileObjectStorage(ctx, w.Queries)
}

// ReconcileObjectStorage is the hourly orphan pass. It no-ops when object storage is off.
func ReconcileObjectStorage(ctx context.Context, q *db.Queries) error {
	st := storage.Default()
	lister, ok := st.(storage.PrefixLister)
	if q == nil || !ok || !st.Enabled() {
		return nil
	}
	refs, err := q.ListReferencedStorageKeys(ctx)
	if err != nil {
		return err
	}
	referenced := make([]string, 0, len(refs))
	for _, key := range refs {
		if key.Valid && key.String != "" {
			referenced = append(referenced, key.String)
		}
	}
	var listed []string
	for _, prefix := range []string{
		storage.PrefixKnowledge, storage.PrefixChat, storage.PrefixUserDocs,
		storage.PrefixExports, storage.PrefixAgents, storage.PrefixLlms, storage.PrefixBranding,
	} {
		keys, err := lister.ListPrefix(ctx, prefix+"/", 200)
		if err != nil {
			log.Printf("[Jobs] object list %s: %v", prefix, err)
			continue
		}
		listed = append(listed, keys...)
	}
	orphans := storage.OrphanKeys(listed, referenced, orphanDeleteCap)
	for _, key := range orphans {
		if err := st.Delete(ctx, key); err != nil {
			log.Printf("[Jobs] orphan delete %s: %v", key, err)
		}
	}
	if len(orphans) > 0 {
		log.Printf("[Jobs] deleted %d orphan objects", len(orphans))
	}
	missing := storage.MissingKeys(referenced, func(key string) bool {
		ok, err := lister.Exists(ctx, key)
		return err == nil && ok
	}, 50)
	if len(missing) > 0 {
		log.Printf("[Jobs] %d storage keys have no object (sample %s)", len(missing), missing[0])
	}
	return nil
}

// DeleteUserObjects removes chat and user-document objects after the SQL
// delete has been decided. Keys must be collected before the cascade.
func DeleteUserObjects(ctx context.Context, keys []string) {
	deleteObjectKeys(ctx, keys)
}
