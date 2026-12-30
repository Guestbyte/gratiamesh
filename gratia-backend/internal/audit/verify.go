package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// VerifyResult summarizes an audit_events hash-chain check.
type VerifyResult struct {
	OK           bool
	Checked      int64
	AnchorSeq    int64
	AnchorHash   string
	BrokenSeq    int64
	BrokenID     string
	BrokenReason string
}

// ComputeEventHash mirrors gratia.audit_event_hash() in PostgreSQL so Go verifies
// SHA-256 digests independently of the database.
func ComputeEventHash(prevHash, id, actorUserID, actorEmail, action, resourceType, resourceID, resourceName, summary, detailJSON, createdAtUTC string) string {
	payload := strings.Join([]string{
		prevHash,
		id,
		actorUserID,
		actorEmail,
		action,
		resourceType,
		resourceID,
		resourceName,
		summary,
		detailJSON,
		createdAtUTC,
	}, "\x1f")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

// VerifyChain walks gratia.audit_events in seq order, starting from the latest
// retention purge anchor (or GENESIS), and reports the first broken row if any.
func VerifyChain(ctx context.Context, pool *pgxpool.Pool) (VerifyResult, error) {
	if pool == nil {
		return VerifyResult{}, errors.New("audit verify: nil database pool")
	}

	expectedPrev := "GENESIS"
	var expectedSeq int64
	var res VerifyResult

	anchorSQL := "SELECT last_seq, last_hash FROM gratia.audit_chain_anchors ORDER BY id DESC LIMIT 1"
	err := pool.QueryRow(ctx, anchorSQL).Scan(&expectedSeq, &expectedPrev)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return VerifyResult{}, fmt.Errorf("audit verify: load anchor: %w", err)
	}
	res.AnchorSeq = expectedSeq
	res.AnchorHash = expectedPrev

	rowsSQL := strings.Join([]string{
		"SELECT seq, id::text,",
		"COALESCE(actor_user_id::text, ''),",
		"COALESCE(actor_email, ''),",
		"COALESCE(action, ''),",
		"COALESCE(resource_type, ''),",
		"COALESCE(resource_id, ''),",
		"COALESCE(resource_name, ''),",
		"COALESCE(summary, ''),",
		"COALESCE(detail, '{}'::jsonb)::text,",
		"to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"'),",
		"prev_hash, hash",
		"FROM gratia.audit_events ORDER BY seq ASC",
	}, " ")
	rows, err := pool.Query(ctx, rowsSQL)
	if err != nil {
		return VerifyResult{}, fmt.Errorf("audit verify: query rows: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			seq          int64
			id           string
			actorUserID  string
			actorEmail   string
			action       string
			resourceType string
			resourceID   string
			resourceName string
			summary      string
			detailJSON   string
			createdAtUTC string
			prevHash     string
			hash         string
		)
		if err := rows.Scan(
			&seq, &id, &actorUserID, &actorEmail, &action,
			&resourceType, &resourceID, &resourceName, &summary,
			&detailJSON, &createdAtUTC, &prevHash, &hash,
		); err != nil {
			return VerifyResult{}, fmt.Errorf("audit verify: scan row: %w", err)
		}
		res.Checked++
		if seq != expectedSeq+1 {
			res.BrokenSeq = seq
			res.BrokenID = id
			res.BrokenReason = fmt.Sprintf("sequence gap: got seq=%d want %d", seq, expectedSeq+1)
			return res, nil
		}
		if prevHash != expectedPrev {
			res.BrokenSeq = seq
			res.BrokenID = id
			res.BrokenReason = fmt.Sprintf("prev_hash mismatch: got %q want %q", prevHash, expectedPrev)
			return res, nil
		}
		wantHash := ComputeEventHash(
			prevHash, id, actorUserID, actorEmail, action,
			resourceType, resourceID, resourceName, summary,
			detailJSON, createdAtUTC,
		)
		if hash != wantHash {
			res.BrokenSeq = seq
			res.BrokenID = id
			res.BrokenReason = fmt.Sprintf("hash mismatch: got %q want %q", hash, wantHash)
			return res, nil
		}
		expectedSeq = seq
		expectedPrev = hash
	}
	if err := rows.Err(); err != nil {
		return VerifyResult{}, fmt.Errorf("audit verify: iterate rows: %w", err)
	}

	res.OK = true
	return res, nil
}

// RunVerifyCLI implements "gratia audit-verify".
func RunVerifyCLI(args []string) int {
	fs := flag.NewFlagSet("audit-verify", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	ctx := context.Background()
	if err := db.Connect(); err != nil {
		fmt.Fprintf(os.Stderr, "audit-verify: db init: %v\n", err)
		return 1
	}
	defer db.Close()

	res, err := VerifyChain(ctx, db.Pool)
	if err != nil {
		fmt.Fprintf(os.Stderr, "audit-verify: %v\n", err)
		return 1
	}
	if !res.OK {
		fmt.Fprintf(os.Stderr, "FAIL audit chain broken at seq=%d id=%s: %s (checked=%d anchor_seq=%d)\n",
			res.BrokenSeq, res.BrokenID, res.BrokenReason, res.Checked, res.AnchorSeq)
		return 1
	}
	fmt.Printf("OK audit chain verified: checked=%d anchor_seq=%d\n", res.Checked, res.AnchorSeq)
	return 0
}
