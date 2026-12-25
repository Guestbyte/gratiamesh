package dataproducts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrGlossaryNotFound = errors.New("glossary term not found")
	ErrGlossaryInvalid  = errors.New("invalid glossary input")
	ErrGlossaryConflict = errors.New("glossary conflict")
)

// GlossaryStore is the narrow persistence slice satisfied by *db.Queries.
type GlossaryStore interface {
	ListGlossaryFiltered(ctx context.Context, arg db.ListGlossaryFilteredParams) ([]db.GratiaGlossary, error)
	GetGlossaryByID(ctx context.Context, id uuid.UUID) (db.GratiaGlossary, error)
	InsertGlossaryTerm(ctx context.Context, arg db.InsertGlossaryTermParams) (db.GratiaGlossary, error)
	UpdateGlossaryTerm(ctx context.Context, arg db.UpdateGlossaryTermParams) (db.GratiaGlossary, error)
	DeleteGlossaryTerm(ctx context.Context, id uuid.UUID) (int64, error)
	ListAgentsByGlossary(ctx context.Context, id uuid.UUID) ([]db.ListAgentsByGlossaryRow, error)
	GetDataProductByID(ctx context.Context, id uuid.UUID) (db.GratiaDataProduct, error)
	CountProductionGlossaryByDataProduct(ctx context.Context, dataProductID uuid.NullUUID) (int64, error)
}

type GlossaryListFilter struct {
	Status      string // "", "all", or one of draft|in_review|production|deprecated
	KnowledgeID string // optional UUID
}

type GlossaryCreateInput struct {
	Term          string
	Definition    string
	Synonyms      []string
	Context       *string
	OwnerFunction *string
	KnowledgeID   *string
	DataProductID *string
	Status        string // defaults to "draft"
}

type GlossaryPatchInput struct {
	Term          *string
	Definition    *string
	Synonyms      *[]string
	Context       *string
	OwnerFunction *string
	KnowledgeID   *string
	DataProductID *string
	Status        *string
}

func ValidGlossaryStatus(s string) bool {
	switch s {
	case "draft", "in_review", "production", "deprecated":
		return true
	default:
		return false
	}
}

func cleanSynonyms(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, s := range in {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, t)
	}
	return out
}

func parseOptUUID(raw *string, field string) (uuid.NullUUID, bool, error) {
	if raw == nil {
		return uuid.NullUUID{}, false, nil
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return uuid.NullUUID{}, true, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.NullUUID{}, false, fmt.Errorf("%w: invalid %s", ErrGlossaryInvalid, field)
	}
	return uuid.NullUUID{UUID: id, Valid: true}, false, nil
}

func mapPgGlossaryErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrGlossaryNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return fmt.Errorf("%w: glossary term already exists", ErrGlossaryConflict)
		case "23503":
			return fmt.Errorf("%w: referenced knowledge_id or data_product_id does not exist", ErrGlossaryInvalid)
		}
	}
	return err
}

func ListGlossary(ctx context.Context, store GlossaryStore, f GlossaryListFilter) ([]db.GratiaGlossary, error) {
	params := db.ListGlossaryFilteredParams{}
	st := strings.TrimSpace(f.Status)
	switch st {
	case "":
		// Preserve default production-only behavior for agent binding pickers.
		params.Status = pgtype.Text{String: "production", Valid: true}
	case "all":
		// No status filter.
	default:
		if !ValidGlossaryStatus(st) {
			return nil, fmt.Errorf("%w: invalid status %q", ErrGlossaryInvalid, st)
		}
		params.Status = pgtype.Text{String: st, Valid: true}
	}
	if kid := strings.TrimSpace(f.KnowledgeID); kid != "" {
		id, err := uuid.Parse(kid)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid knowledge_id", ErrGlossaryInvalid)
		}
		params.KnowledgeID = uuid.NullUUID{UUID: id, Valid: true}
	}
	return store.ListGlossaryFiltered(ctx, params)
}

func GetGlossary(ctx context.Context, store GlossaryStore, id uuid.UUID) (db.GratiaGlossary, error) {
	row, err := store.GetGlossaryByID(ctx, id)
	if err != nil {
		return db.GratiaGlossary{}, mapPgGlossaryErr(err)
	}
	return row, nil
}

