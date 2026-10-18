package platformassist

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed catalog.json
var catalogJSON []byte

type catalogToolConfig struct {
	Action      string                 `json:"action"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

type catalogTool struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Enabled     bool               `json:"enabled"`
	Config      catalogToolConfig  `json:"config"`
}

type catalogAgent struct {
	Indicator       string          `json:"indicator"`
	Name            string          `json:"name"`
	AgentType       string          `json:"agent_type"`
	Description     string          `json:"description"`
	Temperature     *float64        `json:"temperature"`
	ChatMemoryLimit *int            `json:"chat_memory_limit"`
	SystemPrompt    string          `json:"system_prompt"`
	PreferredLLM    string          `json:"preferred_llm"`
	ContextPolicy   json.RawMessage `json:"context_policy"`
}

type catalog struct {
	Tools      []catalogTool `json:"tools"`
	Agent      catalogAgent  `json:"agent"`
	ToolGroups []string      `json:"tool_groups"`
}

func loadCatalog() (catalog, error) {
	var c catalog
	if err := json.Unmarshal(catalogJSON, &c); err != nil {
		return catalog{}, fmt.Errorf("platformassist: parse catalog: %w", err)
	}
	if c.Agent.Indicator == "" {
		c.Agent.Indicator = Indicator
	}
	if c.Agent.Name == "" {
		c.Agent.Name = "GratiaMesh Assistant"
	}
	if c.Agent.AgentType == "" {
		c.Agent.AgentType = "leaf"
	}
	if len(c.ToolGroups) == 0 {
		c.ToolGroups = []string{"gratia-platform-read", "gratia-platform-write"}
	}
	return c, nil
}
