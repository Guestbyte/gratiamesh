package azuresearch

import (
	"context"
	"fmt"

	"gratia/internal/db"

	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// AzureAISearchRetriever queries a remote Azure AI Search index or knowledge base.
type AzureAISearchRetriever struct {
	knowledgeID uuid.UUID
	client      *AzureSearchClient
	cfg         *AzureSearchInlineConfig
	defaultTopK int
}

// NewAzureAISearchRetrieverFromKnowledge resolves credentials and builds the retriever.
func NewAzureAISearchRetrieverFromKnowledge(
	ctx context.Context,
	q *db.Queries,
	k db.GratiaKnowledge,
) (*AzureAISearchRetriever, error) {
	conn, err := ResolveAzureSearchConnection(ctx, q, k)
	if err != nil {
		return nil, err
	}
	client := NewAzureSearchClient(conn)
	if client == nil {
		return nil, fmt.Errorf("azure search client unavailable")
	}
	return &AzureAISearchRetriever{
		knowledgeID: k.ID,
		client:      client,
		cfg:         conn.Config,
		defaultTopK: 10,
	}, nil
}

// BuildAzureSearchRetrievers constructs one retriever per remote knowledge ID.
func BuildAzureSearchRetrievers(ctx context.Context, q *db.Queries, ids []uuid.UUID) ([]retriever.Retriever, error) {
	out := make([]retriever.Retriever, 0, len(ids))
	for _, id := range ids {
		k, err := q.GetKnowledgeByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("knowledge %s: %w", id, err)
		}
		r, err := NewAzureAISearchRetrieverFromKnowledge(ctx, q, k)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (r *AzureAISearchRetriever) Retrieve(ctx context.Context, query string, opts ...retriever.Option) ([]*schema.Document, error) {
	if r == nil || r.client == nil {
		return nil, fmt.Errorf("azure search retriever not configured")
	}
	topK := r.defaultTopK
	options := retriever.GetCommonOptions(&retriever.Options{TopK: &topK}, opts...)
	if options.TopK != nil {
		topK = *options.TopK
	}
	hits, err := r.client.Search(ctx, query, topK)
	if err != nil {
		return nil, err
	}
	docs := make([]*schema.Document, 0, len(hits))
	for _, h := range hits {
		docID := h.DocumentID
		if docID == "" {
			docID = uuid.New().String()
		}
		sourceURI := remoteSourceURI(r.cfg, docID)
		meta := map[string]any{
			"knowledge_id":  r.knowledgeID.String(),
			"document_id":   h.DocumentID,
			"file_name":     h.Title,
			"title":         h.Title,
			"source_uri":    sourceURI,
			"score":         h.Score,
			"vector_score":  h.Score,
			"remote_source": true,
		}
		if r.cfg.Mode == AzureSearchModeIndex {
			meta["azure_index"] = h.IndexOrKB
		} else {
			meta["azure_kb"] = h.IndexOrKB
		}
		docs = append(docs, &schema.Document{
			ID:       docID,
			Content:  h.Content,
			MetaData: meta,
		})
	}
	return docs, nil
}

func remoteSourceURI(cfg *AzureSearchInlineConfig, docID string) string {
	if cfg == nil {
		return "azure-search:" + docID
	}
	switch cfg.Mode {
	case AzureSearchModeKnowledgeBase:
		return fmt.Sprintf("azure-kb:%s:%s", cfg.KnowledgeBaseName, docID)
	default:
		return fmt.Sprintf("azure-index:%s:%s", cfg.IndexName, docID)
	}
}
