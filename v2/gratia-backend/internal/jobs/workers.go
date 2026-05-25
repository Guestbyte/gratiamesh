package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/extraction"
	"gratia/internal/llmgateway"
	"gratia/internal/repository/vectorrepo"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	KindIngestKnowledge   = "IngestKnowledgeJob"
	KindAgentRun          = "AgentRunJob"
	KindReconcileBifrost  = "ReconcileBifrostJob"
	KindReindexEmbeddings = "ReindexEmbeddingsJob"
)

var (
	ErrPermanent = errors.New("permanent error")
)

func classifyError(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	switch {
	case strings.Contains(s, "unsupported") || strings.Contains(s, "corrupted"):
		return "permanent_unsupported"
	case strings.Contains(s, "timeout"):
		return "transient_timeout"
	case strings.Contains(s, "connection refused") || strings.Contains(s, "ECONNREFUSED"):
		return "transient_connection"
	case strings.Contains(s, "429") || strings.Contains(s, "rate limit"):
		return "transient_rate_limit"
	case strings.Contains(s, "5") && len(s) < 10:
		return "transient_5xx"
	default:
		return "unknown"
	}
}

type IngestKnowledgeWorker struct {
	Queries *db.Queries
}

func (w *IngestKnowledgeWorker) Work(ctx context.Context, job *Job) error {
	var args struct {
		KnowledgeID uuid.UUID `json:"knowledge_id"`
	}
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}

	log.Printf("[IngestKnowledge] knowledge_id=%s attempt=%d/%d", args.KnowledgeID, job.Attempts, job.MaxAttempts)

	k, err := w.Queries.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return fmt.Errorf("get knowledge: %w", err)
	}

	if k.Status == "ready" {
		return nil
	}

	if err := w.Queries.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{
		ID:     args.KnowledgeID,
		Status: "extracting",
	}); err != nil {
		return err
	}

	if !k.ExtractedText.Valid || k.ExtractedText.String == "" {
		if err := w.Queries.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
			ID:        args.KnowledgeID,
			LastError: pgtype.Text{String: "no extracted text available", Valid: true},
		}); err != nil {
			return err
		}
		return fmt.Errorf("%w: no extracted text", ErrPermanent)
	}

	chunks := extraction.Chunk(k.ExtractedText.String, 800, 100)
	for i, chunkText := range chunks {
		_, err := w.Queries.CreateChunk(ctx, db.CreateChunkParams{
			KnowledgeID: args.KnowledgeID,
			Ord:         int32(i),
			Content:     chunkText,
			CharCount:   int32(len(chunkText)),
		})
		if err != nil {
			_ = w.Queries.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
				ID:        args.KnowledgeID,
				LastError: pgtype.Text{String: fmt.Sprintf("chunk %d: %v", i, err), Valid: true},
			})
			return err
		}
	}

	if err := w.Queries.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{
		ID:     args.KnowledgeID,
		Status: "ready",
	}); err != nil {
		return err
	}

	spec, specErr := embedding.ResolveForKnowledgeID(ctx, w.Queries, args.KnowledgeID)
	if specErr == nil {
		emb := embedding.NewEmbedderFromGateway(spec.BifrostModel)
		if emb != nil && db.Pool != nil {
			vec := vectorrepo.NewVectorRepo(db.Pool)
			if err := embedding.IndexKnowledgeChunks(ctx, w.Queries, vec, emb, args.KnowledgeID, spec.StorageKey); err != nil {
				log.Printf("[IngestKnowledge] embedding warning: %v", err)
			}
		}
	}

	log.Printf("[IngestKnowledge] completed knowledge_id=%s chunks=%d", args.KnowledgeID, len(chunks))
	return nil
}

type AgentRunWorker struct {
	Queries *db.Queries
	Gateway llmgateway.Gateway
}