func CreateGlossary(ctx context.Context, store GlossaryStore, in GlossaryCreateInput, approverID uuid.NullUUID) (db.GratiaGlossary, error) {
	term := strings.TrimSpace(in.Term)
	if term == "" || utf8.RuneCountInString(term) > 200 {
		return db.GratiaGlossary{}, fmt.Errorf("%w: term is required (max 200 chars)", ErrGlossaryInvalid)
	}
	def := strings.TrimSpace(in.Definition)
	if def == "" {
		return db.GratiaGlossary{}, fmt.Errorf("%w: definition is required", ErrGlossaryInvalid)
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "draft"
	}
	if !ValidGlossaryStatus(status) {
		return db.GratiaGlossary{}, fmt.Errorf("%w: invalid status %q", ErrGlossaryInvalid, status)
	}
	kid, _, err := parseOptUUID(in.KnowledgeID, "knowledge_id")
	if err != nil {
		return db.GratiaGlossary{}, err
	}
	dpid, _, err := parseOptUUID(in.DataProductID, "data_product_id")
	if err != nil {
		return db.GratiaGlossary{}, err
	}
	params := db.InsertGlossaryTermParams{
		Term:          term,
		Definition:    def,
		Synonyms:      cleanSynonyms(in.Synonyms),
		KnowledgeID:   kid,
		DataProductID: dpid,
		Status:        status,
	}
	if in.Context != nil && strings.TrimSpace(*in.Context) != "" {
		params.Context = pgtype.Text{String: strings.TrimSpace(*in.Context), Valid: true}
	}
	if in.OwnerFunction != nil && strings.TrimSpace(*in.OwnerFunction) != "" {
		params.OwnerFunction = pgtype.Text{String: strings.TrimSpace(*in.OwnerFunction), Valid: true}
	}
	if status == "production" {
		params.ApprovedBy = approverID
		params.ApprovedAt = pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	}
	row, err := store.InsertGlossaryTerm(ctx, params)
	if err != nil {
		return db.GratiaGlossary{}, mapPgGlossaryErr(err)
	}
	return row, nil
}

// checkMetricGlossaryGuard prevents leaving a production metric data product without
// any production glossary term (mirrors CertifyGate's production metric requirement).
func checkMetricGlossaryGuard(ctx context.Context, store GlossaryStore, existing db.GratiaGlossary, action string) error {
	if existing.Status != "production" || !existing.DataProductID.Valid {
		return nil
	}
	dp, err := store.GetDataProductByID(ctx, existing.DataProductID.UUID)
	if err != nil {
		return nil
	}
	if dp.Kind != "metric" || (dp.Status != "production" && dp.Status != "published") {
		return nil
	}
	cnt, err := store.CountProductionGlossaryByDataProduct(ctx, existing.DataProductID)
	if err != nil {
		return err
	}
	if cnt <= 1 {
		return fmt.Errorf("%w: cannot %s: last production glossary term linked to production metric data product %q", ErrGlossaryConflict, action, dp.Name)
	}
	return nil
}

