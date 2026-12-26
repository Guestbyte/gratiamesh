package dataproducts

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/resourceacl"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

type KnowledgeSource struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type KnowledgeChunk struct {
	ID          uuid.UUID     `json:"id"`
	KnowledgeID uuid.UUID     `json:"knowledge_id"`
	DocumentID  uuid.NullUUID `json:"document_id"`
	Title       string        `json:"title"`
	Source      string        `json:"source"`
	Content     string        `json:"content"`
	Score       float64       `json:"score"`
}

type DPSearchResult struct {
	Chunks           []KnowledgeChunk  `json:"chunks"`
	KnowledgeSources []KnowledgeSource `json:"knowledge_sources"`
}

func visibleDPKnowledge(ctx context.Context, q *db.Queries, dpID uuid.UUID) ([]db.GratiaKnowledge, error) {
	links, err := q.ListDataProductKnowledgeLinks(ctx, dpID)
	if err != nil {
		return nil, fmt.Errorf("list data product knowledge: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(links))
	for _, l := range links {
		ids = append(ids, l.KnowledgeID)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	ids, err = resourceacl.FilterKnowledgeIDs(ctx, q, ids)
	if err != nil {
		return nil, fmt.Errorf("filter data product knowledge: %w", err)
	}
	out := make([]db.GratiaKnowledge, 0, len(ids))
	for _, id := range ids {
		k, err := q.GetKnowledgeByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("load data product knowledge: %w", err)
		}
		// Only local vector collections are searched by the hybrid index.
		if k.SourceType == "graph" || k.SourceType == "azure_ai_search" {
			continue
		}
		out = append(out, k)
	}
	return out, nil
}

func knowledgeSources(ks []db.GratiaKnowledge) []KnowledgeSource {
	out := make([]KnowledgeSource, 0, len(ks))
	for _, k := range ks {
		out = append(out, KnowledgeSource{ID: k.ID, Name: k.Name})
	}
	return out
}

// DPKnowledgeSources lists the linked, searchable Knowledge collections visible to the caller.
func DPKnowledgeSources(ctx context.Context, q *db.Queries, dpID uuid.UUID) ([]KnowledgeSource, error) {
	ks, err := visibleDPKnowledge(ctx, q, dpID)
	if err != nil {
		return nil, err
	}
	return knowledgeSources(ks), nil
}

// SearchDPKnowledge searches linked Knowledge under the caller's collection and document ACLs.
// The caller must already have checked access to the Data Product itself.
func SearchDPKnowledge(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct, query string, topK int) (DPSearchResult, error) {
	ks, err := visibleDPKnowledge(ctx, q, dp.ID)
	if err != nil {
		return DPSearchResult{}, err
	}
	res := DPSearchResult{Chunks: []KnowledgeChunk{}, KnowledgeSources: knowledgeSources(ks)}
	query = strings.TrimSpace(query)
	if query == "" || len(ks) == 0 {
		return res, nil
	}
	if topK <= 0 {
		topK = 10
	} else if topK > 50 {
		topK = 50
	}
	if db.Pool == nil {
		return DPSearchResult{}, fmt.Errorf("db pool not initialised")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	type groupKey struct {
		spec   embedding.ModelSpec
		bypass bool
	}
	type group struct {
		key    groupKey
		ids    []uuid.UUID
		groups []uuid.UUID
	}
	var groups []*group
	index := map[groupKey]*group{}
	for _, k := range ks {
		spec, err := embedding.ResolveForKnowledge(ctx, q, k)
		if err != nil {
			return DPSearchResult{}, fmt.Errorf("resolve embedding model: %w", err)
		}
		var owner uuid.UUID
		if k.OwnerUserID.Valid {
			owner = k.OwnerUserID.UUID
		}
		// Owners bypass document ACLs only within their own collections.
		docGroups, bypass, err := resourceacl.DocACLScope(ctx, q, owner)
		if err != nil {
			return DPSearchResult{}, fmt.Errorf("document acl: %w", err)
		}
		key := groupKey{spec: spec, bypass: bypass}
		g := index[key]
		if g == nil {
			g = &group{key: key, groups: docGroups}
			index[key] = g
			groups = append(groups, g)
		}
		g.ids = append(g.ids, k.ID)
	}

	vec := vectorrepo.NewVectorRepo(db.Pool)
	vectors := map[embedding.ModelSpec]pgvector.Vector{}
	for _, g := range groups {
		qvec, ok := vectors[g.key.spec]
		if !ok {
			emb, err := embedding.NewEmbedderForKnowledge(ctx, q, g.ids[0], g.key.spec)
			if err != nil || emb == nil {
				return DPSearchResult{}, fmt.Errorf("embedder not configured")
			}
			qvec, err = emb.Embed(ctx, query)
			if err != nil {
				return DPSearchResult{}, fmt.Errorf("embed query: %w", err)
			}
			vectors[g.key.spec] = qvec
		}
		chunks, err := vec.SearchHybridChunksWithDocACL(ctx, qvec, g.key.spec.StorageKey, g.ids, query, topK, g.groups, g.key.bypass)
		if err != nil {
			return DPSearchResult{}, fmt.Errorf("search data product knowledge: %w", err)
		}
		for _, c := range chunks {
			if !slices.Contains(g.ids, c.KnowledgeID) {
				continue
			}
			content := c.Content
			if r := []rune(content); len(r) > 2000 {
				content = string(r[:2000]) + "…"
			}
			source := c.SourceURI
			if source == "" {
				source = c.FileName
			}
			res.Chunks = append(res.Chunks, KnowledgeChunk{
				ID: c.ID, KnowledgeID: c.KnowledgeID, DocumentID: c.DocumentID,
				Title: c.FileName, Source: source, Content: content, Score: c.Score,
			})
		}
	}
	sort.SliceStable(res.Chunks, func(i, j int) bool { return res.Chunks[i].Score > res.Chunks[j].Score })
	if len(res.Chunks) > topK {
		res.Chunks = res.Chunks[:topK]
	}
	return res, nil
}

// AuditDPSearch records search metadata only; raw query text is never stored.
func AuditDPSearch(ctx context.Context, q *db.Queries, dpID uuid.UUID, channel string, res DPSearchResult, rowCount int, searched bool) {
	ids := []uuid.UUID{}
	if searched {
		for _, s := range res.KnowledgeSources {
			ids = append(ids, s.ID)
		}
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.search", ResourceType: "data_product",
		ResourceID: dpID.String(), Summary: "governed data product search",
		Detail: map[string]any{
			"channel": channel, "dp_id": dpID.String(), "knowledge_ids": ids,
			"chunk_count": len(res.Chunks), "row_count": rowCount,
		},
	})
}
