package tools

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
)

// ArchiveChatAttachmentBestEffort archives a chat attachment into its uploader's
// My Documents (same dedup as upsert_record). Failures are logged, never returned,
// so uploading or sending a message is never broken by archiving.
func ArchiveChatAttachmentBestEffort(ctx context.Context, q *db.Queries, att db.GratiaChatAttachment) {
	if _, err := archiveChatAttachmentFor(ctx, q, att.UserID, att); err != nil {
		log.Printf("[chat] archive attachment %s to My Documents failed: %v", att.ID, err)
	}
}

// ArchiveSessionChatAttachments archives the given attachments of a session (best effort).
func ArchiveSessionChatAttachments(ctx context.Context, q *db.Queries, sessionID uuid.UUID, ids []uuid.UUID) {
	for _, id := range ids {
		att, err := q.GetChatAttachmentForSession(ctx, db.GetChatAttachmentForSessionParams{ID: id, SessionID: sessionID})
		if err != nil {
			continue
		}
		ArchiveChatAttachmentBestEffort(ctx, q, att)
	}
}

// RunArchiveChatAttachmentsCLI backfills My Documents with existing chat attachments.
//
//	gratia archive-chat-attachments -user <uuid> [-agent <uuid>] [-attachment <uuid>] [-dry-run]
func RunArchiveChatAttachmentsCLI(args []string) int {
	fs := flag.NewFlagSet("archive-chat-attachments", flag.ContinueOnError)
	user := fs.String("user", "", "owner user UUID (required)")
	agent := fs.String("agent", "", "only sessions of this agent UUID")
	attachment := fs.String("attachment", "", "only this attachment UUID")
	dryRun := fs.Bool("dry-run", false, "list what would be archived without writing")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	userID, err := uuid.Parse(*user)
	if err != nil {
		fmt.Println("invalid or missing -user")
		return 2
	}
	agentID, attID := uuid.Nil, uuid.Nil
	if *agent != "" {
		if agentID, err = uuid.Parse(*agent); err != nil {
			fmt.Println("invalid -agent")
			return 2
		}
	}
	if *attachment != "" {
		if attID, err = uuid.Parse(*attachment); err != nil {
			fmt.Println("invalid -attachment")
			return 2
		}
	}
	ctx := context.Background()
	if err := db.Connect(); err != nil {
		fmt.Println("database connect failed:", err)
		return 1
	}
	defer db.Close()
	if err := storage.InitFromEnv(ctx); err != nil {
		fmt.Println("storage init failed:", err)
		return 1
	}
	failed, err := backfillChatAttachments(ctx, db.New(db.Pool), userID, agentID, attID, *dryRun, fs.Output())
	if err != nil {
		fmt.Println("backfill failed:", err)
		return 1
	}
	if failed > 0 {
		return 1
	}
	return 0
}

func backfillChatAttachments(ctx context.Context, q *db.Queries, userID, agentID, attID uuid.UUID, dryRun bool, out io.Writer) (int, error) {
	rows, err := db.Pool.Query(ctx, `
		SELECT a.id, a.session_id
		FROM gratia.chat_attachments a
		JOIN gratia.chat_sessions s ON s.id = a.session_id
		WHERE a.user_id = $1
		  AND ($2::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR s.agent_id = $2)
		  AND ($3::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR a.id = $3)
		ORDER BY a.created_at`, userID, agentID, attID)
	if err != nil {
		return 0, err
	}
	type ref struct{ id, session uuid.UUID }
	var refs []ref
	for rows.Next() {
		var r ref
		if err := rows.Scan(&r.id, &r.session); err != nil {
			rows.Close()
			return 0, err
		}
		refs = append(refs, r)
	}
	rows.Close()

	archived, skipped, failed := 0, 0, 0
	for _, r := range refs {
		var exists bool
		if err := db.Pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM gratia.knowledge k
			JOIN gratia.knowledge_documents d ON d.knowledge_id = k.id
			WHERE k.owner_user_id = $1 AND d.source_uri = $2)`,
			userID, "chat-attachment://"+r.id.String()).Scan(&exists); err != nil {
			return failed, err
		}
		if exists {
			skipped++
			fmt.Fprintf(out, "already archived attachment=%s\n", r.id)
			continue
		}
		if dryRun {
			archived++
			fmt.Fprintf(out, "would archive attachment=%s session=%s\n", r.id, r.session)
			continue
		}
		att, err := q.GetChatAttachmentForSession(ctx, db.GetChatAttachmentForSessionParams{ID: r.id, SessionID: r.session})
		if err == nil {
			_, err = archiveChatAttachmentFor(ctx, q, userID, att)
		}
		if err != nil {
			failed++
			fmt.Fprintf(out, "failed attachment=%s: %v\n", r.id, err)
			continue
		}
		archived++
		fmt.Fprintf(out, "archived attachment=%s session=%s\n", r.id, r.session)
	}
	fmt.Fprintf(out, "total=%d archived=%d already=%d failed=%d dry_run=%t\n", len(refs), archived, skipped, failed, dryRun)
	return failed, nil
}
