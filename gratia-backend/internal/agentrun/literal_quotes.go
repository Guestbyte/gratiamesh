package agentrun

import (
	"context"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/metrics"
	"gratia/internal/tools"

	"github.com/google/uuid"
)

func withLiteralQuoteHint(sysPrompt string, agent db.GratiaAgent) string {
	if !agent.RequireLiteralQuotes || !agent.RequireRagCitation {
		return sysPrompt
	}
	base := strings.TrimSpace(sysPrompt)
	if base == "" {
		return guardrails.LiteralQuoteHint
	}
	return base + "\n\n" + guardrails.LiteralQuoteHint
}

func attachLiteralQuotes(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, result *Result) {
	if result == nil || !agent.RequireLiteralQuotes || !agent.RequireRagCitation {
		return
	}
	content := ""
	if result.Message != nil {
		content = result.Message.Content
	}
	passages := knowledgePassagesForVerify(ctx, queries, result.Citations)
	if len(passages) == 0 {
		return // Q15: web-only / no knowledge → silent no-op
	}
	claims := guardrails.VerifyLiteralQuotes(content, passages)
	if len(claims) == 0 {
		return // Q6: silent when no parseable quotes
	}
	result.QuoteClaims = claims
	var ok, bad int
	for _, c := range claims {
		if c.Verified {
			ok++
		} else {
			bad++
		}
	}
	metrics.IncLiteralQuoteVerified(ok)
	metrics.IncLiteralQuoteUnverified(bad)
}

func knowledgePassagesForVerify(ctx context.Context, queries *db.Queries, cites []agents.CitationHit) []guardrails.KnowledgePassage {
	out := make([]guardrails.KnowledgePassage, 0, len(cites))
	for _, c := range cites {
		if strings.EqualFold(strings.TrimSpace(c.Via), tools.KnowledgeViaWeb) {
			continue
		}
		if strings.TrimSpace(c.ChunkID) == "" {
			continue
		}
		p := guardrails.KnowledgePassage{
			ChunkID:     c.ChunkID,
			KnowledgeID: c.KnowledgeID,
			DocumentID:  c.DocumentID,
			Snippet:     c.Snippet,
		}
		if id, err := uuid.Parse(c.ChunkID); err == nil && queries != nil {
			if chunk, err := queries.GetChunkByID(ctx, id); err == nil {
				p.Content = chunk.Content
				if p.DocumentID == "" && chunk.DocumentID.Valid {
					p.DocumentID = chunk.DocumentID.UUID.String()
				}
				if p.KnowledgeID == "" {
					p.KnowledgeID = chunk.KnowledgeID.String()
				}
			}
		}
		out = append(out, p)
	}
	return out
}
