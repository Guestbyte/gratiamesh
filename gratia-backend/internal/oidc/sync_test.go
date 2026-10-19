package oidc

import (
	"context"
	"testing"

	"gratia/internal/db"
	"gratia/internal/rbac"
)

func TestSyncJITWithoutMapsOnlyOperator(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	res, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", true, nil))
	if err != nil {
		t.Fatal(err)
	}
	names := f.oidcRoleNames(res.User.ID)
	if len(names) != 1 || names[0] != rbac.RoleOperator {
		t.Fatalf("%#v", names)
	}
}

func TestSyncMappedDeveloperThenRemoved(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	p.GroupSyncMode = "roles"
	dev := f.roles[rbac.RoleDeveloper]
	f.maps = []db.GratiaOIDCGroupMap{{
		ProviderID: p.ID,
		IdpValue:   "Gratia.Developer",
		MapKind:    mapKindRole,
		TargetID:   dev.ID,
	}}
	c := claimsFor("ana@empresa.es", "sub-1", true, []string{"Gratia.Developer"})
	res, err := ResolveOrProvision(ctx, f, p, c)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, n := range f.oidcRoleNames(res.User.ID) {
		got[n] = true
	}
	if !got[rbac.RoleOperator] || !got[rbac.RoleDeveloper] {
		t.Fatalf("want operator∪developer got %#v", got)
	}

	c.Roles = nil
	_, err = ResolveOrProvision(ctx, f, p, c)
	if err != nil {
		t.Fatal(err)
	}
	got = map[string]bool{}
	for _, n := range f.oidcRoleNames(res.User.ID) {
		got[n] = true
	}
	if !got[rbac.RoleOperator] || got[rbac.RoleDeveloper] {
		t.Fatalf("developer should drop, got %#v", got)
	}
}

func TestSyncPreservesLocalGrant(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	p.GroupSyncMode = "roles"
	dev := f.roles[rbac.RoleDeveloper]
	f.maps = []db.GratiaOIDCGroupMap{{
		ProviderID: p.ID,
		IdpValue:   "Gratia.Developer",
		MapKind:    mapKindRole,
		TargetID:   dev.ID,
	}}
	res, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", true, nil))
	if err != nil {
		t.Fatal(err)
	}
	f.userRoles = append(f.userRoles, fakeGrant{
		UserID: res.User.ID, TargetID: dev.ID, Source: "local",
	})
	_, err = ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", true, nil))
	if err != nil {
		t.Fatal(err)
	}
	local := f.localRoleNames(res.User.ID)
	if len(local) != 1 || local[0] != rbac.RoleDeveloper {
		t.Fatalf("local %#v", local)
	}
}

func TestValidateMapSuperadmin(t *testing.T) {
	if err := ValidateMapTarget(mapKindRole, "superadmin"); err != ErrMapSuperadmin {
		t.Fatalf("%v", err)
	}
	if err := ValidateMapTarget(mapKindRole, "admin"); err != nil {
		t.Fatal(err)
	}
}

func TestSyncOverageKeepsFloor(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	p.GroupSyncMode = "roles"
	dev := f.roles[rbac.RoleDeveloper]
	f.maps = []db.GratiaOIDCGroupMap{{
		ProviderID: p.ID,
		IdpValue:   "Gratia.Developer",
		MapKind:    mapKindRole,
		TargetID:   dev.ID,
	}}
	c := claimsFor("ana@empresa.es", "sub-1", true, []string{"Gratia.Developer"})
	c.GroupsOverage = true
	res, err := ResolveOrProvision(ctx, f, p, c)
	if err != nil {
		t.Fatal(err)
	}
	got := f.oidcRoleNames(res.User.ID)
	if len(got) != 1 || got[0] != rbac.RoleOperator {
		t.Fatalf("overage should not add mapped roles: %#v", got)
	}
}
