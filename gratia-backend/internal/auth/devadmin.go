package auth

import (
	"context"
	"errors"
	"os"
	"strings"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5"
)

// ProductionEnv is true only for APP_ENV=production or prod.
// Unset and development keep the migration seed login (root / root).
func ProductionEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))) {
	case "production", "prod":
		return true
	default:
		return false
	}
}

// DefaultAdminPasswordStillSet reports whether the seeded user "root"
// still accepts the password "root". A missing user is not an error.
func DefaultAdminPasswordStillSet(ctx context.Context, q *db.Queries) (bool, error) {
	user, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return VerifyPassword("root", user.PasswordHash)
}
