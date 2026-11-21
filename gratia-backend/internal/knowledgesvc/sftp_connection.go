package knowledgesvc

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// SFTPConnection is a live SFTP session + parsed config.
type SFTPConnection struct {
	Client *sftp.Client
	SSH    *ssh.Client
	Config *SFTPInlineConfig
}

// Close closes SFTP and SSH clients.
func (c *SFTPConnection) Close() {
	if c == nil {
		return
	}
	if c.Client != nil {
		_ = c.Client.Close()
	}
	if c.SSH != nil {
		_ = c.SSH.Close()
	}
}

// ResolveSFTPConnection opens SFTP for a knowledge row.
func ResolveSFTPConnection(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (*SFTPConnection, error) {
	_ = ctx
	_ = q
	if k.SourceType != "sftp" {
		return nil, fmt.Errorf("knowledge source is not sftp")
	}
	cfg, err := LoadSFTPConfig(k)
	if err != nil {
		return nil, err
	}
	client, sshClient, err := DialSFTP(cfg)
	if err != nil {
		return nil, err
	}
	return &SFTPConnection{Client: client, SSH: sshClient, Config: cfg}, nil
}

// LoadSFTPConfig opens sealed inline config for a knowledge row.
func LoadSFTPConfig(k db.GratiaKnowledge) (*SFTPInlineConfig, error) {
	opened, err := openInline(k.SftpInlineConfig, k.SftpInlineSecretEnc) // sqlc: sftp_inline_*
	if err != nil {
		return nil, fmt.Errorf("sftp_inline_config: %w", err)
	}
	return ParseSFTPInlineConfig(opened)
}

// ResolveSFTPConnectionFromProbeInput dials from raw create/probe payload.
func ResolveSFTPConnectionFromProbeInput(inlineJSON []byte) (*SFTPConnection, error) {
	cfg, err := ParseSFTPInlineConfig(inlineJSON)
	if err != nil {
		return nil, err
	}
	client, sshClient, err := DialSFTP(cfg)
	if err != nil {
		return nil, err
	}
	return &SFTPConnection{Client: client, SSH: sshClient, Config: cfg}, nil
}

// ValidateSFTPCreateInput validates create payload and returns sealed-ready JSON.
func ValidateSFTPCreateInput(inlineJSON []byte) ([]byte, error) {
	cfg, err := ParseSFTPInlineConfig(inlineJSON)
	if err != nil {
		return nil, err
	}
	return json.Marshal(cfg)
}

// OpenSFTPInlineConfig merges sealed secrets into public JSON.
func OpenSFTPInlineConfig(public, enc []byte) ([]byte, error) {
	return openInline(public, enc)
}

// SFTPSourceURI builds the document source_uri for a remote path.
func SFTPSourceURI(remotePath string) string {
	return "sftp:" + strings.TrimSpace(remotePath)
}

// SFTPRemotePathFromURI extracts the remote path from source_uri.
func SFTPRemotePathFromURI(uri string) string {
	return strings.TrimPrefix(strings.TrimSpace(uri), "sftp:")
}
