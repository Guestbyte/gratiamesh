package knowledgesvc

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateSFTPInlineConfig_remoteDefault(t *testing.T) {
	cfg := &SFTPInlineConfig{
		Host:       "sftp.example",
		Username:   "u",
		Password:   "p",
		RemotePath: "/inbox",
	}
	require.NoError(t, ValidateSFTPInlineConfig(cfg))
	require.Equal(t, SFTPBlobRemote, cfg.BlobMode)
	require.Equal(t, 22, cfg.Port)
}

func TestValidateSFTPInlineConfig_mirrorRequiresAck(t *testing.T) {
	cfg := &SFTPInlineConfig{
		Host:       "sftp.example",
		Username:   "u",
		Password:   "p",
		RemotePath: "/inbox",
		BlobMode:   SFTPBlobMirror,
		Ack:        "none",
	}
	require.Error(t, ValidateSFTPInlineConfig(cfg))

	cfg.Ack = SFTPAckMove
	require.Error(t, ValidateSFTPInlineConfig(cfg)) // missing done path

	cfg.RemoteDonePath = "/inbox/done"
	require.NoError(t, ValidateSFTPInlineConfig(cfg))
}

func TestValidateSFTPCreateInput_roundtrip(t *testing.T) {
	raw, err := json.Marshal(map[string]any{
		"host": "h", "username": "u", "password": "secret",
		"remote_path": "/r", "blob_mode": "mirror", "ack": "delete",
	})
	require.NoError(t, err)
	out, err := ValidateSFTPCreateInput(raw)
	require.NoError(t, err)
	cfg, err := ParseSFTPInlineConfig(out)
	require.NoError(t, err)
	require.Equal(t, SFTPBlobMirror, cfg.BlobMode)
	require.Equal(t, SFTPAckDelete, cfg.Ack)
}
