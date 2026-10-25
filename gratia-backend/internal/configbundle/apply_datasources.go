package configbundle

import (
	"context"
	"fmt"
	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/slugutil"
	"strings"

	"github.com/jackc/pgx/v5"
)

func applyDatasources(ctx context.Context, q *db.Queries, defs []DatasourceDef, mode SecretsMode) error {
	for _, d := range defs {
		cfg := mapJSON(d.Config)
		row, found, err := resolveDatasource(ctx, q, d.Slug, d.Name)
		if err != nil {
			return err
		}
		if !found {
			slug := strings.TrimSpace(d.Slug)
			if slug == "" {
				slug = slugutil.FromName(d.Name, "datasource")
			} else {
				slug = slugutil.Normalize(slug, "datasource")
			}
			pub, enc, serr := datasources.SaveStoredConfig(cfg)
			if serr != nil {
				return fmt.Errorf("seal datasource %s: %w", d.Name, serr)
			}
			_, err = q.CreateDatasource(ctx, db.CreateDatasourceParams{
				Name: d.Name, Slug: slug, Kind: d.Kind, Config: pub, Status: "unknown", ConfigSecretEnc: enc,
			})
			if err != nil {
				return fmt.Errorf("create datasource %s: %w", d.Name, err)
			}
			continue
		}
		opened, oerr := datasources.OpenStoredConfig(row.Config, row.ConfigSecretEnc)
		if oerr != nil {
			return fmt.Errorf("open datasource %s: %w", d.Name, oerr)
		}
		if mode == SecretsOmit {
			merged, merr := datasources.MergeSecrets(cfg, opened)
			if merr == nil {
				cfg = merged
			} else {
				cfg = opened
			}
		}
		pub, enc, serr := datasources.SaveStoredConfig(cfg)
		if serr != nil {
			return fmt.Errorf("seal datasource %s: %w", d.Name, serr)
		}
		slug := row.Slug
		if s := strings.TrimSpace(d.Slug); s != "" {
			slug = slugutil.Normalize(s, "datasource")
		}
		_, err = q.UpdateDatasource(ctx, db.UpdateDatasourceParams{
			ID: row.ID, Name: d.Name, Slug: slug, Kind: d.Kind, Config: pub, Status: row.Status, ConfigSecretEnc: enc,
		})
		if err != nil {
			return fmt.Errorf("update datasource %s: %w", d.Name, err)
		}
	}
	return nil
}

func resolveDatasource(ctx context.Context, q *db.Queries, slug, name string) (db.GratiaDatasource, bool, error) {
	if s := strings.TrimSpace(slug); s != "" {
		row, err := q.GetDatasourceBySlug(ctx, s)
		if err == nil {
			return row, true, nil
		}
		if err != pgx.ErrNoRows {
			return db.GratiaDatasource{}, false, err
		}
	}
	row, n, err := firstDatasourceByName(ctx, q, name)
	if err != nil {
		return db.GratiaDatasource{}, false, err
	}
	return row, n > 0, nil
}

func firstDatasourceByName(ctx context.Context, q *db.Queries, name string) (db.GratiaDatasource, int, error) {
	rows, err := q.ListDatasources(ctx)
	if err != nil {
		return db.GratiaDatasource{}, 0, err
	}
	n := 0
	var first db.GratiaDatasource
	for _, r := range rows {
		if r.Name == name {
			if n == 0 {
				first = r
			}
			n++
		}
	}
	return first, n, nil
}
