package rbac

import (
	"context"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
)

type fakeQuerier struct {
	byUser map[uuid.UUID][]string
	synced []db.SyncUserLegacyRoleParams
	loads  int
}

func (f *fakeQuerier) ListEffectivePermissionCodes(_ context.Context, userID uuid.UUID) ([]string, error) {
	f.loads++
	return append([]string(nil), f.byUser[userID]...), nil
}

func (f *fakeQuerier) UserHasPermissionCode(_ context.Context, arg db.UserHasPermissionCodeParams) (bool, error) {
	for _, c := range f.byUser[arg.UserID] {
		if c == arg.Code {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeQuerier) SyncUserLegacyRole(_ context.Context, arg db.SyncUserLegacyRoleParams) error {
	f.synced = append(f.synced, arg)
	return nil
}

func TestHasPermissionAndCache(t *testing.T) {
	uid := uuid.New()
	fq := &fakeQuerier{byUser: map[uuid.UUID][]string{
		uid: {PermUIAdminAccess, "agents.read", PermChatExecute},
	}}
	svc := New(fq)
	svc.ttl = time.Hour

	ok, err := svc.HasPermission(context.Background(), uid, PermUIAdminAccess)
	if err != nil || !ok {
		t.Fatalf("HasPermission ui.admin_access: %v %v", ok, err)
	}
	ok, err = svc.HasPermission(context.Background(), uid, "agents.create")
	if err != nil || ok {
		t.Fatalf("HasPermission agents.create want false: %v %v", ok, err)
	}

	// Mutate underlying data; cache should still see old set until invalidate.
	fq.byUser[uid] = []string{PermChatExecute}
	ok, err = svc.HasPermission(context.Background(), uid, PermUIAdminAccess)
	if err != nil || !ok {
		t.Fatalf("cached HasPermission should still be true: %v %v", ok, err)
	}
	svc.Invalidate(uid)
	ok, err = svc.HasPermission(context.Background(), uid, PermUIAdminAccess)
	if err != nil || ok {
		t.Fatalf("after invalidate want false: %v %v", ok, err)
	}
}

func TestListEffectiveSorted(t *testing.T) {
	uid := uuid.New()
	fq := &fakeQuerier{byUser: map[uuid.UUID][]string{
		uid: {"zzz", "aaa", "mmm"},
	}}
	svc := New(fq)
	got, err := svc.ListEffective(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"aaa", "mmm", "zzz"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestSyncLegacyRole(t *testing.T) {
	uid := uuid.New()
	fq := &fakeQuerier{byUser: map[uuid.UUID][]string{
		uid: {PermUIAdminAccess},
	}}
	svc := New(fq)
	if err := svc.SyncLegacyRole(context.Background(), uid); err != nil {
		t.Fatal(err)
	}
	if len(fq.synced) != 1 || fq.synced[0].Role != LegacyRoleAdmin {
		t.Fatalf("synced=%v", fq.synced)
	}

	svc.Invalidate(uid)
	fq.byUser[uid] = []string{PermChatExecute}
	if err := svc.SyncLegacyRole(context.Background(), uid); err != nil {
		t.Fatal(err)
	}
	if fq.synced[1].Role != LegacyRoleUser {
		t.Fatalf("synced=%v", fq.synced)
	}
}

func TestInvalidateAll(t *testing.T) {
	uid := uuid.New()
	fq := &fakeQuerier{byUser: map[uuid.UUID][]string{
		uid: {PermUIAdminAccess},
	}}
	svc := New(fq)
	svc.ttl = time.Hour
	ok, err := svc.HasPermission(context.Background(), uid, PermUIAdminAccess)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	fq.byUser[uid] = nil
	svc.InvalidateAll()
	ok, err = svc.HasPermission(context.Background(), uid, PermUIAdminAccess)
	if err != nil || ok {
		t.Fatalf("after InvalidateAll want false: %v %v", ok, err)
	}
}

func TestExpiredEntryEvictedFromCache(t *testing.T) {
	uid := uuid.New()
	fq := &fakeQuerier{byUser: map[uuid.UUID][]string{
		uid: {PermUIAdminAccess},
	}}
	svc := New(fq)
	svc.ttl = time.Hour

	ok, err := svc.HasPermission(context.Background(), uid, PermUIAdminAccess)
	if err != nil || !ok {
		t.Fatal(err)
	}
	if len(svc.cache) != 1 {
		t.Fatalf("expected 1 cache entry after load, got %d", len(svc.cache))
	}

	// Force expiry by backdating the entry, then call getCached directly:
	// it must evict the stale key rather than leave it in the map.
	svc.mu.Lock()
	svc.cache[uid] = cacheEntry{codes: svc.cache[uid].codes, expires: time.Now().Add(-time.Second)}
	svc.mu.Unlock()

	if _, ok := svc.getCached(uid); ok {
		t.Fatal("expired entry should be a miss")
	}
	if len(svc.cache) != 0 {
		t.Fatalf("expired cache entry must be evicted, got %d entries", len(svc.cache))
	}
}

func TestLegacyRoleFromPermissions(t *testing.T) {
	if LegacyRoleFromPermissions([]string{PermChatExecute}) != LegacyRoleUser {
		t.Fatal("expected user")
	}
	if LegacyRoleFromPermissions([]string{PermUIAdminAccess}) != LegacyRoleAdmin {
		t.Fatal("expected admin")
	}
}

func TestSharedLoadsOnce(t *testing.T) {
	resetShared()
	t.Cleanup(resetShared)
	uid := uuid.New()
	fq := &fakeQuerier{byUser: map[uuid.UUID][]string{uid: {PermChatExecute}}}
	a := Shared(fq)
	b := Shared(fq)
	if a != b {
		t.Fatal("expected one shared service")
	}
	if _, err := a.HasPermission(context.Background(), uid, PermChatExecute); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ListEffective(context.Background(), uid); err != nil {
		t.Fatal(err)
	}
	if fq.loads != 1 {
		t.Fatalf("permission query loads = %d, want 1", fq.loads)
	}
}
