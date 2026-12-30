package knowledgesvc

import (
	"context"
	"errors"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/embedding"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// BackfillMyDocumentsEmbeddings assigns the default embedding model to personal
// documents without one and queues their reindex. An empty owner means all users.
func BackfillMyDocumentsEmbeddings(ctx context.Context, owner uuid.NullUUID) error {
	if db.Pool == nil {
		return nil
	}
	rows, err := db.Pool.Query(ctx, "SELECT id FROM gratia.knowledge WHERE owner_user_id IS NOT NULL AND ($1::uuid IS NULL OR owner_user_id = $1) AND embedding_llm_id IS NULL AND source_type = 'files'", owner)
	if err != nil {
		return fmt.Errorf("list my documents without embedding: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return fmt.Errorf("list my documents without embedding: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	llm, err := embedding.DefaultLLMID(ctx, db.New(db.Pool))
	if err != nil || !llm.Valid {
		return err
	}
	var errs []error
	for _, id := range ids {
		if err := backfillMyDocumentEmbedding(ctx, id, llm.UUID); err != nil {
			errs = append(errs, fmt.Errorf("backfill my document %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

func backfillMyDocumentEmbedding(ctx context.Context, id, llm uuid.UUID) error {
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := db.New(tx)

	var locked uuid.UUID
	err = tx.QueryRow(ctx, "SELECT id FROM gratia.knowledge WHERE id = $1 AND owner_user_id IS NOT NULL AND embedding_llm_id IS NULL FOR UPDATE", id).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Leave busy collections untouched so a later access retries them.
	active, err := KnowledgeIndexRunActive(ctx, q, id)
	if err != nil || active {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE gratia.knowledge SET embedding_llm_id = $2, updated_at = now() WHERE id = $1", id, llm); err != nil {
		return err
	}
	var hasDocs bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM gratia.knowledge_documents WHERE knowledge_id = $1)", id).Scan(&hasDocs); err != nil {
		return err
	}
	if hasDocs {
		if err := EnqueueKnowledgeReindex(ctx, q, id, "embedding_change"); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
