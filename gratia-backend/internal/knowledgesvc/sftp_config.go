package knowledgesvc

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	SFTPBlobRemote = "remote"
	SFTPBlobMirror = "mirror"
	SFTPAckDelete  = "delete"
	SFTPAckMove    = "move"
)

// SFTPInlineConfig is stored on knowledge.sftp_inline_config (+ sealed secrets).
type SFTPInlineConfig struct {
	Host                string `json:"host"`
	Port                int    `json:"port,omitempty"`
	Username            string `json:"username"`
	Password            string `json:"password,omitempty"`
	PrivateKey          string `json:"private_key,omitempty"`
	Passphrase          string `json:"passphrase,omitempty"`
	HostKeyPolicy       string `json:"host_key_policy,omitempty"` // accept_new | pin
	HostKeyFingerprint  string `json:"host_key_fingerprint,omitempty"`
	RemotePath          string `json:"remote_path"`
	FilePattern         string `json:"file_pattern,omitempty"`
	BlobMode            string `json:"blob_mode"` // remote | mirror
	Ack                 string `json:"ack,omitempty"`
	RemoteDonePath      string `json:"remote_done_path,omitempty"`
	ArchiveAfterDays    int    `json:"archive_after_days,omitempty"`
	ArchiveMaxBytes     int64  `json:"archive_max_bytes,omitempty"`
	ArchiveAction       string `json:"archive_action,omitempty"` // delete | prefix
}