func (w *AgentRunWorker) Work(ctx context.Context, job *Job) error {
	var args struct {
		RunID uuid.UUID `json:"run_id"`
	}
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}

	log.Printf("[AgentRun] run_id=%s attempt=%d/%d", args.RunID, job.Attempts, job.MaxAttempts)

	_, err := w.Queries.GetAgentRunByID(ctx, args.RunID)
	if err != nil {
		return fmt.Errorf("get agent run: %w", err)
	}

	log.Printf("[AgentRun] completed run_id=%s", args.RunID)
	return nil
}

type ReconcileBifrostWorker struct {
	Queries *db.Queries
	Gateway llmgateway.Gateway
}

func (w *ReconcileBifrostWorker) Work(ctx context.Context, job *Job) error {
	log.Printf("[ReconcileBifrost] attempt=%d/%d", job.Attempts, job.MaxAttempts)

	client, ok := w.Gateway.(*llmgateway.BifrostClient)
	if !ok {
		log.Printf("[ReconcileBifrost] gateway is not bifrost client, skipping")
		return nil
	}

	if _, err := client.ReconcileAll(ctx, w.Queries); err != nil {
		return fmt.Errorf("reconcile providers: %w", err)
	}
	if err := client.SyncAllLLMs(ctx, w.Queries); err != nil {
		return fmt.Errorf("reconcile llms: %w", err)
	}

	log.Printf("[ReconcileBifrost] completed")
	return nil
}

type ReindexEmbeddingsWorker struct {
	Queries *db.Queries
	Gateway llmgateway.Gateway
}

func (w *ReindexEmbeddingsWorker) Work(ctx context.Context, job *Job) error {
	var args struct {
		KnowledgeID    uuid.UUID `json:"knowledge_id"`
		EmbeddingModel string    `json:"embedding_model"`
	}
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}

	spec, err := embedding.ResolveForKnowledgeID(ctx, w.Queries, args.KnowledgeID)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrPermanent, err)
	}
	model := spec.StorageKey
	if args.EmbeddingModel != "" && args.EmbeddingModel != model {
		log.Printf("[ReindexEmbeddings] job model %q overridden by knowledge spec %q", args.EmbeddingModel, model)
	}
	bifrostModel := spec.BifrostModel
	log.Printf("[ReindexEmbeddings] knowledge=%s model=%s attempt=%d/%d", args.KnowledgeID, model, job.Attempts, job.MaxAttempts)

	if args.KnowledgeID == uuid.Nil {
		return fmt.Errorf("%w: knowledge_id required", ErrPermanent)
	}
	if err := w.Queries.DeleteEmbeddingsByKnowledgeID(ctx, args.KnowledgeID); err != nil {
		return err
	}
	emb := embedding.NewEmbedderFromGateway(bifrostModel)
	if emb == nil || db.Pool == nil {
		return fmt.Errorf("embedder not available")
	}
	vec := vectorrepo.NewVectorRepo(db.Pool)
	if err := embedding.IndexKnowledgeChunks(ctx, w.Queries, vec, emb, args.KnowledgeID, model); err != nil {
		return err
	}
	return nil
}

type Job struct {
	ID          int64
	Args        []byte
	Attempts    int
	MaxAttempts int
	Kind        string
}

type DLQMiddleware struct {
	Queries *db.Queries
}

func (m *DLQMiddleware) Wrap(worker func(ctx context.Context, job *Job) error) func(ctx context.Context, job *Job) error {
	return func(ctx context.Context, job *Job) error {
		err := worker(ctx, job)
		if err != nil && job.Attempts >= job.MaxAttempts {
			errKind := classifyError(err)
			argsJSON := job.Args
			if len(argsJSON) == 0 {
				argsJSON = []byte("{}")
			}

			_, dbErr := m.Queries.InsertFailedJob(ctx, db.InsertFailedJobParams{
				JobKind:    job.Kind,
				JobArgs:    argsJSON,
				Attempts:   int32(job.Attempts),
				LastError:  err.Error(),
				ErrorKind:  pgtype.Text{String: errKind, Valid: errKind != ""},
				OriginalID: pgtype.Int8{},
			})
			if dbErr != nil {
				log.Printf("[DLQ] failed to record failed job: %v", dbErr)
			}
		}
		return err
	}
}
