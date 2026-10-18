// Package roles parses the GRATIA_ROLE env var and exposes typed helpers
// that gate runtime features per pod role. It is the single source of
// truth for "is this pod an api or a worker?".
//
// Roles:
//   - api:    serves HTTP traffic; does NOT start the background jobs runner.
//   - worker: starts the background jobs runner; does NOT serve public HTTP.
//
// GRATIA_ROLE is required: an empty or unknown value is a fatal boot error
// so misconfigurations surface immediately instead of silently running the
// wrong role.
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
)

// ErrEmpty is returned when GRATIA_ROLE is unset. It is exported so the
// caller can render an actionable message in the boot log.
var ErrEmpty = fmt.Errorf("roles: GRATIA_ROLE is required (want api|worker)")

// FromEnv reads GRATIA_ROLE. An empty or unknown value returns an error
// so misconfigurations surface at boot rather than as silent role drift.
// GRACIA_ROLE and ROLE are no longer honoured; the split is the only
// supported topology since R13.
func FromEnv() (Role, error) {
	v := strings.TrimSpace(os.Getenv("GRATIA_ROLE"))
	return Parse(v)
}

// Parse converts a string into a Role. Empty input is an error; only the
// canonical api/worker values are accepted.
func Parse(s string) (Role, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "api":
		return RoleAPI, nil
	case "worker":
		return RoleWorker, nil
	case "":
		return "", ErrEmpty
	default:
		return "", fmt.Errorf("roles: unknown role %q (want api|worker)", s)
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
func (r Role) IsAPI() bool { return r == RoleAPI }

// IsWorker reports whether the role runs the jobs runner.
func (r Role) IsWorker() bool { return r == RoleWorker }

// String renders the role in canonical form.
func (r Role) String() string { return string(r) }
