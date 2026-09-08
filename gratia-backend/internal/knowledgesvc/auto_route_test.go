package knowledgesvc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/extraction"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDecideAutoRoute(t *testing.T) {
	reg := DefaultRegistry()
	cases := []struct {
		name, ct, file string
		state          TikaState
		wantRouted     extraction.Mode
		wantSkip       string
		wantDown       bool
	}{
		{"ok pdf", "application/pdf", "a.pdf", TikaOK, extraction.ModeInternal, "", false},
		{"ok docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "a.docx", TikaOK, extraction.ModeInternal, "", false},
		{"ok legacy doc", "application/msword", "legacy.doc", TikaOK, extraction.ModeTika, "", false},
		{"ok eml", "message/rfc822", "mail.eml", TikaOK, extraction.ModeTika, "", false},
		{"disabled pdf", "application/pdf", "a.pdf", TikaDisabled, extraction.ModeInternal, "", false},
		{"disabled doc", "application/msword", "legacy.doc", TikaDisabled, "", extraction.SkipReasonTikaDisabledUnsupportedMIME, false},
		{"disabled eml", "message/rfc822", "mail.eml", TikaDisabled, "", extraction.SkipReasonTikaDisabledUnsupportedMIME, false},
		{"down any", "application/pdf", "a.pdf", TikaDown, "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DecideAutoRoute(tc.ct, tc.file, reg, tc.state)
			if got.TikaDown != tc.wantDown {
				t.Fatalf("TikaDown=%v want %v", got.TikaDown, tc.wantDown)
			}
			if got.SkipReason != tc.wantSkip {
				t.Fatalf("SkipReason=%q want %q", got.SkipReason, tc.wantSkip)
			}
			if got.Routed != tc.wantRouted {
				t.Fatalf("Routed=%q want %q", got.Routed, tc.wantRouted)
			}
		})
	}
}

func TestProbeTikaState_Disabled(t *testing.T) {
	InvalidateTikaProbe()
	prev, had := os.LookupEnv("TIKA_BASE_URL")
	_ = os.Unsetenv("TIKA_BASE_URL")
	t.Cleanup(func() {
		InvalidateTikaProbe()
		if had {
			_ = os.Setenv("TIKA_BASE_URL", prev)
		} else {
			_ = os.Unsetenv("TIKA_BASE_URL")
		}
	})
	if got := ProbeTikaState(context.Background()); got != TikaDisabled {
		t.Fatalf("got %q want disabled", got)
	}
}

func TestProbeTikaState_Down(t *testing.T) {
	InvalidateTikaProbe()
	prev, had := os.LookupEnv("TIKA_BASE_URL")
	_ = os.Setenv("TIKA_BASE_URL", "http://127.0.0.1:1")
	t.Cleanup(func() {
		InvalidateTikaProbe()
		if had {
			_ = os.Setenv("TIKA_BASE_URL", prev)
		} else {
			_ = os.Unsetenv("TIKA_BASE_URL")
		}
	})
	if got := ProbeTikaState(context.Background()); got != TikaDown {
		t.Fatalf("got %q want down", got)
	}
}

func TestEnsureModeAvailable_AutoAlwaysOK(t *testing.T) {
	InvalidateTikaProbe()
	prev, had := os.LookupEnv("TIKA_BASE_URL")
	_ = os.Unsetenv("TIKA_BASE_URL")
	t.Cleanup(func() {
		InvalidateTikaProbe()
		if had {
			_ = os.Setenv("TIKA_BASE_URL", prev)
		} else {
			_ = os.Unsetenv("TIKA_BASE_URL")
		}
	})
	if err := EnsureModeAvailable(context.Background(), extraction.ModeAuto); err != nil {
		t.Fatalf("auto should be available without Tika: %v", err)
	}
}

func TestErrDocumentSkipped_Is(t *testing.T) {
	wrapped := fmt.Errorf("%w: %s", ErrDocumentSkipped, extraction.SkipReasonTikaDisabledUnsupportedMIME)
	if !errors.Is(wrapped, ErrDocumentSkipped) {
		t.Fatal("errors.Is must detect ErrDocumentSkipped")
	}
}

func mimeRouterTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@127.0.0.1:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("postgres ping failed: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

func TestResolveMode_AutoAndInherit(t *testing.T) {
	pool := mimeRouterTestPool(t)
	q := db.New(pool)
	ctx := context.Background()

	var kidAuto uuid.UUID
	nameAuto := "mime-auto-" + uuid.New().String()[:8]
	err := pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge (name, slug, source_type, status, extraction_mode)
VALUES ($1, $1, 'files', 'ready', 'auto')
RETURNING id`, nameAuto).Scan(&kidAuto)
	if err != nil {
		t.Fatalf("insert auto knowledge: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, kidAuto) })

	mode, err := ResolveMode(ctx, q, kidAuto)
	if err != nil {
		t.Fatal(err)
	}
	if mode != extraction.ModeAuto {
		t.Fatalf("got %q want auto", mode)
	}

	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	prevMode := settings.ExtractionMode
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `UPDATE gratia.app_settings SET extraction_mode = $1 WHERE id = $2`, prevMode, settings.ID)
	})
	_, err = pool.Exec(ctx, `UPDATE gratia.app_settings SET extraction_mode = 'auto' WHERE id = $1`, settings.ID)
	if err != nil {
		t.Fatalf("set settings auto: %v", err)
	}

	var kidInherit uuid.UUID
	nameInherit := "mime-inherit-" + uuid.New().String()[:8]
	err = pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge (name, slug, source_type, status, extraction_mode)
VALUES ($1, $1, 'files', 'ready', 'inherit')
RETURNING id`, nameInherit).Scan(&kidInherit)
	if err != nil {
		t.Fatalf("insert inherit knowledge: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, kidInherit) })

	mode, err = ResolveMode(ctx, q, kidInherit)
	if err != nil {
		t.Fatal(err)
	}
	if mode != extraction.ModeAuto {
		t.Fatalf("inherit+settings auto: got %q want auto", mode)
	}
}

func TestMarkDocSkipped_statusAndAggregate(t *testing.T) {
	pool := mimeRouterTestPool(t)
	q := db.New(pool)
	ctx := context.Background()

	var kid uuid.UUID
	name := "mime-skip-" + uuid.New().String()[:8]
	err := pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge (name, slug, source_type, status, extraction_mode)
VALUES ($1, $1, 'files', 'embedding', 'auto')
RETURNING id`, name).Scan(&kid)
	if err != nil {
		t.Fatalf("insert knowledge: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, kid) })

	var docID uuid.UUID
	err = pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, status)
VALUES ($1, 'legacy.doc', 'pending')
RETURNING id`, kid).Scan(&docID)
	if err != nil {
		t.Fatalf("insert doc: %v", err)
	}

	markDocSkipped(ctx, q, docID, kid, extraction.SkipReasonTikaDisabledUnsupportedMIME)

	doc, err := q.GetKnowledgeDocumentByID(ctx, docID)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Status != "skipped" {
		t.Fatalf("doc status=%q want skipped", doc.Status)
	}
	if !doc.LastError.Valid || doc.LastError.String != extraction.SkipReasonTikaDisabledUnsupportedMIME {
		t.Fatalf("last_error=%v", doc.LastError)
	}

	k, err := q.GetKnowledgeByID(ctx, kid)
	if err != nil {
		t.Fatal(err)
	}
	if k.Status != "ready" {
		t.Fatalf("knowledge status=%q want ready (all docs skipped)", k.Status)
	}
}