func UpdateGlossary(ctx context.Context, store GlossaryStore, id uuid.UUID, patch GlossaryPatchInput, approverID uuid.NullUUID) (db.GratiaGlossary, error) {
	existing, err := store.GetGlossaryByID(ctx, id)
	if err != nil {
		return db.GratiaGlossary{}, mapPgGlossaryErr(err)
	}
	params := db.UpdateGlossaryTermParams{ID: id}
	if patch.Term != nil {
		t := strings.TrimSpace(*patch.Term)
		if t == "" || utf8.RuneCountInString(t) > 200 {
			return db.GratiaGlossary{}, fmt.Errorf("%w: term must be 1..200 chars", ErrGlossaryInvalid)
		}
		params.Term = pgtype.Text{String: t, Valid: true}
	}
	if patch.Definition != nil {
		d := strings.TrimSpace(*patch.Definition)
		if d == "" {
			return db.GratiaGlossary{}, fmt.Errorf("%w: definition cannot be empty", ErrGlossaryInvalid)
		}
		params.Definition = pgtype.Text{String: d, Valid: true}
	}
	if patch.Synonyms != nil {
		params.Synonyms = cleanSynonyms(*patch.Synonyms)
	}
	if patch.Context != nil {
		s := strings.TrimSpace(*patch.Context)
		if s == "" {
			params.ClearContext = true
		} else {
			params.Context = pgtype.Text{String: s, Valid: true}
		}
	}
	if patch.OwnerFunction != nil {
		s := strings.TrimSpace(*patch.OwnerFunction)
		if s == "" {
			params.ClearOwnerFunction = true
		} else {
			params.OwnerFunction = pgtype.Text{String: s, Valid: true}
		}
	}
	kid, clearK, err := parseOptUUID(patch.KnowledgeID, "knowledge_id")
	if err != nil {
		return db.GratiaGlossary{}, err
	}
	params.ClearKnowledge = clearK
	params.KnowledgeID = kid

	dpid, clearDP, err := parseOptUUID(patch.DataProductID, "data_product_id")
	if err != nil {
		return db.GratiaGlossary{}, err
	}
	params.ClearDataProduct = clearDP
	params.DataProductID = dpid

	leavingProd := false
	if patch.Status != nil {
		st := strings.TrimSpace(*patch.Status)
		if !ValidGlossaryStatus(st) {
			return db.GratiaGlossary{}, fmt.Errorf("%w: invalid status %q", ErrGlossaryInvalid, st)
		}
		params.Status = pgtype.Text{String: st, Valid: true}
		if existing.Status == "production" && st != "production" {
			leavingProd = true
		}
		if st == "production" && existing.Status != "production" {
			params.ApprovedBy = approverID
			params.ApprovedAt = pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
		}
	}
	changingDP := existing.DataProductID.Valid && (clearDP || (dpid.Valid && dpid.UUID != existing.DataProductID.UUID))
	if leavingProd || changingDP {
		if err := checkMetricGlossaryGuard(ctx, store, existing, "update"); err != nil {
			return db.GratiaGlossary{}, err
		}
	}
	row, err := store.UpdateGlossaryTerm(ctx, params)
	if err != nil {
		return db.GratiaGlossary{}, mapPgGlossaryErr(err)
	}
	return row, nil
}

func DeleteGlossary(ctx context.Context, store GlossaryStore, id uuid.UUID) (db.GratiaGlossary, error) {
	existing, err := store.GetGlossaryByID(ctx, id)
	if err != nil {
		return db.GratiaGlossary{}, mapPgGlossaryErr(err)
	}
	agents, err := store.ListAgentsByGlossary(ctx, id)
	if err != nil {
		return db.GratiaGlossary{}, err
	}
	if len(agents) > 0 {
		names := make([]string, 0, len(agents))
		for _, a := range agents {
			names = append(names, a.Name)
		}
		return db.GratiaGlossary{}, fmt.Errorf("%w: bound to %d agent(s): %s", ErrGlossaryConflict, len(agents), strings.Join(names, ", "))
	}
	if err := checkMetricGlossaryGuard(ctx, store, existing, "delete"); err != nil {
		return db.GratiaGlossary{}, err
	}
	n, err := store.DeleteGlossaryTerm(ctx, id)
	if err != nil {
		return db.GratiaGlossary{}, mapPgGlossaryErr(err)
	}
	if n == 0 {
		return db.GratiaGlossary{}, ErrGlossaryNotFound
	}
	return existing, nil
}

func GlossaryToMap(row db.GratiaGlossary) map[string]any {
	syns := row.Synonyms
	if syns == nil {
		syns = []string{}
	}
	out := map[string]any{
		"id":         row.ID.String(),
		"term":       row.Term,
		"definition": row.Definition,
		"synonyms":   syns,
		"status":     row.Status,
	}
	if row.Context.Valid {
		out["context"] = row.Context.String
	}
	if row.OwnerFunction.Valid {
		out["owner_function"] = row.OwnerFunction.String
	}
	if row.KnowledgeID.Valid {
		out["knowledge_id"] = row.KnowledgeID.UUID.String()
	}
	if row.DataProductID.Valid {
		out["data_product_id"] = row.DataProductID.UUID.String()
	}
	if row.ApprovedBy.Valid {
		out["approved_by"] = row.ApprovedBy.UUID.String()
	}
	if row.ApprovedAt.Valid {
		out["approved_at"] = row.ApprovedAt.Time.UTC().Format(time.RFC3339)
	}
	if row.CreatedAt.Valid {
		out["created_at"] = row.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if row.UpdatedAt.Valid {
		out["updated_at"] = row.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	return out
}
