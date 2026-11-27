package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/rbac"
	"gratia/internal/vaultsvc"

	"github.com/google/uuid"
)

func init() {
	register("secrets.list", actionListVaultSecrets)
	register("secrets.get", actionGetVaultSecret)
	register("secrets.bind", actionBindVaultSecret)
	register("secrets.unbind", actionUnbindVaultSecret)
	register("secrets.disable", actionDisableVaultSecret)
	register("secrets.enable", actionEnableVaultSecret)
	register("secrets.delete", actionDeleteVaultSecret)
}

func vaultService() (*vaultsvc.Service, error) {
	if db.Pool == nil {
		return nil, fmt.Errorf("database unavailable")
	}
	return vaultsvc.New(db.Pool), nil
}

func currentActorUUID(ctx context.Context) (uuid.UUID, error) {
	uid, err := auth.CurrentUserID(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := uuid.Parse(uid)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid user id")
	}
	return id, nil
}

func resolveVaultSecret(ctx context.Context, queries *db.Queries, id, name string) (db.GratiaVaultSecret, error) {
	if s := strings.TrimSpace(id); s != "" {
		uid, err := uuid.Parse(s)
		if err != nil {
			return db.GratiaVaultSecret{}, fmt.Errorf("invalid id")
		}
		row, err := queries.GetVaultSecretByID(ctx, uid)
		if err != nil {
			return db.GratiaVaultSecret{}, fmt.Errorf("vault secret not found")
		}
		return row, nil
	}
	n := strings.TrimSpace(name)
	if n == "" {
		return db.GratiaVaultSecret{}, fmt.Errorf("id or name is required")
	}
	row, err := queries.GetVaultSecretByName(ctx, strings.ToLower(n))
	if err != nil {
		return db.GratiaVaultSecret{}, fmt.Errorf("vault secret %q not found", n)
	}
	return row, nil
}

func bindingSummary(b db.GratiaVaultSecretBinding) map[string]any {
	return map[string]any{
		"id":            b.ID.String(),
		"secret_id":     b.SecretID.String(),
		"consumer_kind": b.ConsumerKind,
		"consumer_id":   b.ConsumerID.String(),
		"alias":         b.Alias,
		"purpose":       b.Purpose,
		"destination":   json.RawMessage(b.Destination),
		"created_at":    b.CreatedAt.Time,
	}
}

func actionListVaultSecrets(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	svc, err := vaultService()
	if err != nil {
		return "", err
	}
	actor, err := currentActorUUID(ctx)
	if err != nil {
		return "", err
	}
	var params struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	manageAll := false
	if rbacSvc := rbac.Shared(queries); rbacSvc != nil {
		if ok, _ := rbacSvc.HasPermission(ctx, actor, "secrets.manage"); ok {
			manageAll = true
		} else if ok, _ := rbacSvc.HasPermission(ctx, actor, "secrets.read_all_metadata"); ok {
			manageAll = true
		}
	}
	items, err := svc.List(ctx, actor, manageAll)
	if err != nil {
		return "", err
	}
	limit := int(clampLimit(params.Limit))
	if len(items) > limit {
		items = items[:limit]
	}
	out := make([]map[string]any, 0, len(items))
	for _, m := range items {
		out = append(out, map[string]any{
			"id":              m.ID.String(),
			"name":            m.Name,
			"display_name":    m.DisplayName,
			"credential_type": m.CredentialType,
			"status":          m.Status,
			"has_value":       m.HasValue,
			"version":         m.Version,
			"binding_count":   m.BindingCount,
			"last_used_at":    m.LastUsedAt,
		})
	}
	return encodeJSON(map[string]any{"count": len(out), "secrets": out})
}

