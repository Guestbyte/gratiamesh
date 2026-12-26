package configbundle

import (
	"fmt"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

// ParseArtifact unpacks a .tar.gz or encrypted blob into a Bundle.
// passphrase is required when data is GBE1-encrypted.
func ParseArtifact(data []byte, passphrase string) (*Bundle, error) {
	raw := data
	if IsEncryptedBundle(data) {
		plain, err := DecryptBundle(data, passphrase)
		if err != nil {
			return nil, err
		}
		raw = plain
	}
	files, err := Unpack(raw)
	if err != nil {
		return nil, err
	}
	return ParseFiles(files)
}

// ParseFiles builds a Bundle from an unpacked path→bytes map.
func ParseFiles(files map[string][]byte) (*Bundle, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("configbundle: empty bundle")
	}
	manifestPath := findFile(files, "manifest.yaml")
	if manifestPath == "" {
		return nil, fmt.Errorf("configbundle: missing manifest.yaml")
	}
	var man Manifest
	if err := yaml.Unmarshal(files[manifestPath], &man); err != nil {
		return nil, fmt.Errorf("configbundle: manifest: %w", err)
	}
	if man.Version == 0 {
		man.Version = SchemaVersion
	}
	if man.Version > SchemaVersion {
		return nil, fmt.Errorf("configbundle: unsupported schema version %d (max %d)", man.Version, SchemaVersion)
	}
	root := BundleRoot
	if i := strings.Index(manifestPath, "/manifest.yaml"); i > 0 {
		root = manifestPath[:i]
	}
	b := &Bundle{Manifest: man}
	if metaPath := path.Join(root, "meta.yaml"); len(files[metaPath]) > 0 {
		_ = yaml.Unmarshal(files[metaPath], &b.Meta)
	}
	if p := path.Join(root, "app_settings.yaml"); len(files[p]) > 0 {
		var def AppSettingsDef
		if err := yaml.Unmarshal(files[p], &def); err != nil {
			return nil, fmt.Errorf("configbundle: app_settings: %w", err)
		}
		b.AppSettings = &def
	}
	loadDir := func(subdir string, add func([]byte) error) error {
		prefix := path.Join(root, subdir) + "/"
		for fp, body := range files {
			if !strings.HasPrefix(fp, prefix) || !strings.HasSuffix(fp, ".yaml") {
				continue
			}
			if err := add(body); err != nil {
				return fmt.Errorf("configbundle: %s: %w", fp, err)
			}
		}
		return nil
	}
	if err := loadDir("llms", func(body []byte) error {
		var d LLMDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.LLMs = append(b.LLMs, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("agents", func(body []byte) error {
		var d AgentDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.Agents = append(b.Agents, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("tools", func(body []byte) error {
		var d ToolDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.Tools = append(b.Tools, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("tool_groups", func(body []byte) error {
		var d ToolGroupDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.ToolGroups = append(b.ToolGroups, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("mcp_servers", func(body []byte) error {
		var d MCPServerDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.MCPServers = append(b.MCPServers, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("sandboxes", func(body []byte) error {
		var d SandboxDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.Sandboxes = append(b.Sandboxes, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("knowledge", func(body []byte) error {
		var d KnowledgeDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.Knowledge = append(b.Knowledge, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("datasources", func(body []byte) error {
		var d DatasourceDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.Datasources = append(b.Datasources, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("data_retrievers", func(body []byte) error {
		var d DataRetrieverDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.DataRetrievers = append(b.DataRetrievers, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("data_products", func(body []byte) error {
		var d DataProductDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.DataProducts = append(b.DataProducts, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("glossary", func(body []byte) error {
		var d GlossaryDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.Glossary = append(b.Glossary, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := loadDir("oauth_clients", func(body []byte) error {
		var d OAuthClientDef
		if err := yaml.Unmarshal(body, &d); err != nil {
			return err
		}
		b.OAuthClients = append(b.OAuthClients, d)
		return nil
	}); err != nil {
		return nil, err
	}
	return b, nil
}

func findFile(files map[string][]byte, base string) string {
	want := "/" + base
	for p := range files {
		if p == base || strings.HasSuffix(p, want) {
			return p
		}
	}
	return ""
}

// BundleToInventory copies defs into an Inventory.
func BundleToInventory(b *Bundle) Inventory {
	if b == nil {
		return Inventory{}
	}
	return Inventory{
		AppSettings:    b.AppSettings,
		LLMs:           append([]LLMDef(nil), b.LLMs...),
		Agents:         append([]AgentDef(nil), b.Agents...),
		Tools:          append([]ToolDef(nil), b.Tools...),
		ToolGroups:     append([]ToolGroupDef(nil), b.ToolGroups...),
		MCPServers:     append([]MCPServerDef(nil), b.MCPServers...),
		Sandboxes:      append([]SandboxDef(nil), b.Sandboxes...),
		Knowledge:      append([]KnowledgeDef(nil), b.Knowledge...),
		Datasources:    append([]DatasourceDef(nil), b.Datasources...),
		DataRetrievers: append([]DataRetrieverDef(nil), b.DataRetrievers...),
		DataProducts:   append([]DataProductDef(nil), b.DataProducts...),
		Glossary:       append([]GlossaryDef(nil), b.Glossary...),
		OAuthClients:   append([]OAuthClientDef(nil), b.OAuthClients...),
	}
}
