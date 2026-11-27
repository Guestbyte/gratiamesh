package vaultsvc

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	TypeBearer        = "bearer"
	TypeAPIKeyHeader  = "api_key_header"
	TypeBasicPassword = "basic_password"
	TypeOpaque        = "opaque"

	StatusActive   = "active"
	StatusDisabled = "disabled"

	PurposeHTTPOutbound = "http_outbound"
	PurposeMCPAuth      = "mcp_auth"
	PurposeToolConfig   = "tool_config"
	PurposeProviderKey  = "provider_key"
	PurposeConnector    = "connector"
	PurposeWebhookHMAC  = "webhook_hmac"
	PurposeSMTPPassword = "smtp_password"
	PurposeOpaque       = "opaque"

	ConsumerSandbox      = "sandbox"
	ConsumerTool         = "tool"
	ConsumerAgent        = "agent"
	ConsumerDatasource   = "datasource"
	ConsumerKnowledge    = "knowledge"
	ConsumerWebhookTrig  = "webhook_trigger"
	ConsumerWebhookSub   = "webhook_subscription"
	ConsumerAppSetting   = "app_setting"
	ConsumerLLMProvider  = "llm_provider"
)

// DestinationPolicy for http_outbound bindings.
type DestinationPolicy struct {
	Origins     []string `json:"origins"`      // https://host:port
	Methods     []string `json:"methods"`      // GET, POST, …
	PathPrefix  []string `json:"path_prefixes"`
}

func (d DestinationPolicy) Marshal() json.RawMessage {
	b, _ := json.Marshal(d)
	if len(b) == 0 {
		return []byte("{}")
	}
	return b
}

// SecretMeta is API-safe metadata (never values/ciphertext).
type SecretMeta struct {
	ID             uuid.UUID       `json:"id"`
	Name           string          `json:"name"`
	DisplayName    string          `json:"display_name"`
	CredentialType string          `json:"credential_type"`
	AuthConfig     json.RawMessage `json:"auth_config,omitempty"`
	Storage        string          `json:"storage"`
	Status         string          `json:"status"`
	HasValue       bool            `json:"has_value"`
	Version        int             `json:"version,omitempty"`
	CreatedBy      *uuid.UUID      `json:"created_by,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	LastUsedAt     *time.Time      `json:"last_used_at,omitempty"`
	BindingCount   int64           `json:"binding_count,omitempty"`
}

// CreateInput is plaintext intake for UI/CLI only.
type CreateInput struct {
	Name           string
	DisplayName    string
	CredentialType string
	AuthConfig     json.RawMessage
	Value          []byte
	ActorID        uuid.UUID
}

// RotateInput replaces the active value.
type RotateInput struct {
	SecretID uuid.UUID
	Value    []byte
	ActorID  uuid.UUID
}

// BindInput attaches a secret to a consumer.
type BindInput struct {
	SecretID      uuid.UUID
	ConsumerKind  string
	ConsumerID    uuid.UUID
	Alias         string
	Purpose       string
	Destination   DestinationPolicy
	ActorID       uuid.UUID
}

// GrantInput grants use/manage to a user/group.
type GrantInput struct {
	SecretID    uuid.UUID
	GranteeKind string
	GranteeID   uuid.UUID
	Level       string
	ActorID     uuid.UUID
}
