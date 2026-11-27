package webhooks

import (
	"context"

	"gratia/internal/db"
	"gratia/internal/vaultresolve"
)

func openSubscriptionSecret(ctx context.Context, sub db.GratiaWebhookSubscription) (string, error) {
	if vaultresolve.HasRef(sub.VaultSecretID) {
		plain, _, err := vaultresolve.OpenRef(ctx, vaultresolve.Pool(), sub.VaultSecretID)
		return plain, err
	}
	return DecryptSecret(sub.SecretEnc)
}
