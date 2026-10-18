package rbac

// SystemRoles is the ordered list of built-in role names from migration 00071.
var SystemRoles = []string{
	RoleSuperadmin,
	RoleAdmin,
	RoleDeveloper,
	RoleAnalyst,
	RoleReadonly,
	RoleOperator,
}
