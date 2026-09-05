package alerts

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"

	"gratia/internal/webhooks"
)

// Message is a channel delivery payload.
type Message struct {
	To      []string
	Subject string
	Body    string
}

// Channel sends notifications.
type Channel interface {
	Send(msg Message) error
}

// SMTPConfig is instance SMTP settings.
type SMTPConfig struct {
	Host     string
	Port     int
	TLS      bool
	From     string
	Username string
	Password string // plaintext (decrypted)
}

// SMTPChannel delivers via net/smtp.
type SMTPChannel struct {
	Cfg SMTPConfig
}

// Send implements Channel.
func (c SMTPChannel) Send(msg Message) error {
	if len(msg.To) == 0 {
		return fmt.Errorf("alerts: no recipients")
	}
	host := strings.TrimSpace(c.Cfg.Host)
	if host == "" {
		return fmt.Errorf("alerts: smtp host empty")
	}
	from := strings.TrimSpace(c.Cfg.From)
	if from == "" {
		return fmt.Errorf("alerts: smtp from empty")
	}
	port := c.Cfg.Port
	if port <= 0 {
		port = 587
	}
	addr := fmt.Sprintf("%s:%d", host, port)

	headers := []string{
		"From: " + from,
		"To: " + strings.Join(msg.To, ", "),
		"Subject: " + sanitizeHeader(msg.Subject),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
	}
	body := strings.Join(headers, "\r\n") + "\r\n\r\n" + msg.Body

	var auth smtp.Auth
	if strings.TrimSpace(c.Cfg.Username) != "" {
		auth = smtp.PlainAuth("", c.Cfg.Username, c.Cfg.Password, host)
	}

	if c.Cfg.TLS {
		return sendSTARTTLS(addr, host, auth, from, msg.To, []byte(body))
	}
	return smtp.SendMail(addr, auth, from, msg.To, []byte(body))
}

func sendSTARTTLS(addr, host string, auth smtp.Auth, from string, to []string, msg []byte) error {
	conn, err := net.DialTimeout("tcp", addr, 15*time.Second)
	if err != nil {
		return fmt.Errorf("alerts: dial smtp: %w", err)
	}
	defer conn.Close()
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("alerts: smtp client: %w", err)
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		cfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
		if err := client.StartTLS(cfg); err != nil {
			return fmt.Errorf("alerts: starttls: %w", err)
		}
	}
	if auth != nil {
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(auth); err != nil {
				return fmt.Errorf("alerts: smtp auth: %w", err)
			}
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, rcpt := range to {
		if err := client.Rcpt(rcpt); err != nil {
			return err
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func sanitizeHeader(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// EncryptSMTPPassword seals a password for app_settings.smtp_password_enc.
func EncryptSMTPPassword(plain string) ([]byte, error) {
	if strings.TrimSpace(plain) == "" {
		return nil, nil
	}
	return webhooks.EncryptSecret(plain)
}

// DecryptSMTPPassword opens smtp_password_enc.
func DecryptSMTPPassword(enc []byte) (string, error) {
	if len(enc) == 0 {
		return "", nil
	}
	return webhooks.DecryptSecret(enc)
}
