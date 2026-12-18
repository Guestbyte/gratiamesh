package knowledgesvc

import (
	"context"

	"gratia/internal/db"
)

// batchSyncOwner is the index-lock owner for a remote sync source, or "" if ingest may reindex immediately.
func batchSyncOwner(sourceType string) string {
	switch sourceType {
	case "s3":
		return IndexOwnerS3Sync
	case "drive":
		return IndexOwnerDriveSync
	case "git":
		return IndexOwnerGitSync
	case "web":
		return IndexOwnerWebSync
	case "microsoft365":
		return IndexOwnerMicrosoft365Sync
	case "azure_blob":
		return IndexOwnerAzureBlobSync
	case "sftp":
		return IndexOwnerSFTPSync
	default:
		return ""
	}
}

// isBatchIngest is true while a remote sync still owns the collection or has sync jobs queued.
// Collection reindex waits for the sync finalize phase.
func isBatchIngest(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) bool {
	owner := batchSyncOwner(k.SourceType)
	if owner == "" {
		return false
	}
	if IsKnowledgeIndexActive(k) && pgText(k.IndexLockOwner) == owner {
		return true
	}
	n, err := q.CountPendingSyncJobsForKnowledge(ctx, k.ID)
	return err == nil && n > 0
}