func actionGetVaultSecret(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	svc, err := vaultService()
	if err != nil {
		return "", err
	}
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	row, err := resolveVaultSecret(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	meta, err := svc.Get(ctx, row.ID)
	if err != nil {
		return "", err
	}
	bindings, err := queries.ListVaultSecretBindingsBySecret(ctx, row.ID)
	if err != nil {
		return "", err
	}
	bs := make([]map[string]any, 0, len(bindings))
	for _, b := range bindings {
		bs = append(bs, bindingSummary(b))
	}
	return encodeJSON(map[string]any{
		"secret": map[string]any{
			"id":              meta.ID.String(),
			"name":            meta.Name,
			"display_name":    meta.DisplayName,
			"credential_type": meta.CredentialType,
			"status":          meta.Status,
			"has_value":       meta.HasValue,
			"version":         meta.Version,
			"binding_count":   meta.BindingCount,
			"storage":         meta.Storage,
			"created_at":      meta.CreatedAt,
			"updated_at":      meta.UpdatedAt,
			"last_used_at":    meta.LastUsedAt,
		},
		"bindings": bs,
	})
}

func actionBindVaultSecret(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	svc, err := vaultService()
	if err != nil {
		return "", err
	}
	actor, err := currentActorUUID(ctx)
	if err != nil {
		return "", err
	}
	var params struct {
		ID           string                     `json:"id"`
		Name         string                     `json:"name"`
		ConsumerKind string                     `json:"consumer_kind"`
		ConsumerID   string                     `json:"consumer_id"`
		Alias        string                     `json:"alias"`
		Purpose      string                     `json:"purpose"`
		Destination  vaultsvc.DestinationPolicy `json:"destination"`
		Confirm      bool                       `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "secrets.bind"); err != nil {
		return "", err
	}
	row, err := resolveVaultSecret(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	cid, err := uuid.Parse(strings.TrimSpace(params.ConsumerID))
	if err != nil {
		return "", fmt.Errorf("invalid consumer_id")
	}
	b, err := svc.Bind(ctx, vaultsvc.BindInput{
		SecretID: row.ID, ConsumerKind: strings.TrimSpace(params.ConsumerKind),
		ConsumerID: cid, Alias: params.Alias, Purpose: params.Purpose,
		Destination: params.Destination, ActorID: actor,
	})
	if err != nil {
		return "", mapVaultErr(err)
	}
	return encodeJSON(map[string]any{"bound": true, "binding": bindingSummary(b)})
}

func actionUnbindVaultSecret(ctx context.Context, _ *db.Queries, args json.RawMessage) (string, error) {
	svc, err := vaultService()
	if err != nil {
		return "", err
	}
	actor, err := currentActorUUID(ctx)
	if err != nil {
		return "", err
	}
	var params struct {
		BindingID string `json:"binding_id"`
		Confirm   bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "secrets.unbind"); err != nil {
		return "", err
	}
	bid, err := uuid.Parse(strings.TrimSpace(params.BindingID))
	if err != nil {
		return "", fmt.Errorf("invalid binding_id")
	}
	if err := svc.Unbind(ctx, bid, actor); err != nil {
		return "", mapVaultErr(err)
	}
	return encodeJSON(map[string]any{"unbound": true, "binding_id": bid.String()})
}

func actionDisableVaultSecret(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	return setVaultStatus(ctx, queries, args, vaultsvc.StatusDisabled, "secrets.disable")
}

func actionEnableVaultSecret(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	return setVaultStatus(ctx, queries, args, vaultsvc.StatusActive, "secrets.enable")
}

func setVaultStatus(ctx context.Context, queries *db.Queries, args json.RawMessage, status, action string) (string, error) {
	svc, err := vaultService()
	if err != nil {
		return "", err
	}
	actor, err := currentActorUUID(ctx)
	if err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, action); err != nil {
		return "", err
	}
	row, err := resolveVaultSecret(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	meta, err := svc.SetStatus(ctx, row.ID, actor, status)
	if err != nil {
		return "", mapVaultErr(err)
	}
	return encodeJSON(map[string]any{
		"updated": true,
		"secret": map[string]any{
			"id": meta.ID.String(), "name": meta.Name, "status": meta.Status,
			"binding_count": meta.BindingCount, "has_value": meta.HasValue,
		},
	})
}

func actionDeleteVaultSecret(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	svc, err := vaultService()
	if err != nil {
		return "", err
	}
	actor, err := currentActorUUID(ctx)
	if err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "secrets.delete"); err != nil {
		return "", err
	}
	row, err := resolveVaultSecret(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if err := svc.Delete(ctx, row.ID, actor); err != nil {
		return "", mapVaultErr(err)
	}
	return encodeJSON(map[string]any{"deleted": true, "id": row.ID.String(), "name": row.Name})
}

func mapVaultErr(err error) error {
	switch {
	case errors.Is(err, vaultsvc.ErrNotFound):
		return fmt.Errorf("vault secret not found")
	case errors.Is(err, vaultsvc.ErrBindingsExist):
		return fmt.Errorf("secret still has bindings (unbind first)")
	case errors.Is(err, vaultsvc.ErrDisabled):
		return fmt.Errorf("secret is disabled")
	case errors.Is(err, vaultsvc.ErrKEKMissing):
		return fmt.Errorf("vault master key not configured")
	case errors.Is(err, vaultsvc.ErrForbidden):
		return fmt.Errorf("forbidden")
	case errors.Is(err, vaultsvc.ErrValidation):
		return err
	default:
		return err
	}
}
