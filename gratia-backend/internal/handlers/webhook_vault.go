package handlers

import (
	"context"

	"gratia/internal/db"
	"gratia/internal/vaultresolve"
	"gratia/internal/webhooks"
)

func openWebhookTriggerSecret(ctx context.Context, trigger db.GratiaWebhookTrigger) (string, error) {
	if vaultresolve.HasRef(trigger.VaultSecretID) {
		plain, _, err := vaultresolve.OpenRef(ctx, vaultresolve.Pool(), trigger.VaultSecretID)
		return plain, err
	}
	return webhooks.DecryptSecret(trigger.SecretEnc)
}

func openWebhookSubscriptionSecret(ctx context.Context, sub db.GratiaWebhookSubscription) (string, error) {
	if vaultresolve.HasRef(sub.VaultSecretID) {
		plain, _, err := vaultresolve.OpenRef(ctx, vaultresolve.Pool(), sub.VaultSecretID)
		return plain, err
	}
	return webhooks.DecryptSecret(sub.SecretEnc)
}
