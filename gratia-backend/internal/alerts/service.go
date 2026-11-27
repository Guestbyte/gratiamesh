package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/vaultresolve"
)

// Service fires and delivers platform alerts.
type Service struct {
	Q *db.Queries
}

// FireInput describes a new alert attempt.
type FireInput struct {
	Kind         string
	Severity     string
	ResourceType string
	ResourceID   string
	DedupeKey    string
	Recipients   Recipients
	Payload      map[string]any
	Subject      string
	Body         string
}

// PublicBaseURL returns the UI origin for deep-links in emails.
func PublicBaseURL() string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("GRATIA_PUBLIC_BASE_URL")), "/"); v != "" {
		return v
	}
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("GRATIA_API_PUBLIC_BASE_URL")), "/"); v != "" {
		return v
	}
	return "https://gratiamesh.local"
}

// ResolveEmails expands roles + explicit emails (D8).
func (s Service) ResolveEmails(ctx context.Context, r Recipients) ([]string, error) {
	r = NormalizeRecipients(r)
	seen := map[string]struct{}{}
	var out []string
	add := func(e string) {
		e = strings.TrimSpace(strings.ToLower(e))
		if e == "" {
			return
		}
		if _, ok := seen[e]; ok {
			return
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	for _, e := range r.Emails {
		add(e)
	}
	if s.Q == nil {
		return out, nil
	}
	for _, role := range r.Roles {
		emails, err := s.Q.ListEnabledUserEmailsByRoleName(ctx, role)
		if err != nil {
			return nil, fmt.Errorf("resolve role %s: %w", role, err)
		}
		for _, e := range emails {
			add(e)
		}
	}
	return out, nil
}

// SMTPFromSettings builds SMTPConfig from app_settings row.
func SMTPFromSettings(row db.GratiaAppSetting) (SMTPConfig, error) {
	var (
		pass string
		err  error
	)
	if vaultresolve.HasRef(row.SmtpPasswordVaultID) {
		pass, _, err = vaultresolve.OpenRef(context.Background(), vaultresolve.Pool(), row.SmtpPasswordVaultID)
	} else {
		pass, err = DecryptSMTPPassword(row.SmtpPasswordEnc)
	}
	if err != nil {
		return SMTPConfig{}, err
	}
	port := int(row.SmtpPort)
	if port <= 0 {
		port = 587
	}
	return SMTPConfig{
		Host:     row.SmtpHost,
		Port:     port,
		TLS:      row.SmtpTLS,
		From:     row.SmtpFrom,
		Username: row.SmtpUsername,
		Password: pass,
	}, nil
}

// Fire creates a firing (deduped) and attempts SMTP delivery. Never returns
// an error that should fail the domain job — logs and records status instead.
func (s Service) Fire(ctx context.Context, in FireInput) {
	if s.Q == nil {
		return
	}
	if in.Severity == "" {
		in.Severity = SeverityWarning
	}
	if in.DedupeKey == "" {
		in.DedupeKey = fmt.Sprintf("%s:%s:%s:%d", in.Kind, in.ResourceType, in.ResourceID, time.Now().UTC().UnixNano())
	}

	if existing, err := s.Q.GetAlertFiringByDedupeKey(ctx, in.DedupeKey); err == nil && existing.ID != uuid.Nil {
		return // already fired
	} else if err != nil && !isNoRows(err) {
		log.Printf("[alerts] dedupe lookup: %v", err)
		return
	}

	emails, err := s.ResolveEmails(ctx, in.Recipients)
	if err != nil {
		log.Printf("[alerts] resolve recipients: %v", err)
		emails = nil
	}
	recipientsJSON, _ := json.Marshal(emails)
	payloadJSON, _ := json.Marshal(in.Payload)
	if payloadJSON == nil {
		payloadJSON = []byte("{}")
	}

	settings, err := s.Q.GetAppSettings(ctx)
	if err != nil {
		log.Printf("[alerts] get settings: %v", err)
		return
	}

	status := StatusPending
	skipReason := ""
	errMsg := ""
	var sentAt pgtype.Timestamptz

	if !SMTPConfigured(settings.SmtpHost, settings.SmtpFrom) {
		status = StatusSkipped
		skipReason = SkipNoSMTP
	} else if len(emails) == 0 {
		status = StatusSkipped
		skipReason = SkipNoRecipients
	} else {
		cfg, cerr := SMTPFromSettings(settings)
		if cerr != nil {
			status = StatusFailed
			errMsg = cerr.Error()
		} else {
			ch := SMTPChannel{Cfg: cfg}
			if sendErr := ch.Send(Message{To: emails, Subject: in.Subject, Body: in.Body}); sendErr != nil {
				status = StatusFailed
				errMsg = sendErr.Error()
				log.Printf("[alerts] smtp send kind=%s: %v", in.Kind, sendErr)
			} else {
				status = StatusSent
				sentAt = pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
			}
		}
	}

	row, err := s.Q.InsertAlertFiring(ctx, db.InsertAlertFiringParams{
		Kind:         in.Kind,
		Severity:     in.Severity,
		ResourceType: in.ResourceType,
		ResourceID:   in.ResourceID,
		DedupeKey:    in.DedupeKey,
		Status:       status,
		SkipReason:   skipReason,
		Channel:      ChannelSMTP,
		Recipients:   recipientsJSON,
		Payload:      payloadJSON,
		ErrorMessage: errMsg,
		SentAt:       sentAt,
	})
	if err != nil {
		// Unique violation = concurrent dedupe
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return
		}
		log.Printf("[alerts] insert firing: %v", err)
		return
	}

	audit.Record(ctx, s.Q, audit.Event{
		Action:       "create",
		ResourceType: "alert_firing",
		ResourceID:   row.ID.String(),
		ResourceName: in.Kind,
		Summary:      fmt.Sprintf("alert %s status=%s", in.Kind, status),
		Detail: map[string]any{
			"kind":        in.Kind,
			"status":      status,
			"skip_reason": skipReason,
			"resource":    in.ResourceType + ":" + in.ResourceID,
		},
	})
}

// TestChannel sends a test email and records a firing row.
func (s Service) TestChannel(ctx context.Context, to string) error {
	if s.Q == nil {
		return fmt.Errorf("alerts: no queries")
	}
	settings, err := s.Q.GetAppSettings(ctx)
	if err != nil {
		return err
	}
	if !SMTPConfigured(settings.SmtpHost, settings.SmtpFrom) {
		return fmt.Errorf("SMTP is not configured (host and from required)")
	}
	to = strings.TrimSpace(strings.ToLower(to))
	if to == "" {
		emails, rerr := s.ResolveEmails(ctx, ParseRecipients(settings.AlertDefaultRecipients))
		if rerr != nil {
			return rerr
		}
		if len(emails) == 0 {
			return fmt.Errorf("no test recipient: set to= or alert recipients")
		}
		to = emails[0]
	}
	cfg, err := SMTPFromSettings(settings)
	if err != nil {
		return err
	}
	body := fmt.Sprintf("GratiaMesh SMTP test at %s\n\nIf you received this, the alerts channel is working.\n",
		time.Now().UTC().Format(time.RFC3339))
	sendErr := (SMTPChannel{Cfg: cfg}).Send(Message{
		To:      []string{to},
		Subject: "[GratiaMesh] SMTP channel test",
		Body:    body,
	})
	status := StatusSent
	errMsg := ""
	var sentAt pgtype.Timestamptz
	if sendErr != nil {
		status = StatusFailed
		errMsg = sendErr.Error()
	} else {
		sentAt = pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	}
	recipientsJSON, _ := json.Marshal([]string{to})
	payloadJSON, _ := json.Marshal(map[string]any{"to": to})
	_, _ = s.Q.InsertAlertFiring(ctx, db.InsertAlertFiringParams{
		Kind:         KindChannelTest,
		Severity:     SeverityInfo,
		ResourceType: "app_settings",
		ResourceID:   "singleton",
		DedupeKey:    fmt.Sprintf("%s:%s:%s", KindChannelTest, to, uuid.New().String()),
		Status:       status,
		SkipReason:   "",
		Channel:      ChannelSMTP,
		Recipients:   recipientsJSON,
		Payload:      payloadJSON,
		ErrorMessage: errMsg,
		SentAt:       sentAt,
	})
	return sendErr
}

func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