// ParseSFTPInlineConfig unmarshals and validates.
func ParseSFTPInlineConfig(raw []byte) (*SFTPInlineConfig, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("sftp_inline_config required")
	}
	var cfg SFTPInlineConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("invalid sftp_inline_config: %w", err)
	}
	if err := ValidateSFTPInlineConfig(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ValidateSFTPInlineConfig normalizes and checks required fields.
func ValidateSFTPInlineConfig(cfg *SFTPInlineConfig) error {
	if cfg == nil {
		return fmt.Errorf("sftp config is nil")
	}
	cfg.Host = strings.TrimSpace(cfg.Host)
	cfg.Username = strings.TrimSpace(cfg.Username)
	cfg.Password = strings.TrimSpace(cfg.Password)
	cfg.PrivateKey = strings.TrimSpace(cfg.PrivateKey)
	cfg.Passphrase = strings.TrimSpace(cfg.Passphrase)
	cfg.HostKeyPolicy = strings.ToLower(strings.TrimSpace(cfg.HostKeyPolicy))
	cfg.HostKeyFingerprint = strings.TrimSpace(cfg.HostKeyFingerprint)
	cfg.RemotePath = strings.TrimSpace(cfg.RemotePath)
	cfg.FilePattern = strings.TrimSpace(cfg.FilePattern)
	cfg.BlobMode = strings.ToLower(strings.TrimSpace(cfg.BlobMode))
	cfg.Ack = strings.ToLower(strings.TrimSpace(cfg.Ack))
	cfg.RemoteDonePath = strings.TrimSpace(cfg.RemoteDonePath)
	cfg.ArchiveAction = strings.ToLower(strings.TrimSpace(cfg.ArchiveAction))

	if cfg.Host == "" {
		return fmt.Errorf("host required")
	}
	if cfg.Port <= 0 {
		cfg.Port = 22
	}
	if cfg.Port > 65535 {
		return fmt.Errorf("invalid port")
	}
	if cfg.Username == "" {
		return fmt.Errorf("username required")
	}
	if cfg.Password == "" && cfg.PrivateKey == "" {
		return fmt.Errorf("password or private_key required")
	}
	if cfg.RemotePath == "" {
		return fmt.Errorf("remote_path required")
	}
	if cfg.FilePattern == "" {
		cfg.FilePattern = "*"
	}
	if cfg.HostKeyPolicy == "" {
		cfg.HostKeyPolicy = "accept_new"
	}
	if cfg.HostKeyPolicy != "accept_new" && cfg.HostKeyPolicy != "pin" {
		return fmt.Errorf("host_key_policy must be accept_new or pin")
	}
	if cfg.HostKeyPolicy == "pin" && cfg.HostKeyFingerprint == "" {
		return fmt.Errorf("host_key_fingerprint required when host_key_policy=pin")
	}
	if cfg.BlobMode == "" {
		cfg.BlobMode = SFTPBlobRemote
	}
	if cfg.BlobMode != SFTPBlobRemote && cfg.BlobMode != SFTPBlobMirror {
		return fmt.Errorf("blob_mode must be remote or mirror")
	}
	if cfg.BlobMode == SFTPBlobMirror {
		if cfg.Ack == "" {
			cfg.Ack = SFTPAckDelete
		}
		if cfg.Ack != SFTPAckDelete && cfg.Ack != SFTPAckMove {
			return fmt.Errorf("ack must be delete or move for mirror mode")
		}
		if cfg.Ack == SFTPAckMove && cfg.RemoteDonePath == "" {
			return fmt.Errorf("remote_done_path required when ack=move")
		}
		if cfg.ArchiveAction == "" {
			cfg.ArchiveAction = "delete"
		}
		if cfg.ArchiveAction != "delete" && cfg.ArchiveAction != "prefix" {
			return fmt.Errorf("archive_action must be delete or prefix")
		}
		if cfg.ArchiveAfterDays < 0 {
			return fmt.Errorf("archive_after_days must be >= 0")
		}
		if cfg.ArchiveMaxBytes < 0 {
			return fmt.Errorf("archive_max_bytes must be >= 0")
		}
	} else {
		cfg.Ack = ""
		cfg.RemoteDonePath = ""
	}
	return nil
}

// MergeInlineSFTPConfig overlays patch onto existing config (keeps secrets if patch omits them).
func MergeInlineSFTPConfig(existing []byte, patch json.RawMessage) ([]byte, error) {
	var base, delta SFTPInlineConfig
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &base); err != nil {
			return nil, err
		}
	}
	if len(patch) > 0 {
		if err := json.Unmarshal(patch, &delta); err != nil {
			return nil, err
		}
	}
	if v := strings.TrimSpace(delta.Host); v != "" {
		base.Host = v
	}
	if delta.Port > 0 {
		base.Port = delta.Port
	}
	if v := strings.TrimSpace(delta.Username); v != "" {
		base.Username = v
	}
	if v := strings.TrimSpace(delta.Password); v != "" {
		base.Password = v
	}
	if v := strings.TrimSpace(delta.PrivateKey); v != "" {
		base.PrivateKey = v
	}
	if v := strings.TrimSpace(delta.Passphrase); v != "" {
		base.Passphrase = v
	}
	if v := strings.TrimSpace(delta.HostKeyPolicy); v != "" {
		base.HostKeyPolicy = v
	}
	if v := strings.TrimSpace(delta.HostKeyFingerprint); v != "" {
		base.HostKeyFingerprint = v
	}
	if v := strings.TrimSpace(delta.RemotePath); v != "" {
		base.RemotePath = v
	}
	if v := strings.TrimSpace(delta.FilePattern); v != "" {
		base.FilePattern = v
	}
	if v := strings.TrimSpace(delta.BlobMode); v != "" {
		base.BlobMode = v
	}
	if v := strings.TrimSpace(delta.Ack); v != "" {
		base.Ack = v
	}
	if v := strings.TrimSpace(delta.RemoteDonePath); v != "" {
		base.RemoteDonePath = v
	}
	if delta.ArchiveAfterDays != 0 || (len(patch) > 0 && strings.Contains(string(patch), "archive_after_days")) {
		base.ArchiveAfterDays = delta.ArchiveAfterDays
	}
	if delta.ArchiveMaxBytes != 0 || (len(patch) > 0 && strings.Contains(string(patch), "archive_max_bytes")) {
		base.ArchiveMaxBytes = delta.ArchiveMaxBytes
	}
	if v := strings.TrimSpace(delta.ArchiveAction); v != "" {
		base.ArchiveAction = v
	}
	return json.Marshal(base)
}

// MatchSFTPFilePattern matches basename against collection glob.
func MatchSFTPFilePattern(name, pattern string) bool {
	return MatchMicrosoft365FilePattern(name, pattern)
}
