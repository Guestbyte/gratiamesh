package vaultsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/secretskek"
	"gratia/internal/vaultwse3"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	MaxPlaintext     = 64 * 1024
	MaxHTTPCredBytes = 8 * 1024
)

var (
	ErrNotFound      = errors.New("vault: secret not found")
	ErrForbidden     = errors.New("vault: forbidden")
	ErrKEKMissing    = errors.New("vault: master key not configured")
	ErrBindingsExist = errors.New("vault: secret still has bindings")
	ErrDisabled      = errors.New("vault: secret disabled")
	ErrValidation    = errors.New("vault: validation")
	nameRE           = regexp.MustCompile(`^[a-z0-9][a-z0-9/_-]{0,127}$`)
)

// Service is the Vault domain API.
type Service struct {
	Pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service { return &Service{Pool: pool} }

func (s *Service) q() *db.Queries { return db.New(s.Pool) }

func validateName(name string) error {
	name = strings.TrimSpace(name)
	if !nameRE.MatchString(name) {
		return fmt.Errorf("%w: invalid name", ErrValidation)
	}
	return nil
}

func validateType(t string) error {
	switch t {
	case TypeBearer, TypeAPIKeyHeader, TypeBasicPassword, TypeOpaque:
		return nil
	default:
		return fmt.Errorf("%w: invalid credential_type", ErrValidation)
	}
}

func validateValue(credType string, v []byte) error {
	if len(v) == 0 {
		return fmt.Errorf("%w: value required", ErrValidation)
	}
	if len(v) > MaxPlaintext {
		return fmt.Errorf("%w: value exceeds 64 KiB", ErrValidation)
	}
	if credType != TypeOpaque && len(v) > MaxHTTPCredBytes {
		return fmt.Errorf("%w: HTTP credential exceeds 8 KiB", ErrValidation)
	}
	if !utf8.Valid(v) && credType != TypeOpaque {
		// opaque may be binary; HTTP credentials should be UTF-8 tokens.
		return fmt.Errorf("%w: value must be valid UTF-8", ErrValidation)
	}
	return nil
}

func requireKEK() error {
	if !secretskek.CurrentStatus().Active {
		return ErrKEKMissing
	}
	return nil
}

// Create stores a new secret + first active version in one transaction with audit.
func (s *Service) Create(ctx context.Context, in CreateInput) (SecretMeta, error) {
	if err := requireKEK(); err != nil {
		return SecretMeta{}, err
	}
	if err := validateName(in.Name); err != nil {
		return SecretMeta{}, err
	}
	if err := validateType(in.CredentialType); err != nil {
		return SecretMeta{}, err
	}
	if err := validateValue(in.CredentialType, in.Value); err != nil {
		return SecretMeta{}, err
	}
	if in.AuthConfig == nil {
		in.AuthConfig = []byte("{}")
	}
	display := strings.TrimSpace(in.DisplayName)
	if display == "" {
		display = in.Name
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return SecretMeta{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q().WithTx(tx)

	row, err := q.CreateVaultSecret(ctx, db.CreateVaultSecretParams{
		Name: in.Name, DisplayName: display, CredentialType: in.CredentialType,
		AuthConfig: in.AuthConfig, Storage: "postgres",
		CreatedBy: uuid.NullUUID{UUID: in.ActorID, Valid: in.ActorID != uuid.Nil},
	})
	if err != nil {
		return SecretMeta{}, fmt.Errorf("create secret: %w", err)
	}
	ct, nonce, wrapped, keyID, err := vaultwse3.Seal(ctx, row.ID, 1, in.CredentialType, in.Value)
	if err != nil {
		return SecretMeta{}, err
	}
	ver, err := q.CreateVaultSecretVersion(ctx, db.CreateVaultSecretVersionParams{
		SecretID: row.ID, ValueVersion: 1, Ciphertext: ct, Nonce: nonce,
		WrappedDek: wrapped, WrappedByKeyID: keyID, Active: true,
		CreatedBy: uuid.NullUUID{UUID: in.ActorID, Valid: in.ActorID != uuid.Nil},
	})
	if err != nil {
		return SecretMeta{}, fmt.Errorf("create version: %w", err)
	}
	if err := recordAuditTx(ctx, q, audit.Event{
		Action: "vault.secret.create", ResourceType: "vault_secret",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "created vault secret",
		Detail:  map[string]any{"credential_type": row.CredentialType, "version": ver.ValueVersion},
	}); err != nil {
		return SecretMeta{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return SecretMeta{}, err
	}
	metrics.IncVaultOp("create", "ok")
	return metaFrom(row, 1, 0), nil
}

// Rotate replaces the active value version atomically.
func (s *Service) Rotate(ctx context.Context, in RotateInput) (SecretMeta, error) {
	if err := requireKEK(); err != nil {
		return SecretMeta{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return SecretMeta{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q().WithTx(tx)
	row, err := q.GetVaultSecretByID(ctx, in.SecretID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SecretMeta{}, ErrNotFound
		}
		return SecretMeta{}, err
	}
	if err := validateValue(row.CredentialType, in.Value); err != nil {
		return SecretMeta{}, err
	}
	maxV, err := q.MaxVaultSecretVersion(ctx, row.ID)
	if err != nil {
		return SecretMeta{}, err
	}
	next := int(maxV) + 1
	ct, nonce, wrapped, keyID, err := vaultwse3.Seal(ctx, row.ID, next, row.CredentialType, in.Value)
	if err != nil {
		return SecretMeta{}, err
	}
	if err := q.DeactivateVaultSecretVersions(ctx, row.ID); err != nil {
		return SecretMeta{}, err
	}
	if _, err := q.CreateVaultSecretVersion(ctx, db.CreateVaultSecretVersionParams{
		SecretID: row.ID, ValueVersion: int32(next), Ciphertext: ct, Nonce: nonce,
		WrappedDek: wrapped, WrappedByKeyID: keyID, Active: true,
		CreatedBy: uuid.NullUUID{UUID: in.ActorID, Valid: in.ActorID != uuid.Nil},
	}); err != nil {
		return SecretMeta{}, err
	}
	_ = q.DeleteInactiveVaultSecretVersions(ctx, row.ID)
	if err := recordAuditTx(ctx, q, audit.Event{
		Action: "vault.secret.rotate", ResourceType: "vault_secret",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "rotated vault secret value",
		Detail:  map[string]any{"version": next},
	}); err != nil {
		return SecretMeta{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return SecretMeta{}, err
	}
	metrics.IncVaultOp("rotate", "ok")
	n, _ := s.q().CountVaultSecretBindings(ctx, row.ID)
	return metaFrom(row, next, n), nil
}

// SetStatus enables/disables a secret (emergency cutoff).
func (s *Service) SetStatus(ctx context.Context, secretID, actor uuid.UUID, status string) (SecretMeta, error) {
	if status != StatusActive && status != StatusDisabled {
		return SecretMeta{}, fmt.Errorf("%w: status", ErrValidation)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return SecretMeta{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q().WithTx(tx)
	params := db.SetVaultSecretStatusParams{ID: secretID, Status: status}
	if status == StatusDisabled {
		params.DisabledBy = uuid.NullUUID{UUID: actor, Valid: actor != uuid.Nil}
	}
	row, err := q.SetVaultSecretStatus(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SecretMeta{}, ErrNotFound
		}
		return SecretMeta{}, err
	}
	action := "vault.secret.enable"
	if status == StatusDisabled {
		action = "vault.secret.disable"
	}
	if err := recordAuditTx(ctx, q, audit.Event{
		Action: action, ResourceType: "vault_secret",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: status + " vault secret",
	}); err != nil {
		return SecretMeta{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return SecretMeta{}, err
	}
	metrics.IncVaultOp(status, "ok")
	ver := 0
	if v, err := s.q().GetActiveVaultSecretVersion(ctx, row.ID); err == nil {
		ver = int(v.ValueVersion)
	}
	n, _ := s.q().CountVaultSecretBindings(ctx, row.ID)
	return metaFrom(row, ver, n), nil
}

// Delete removes a disabled unbound secret.
func (s *Service) Delete(ctx context.Context, secretID, actor uuid.UUID) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q().WithTx(tx)
	row, err := q.GetVaultSecretByID(ctx, secretID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if row.Status != StatusDisabled {
		return fmt.Errorf("%w: disable secret before delete", ErrValidation)
	}
	n, err := q.CountVaultSecretBindings(ctx, secretID)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrBindingsExist
	}
	name := row.Name
	if err := q.DeleteVaultSecret(ctx, secretID); err != nil {
		return err
	}
	if err := recordAuditTx(ctx, q, audit.Event{
		Action: "vault.secret.delete", ResourceType: "vault_secret",
		ResourceID: secretID.String(), ResourceName: name,
		Summary: "deleted vault secret",
		Detail:  map[string]any{"actor": actor.String()},
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	metrics.IncVaultOp("delete", "ok")
	return nil
}

// Bind creates a consumer binding.
func (s *Service) Bind(ctx context.Context, in BindInput) (db.GratiaVaultSecretBinding, error) {
	if strings.TrimSpace(in.Purpose) == "" {
		return db.GratiaVaultSecretBinding{}, fmt.Errorf("%w: purpose required", ErrValidation)
	}
	if in.Purpose == PurposeHTTPOutbound {
		if err := ValidateDestination(in.Destination); err != nil {
			return db.GratiaVaultSecretBinding{}, err
		}
	}
	alias := strings.TrimSpace(in.Alias)
	if in.Purpose == PurposeHTTPOutbound && alias == "" {
		return db.GratiaVaultSecretBinding{}, fmt.Errorf("%w: alias required for http_outbound", ErrValidation)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return db.GratiaVaultSecretBinding{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q().WithTx(tx)
	sec, err := q.GetVaultSecretByID(ctx, in.SecretID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaVaultSecretBinding{}, ErrNotFound
		}
		return db.GratiaVaultSecretBinding{}, err
	}
	if sec.Status != StatusActive {
		return db.GratiaVaultSecretBinding{}, ErrDisabled
	}
	row, err := q.CreateVaultSecretBinding(ctx, db.CreateVaultSecretBindingParams{
		SecretID: in.SecretID, ConsumerKind: in.ConsumerKind, ConsumerID: in.ConsumerID,
		Alias: alias, Purpose: in.Purpose, Destination: in.Destination.Marshal(),
		CreatedBy: uuid.NullUUID{UUID: in.ActorID, Valid: in.ActorID != uuid.Nil},
	})
	if err != nil {
		return db.GratiaVaultSecretBinding{}, err
	}
	if err := recordAuditTx(ctx, q, audit.Event{
		Action: "vault.binding.create", ResourceType: "vault_secret_binding",
		ResourceID: row.ID.String(), ResourceName: sec.Name,
		Summary: "bound vault secret",
		Detail: map[string]any{
			"secret_id": sec.ID.String(), "consumer_kind": in.ConsumerKind,
			"consumer_id": in.ConsumerID.String(), "purpose": in.Purpose, "alias": alias,
		},
	}); err != nil {
		return db.GratiaVaultSecretBinding{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return db.GratiaVaultSecretBinding{}, err
	}
	metrics.IncVaultOp("bind", "ok")
	return row, nil
}

// Unbind removes a binding.
func (s *Service) Unbind(ctx context.Context, bindingID, actor uuid.UUID) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q().WithTx(tx)
	b, err := q.GetVaultSecretBindingByID(ctx, bindingID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if err := q.DeleteVaultSecretBinding(ctx, bindingID); err != nil {
		return err
	}
	if err := recordAuditTx(ctx, q, audit.Event{
		Action: "vault.binding.delete", ResourceType: "vault_secret_binding",
		ResourceID: bindingID.String(),
		Summary:    "unbound vault secret",
		Detail: map[string]any{
			"secret_id": b.SecretID.String(), "consumer_kind": b.ConsumerKind,
			"consumer_id": b.ConsumerID.String(), "actor": actor.String(),
		},
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	metrics.IncVaultOp("unbind", "ok")
	return nil
}

// Grant adds a use/manage grant.
func (s *Service) Grant(ctx context.Context, in GrantInput) (db.GratiaVaultSecretGrant, error) {
	if in.GranteeKind != "user" && in.GranteeKind != "group" {
		return db.GratiaVaultSecretGrant{}, fmt.Errorf("%w: grantee_kind", ErrValidation)
	}
	if in.Level != "use" && in.Level != "manage" {
		return db.GratiaVaultSecretGrant{}, fmt.Errorf("%w: grant_level", ErrValidation)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return db.GratiaVaultSecretGrant{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q().WithTx(tx)
	sec, err := q.GetVaultSecretByID(ctx, in.SecretID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaVaultSecretGrant{}, ErrNotFound
		}
		return db.GratiaVaultSecretGrant{}, err
	}
	row, err := q.CreateVaultSecretGrant(ctx, db.CreateVaultSecretGrantParams{
		SecretID: in.SecretID, GranteeKind: in.GranteeKind, GranteeID: in.GranteeID,
		GrantLevel: in.Level, CreatedBy: uuid.NullUUID{UUID: in.ActorID, Valid: in.ActorID != uuid.Nil},
	})
	if err != nil {
		return db.GratiaVaultSecretGrant{}, err
	}
	if err := recordAuditTx(ctx, q, audit.Event{
		Action: "vault.grant.create", ResourceType: "vault_secret_grant",
		ResourceID: row.ID.String(), ResourceName: sec.Name,
		Summary: "granted vault secret use",
		Detail:  map[string]any{"grantee_kind": in.GranteeKind, "grantee_id": in.GranteeID.String(), "level": in.Level},
	}); err != nil {
		return db.GratiaVaultSecretGrant{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return db.GratiaVaultSecretGrant{}, err
	}
	metrics.IncVaultOp("grant", "ok")
	return row, nil
}

// ResolveActive opens the active value for an active secret. Fail closed.
func (s *Service) ResolveActive(ctx context.Context, secretID uuid.UUID) ([]byte, db.GratiaVaultSecret, error) {
	q := s.q()
	sec, err := q.GetVaultSecretByID(ctx, secretID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			metrics.IncVaultOp("resolve", "not_found")
			return nil, db.GratiaVaultSecret{}, ErrNotFound
		}
		return nil, db.GratiaVaultSecret{}, err
	}
	if sec.Status != StatusActive {
		metrics.IncVaultOp("resolve", "disabled")
		return nil, sec, ErrDisabled
	}
	ver, err := q.GetActiveVaultSecretVersion(ctx, secretID)
	if err != nil {
		metrics.IncVaultOp("resolve", "error")
		return nil, sec, fmt.Errorf("vault: no active version: %w", err)
	}
	plain, err := vaultwse3.Open(ctx, sec.ID, int(ver.ValueVersion), sec.CredentialType, ver.Ciphertext, ver.Nonce, ver.WrappedDek, ver.WrappedByKeyID)
	if err != nil {
		metrics.IncVaultOp("resolve", "error")
		return nil, sec, err
	}
	_ = q.TouchVaultSecretUsed(ctx, secretID)
	metrics.IncVaultOp("resolve", "ok")
	return plain, sec, nil
}

// List returns secrets visible to the actor.
func (s *Service) List(ctx context.Context, actor uuid.UUID, manageAll bool) ([]SecretMeta, error) {
	rows, err := s.q().ListVaultSecretsVisible(ctx, db.ListVaultSecretsVisibleParams{
		ManageAll: manageAll,
		ActorID:   uuid.NullUUID{UUID: actor, Valid: actor != uuid.Nil},
	})
	if err != nil {
		return nil, err
	}
	out := make([]SecretMeta, 0, len(rows))
	for _, r := range rows {
		ver := 0
		if v, err := s.q().GetActiveVaultSecretVersion(ctx, r.ID); err == nil {
			ver = int(v.ValueVersion)
		}
		n, _ := s.q().CountVaultSecretBindings(ctx, r.ID)
		out = append(out, metaFrom(r, ver, n))
	}
	return out, nil
}

// Get returns one secret metadata.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (SecretMeta, error) {
	row, err := s.q().GetVaultSecretByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SecretMeta{}, ErrNotFound
		}
		return SecretMeta{}, err
	}
	ver := 0
	if v, err := s.q().GetActiveVaultSecretVersion(ctx, row.ID); err == nil {
		ver = int(v.ValueVersion)
	}
	n, _ := s.q().CountVaultSecretBindings(ctx, row.ID)
	return metaFrom(row, ver, n), nil
}

func metaFrom(row db.GratiaVaultSecret, version int, bindings int64) SecretMeta {
	m := SecretMeta{
		ID: row.ID, Name: row.Name, DisplayName: row.DisplayName,
		CredentialType: row.CredentialType, AuthConfig: row.AuthConfig,
		Storage: row.Storage, Status: row.Status, HasValue: true,
		Version: version, CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
		BindingCount: bindings,
	}
	if row.CreatedBy.Valid {
		id := row.CreatedBy.UUID
		m.CreatedBy = &id
	}
	if row.LastUsedAt.Valid {
		t := row.LastUsedAt.Time
		m.LastUsedAt = &t
	}
	return m
}

func recordAuditTx(ctx context.Context, q *db.Queries, ev audit.Event) error {
	// Transactional: fail mutation if audit insert fails.
	params := db.InsertAuditEventParams{Action: ev.Action, ResourceType: ev.ResourceType}
	if ev.ResourceID != "" {
		params.ResourceID = pgtype.Text{String: ev.ResourceID, Valid: true}
	}
	if ev.ResourceName != "" {
		params.ResourceName = pgtype.Text{String: ev.ResourceName, Valid: true}
	}
	if ev.Summary != "" {
		params.Summary = pgtype.Text{String: ev.Summary, Valid: true}
	}
	if ev.Detail != nil {
		if b, err := json.Marshal(ev.Detail); err == nil {
			params.Detail = b
		}
	}
	_, err := q.InsertAuditEvent(ctx, params)
	if err != nil {
		return fmt.Errorf("vault audit: %w", err)
	}
	return nil
}

// Ensure compile-time use of time in this file.
var _ = time.Time{}
