package configbundle

import (
	"context"
	"fmt"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5"
	"gopkg.in/yaml.v3"
)

// ChangeAction is create | update | skip.
type ChangeAction string

const (
	ActionCreate ChangeAction = "create"
	ActionUpdate ChangeAction = "update"
	ActionSkip   ChangeAction = "skip"
)

// Change is one planned resource mutation.
type Change struct {
	Action       ChangeAction `json:"action"`
	ResourceType string       `json:"resource_type"`
	ResourceID   string       `json:"resource_id"`
	Reason       string       `json:"reason,omitempty"`
}

// ImportPlan is the dry-run result.
type ImportPlan struct {
	Create          []Change        `json:"create"`
	Update          []Change        `json:"update"`
	Skip            []Change        `json:"skip"`
	Warnings        []string        `json:"warnings,omitempty"`
	DetectedValues  []DetectedValue `json:"detected_values,omitempty"`
	SecretsMode     SecretsMode     `json:"secrets_mode"`
	ReplacementHits int             `json:"replacement_hits,omitempty"`
}

func (p *ImportPlan) add(c Change) {
	switch c.Action {
	case ActionCreate:
		p.Create = append(p.Create, c)
	case ActionUpdate:
		p.Update = append(p.Update, c)
	default:
		p.Skip = append(p.Skip, c)
	}
}

// BuildPlan compares desired inventory against the live database.
func BuildPlan(ctx context.Context, q *db.Queries, inv Inventory, mode SecretsMode) (*ImportPlan, error) {
	if q == nil {
		return nil, fmt.Errorf("configbundle: nil queries")
	}
	plan := &ImportPlan{
		SecretsMode:    mode,
		DetectedValues: DetectRemapCandidates(inv),
	}
	if inv.AppSettings != nil {
		_, err := q.GetAppSettings(ctx)
		if err == pgx.ErrNoRows {
			plan.add(Change{Action: ActionCreate, ResourceType: string(TypeAppSettings), ResourceID: "singleton", Reason: "missing"})
		} else if err != nil {
			return nil, err
		} else {
			plan.add(Change{Action: ActionUpdate, ResourceType: string(TypeAppSettings), ResourceID: "singleton", Reason: "present"})
		}
	}
	if len(inv.LLMs) > 0 {
		poolWarnings, perr := validatePoolBundleDefs(ctx, q, inv.LLMs)
		if perr != nil {
			return nil, perr
		}
		plan.Warnings = append(plan.Warnings, poolWarnings...)
	}
	for _, l := range inv.LLMs {
		_, err := q.GetLLMByName(ctx, l.Name)
		plan.add(existChange(string(TypeLLMs), l.Name, err))
	}
	for _, g := range inv.ToolGroups {
		_, err := q.GetToolGroupBySlug(ctx, g.Slug)
		plan.add(existChange(string(TypeToolGroups), g.Slug, err))
	}
	for _, t := range inv.Tools {
		_, err := q.GetToolByName(ctx, t.Name)
		plan.add(existChange(string(TypeTools), t.Name, err))
	}
	for _, m := range inv.MCPServers {
		_, err := q.GetMCPServerByName(ctx, m.Name)
		plan.add(existChange(string(TypeMCPServers), m.Name, err))
	}
	for _, s := range inv.Sandboxes {
		_, err := q.GetSandboxByName(ctx, s.Name)
		plan.add(existChange(string(TypeSandboxes), s.Name, err))
	}
	for _, k := range inv.Knowledge {
		rid := k.Slug
		if rid == "" {
			rid = k.Name
		}
		if k.Slug != "" {
			_, err := q.GetKnowledgeBySlug(ctx, k.Slug)
			plan.add(existChange(string(TypeKnowledge), rid, err))
			continue
		}
		n, _, err := countKnowledgeByName(ctx, q, k.Name)
		if err != nil {
			return nil, err
		}
		switch {
		case n == 0:
			plan.add(Change{Action: ActionCreate, ResourceType: string(TypeKnowledge), ResourceID: rid, Reason: "new"})
		case n == 1:
			plan.add(Change{Action: ActionUpdate, ResourceType: string(TypeKnowledge), ResourceID: rid, Reason: "name match"})
		default:
			plan.add(Change{Action: ActionUpdate, ResourceType: string(TypeKnowledge), ResourceID: rid, Reason: "ambiguous name — first match"})
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("knowledge %q matches %d rows; prefer slug in bundle", k.Name, n))
		}
	}
	for _, d := range inv.Datasources {
		rid := d.Slug
		if rid == "" {
			rid = d.Name
		}
		if d.Slug != "" {
			_, err := q.GetDatasourceBySlug(ctx, d.Slug)
			plan.add(existChange(string(TypeDatasources), rid, err))
			continue
		}
		n, _, err := countDatasourcesByName(ctx, q, d.Name)
		if err != nil {
			return nil, err
		}
		switch {
		case n == 0:
			plan.add(Change{Action: ActionCreate, ResourceType: string(TypeDatasources), ResourceID: rid, Reason: "new"})
		default:
			plan.add(Change{Action: ActionUpdate, ResourceType: string(TypeDatasources), ResourceID: rid, Reason: "name match"})
			if n > 1 {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("datasource %q matches %d rows; prefer slug in bundle", d.Name, n))
			}
		}
	}
	for _, a := range inv.Agents {
		_, err := q.GetAgentByIndicator(ctx, a.Indicator)
		plan.add(existChange(string(TypeAgents), a.Indicator, err))
		if len(a.Knowledge) == 0 {
			// ok
		}
	}
	for _, r := range inv.DataRetrievers {
		found := false
		rows, err := q.ListDataRetrievers(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.Name == r.Name {
				found = true
				break
			}
		}
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("data_retriever %q: matched by name (no unique constraint)", r.Name))
		if found {
			plan.add(Change{Action: ActionUpdate, ResourceType: string(TypeDataRetrievers), ResourceID: r.Name, Reason: "name match"})
		} else {
			plan.add(Change{Action: ActionCreate, ResourceType: string(TypeDataRetrievers), ResourceID: r.Name, Reason: "new"})
		}
	}
	if len(inv.DataProducts) > 0 {
		existing, err := q.ListAllDataProducts(ctx)
		if err != nil {
			return nil, err
		}
		byName := map[string]bool{}
		for _, row := range existing {
			byName[row.Name] = true
		}
		for _, dp := range inv.DataProducts {
			if byName[dp.Name] {
				plan.add(Change{Action: ActionUpdate, ResourceType: string(TypeDataProducts), ResourceID: dp.Name, Reason: "exists"})
			} else {
				plan.add(Change{Action: ActionCreate, ResourceType: string(TypeDataProducts), ResourceID: dp.Name, Reason: "new"})
			}
		}
	}
	if len(inv.Glossary) > 0 {
		existing, err := q.ListGlossaryFiltered(ctx, db.ListGlossaryFilteredParams{})
		if err != nil {
			return nil, err
		}
		byTerm := map[string]bool{}
		for _, row := range existing {
			byTerm[row.Term] = true
		}
		for _, g := range inv.Glossary {
			if byTerm[g.Term] {
				plan.add(Change{Action: ActionUpdate, ResourceType: string(TypeGlossary), ResourceID: g.Term, Reason: "exists"})
			} else {
				plan.add(Change{Action: ActionCreate, ResourceType: string(TypeGlossary), ResourceID: g.Term, Reason: "new"})
			}
		}
	}
	if len(inv.OAuthClients) > 0 && db.Pool != nil {
		for _, c := range inv.OAuthClients {
			var dummy string
			err := db.Pool.QueryRow(ctx, "SELECT client_id FROM gratia.oauth_clients WHERE client_id = $1", c.ClientID).Scan(&dummy)
			plan.add(existChange(string(TypeOAuthClients), c.ClientID, err))
		}
	}
	return plan, nil
}

