package chatmedia

import (
	"context"
	"os"
	"strings"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBuildEinoParts_ArchivedNoteAndScannedPDFOCR(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prev })

	q := db.New(pool)
	u, err := q.CreateUser(ctx, db.CreateUserParams{
		Email: "vision-" + uuid.NewString() + "@example.test",
		Name:  "Vision", PasswordHash: "test", Role: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM gratia.knowledge WHERE owner_user_id=$1", u.ID)
		_ = q.DeleteUser(ctx, u.ID)
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	archive := func(attID uuid.UUID, status, text string) uuid.UUID {
		kid := uuid.New()
		exec("INSERT INTO gratia.knowledge (id,name,slug,source_type,owner_user_id) VALUES ($1,'f.pdf',$2,'files',$3)", kid, "f-"+kid.String()[:8], u.ID)
		exec("INSERT INTO gratia.knowledge_documents (knowledge_id,file_name,status,source_uri,extracted_text) VALUES ($1,'f.pdf',$2,$3,NULLIF($4,''))", kid, status, "chat-attachment://"+attID.String(), text)
		return kid
	}
	pdf := func(id uuid.UUID) db.GratiaChatAttachment {
		// No storage key: pdftotext path yields no digital text, like a scanned PDF.
		return db.GratiaChatAttachment{ID: id, UserID: u.ID, FileName: "scan.pdf", ContentType: "application/pdf"}
	}
	text := func(att db.GratiaChatAttachment) string {
		parts, err := buildEinoParts(ctx, stubAttachmentLister{atts: []db.GratiaChatAttachment{att}}, uuid.New(), "guarda")
		if err != nil {
			t.Fatal(err)
		}
		return parts[len(parts)-1].Text
	}

	pending := uuid.New()
	archive(pending, "pending", "")
	if got := text(pdf(pending)); !strings.Contains(got, "OCR is in progress") {
		t.Fatalf("pending OCR: %q", got)
	}

	done := uuid.New()
	kid := archive(done, "ready", "FINIQUITO importe 1.234,56 EUR")
	got := text(pdf(done))
	if !strings.Contains(got, "FINIQUITO importe 1.234,56 EUR") || !strings.Contains(got, "document_id="+kid.String()) {
		t.Fatalf("OCR text/doc id missing: %q", got)
	}

	img := db.GratiaChatAttachment{ID: done, UserID: u.ID, FileName: "x.txt", ContentType: "text/plain"}
	if got := text(img); !strings.Contains(got, "already saved in My Documents document_id="+kid.String()) {
		t.Fatalf("archived note missing: %q", got)
	}

	none := uuid.New()
	if got := text(pdf(none)); strings.Contains(got, "My Documents document_id") || !strings.Contains(got, "no extractable digital text") {
		t.Fatalf("unarchived scanned PDF: %q", got)
	}
}
