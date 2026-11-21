package knowledgesvc

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// SFTPObject is a listed remote file.
type SFTPObject struct {
	Path string // absolute remote path
	Rel  string // path relative to remote_path
	Size int64
	Mod  time.Time
}

// DialSFTP opens an SSH+SFTP session from inline config.
func DialSFTP(cfg *SFTPInlineConfig) (*sftp.Client, *ssh.Client, error) {
	if cfg == nil {
		return nil, nil, fmt.Errorf("sftp config is nil")
	}
	auth, err := sftpAuthMethods(cfg)
	if err != nil {
		return nil, nil, err
	}
	hostKeyCallback, err := sftpHostKeyCallback(cfg)
	if err != nil {
		return nil, nil, err
	}
	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	sshCfg := &ssh.ClientConfig{
		User:            cfg.Username,
		Auth:            auth,
		HostKeyCallback: hostKeyCallback,
		Timeout:         30 * time.Second,
	}
	sshClient, err := ssh.Dial("tcp", addr, sshCfg)
	if err != nil {
		return nil, nil, fmt.Errorf("ssh dial: %w", err)
	}
	sftpClient, err := sftp.NewClient(sshClient)
	if err != nil {
		_ = sshClient.Close()
		return nil, nil, fmt.Errorf("sftp client: %w", err)
	}
	return sftpClient, sshClient, nil
}

func sftpAuthMethods(cfg *SFTPInlineConfig) ([]ssh.AuthMethod, error) {
	var methods []ssh.AuthMethod
	if cfg.PrivateKey != "" {
		var signer ssh.Signer
		var err error
		if cfg.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cfg.PrivateKey), []byte(cfg.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(cfg.PrivateKey))
		}
		if err != nil {
			return nil, fmt.Errorf("parse private_key: %w", err)
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}
	if cfg.Password != "" {
		methods = append(methods, ssh.Password(cfg.Password))
	}
	if len(methods) == 0 {
		return nil, fmt.Errorf("no auth method")
	}
	return methods, nil
}

func sftpHostKeyCallback(cfg *SFTPInlineConfig) (ssh.HostKeyCallback, error) {
	switch cfg.HostKeyPolicy {
	case "pin":
		want := normalizeFingerprint(cfg.HostKeyFingerprint)
		return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			got := sshFingerprintSHA256(key)
			if got != want && normalizeFingerprint(got) != want {
				return fmt.Errorf("host key fingerprint mismatch")
			}
			return nil
		}, nil
	default: // accept_new — ponytail: no known_hosts file; accept any (dev-friendly)
		return ssh.InsecureIgnoreHostKey(), nil
	}
}

func sshFingerprintSHA256(key ssh.PublicKey) string {
	sum := sha256.Sum256(key.Marshal())
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

func normalizeFingerprint(fp string) string {
	fp = strings.TrimSpace(fp)
	fp = strings.TrimPrefix(fp, "SHA256:")
	return strings.ToLower(strings.TrimRight(fp, "="))
}

// ListSFTPPage walks remote_path and returns one page of files (offset-based).
func ListSFTPPage(client *sftp.Client, remotePath string, offset, pageSize int) ([]SFTPObject, int, error) {
	if client == nil {
		return nil, 0, fmt.Errorf("sftp client is nil")
	}
	if pageSize <= 0 {
		pageSize = 100
	}
	if offset < 0 {
		offset = 0
	}
	remotePath = path.Clean(remotePath)
	var out []SFTPObject
	idx := 0
	next := -1
	walker := client.Walk(remotePath)
	for walker.Step() {
		if err := walker.Err(); err != nil {
			continue
		}
		fi := walker.Stat()
		if fi == nil || fi.IsDir() {
			continue
		}
		if idx < offset {
			idx++
			continue
		}
		if len(out) >= pageSize {
			next = idx
			break
		}
		full := walker.Path()
		rel := strings.TrimPrefix(full, remotePath)
		rel = strings.TrimPrefix(rel, "/")
		out = append(out, SFTPObject{
			Path: full,
			Rel:  rel,
			Size: fi.Size(),
			Mod:  fi.ModTime(),
		})
		idx++
	}
	if next < 0 {
		return out, 0, nil
	}
	return out, next, nil
}

// ListAllSFTPPaths returns every file path under remote_path (for tombstone).
func ListAllSFTPPaths(client *sftp.Client, remotePath string) (map[string]struct{}, error) {
	present := map[string]struct{}{}
	remotePath = path.Clean(remotePath)
	walker := client.Walk(remotePath)
	for walker.Step() {
		if err := walker.Err(); err != nil {
			continue
		}
		fi := walker.Stat()
		if fi == nil || fi.IsDir() {
			continue
		}
		present[walker.Path()] = struct{}{}
	}
	return present, nil
}

// DownloadSFTPFile reads a remote file fully into memory.
func DownloadSFTPFile(ctx context.Context, client *sftp.Client, remotePath string) ([]byte, error) {
	_ = ctx
	f, err := client.Open(remotePath)
	if err != nil {
		return nil, fmt.Errorf("sftp open: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("sftp read: %w", err)
	}
	return data, nil
}

// AckSFTPFile deletes or moves a remote file after successful mirror.
func AckSFTPFile(client *sftp.Client, cfg *SFTPInlineConfig, remotePath string) error {
	if client == nil || cfg == nil {
		return fmt.Errorf("sftp ack: nil client/config")
	}
	switch cfg.Ack {
	case SFTPAckMove:
		destDir := path.Clean(cfg.RemoteDonePath)
		if err := client.MkdirAll(destDir); err != nil && !os.IsExist(err) {
			// MkdirAll may return other errors if exists — ignore Exist-like
			_ = err
		}
		dest := path.Join(destDir, path.Base(remotePath))
		if err := client.Rename(remotePath, dest); err != nil {
			return fmt.Errorf("sftp move ack: %w", err)
		}
		return nil
	default:
		if err := client.Remove(remotePath); err != nil {
			return fmt.Errorf("sftp delete ack: %w", err)
		}
		return nil
	}
}