func existChange(rtype, id string, err error) Change {
	if err == pgx.ErrNoRows {
		return Change{Action: ActionCreate, ResourceType: rtype, ResourceID: id, Reason: "new"}
	}
	if err != nil {
		return Change{Action: ActionSkip, ResourceType: rtype, ResourceID: id, Reason: err.Error()}
	}
	return Change{Action: ActionUpdate, ResourceType: rtype, ResourceID: id, Reason: "exists"}
}

func countKnowledgeByName(ctx context.Context, q *db.Queries, name string) (int, string, error) {
	n := 0
	offset := int32(0)
	for {
		rows, err := q.ListKnowledge(ctx, db.ListKnowledgeParams{Limit: 500, Offset: offset})
		if err != nil {
			return 0, "", err
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			if r.Name == name {
				n++
			}
		}
		if int32(len(rows)) < 500 {
			break
		}
		offset += 500
	}
	return n, "", nil
}

func countDatasourcesByName(ctx context.Context, q *db.Queries, name string) (int, string, error) {
	rows, err := q.ListDatasources(ctx)
	if err != nil {
		return 0, "", err
	}
	n := 0
	for _, r := range rows {
		if r.Name == name {
			n++
		}
	}
	return n, "", nil
}

// Fingerprint returns a stable YAML digest of a def (for skip-if-equal later).
func Fingerprint(v any) (string, error) {
	b, err := yaml.Marshal(v)
	if err != nil {
		return "", err
	}
	return SHA256Hex(b), nil
}
