package handlers

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultBrandingAvatarEmbedded(t *testing.T) {
	require.NotEmpty(t, defaultBrandingAvatar, "Grati default avatar must be go:embed'd")
	require.True(t, bytes.HasPrefix(defaultBrandingAvatar, []byte{0x89, 'P', 'N', 'G'}), "default avatar must be PNG")
	require.Equal(t, "image/png", defaultBrandingAvatarMIME)
	require.Greater(t, len(defaultBrandingAvatar), 1024)
	require.Equal(t, "/api/v1/branding/avatar", publicBrandingAvatarPath)
}
