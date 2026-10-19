package oidc

import (
	"context"
	"testing"

	"gratia/internal/rbac"
)

func TestResolveJITHappyPath(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	res, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", true, nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != OutcomeProvision || res.User.AuthMethod != "oidc" {
		t.Fatalf("%+v", res)
	}
	if len(f.users) != 1 {
		t.Fatalf("users %d", len(f.users))
	}
	names := f.oidcRoleNames(res.User.ID)
	if len(names) != 1 || names[0] != rbac.RoleOperator {
		t.Fatalf("roles %#v", names)
	}
}

func TestResolveDomainBlocked(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	_, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@gmail.com", "sub-1", true, nil))
	if err != ErrDomainBlocked {
		t.Fatalf("got %v", err)
	}
	if len(f.users) != 0 {
		t.Fatal("must not create")
	}
}

func TestResolveEmailUnverified(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	_, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", false, nil))
	if err != ErrEmailUnverified {
		t.Fatalf("got %v", err)
	}
}

func TestResolveSecondLoginSameSub(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	first, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", true, nil))
	if err != nil {
		t.Fatal(err)
	}
	second, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", true, nil))
	if err != nil {
		t.Fatal(err)
	}
	if second.Outcome != OutcomeLogin || second.User.ID != first.User.ID {
		t.Fatalf("%+v", second)
	}
	if len(f.users) != 1 {
		t.Fatalf("users %d", len(f.users))
	}
}

func TestResolveLinkLocalVerified(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	u := f.addLocalUser("ana@empresa.es", "local", "$argon2id$x", true)
	res, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-9", true, nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != OutcomeLink || res.User.ID != u.ID {
		t.Fatalf("%+v", res)
	}
	if res.User.AuthMethod != "local_and_oidc" {
		t.Fatalf("method %s", res.User.AuthMethod)
	}
	if res.User.PasswordHash != "$argon2id$x" {
		t.Fatal("must not touch password")
	}
}

func TestResolveNoLinkOutsideDomain(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	f.addLocalUser("root@localhost", "local", "hash", true)
	_, err := ResolveOrProvision(ctx, f, p, claimsFor("root@localhost", "sub-root", true, nil))
	if err != ErrDomainBlocked {
		t.Fatalf("got %v", err)
	}
}

func TestResolveJITDisabled(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, false)
	_, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", true, nil))
	if err != ErrNotProvisioned {
		t.Fatalf("got %v", err)
	}
}

func TestResolveDisabledUser(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	u := f.addLocalUser("ana@empresa.es", "local", "hash", false)
	_, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", true, nil))
	if err != ErrUserDisabled {
		t.Fatalf("got %v uid=%s", err, u.ID)
	}
}

func TestResolveAllowlistOnReturningLogin(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	if _, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", true, nil)); err != nil {
		t.Fatal(err)
	}
	p.JitEnabled = false
	p.AllowedEmailDomains = []string{"other.es"}
	_, err := ResolveOrProvision(ctx, f, p, claimsFor("ana@empresa.es", "sub-1", true, nil))
	if err != ErrDomainBlocked {
		t.Fatalf("got %v", err)
	}
}

func TestResolveEmptySubject(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	_, err := ResolveOrProvision(ctx, f, p, Claims{Subject: "  ", Email: "ana@empresa.es", EmailVerified: true})
	if err != ErrSubjectMissing {
		t.Fatalf("got %v", err)
	}
	if len(f.users) != 0 {
		t.Fatal("must not create")
	}
}

func TestResolveEmailMissing(t *testing.T) {
	ctx := context.Background()
	f := newFakeStore()
	p := testProvider(f, []string{"empresa.es"}, true)
	_, err := ResolveOrProvision(ctx, f, p, Claims{Subject: "s", EmailVerified: true})
	if err != ErrEmailMissing {
		t.Fatalf("got %v", err)
	}
}
