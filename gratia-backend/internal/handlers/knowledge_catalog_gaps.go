package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type unmatchedTermAgent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type unmatchedTermItem struct {
	Term           string               `json:"term"`
	NormalizedTerm string               `json:"normalized_term"`
	Count          int                  `json:"count"`
	LastSeenAt     time.Time            `json:"last_seen_at"`
	Status         string               `json:"status"` // "missing" | "unbound"
	InQueue        bool                 `json:"in_queue"`
	Agents         []unmatchedTermAgent `json:"agents"`
}

type negativeFeedbackItem struct {
	ID        string    `json:"id"`
	AgentID   string    `json:"agent_id,omitempty"`
	AgentName string    `json:"agent_name"`
	Rating    int32     `json:"rating"`
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"created_at"`
}

func parseWindowParams(r *http.Request) (days, limit int) {
	days = 30
	if v, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("days"))); err == nil && v >= 1 && v <= 365 {
		days = v
	}
	limit = 100
	if v, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit"))); err == nil && v >= 1 && v <= 500 {
		limit = v
	}
	return days, limit
}

// ListUnmatchedTerms GET /api/v1/knowledge/catalog/unmatched-terms
// Surfaces glossary terms that agents looked up via lookup_definition without a match.
// Privacy: returns only the normalized term, counts, timestamps and agents — never conversation content.
func ListUnmatchedTerms(w http.ResponseWriter, r *http.Request) {
	if db.Pool == nil {
		httpx.WriteInternalError(w, "handlers/catalog_gaps", nil)
		return
	}
	ctx := r.Context()
	days, limit := parseWindowParams(r)

	rows, err := db.Pool.Query(ctx, `
		SELECT
			COALESCE(tool->>'args', '') AS args,
			COALESCE(tool->>'result', '') AS result,
			r.agent_id,
			COALESCE(a.name, r.agent_id::text) AS agent_name,
			t.created_at
		FROM gratia.agent_run_traces t
		JOIN gratia.agent_runs r ON r.id = t.run_id
		LEFT JOIN gratia.agents a ON a.id = r.agent_id
		CROSS JOIN LATERAL jsonb_array_elements(COALESCE(t.trace->'tools', '[]'::jsonb)) AS tool
		WHERE tool->>'name' = 'lookup_definition'
		  AND t.created_at >= now() - ($1::int * interval '1 day')
		ORDER BY t.created_at DESC
		LIMIT 5000
	`, days)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/catalog_gaps", err)
		return
	}
	defer rows.Close()

	type agg struct {
		display    string
		count      int
		lastSeen   time.Time
		agents     map[string]string
	}
	byNorm := map[string]*agg{}

	for rows.Next() {
		var rawArgs, rawRes, agentName string
		var agentID uuid.UUID
		var createdAt time.Time
		if err := rows.Scan(&rawArgs, &rawRes, &agentID, &agentName, &createdAt); err != nil {
			httpx.WriteInternalError(w, "handlers/catalog_gaps", err)
			return
		}
		var res struct {
			Found *bool  `json:"found"`
			Term  string `json:"term"`
		}
		if err := json.Unmarshal([]byte(rawRes), &res); err != nil || res.Found == nil || *res.Found {
			continue
		}
		term := strings.TrimSpace(res.Term)
		if term == "" {
			var a struct {
				Term string `json:"term"`
			}
			_ = json.Unmarshal([]byte(rawArgs), &a)
			term = strings.TrimSpace(a.Term)
		}
		if term == "" {
			continue
		}
		norm := strings.ToLower(term)
		entry, ok := byNorm[norm]
		if !ok {
			entry = &agg{
				display:  term,
				lastSeen: createdAt,
				agents:   map[string]string{},
			}
			byNorm[norm] = entry
		}
		entry.count++
		if createdAt.After(entry.lastSeen) {
			entry.lastSeen = createdAt
		}
		entry.agents[agentID.String()] = agentName
	}
	if err := rows.Err(); err != nil {
		httpx.WriteInternalError(w, "handlers/catalog_gaps", err)
		return
	}

	// Build set of production glossary terms + synonyms to distinguish "missing" vs "unbound".
	prodTerms := map[string]struct{}{}
	q := db.New(db.Pool)
	if prodRows, err := q.ListProductionGlossary(ctx); err == nil {
		for _, g := range prodRows {
			if t := strings.ToLower(strings.TrimSpace(g.Term)); t != "" {
				prodTerms[t] = struct{}{}
			}
			for _, syn := range g.Synonyms {
				if s := strings.ToLower(strings.TrimSpace(syn)); s != "" {
					prodTerms[s] = struct{}{}
				}
			}
		}
	}

	// Check which terms are already queued as glossary_term discovery candidates.
	queuedTerms := map[string]struct{}{}
	if fRows, err := db.Pool.Query(ctx, `
		SELECT lower(trim(COALESCE(payload->>'term', payload->>'name', '')))
		FROM gratia.discovery_findings
		WHERE finding_type = 'glossary_term'
		  AND status IN ('suggested', 'in_review')
	`); err == nil {
		defer fRows.Close()
		for fRows.Next() {
			var t string
			if fRows.Scan(&t) == nil && t != "" {
				queuedTerms[t] = struct{}{}
			}
		}
	}

	items := make([]unmatchedTermItem, 0, len(byNorm))
	for norm, entry := range byNorm {
		status := "missing"
		if _, exists := prodTerms[norm]; exists {
			status = "unbound"
		}
		_, inQueue := queuedTerms[norm]
		agents := make([]unmatchedTermAgent, 0, len(entry.agents))
		for id, name := range entry.agents {
			agents = append(agents, unmatchedTermAgent{ID: id, Name: name})
		}
		sort.Slice(agents, func(i, j int) bool { return agents[i].Name < agents[j].Name })
		items = append(items, unmatchedTermItem{
			Term:           entry.display,
			NormalizedTerm: norm,
			Count:          entry.count,
			LastSeenAt:     entry.lastSeen,
			Status:         status,
			InQueue:        inQueue,
			Agents:         agents,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		return items[i].LastSeenAt.After(items[j].LastSeenAt)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"days":  days,
	})
}

type queueUnmatchedTermRequest struct {
	Term        string `json:"term"`
	KnowledgeID string `json:"knowledge_id"`
	Definition  string `json:"definition"`
}

// QueueUnmatchedTerm POST /api/v1/knowledge/catalog/unmatched-terms/queue
// Inserts an unmatched term into the existing discovery_findings candidate queue for human review.
func QueueUnmatchedTerm(w http.ResponseWriter, r *http.Request) {
	if db.Pool == nil {
		httpx.WriteInternalError(w, "handlers/catalog_gaps", nil)
		return
	}
	var req queueUnmatchedTermRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	term := strings.TrimSpace(req.Term)
	if term == "" || len(term) > 256 {
		httpx.WriteError(w, http.StatusBadRequest, "term required (max 256 chars)")
		return
	}

	ctx := r.Context()
	var kid uuid.UUID
	if rawKID := strings.TrimSpace(req.KnowledgeID); rawKID != "" {
		parsed, err := uuid.Parse(rawKID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge_id")
			return
		}
		kid = parsed
	} else {
		if err := db.Pool.QueryRow(ctx, `SELECT id FROM gratia.knowledge ORDER BY created_at ASC LIMIT 1`).Scan(&kid); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "knowledge_id required (no knowledge collection available)")
			return
		}
	}

	norm := strings.ToLower(term)
	sum := sha256.Sum256([]byte("unmatched_term:" + norm))
	fingerprint := "unmatched:" + hex.EncodeToString(sum[:16])

	payloadObj := map[string]any{
		"term":   term,
		"source": "unmatched_lookup_definition",
	}
	if def := strings.TrimSpace(req.Definition); def != "" {
		payloadObj["definition"] = def
	}
	payload, _ := json.Marshal(payloadObj)
	evidence, _ := json.Marshal(map[string]any{
		"source": "agent_run_traces",
		"tool":   "lookup_definition",
	})

	q := db.New(db.Pool)
	finding, err := q.UpsertDiscoveryFinding(ctx, db.UpsertDiscoveryFindingParams{
		KnowledgeID: kid,
		FindingType: "glossary_term",
		Payload:     payload,
		Evidence:    evidence,
		Confidence:  0.7,
		DetectedBy:  "manual",
		Fingerprint: fingerprint,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Already exists in non-'suggested' status (e.g. in_review or validated).
			var existingID uuid.UUID
			var existingStatus string
			if err2 := db.Pool.QueryRow(ctx, `
				SELECT id, status FROM gratia.discovery_findings
				WHERE knowledge_id = $1 AND fingerprint = $2
			`, kid, fingerprint).Scan(&existingID, &existingStatus); err2 == nil {
				httpx.WriteJSON(w, http.StatusOK, map[string]any{
					"id":           existingID,
					"knowledge_id": kid,
					"status":       existingStatus,
					"already_queued": true,
				})
				return
			}
		}
		httpx.WriteInternalError(w, "handlers/catalog_gaps", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, finding)
}

// ListNegativeFeedback GET /api/v1/knowledge/catalog/negative-feedback
// Returns recent thumbs-down user ratings with agent, date, and optional comment — never full conversations.
func ListNegativeFeedback(w http.ResponseWriter, r *http.Request) {
	if db.Pool == nil {
		httpx.WriteInternalError(w, "handlers/catalog_gaps", nil)
		return
	}
	ctx := r.Context()
	days, limit := parseWindowParams(r)

	rows, err := db.Pool.Query(ctx, `
		SELECT
			f.id,
			COALESCE(r.agent_id, cs.agent_id) AS agent_id,
			COALESCE(a.name, '') AS agent_name,
			f.rating,
			COALESCE(f.comment, '') AS comment,
			f.created_at
		FROM gratia.feedback f
		LEFT JOIN gratia.agent_runs r ON r.id = f.run_id
		LEFT JOIN gratia.chat_messages cm ON cm.id = f.message_id
		LEFT JOIN gratia.chat_sessions cs ON cs.id = cm.session_id
		LEFT JOIN gratia.agents a ON a.id = COALESCE(r.agent_id, cs.agent_id)
		WHERE f.rating = -1
		  AND f.created_at >= now() - ($1::int * interval '1 day')
		ORDER BY f.created_at DESC
		LIMIT $2
	`, days, limit)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/catalog_gaps", err)
		return
	}
	defer rows.Close()

	items := make([]negativeFeedbackItem, 0)
	for rows.Next() {
		var id uuid.UUID
		var agentID uuid.NullUUID
		var agentName, comment string
		var rating int32
		var createdAt time.Time
		if err := rows.Scan(&id, &agentID, &agentName, &rating, &comment, &createdAt); err != nil {
			httpx.WriteInternalError(w, "handlers/catalog_gaps", err)
			return
		}
		item := negativeFeedbackItem{
			ID:        id.String(),
			AgentName: agentName,
			Rating:    rating,
			Comment:   comment,
			CreatedAt: createdAt,
		}
		if agentID.Valid {
			item.AgentID = agentID.UUID.String()
			if item.AgentName == "" {
				item.AgentName = item.AgentID
			}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		httpx.WriteInternalError(w, "handlers/catalog_gaps", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"days":  days,
	})
}
