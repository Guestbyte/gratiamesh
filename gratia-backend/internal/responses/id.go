package responses

import (
	"strings"

	"github.com/google/uuid"
)

const (
	publicResponsePrefix     = "resp_"
	publicConversationPrefix = "conv_"
)

// NewPublicResponseID returns a client-facing response id (resp_*).
func NewPublicResponseID() string {
	return publicResponsePrefix + strings.ReplaceAll(uuid.New().String(), "-", "")
}

// NewPublicConversationID returns a client-facing conversation id (conv_*).
func NewPublicConversationID() string {
	return publicConversationPrefix + strings.ReplaceAll(uuid.New().String(), "-", "")
}

// IsGratiaResponseID reports whether id is stored locally in response_records.
func IsGratiaResponseID(id string) bool {
	return strings.HasPrefix(strings.TrimSpace(id), publicResponsePrefix)
}

// IsGratiaConversationID reports whether id is stored locally in conversations.
func IsGratiaConversationID(id string) bool {
	return strings.HasPrefix(strings.TrimSpace(id), publicConversationPrefix)
}
