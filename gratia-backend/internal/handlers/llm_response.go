package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/llmutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// llmResponse serializes gratia.llms rows with extra as JSON object (not base64 []byte).
// Since migration 00094 the LLM never carries a secret; has_credential reflects
// whether its provider has a usable shared credential (gratia.llm_providers).
type llmResponse struct {
	ID              uuid.UUID          `json:"id"`
	Name            string             `json:"name"`
	Provider        string             `json:"provider"`
	ModelName       string             `json:"modelName"`
	BaseURL         pgtype.Text        `json:"baseURL"`
	HasCredential   bool               `json:"has_credential"`
	Enabled         bool               `json:"enabled"`
	MaxInputTokens  pgtype.Int4        `json:"maxInputTokens"`
	MaxOutputTokens pgtype.Int4        `json:"maxOutputTokens"`
	Temperature     pgtype.Float8      `json:"temperature"`
	ReasoningEffort pgtype.Text        `json:"reasoningEffort"`
	AvatarURL       pgtype.Text        `json:"avatarUrl"`
	Extra           json.RawMessage    `json:"extra,omitempty"`
	CreatedAt       pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt       pgtype.Timestamptz `json:"updatedAt"`
	TokenQuota      any                `json:"tokenQuota,omitempty"`
	IsPool          bool               `json:"is_pool,omitempty"`
	AgentCount      int64              `json:"agent_count,omitempty"`
	KnowledgeCount  int64              `json:"knowledge_count,omitempty"`
	PoolCount       int64              `json:"pool_count,omitempty"`
	CanDelete           bool               `json:"can_delete,omitempty"`
	Region              string             `json:"region,omitempty"`
	EffectiveRegion     string             `json:"effective_region,omitempty"`
	ZDR                 *bool              `json:"zdr,omitempty"`
	NoTraining          *bool              `json:"no_training,omitempty"`
	MaskPII             *bool              `json:"mask_pii,omitempty"`
	EffectiveZDR        bool               `json:"effective_zdr"`
	EffectiveNoTraining bool               `json:"effective_no_training"`
	EffectiveMaskPII    bool               `json:"effective_mask_pii"`
}

func newLLMResponse(l db.GratiaLLM) llmResponse {
	r := llmResponse{
		ID:              l.ID,
		Name:            l.Name,
		Provider:        l.Provider,
		ModelName:       l.ModelName,
		BaseURL:         l.BaseURL,
		HasCredential:   llmgateway.IsPoolLLM(l) || llmHasCredentialCached(l),
		IsPool:          llmgateway.IsPoolLLM(l),
		Enabled:         l.Enabled,
		MaxInputTokens:  l.MaxInputTokens,
		MaxOutputTokens: l.MaxOutputTokens,
		Temperature:     l.Temperature,
		ReasoningEffort: l.ReasoningEffort,
		AvatarURL:       l.AvatarURL,
		CreatedAt:       l.CreatedAt,
		UpdatedAt:       l.UpdatedAt,
		TokenQuota:      tokenQuotaAPI(l.TokenQuota),
	}
	if len(l.Extra) > 0 {
		r.Extra = json.RawMessage(l.Extra)
	}
	r.Region = llmutil.RegionFromExtra(l.Extra)
	r.ZDR = llmutil.ZDRFromExtra(l.Extra)
	r.NoTraining = llmutil.NoTrainingFromExtra(l.Extra)
	r.MaskPII = llmutil.MaskPIIFromExtra(l.Extra)
	var provRegion string
	var provZDR, provNoTrain, provMask bool
	if !r.IsPool && db.Pool != nil {
		if p, err := db.New(db.Pool).GetLLMProviderByName(context.Background(), llmgateway.BifrostProviderName(l.Provider)); err == nil {
			provRegion = p.Region.String
			provZDR = p.Zdr
			provNoTrain = p.NoTraining
			provMask = p.MaskPii
		}
	}
	r.EffectiveRegion = llmutil.EffectiveRegion(l.Extra, provRegion)
	r.EffectiveZDR = llmutil.EffectiveBool(r.ZDR, provZDR)
	r.EffectiveNoTraining = llmutil.EffectiveBool(r.NoTraining, provNoTrain)
	r.EffectiveMaskPII = llmutil.EffectiveBool(r.MaskPII, provMask)
	return r
}

// llmHasCredentialCached checks the provider credential. DB errors are
// treated as "no credential" so list rendering degrades gracefully.
func llmHasCredentialCached(l db.GratiaLLM) bool {
	return llmgatewayProviderHasCredential(l.Provider)
}

func writeLLMJSON(w http.ResponseWriter, status int, llm db.GratiaLLM) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(newLLMResponse(llm))
}

func writeLLMsJSON(w http.ResponseWriter, llms []db.GratiaLLM) {
	writeLLMsJSONWithRefs(w, llms, nil, nil)
}

func writeLLMsJSONWithRefs(w http.ResponseWriter, llms []db.GratiaLLM, agentCounts, knowledgeCounts map[uuid.UUID]int64) {
	poolCounts := loadLLMPoolReferenceCounts(llms)
	out := make([]llmResponse, len(llms))
	for i, l := range llms {
		out[i] = newLLMResponse(l)
		if agentCounts != nil {
			out[i].AgentCount = agentCounts[l.ID]
		}
		if knowledgeCounts != nil {
			out[i].KnowledgeCount = knowledgeCounts[l.ID]
		}
		out[i].PoolCount = poolCounts[l.ID]
		out[i].CanDelete = out[i].AgentCount == 0 && out[i].KnowledgeCount == 0 && out[i].PoolCount == 0
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
