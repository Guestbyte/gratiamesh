// Package rbac resolves effective permissions for authenticated users (P0a).
// Authorization must call HasPermission / ListEffective — never trust JWT role claims alone.
package rbac

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// Well-known permission codes (seed in migration 00071).
const (
	PermUIAdminAccess = "ui.admin_access"
	PermUsersRead     = "users.read"
	PermUsersManage   = "users.manage"
	PermRBACAssign    = "rbac.assign"
	PermRBACManage    = "rbac.manage"
	PermAuditRead     = "audit.read"
	PermRunsReadAll          = "runs.read_all"
	PermSandboxesAgentEnable = "sandboxes.agent_enable"
	PermChatExecute   = "chat.execute"
	PermEvalRead      = "eval.read"
	PermEvalManage    = "eval.manage"
)

// Well-known system role names.
const (
	RoleSuperadmin = "superadmin"
	RoleAdmin      = "admin"
	RoleDeveloper  = "developer"
	RoleAnalyst    = "analyst"
	RoleReadonly   = "readonly"
	RoleOperator   = "operator"
)

// LegacyRoleAdmin / LegacyRoleUser are values stored in users.role (compat column).
const (
	LegacyRoleAdmin = "admin"
	LegacyRoleUser  = "user"
)

const defaultCacheTTL = 60 * time.Second

var (
	sharedMu sync.Mutex
	shared   *Service
)

// Shared is the process-wide permission cache. Handlers that called New()
// per request missed the cache and re-ran ListEffectivePermissionCodes.
func Shared(q Querier) *Service {
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if shared == nil {
		shared = New(q)
	}
	return shared
}

func resetShared() {
	sharedMu.Lock()
	shared = nil
	sharedMu.Unlock()
}

// ResetShared clears the process-wide RBAC cache (for tests that swap db.Pool).
func ResetShared() { resetShared() }

// Querier is the subset of db.Querier used by the RBAC service.
type Querier interface {
	ListEffectivePermissionCodes(ctx context.Context, userID uuid.UUID) ([]string, error)
	UserHasPermissionCode(ctx context.Context, arg db.UserHasPermissionCodeParams) (bool, error)
	SyncUserLegacyRole(ctx context.Context, arg db.SyncUserLegacyRoleParams) error
}

// Service resolves and caches effective permissions.
type Service struct {
	q   Querier
	ttl time.Duration

	mu    sync.RWMutex
	cache map[uuid.UUID]cacheEntry
}

type cacheEntry struct {
	codes   map[string]struct{}
	expires time.Time
}

// New returns an RBAC service with in-process cache (TTL 60s).
func New(q Querier) *Service {
	return &Service{
		q:     q,
		ttl:   defaultCacheTTL,
		cache: make(map[uuid.UUID]cacheEntry),
	}
}

// Invalidate drops cached permissions for a user (call after role grant/revoke).
func (s *Service) Invalidate(userID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cache, userID)
}

// InvalidateAll clears the entire permission cache.
func (s *Service) InvalidateAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache = make(map[uuid.UUID]cacheEntry)
}

// HasPermission reports whether userID has the given permission code.
func (s *Service) HasPermission(ctx context.Context, userID uuid.UUID, code string) (bool, error) {
	if code == "" {
		return false, nil
	}
	if codes, ok := s.getCached(userID); ok {
		_, has := codes[code]
		return has, nil
	}
	codes, err := s.load(ctx, userID)
	if err != nil {
		return false, err
	}
	_, has := codes[code]
	return has, nil
}

// ListEffective returns sorted distinct permission codes for the user.
func (s *Service) ListEffective(ctx context.Context, userID uuid.UUID) ([]string, error) {
	if codes, ok := s.getCached(userID); ok {
		return mapKeys(codes), nil
	}
	codes, err := s.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	return mapKeys(codes), nil
}

// SyncLegacyRole updates users.role from effective ui.admin_access (compat for JWT/UI).
func (s *Service) SyncLegacyRole(ctx context.Context, userID uuid.UUID) error {
	has, err := s.HasPermission(ctx, userID, PermUIAdminAccess)
	if err != nil {
		return fmt.Errorf("rbac sync legacy role: %w", err)
	}
	legacy := LegacyRoleUser
	if has {
		legacy = LegacyRoleAdmin
	}
	if err := s.q.SyncUserLegacyRole(ctx, db.SyncUserLegacyRoleParams{
		ID:   userID,
		Role: legacy,
	}); err != nil {
		return fmt.Errorf("rbac sync legacy role update: %w", err)
	}
	return nil
}

// LegacyRoleFromPermissions derives users.role without DB write.
func LegacyRoleFromPermissions(codes []string) string {
	for _, c := range codes {
		if c == PermUIAdminAccess {
			return LegacyRoleAdmin
		}
	}
	return LegacyRoleUser
}

func (s *Service) getCached(userID uuid.UUID) (map[string]struct{}, bool) {
	s.mu.RLock()
	ent, ok := s.cache[userID]
	if !ok {
		s.mu.RUnlock()
		return nil, false
	}
	if time.Now().After(ent.expires) {
		// Entry expired: evict it so users that never come back do not
		// leave a stale entry in the map (TTL respected on read was not
		// enough — the key stayed until an explicit Invalidate*).
		// Upgrade path: release the read lock, take the write lock and
		// re-check before deleting (another goroutine may have refreshed).
		s.mu.RUnlock()
		s.mu.Lock()
		if exp, still := s.cache[userID]; still && time.Now().After(exp.expires) {
			delete(s.cache, userID)
		}
		s.mu.Unlock()
		return nil, false
	}
	s.mu.RUnlock()
	return ent.codes, true
}

func (s *Service) load(ctx context.Context, userID uuid.UUID) (map[string]struct{}, error) {
	list, err := s.q.ListEffectivePermissionCodes(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list effective permissions: %w", err)
	}
	codes := make(map[string]struct{}, len(list))
	for _, c := range list {
		codes[c] = struct{}{}
	}
	s.mu.Lock()
	s.cache[userID] = cacheEntry{codes: codes, expires: time.Now().Add(s.ttl)}
	s.mu.Unlock()
	return codes, nil
}

func mapKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
