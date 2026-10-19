package oidc

import (
	"context"
	"sync"

	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeStore struct {
	mu sync.Mutex

	users      map[uuid.UUID]db.GratiaUser
	byEmail    map[string]uuid.UUID
	links      map[string]db.GratiaOIDCUserLink // issuer+"\x00"+sub
	userProv   map[string]db.GratiaOIDCUserLink // user+"\x00"+provider
	roles      map[string]db.GratiaRole
	rolesByID  map[uuid.UUID]db.GratiaRole
	groups     map[string]db.GratiaUserGroup
	groupsByID map[uuid.UUID]db.GratiaUserGroup
	maps       []db.GratiaOIDCGroupMap
	userRoles  []fakeGrant
	userGroups []fakeGrant
}

type fakeGrant struct {
	UserID     uuid.UUID
	TargetID   uuid.UUID
	Source     string
	ProviderID uuid.UUID
}

func newFakeStore() *fakeStore {
	op := db.GratiaRole{ID: uuid.New(), Name: rbac.RoleOperator, IsSystem: true}
	dev := db.GratiaRole{ID: uuid.New(), Name: rbac.RoleDeveloper, IsSystem: true}
	adm := db.GratiaRole{ID: uuid.New(), Name: rbac.RoleAdmin, IsSystem: true}
	sa := db.GratiaRole{ID: uuid.New(), Name: rbac.RoleSuperadmin, IsSystem: true}
	f := &fakeStore{
		users:      map[uuid.UUID]db.GratiaUser{},
		byEmail:    map[string]uuid.UUID{},
		links:      map[string]db.GratiaOIDCUserLink{},
		userProv:   map[string]db.GratiaOIDCUserLink{},
		roles:      map[string]db.GratiaRole{op.Name: op, dev.Name: dev, adm.Name: adm, sa.Name: sa},
		rolesByID:  map[uuid.UUID]db.GratiaRole{op.ID: op, dev.ID: dev, adm.ID: adm, sa.ID: sa},
		groups:     map[string]db.GratiaUserGroup{},
		groupsByID: map[uuid.UUID]db.GratiaUserGroup{},
	}
	return f
}

func (f *fakeStore) addLocalUser(email, method, hash string, enabled bool) db.GratiaUser {
	u := db.GratiaUser{
		ID:           uuid.New(),
		Email:        email,
		Name:         "Local",
		PasswordHash: hash,
		Role:         rbac.LegacyRoleUser,
		Enabled:      enabled,
		AuthMethod:   method,
	}
	f.users[u.ID] = u
	f.byEmail[email] = u.ID
	return u
}

func (f *fakeStore) addGroup(name string) db.GratiaUserGroup {
	g := db.GratiaUserGroup{ID: uuid.New(), Name: name}
	f.groups[name] = g
	f.groupsByID[g.ID] = g
	return g
}

func linkKey(iss, sub string) string { return iss + "\x00" + sub }
func upKey(uid, pid uuid.UUID) string {
	return uid.String() + "\x00" + pid.String()
}

func (f *fakeStore) GetOIDCUserLinkByIssuerSubject(_ context.Context, arg db.GetOIDCUserLinkByIssuerSubjectParams) (db.GratiaOIDCUserLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l, ok := f.links[linkKey(arg.Issuer, arg.Subject)]
	if !ok {
		return db.GratiaOIDCUserLink{}, pgx.ErrNoRows
	}
	return l, nil
}

func (f *fakeStore) GetOIDCUserLinkByUserProvider(_ context.Context, arg db.GetOIDCUserLinkByUserProviderParams) (db.GratiaOIDCUserLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l, ok := f.userProv[upKey(arg.UserID, arg.ProviderID)]
	if !ok {
		return db.GratiaOIDCUserLink{}, pgx.ErrNoRows
	}
	return l, nil
}

func (f *fakeStore) GetUserByID(_ context.Context, id uuid.UUID) (db.GratiaUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[id]
	if !ok {
		return db.GratiaUser{}, pgx.ErrNoRows
	}
	return u, nil
}

func (f *fakeStore) GetUserByEmail(_ context.Context, email string) (db.GratiaUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.byEmail[email]
	if !ok {
		return db.GratiaUser{}, pgx.ErrNoRows
	}
	return f.users[id], nil
}

func (f *fakeStore) CreateOIDCUser(_ context.Context, arg db.CreateOIDCUserParams) (db.GratiaUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.byEmail[arg.Email]; ok {
		return db.GratiaUser{}, &pgconn.PgError{Code: "23505"}
	}
	u := db.GratiaUser{
		ID:         uuid.New(),
		Email:      arg.Email,
		Name:       arg.Name,
		Role:       arg.Role,
		Enabled:    true,
		AuthMethod: "oidc",
	}
	f.users[u.ID] = u
	f.byEmail[arg.Email] = u.ID
	return u, nil
}

func (f *fakeStore) InsertOIDCUserLink(_ context.Context, arg db.InsertOIDCUserLinkParams) (db.GratiaOIDCUserLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.links[linkKey(arg.Issuer, arg.Subject)]; ok {
		return db.GratiaOIDCUserLink{}, &pgconn.PgError{Code: "23505"}
	}
	l := db.GratiaOIDCUserLink{
		ID:          uuid.New(),
		UserID:      arg.UserID,
		ProviderID:  arg.ProviderID,
		Issuer:      arg.Issuer,
		Subject:     arg.Subject,
		EmailAtLink: arg.EmailAtLink,
	}
	f.links[linkKey(arg.Issuer, arg.Subject)] = l
	f.userProv[upKey(arg.UserID, arg.ProviderID)] = l
	return l, nil
}

func (f *fakeStore) TouchOIDCUserLink(_ context.Context, id uuid.UUID) error { return nil }

func (f *fakeStore) UpdateUserAuthMethod(_ context.Context, arg db.UpdateUserAuthMethodParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[arg.ID]
	u.AuthMethod = arg.AuthMethod
	f.users[arg.ID] = u
	return nil
}

func (f *fakeStore) GetRoleByName(_ context.Context, name string) (db.GratiaRole, error) {
	r, ok := f.roles[name]
	if !ok {
		return db.GratiaRole{}, pgx.ErrNoRows
	}
	return r, nil
}

func (f *fakeStore) GetRoleByID(_ context.Context, id uuid.UUID) (db.GratiaRole, error) {
	r, ok := f.rolesByID[id]
	if !ok {
		return db.GratiaRole{}, pgx.ErrNoRows
	}
	return r, nil
}

func (f *fakeStore) AssignOIDCUserRole(_ context.Context, arg db.AssignOIDCUserRoleParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	pid := arg.OIDCProviderID.UUID
	for _, g := range f.userRoles {
		if g.UserID == arg.UserID && g.TargetID == arg.RoleID {
			return nil
		}
	}
	f.userRoles = append(f.userRoles, fakeGrant{UserID: arg.UserID, TargetID: arg.RoleID, Source: "oidc", ProviderID: pid})
	return nil
}

func (f *fakeStore) ListOIDCGroupMaps(_ context.Context, providerID uuid.UUID) ([]db.GratiaOIDCGroupMap, error) {
	var out []db.GratiaOIDCGroupMap
	for _, m := range f.maps {
		if m.ProviderID == providerID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakeStore) ClearOIDCUserRolesForProvider(_ context.Context, arg db.ClearOIDCUserRolesForProviderParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	keep := f.userRoles[:0]
	for _, g := range f.userRoles {
		if g.UserID == arg.UserID && g.Source == "oidc" && g.ProviderID == arg.OIDCProviderID.UUID {
			continue
		}
		keep = append(keep, g)
	}
	f.userRoles = keep
	return nil
}

func (f *fakeStore) ClearOIDCUserGroupMembersForProvider(_ context.Context, arg db.ClearOIDCUserGroupMembersForProviderParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	keep := f.userGroups[:0]
	for _, g := range f.userGroups {
		if g.UserID == arg.UserID && g.Source == "oidc" && g.ProviderID == arg.OIDCProviderID.UUID {
			continue
		}
		keep = append(keep, g)
	}
	f.userGroups = keep
	return nil
}

func (f *fakeStore) GetUserGroupByName(_ context.Context, name string) (db.GratiaUserGroup, error) {
	g, ok := f.groups[name]
	if !ok {
		return db.GratiaUserGroup{}, pgx.ErrNoRows
	}
	return g, nil
}

func (f *fakeStore) GetUserGroupByID(_ context.Context, id uuid.UUID) (db.GratiaUserGroup, error) {
	g, ok := f.groupsByID[id]
	if !ok {
		return db.GratiaUserGroup{}, pgx.ErrNoRows
	}
	return g, nil
}

func (f *fakeStore) AddOIDCUserGroupMember(_ context.Context, arg db.AddOIDCUserGroupMemberParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.userGroups = append(f.userGroups, fakeGrant{
		UserID: arg.UserID, TargetID: arg.GroupID, Source: "oidc", ProviderID: arg.OIDCProviderID.UUID,
	})
	return nil
}

func (f *fakeStore) SyncUserLegacyRole(_ context.Context, arg db.SyncUserLegacyRoleParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[arg.ID]
	u.Role = arg.Role
	f.users[arg.ID] = u
	return nil
}

func (f *fakeStore) ListEffectivePermissionCodes(_ context.Context, userID uuid.UUID) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, g := range f.userRoles {
		if g.UserID != userID {
			continue
		}
		r := f.rolesByID[g.TargetID]
		if r.Name == rbac.RoleDeveloper || r.Name == rbac.RoleAdmin || r.Name == rbac.RoleSuperadmin {
			return []string{rbac.PermUIAdminAccess}, nil
		}
	}
	return []string{}, nil
}

func (f *fakeStore) oidcRoleNames(userID uuid.UUID) []string {
	var names []string
	for _, g := range f.userRoles {
		if g.UserID == userID && g.Source == "oidc" {
			names = append(names, f.rolesByID[g.TargetID].Name)
		}
	}
	return names
}

func (f *fakeStore) localRoleNames(userID uuid.UUID) []string {
	var names []string
	for _, g := range f.userRoles {
		if g.UserID == userID && g.Source == "local" {
			names = append(names, f.rolesByID[g.TargetID].Name)
		}
	}
	return names
}

func testProvider(f *fakeStore, domains []string, jit bool) db.GratiaOIDCProvider {
	return db.GratiaOIDCProvider{
		ID:                   uuid.New(),
		Name:                 "keycloak",
		Issuer:               "https://idp.example/realms/gratia",
		JitEnabled:           jit,
		AllowedEmailDomains:  domains,
		RequireEmailVerified: true,
		DefaultRole:          rbac.RoleOperator,
		GroupSyncMode:        "off",
		EmailClaim:           "email",
		NameClaim:            "name",
		GroupsClaim:          "groups",
	}
}

func claimsFor(email, sub string, verified bool, roles []string) Claims {
	return Claims{
		Subject:       sub,
		Issuer:        "https://idp.example/realms/gratia",
		Email:         email,
		EmailVerified: verified,
		Name:          "Ana",
		Roles:         roles,
	}
}

var _ Store = (*fakeStore)(nil)
