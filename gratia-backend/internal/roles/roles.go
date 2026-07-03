// Package roles parses the GRATIA_ROLE env var and exposes typed helpers
// that gate runtime features per pod role. It is the single source of
// truth for "is this pod an api, a worker, or both?".
//
// Roles:
//   - api:    serves HTTP traffic; does NOT start the background jobs runner.
//   - worker: starts the background jobs runner; does NOT serve public HTTP.
//   - all:    legacy/monolith behaviour. Starts both. Used as the default
//             for deployments that do not yet set GRATIA_ROLE.
//
// The "all" role is a temporary compatibility shim (see TODO R4/R13) and
// will be removed once split deployments are the norm.
package roles

import (
	"fmt"
	"os"
	"strings"
)

// Role is the deployment role of a GratiaMesh pod.
type Role string

const (
	// RoleAPI serves HTTP traffic and skips the jobs runner.
	RoleAPI Role = "api"
	// RoleWorker starts the jobs runner and skips the public HTTP listener.
	RoleWorker Role = "worker"
	// RoleAll is the monolith default: HTTP + jobs in the same process.
	// Kept for backward compatibility while deployments transition to
	// split roles. Will be removed in a future release.
	RoleAll Role = "all"
)

// FromEnv reads GRATIA_ROLE (falling back to GRACIA_ROLE and ROLE for
// legacy templates that exported the value under a different name). An
// empty value defaults to RoleAll to preserve current behaviour. An
// unknown value returns an error so misconfigurations surface at boot
// rather than as silent role drift.
//
// Deprecated: GRACIA_ROLE and ROLE are accepted for compatibility only.
func FromEnv() (Role, error) {
	v := strings.TrimSpace(os.Getenv("GRATIA_ROLE"))
	if v == "" {
		v = strings.TrimSpace(os.Getenv("GRACIA_ROLE"))
	}
	if v == "" {
		v = strings.TrimSpace(os.Getenv("ROLE"))
	}
	return Parse(v)
}

// Parse converts a string into a Role. Empty input maps to RoleAll.
func Parse(s string) (Role, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return RoleAll, nil
	case "api":
		return RoleAPI, nil
	case "worker":
		return RoleWorker, nil
	case "all":
		return RoleAll, nil
	default:
		return "", fmt.Errorf("roles: unknown role %q (want api|worker|all)", s)
	}
}

// MustParse is the panicking variant of Parse. Intended for tests and
// init-time code paths where an invalid value is a programmer error.
func MustParse(s string) Role {
	r, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return r
}

// IsAPI reports whether the role serves HTTP traffic.
func (r Role) IsAPI() bool { return r == RoleAPI || r == RoleAll }

// IsWorker reports whether the role runs the jobs runner.
func (r Role) IsWorker() bool { return r == RoleWorker || r == RoleAll }

// String renders the role in canonical form.
func (r Role) String() string { return string(r) }
