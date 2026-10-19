package jobs

import (
	"context"
	"log"

	"gratia/internal/cryptoenvelope"
	"gratia/internal/db"
	"gratia/internal/secretjson"
)

// BackfillSealedSecrets moves legacy plaintext credentials into the sealed columns.
// Rows without secret fields are left alone. A missing key skips the pass.
func BackfillSealedSecrets(ctx context.Context, q *db.Queries) {
	if q == nil || !cryptoenvelope.CurrentStatus().Active {
		return
	}
	backfillLLMKeys(ctx, q)
	backfillDatasourceSecrets(ctx, q)
	backfillKnowledgeInline(ctx, q)
}

func backfillLLMKeys(ctx context.Context, q *db.Queries) {
	rows, err := q.ListLLMProvidersWithPlainAPIKey(ctx, 50)
	if err != nil {
		return
	}
	var n int
	for _, row := range rows {
		if !row.APIKey.Valid {
			continue
		}
		_, enc, err := sealPlain(row.APIKey.String)
		if err != nil || len(enc) == 0 {
			continue
		}
		if err := q.SealLLMProviderAPIKey(ctx, db.SealLLMProviderAPIKeyParams{ID: row.ID, APIKeyEnc: enc}); err == nil {
			n++
		}
	}
	if n > 0 {
		log.Printf("[Jobs] sealed %d legacy llm provider api keys", n)
	}
}

func sealPlain(plain string) ([]byte, []byte, error) {
	enc, err := cryptoenvelope.Encrypt(plain)
	return nil, enc, err
}

func backfillDatasourceSecrets(ctx context.Context, q *db.Queries) {
	rows, err := q.ListDatasourcesWithPlainSecrets(ctx, 100)
	if err != nil {
		return
	}
	var n int
	for _, row := range rows {
		pub, enc, err := secretjson.Split(row.Config)
		if err != nil || len(enc) == 0 {
			continue
		}
		if err := q.SealDatasourceConfig(ctx, db.SealDatasourceConfigParams{
			ID: row.ID, Config: pub, ConfigSecretEnc: enc,
		}); err == nil {
			n++
		}
	}
	if n > 0 {
		log.Printf("[Jobs] sealed %d datasource configs", n)
	}
}

func backfillKnowledgeInline(ctx context.Context, q *db.Queries) {
	rows, err := q.ListKnowledgePlainInline(ctx, 50)
	if err != nil {
		return
	}
	var n int
	for _, row := range rows {
		s3pub, s3enc, s3c, err := sealColumn(row.S3InlineConfig, row.S3InlineSecretEnc)
		if err != nil {
			continue
		}
		drivepub, driveenc, drivec, err := sealColumn(row.DriveInlineConfig, row.DriveInlineSecretEnc)
		if err != nil {
			continue
		}
		gitpub, gitenc, gitc, err := sealColumn(row.GitInlineConfig, row.GitInlineSecretEnc)
		if err != nil {
			continue
		}
		webpub, webenc, webc, err := sealColumn(row.WebInlineConfig, row.WebInlineSecretEnc)
		if err != nil {
			continue
		}
		m365pub, m365enc, m365c, err := sealColumn(row.Microsoft365InlineConfig, row.Microsoft365InlineSecretEnc)
		if err != nil {
			continue
		}
		if !s3c && !drivec && !gitc && !webc && !m365c {
			continue
		}
		if err := q.SealKnowledgeInline(ctx, db.SealKnowledgeInlineParams{
			ID:                          row.ID,
			S3InlineConfig:              s3pub,
			S3InlineSecretEnc:           s3enc,
			DriveInlineConfig:           drivepub,
			DriveInlineSecretEnc:        driveenc,
			GitInlineConfig:             gitpub,
			GitInlineSecretEnc:          gitenc,
			WebInlineConfig:             webpub,
			WebInlineSecretEnc:          webenc,
			Microsoft365InlineConfig:    m365pub,
			Microsoft365InlineSecretEnc: m365enc,
		}); err == nil {
			n++
		}
	}
	if n > 0 {
		log.Printf("[Jobs] sealed %d knowledge inline configs", n)
	}
}

func sealColumn(raw, enc []byte) (public, sealed []byte, changed bool, err error) {
	if len(enc) > 0 {
		return raw, enc, false, nil
	}
	pub, sealed, err := secretjson.Split(raw)
	if err != nil {
		return nil, nil, false, err
	}
	if len(sealed) == 0 {
		return raw, nil, false, nil
	}
	return pub, sealed, true, nil
}
