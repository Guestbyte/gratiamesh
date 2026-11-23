package agentrun

import (
	"gratia/internal/agents"
	"gratia/internal/guardrails"
)

// GratiaExtension is the top-level `gratia` block on OpenAI-compatible agent responses.
type GratiaExtension struct {
	Citations   []GratiaCitation        `json:"citations,omitempty"`
	QuoteClaims []guardrails.QuoteClaim `json:"quote_claims,omitempty"`
}

// GratiaCitation is a retrieval passage exposed to API clients.
type GratiaCitation struct {
	ChunkID     string  `json:"chunk_id,omitempty"`
	KnowledgeID string  `json:"knowledge_id,omitempty"`
	Score       float64 `json:"score,omitempty"`
	Snippet     string  `json:"snippet,omitempty"`
	DocumentID  string  `json:"document_id,omitempty"`
	FileName    string  `json:"file_name,omitempty"`
	SourceURI   string  `json:"source_uri,omitempty"`
	Via         string  `json:"via,omitempty"`
}

// BuildGratiaExtension returns the extension when citations and/or quote claims exist.
func BuildGratiaExtension(result Result) *GratiaExtension {
	if len(result.Citations) == 0 && len(result.QuoteClaims) == 0 {
		return nil
	}
	ext := &GratiaExtension{}
	if len(result.Citations) > 0 {
		ext.Citations = make([]GratiaCitation, 0, len(result.Citations))
		for _, c := range result.Citations {
			ext.Citations = append(ext.Citations, citationToGratia(c))
		}
	}
	if len(result.QuoteClaims) > 0 {
		ext.QuoteClaims = result.QuoteClaims
	}
	return ext
}

func citationToGratia(c agents.CitationHit) GratiaCitation {
	return GratiaCitation{
		ChunkID:     c.ChunkID,
		KnowledgeID: c.KnowledgeID,
		Score:       c.Score,
		Snippet:     c.Snippet,
		DocumentID:  c.DocumentID,
		FileName:    c.FileName,
		SourceURI:   c.SourceURI,
		Via:         c.Via,
	}
}
