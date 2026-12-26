package configbundle

import (
	"fmt"
	"path"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// BuildBundle turns a selected inventory into a Bundle with manifest/meta.
func BuildBundle(inv Inventory, scope Scope, mode SecretsMode, gratiaVersion string) (*Bundle, error) {
	if mode == "" {
		mode = SecretsOmit
	}
	if mode == SecretsOmit {
		ApplyModeARedaction(&inv)
	}
	b := &Bundle{
		Manifest: Manifest{
			Version:       SchemaVersion,
			GratiaVersion: gratiaVersion,
			Name:          "export",
			SecretsMode:   mode,
			Scope:         scope,
			ImportDefaults: map[string]interface{}{
				"strategy":      "merge",
				"on_unknown_id": "keep",
				"dry_run":       false,
			},
		},
		Meta: Meta{
			ExportedAt:    time.Now().UTC(),
			SchemaVersion: SchemaVersion,
			SecretsMode:   mode,
			Source:        "gratiamesh",
		},
		AppSettings:    inv.AppSettings,
		LLMs:           inv.LLMs,
		Agents:         inv.Agents,
		Tools:          inv.Tools,
		ToolGroups:     inv.ToolGroups,
		MCPServers:     inv.MCPServers,
		Sandboxes:      inv.Sandboxes,
		Knowledge:      inv.Knowledge,
		Datasources:    inv.Datasources,
		DataRetrievers: inv.DataRetrievers,
		DataProducts:   inv.DataProducts,
		Glossary:       inv.Glossary,
		OAuthClients:   inv.OAuthClients,
	}
	b.Manifest.Components = buildComponentList(b)
	return b, nil
}

func buildComponentList(b *Bundle) ManifestComponents {
	c := ManifestComponents{}
	if b.AppSettings != nil {
		c.AppSettings = "app_settings.yaml"
	}
	for _, x := range b.LLMs {
		c.LLMs = append(c.LLMs, path.Join("llms", safeFile(x.Name)+".yaml"))
	}
	for _, x := range b.Agents {
		c.Agents = append(c.Agents, path.Join("agents", safeFile(x.Indicator)+".yaml"))
	}
	for _, x := range b.Tools {
		c.Tools = append(c.Tools, path.Join("tools", safeFile(x.Name)+".yaml"))
	}
	for _, x := range b.ToolGroups {
		c.ToolGroups = append(c.ToolGroups, path.Join("tool_groups", safeFile(x.Slug)+".yaml"))
	}
	for _, x := range b.MCPServers {
		c.MCPServers = append(c.MCPServers, path.Join("mcp_servers", safeFile(x.Name)+".yaml"))
	}
	for _, x := range b.Sandboxes {
		c.Sandboxes = append(c.Sandboxes, path.Join("sandboxes", safeFile(x.Name)+".yaml"))
	}
	for _, x := range b.Knowledge {
		c.Knowledge = append(c.Knowledge, path.Join("knowledge", safeFile(logicalID(x.Slug, x.Name))+".yaml"))
	}
	for _, x := range b.Datasources {
		c.Datasources = append(c.Datasources, path.Join("datasources", safeFile(logicalID(x.Slug, x.Name))+".yaml"))
	}
	for _, x := range b.DataRetrievers {
		c.DataRetrievers = append(c.DataRetrievers, path.Join("data_retrievers", safeFile(x.Name)+".yaml"))
	}
	for _, x := range b.DataProducts {
		c.DataProducts = append(c.DataProducts, path.Join("data_products", safeFile(x.Name)+".yaml"))
	}
	for _, x := range b.Glossary {
		c.Glossary = append(c.Glossary, path.Join("glossary", safeFile(x.Term)+".yaml"))
	}
	for _, x := range b.OAuthClients {
		c.OAuthClients = append(c.OAuthClients, path.Join("oauth_clients", safeFile(x.ClientID)+".yaml"))
	}
	return c
}

func safeFile(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "unnamed"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" || out == "." || out == ".." {
		return "unnamed"
	}
	return out
}

func logicalID(slug, name string) string {
	if strings.TrimSpace(slug) != "" {
		return slug
	}
	return name
}

// Files serializes a Bundle to relative path → YAML bytes (under BundleRoot/).
func Files(b *Bundle) (map[string][]byte, error) {
	if b == nil {
		return nil, fmt.Errorf("configbundle: nil bundle")
	}
	files := map[string][]byte{}
	root := BundleRoot

	put := func(rel string, v any) error {
		body, err := yaml.Marshal(v)
		if err != nil {
			return fmt.Errorf("configbundle: marshal %s: %w", rel, err)
		}
		files[path.Join(root, rel)] = body
		return nil
	}

	if err := put("manifest.yaml", b.Manifest); err != nil {
		return nil, err
	}
	if err := put("meta.yaml", b.Meta); err != nil {
		return nil, err
	}
	if b.AppSettings != nil {
		if err := put("app_settings.yaml", b.AppSettings); err != nil {
			return nil, err
		}
	}
	for _, x := range b.LLMs {
		if err := put(path.Join("llms", safeFile(x.Name)+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.Agents {
		if err := put(path.Join("agents", safeFile(x.Indicator)+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.Tools {
		if err := put(path.Join("tools", safeFile(x.Name)+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.ToolGroups {
		if err := put(path.Join("tool_groups", safeFile(x.Slug)+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.MCPServers {
		if err := put(path.Join("mcp_servers", safeFile(x.Name)+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.Sandboxes {
		if err := put(path.Join("sandboxes", safeFile(x.Name)+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.Knowledge {
		if err := put(path.Join("knowledge", safeFile(logicalID(x.Slug, x.Name))+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.Datasources {
		if err := put(path.Join("datasources", safeFile(logicalID(x.Slug, x.Name))+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.DataRetrievers {
		if err := put(path.Join("data_retrievers", safeFile(x.Name)+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.DataProducts {
		if err := put(path.Join("data_products", safeFile(x.Name)+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.Glossary {
		if err := put(path.Join("glossary", safeFile(x.Term)+".yaml"), x); err != nil {
			return nil, err
		}
	}
	for _, x := range b.OAuthClients {
		if err := put(path.Join("oauth_clients", safeFile(x.ClientID)+".yaml"), x); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// PackBundle serializes + packs a Bundle as .tar.gz. In mode omit, runs leak linter.
func PackBundle(b *Bundle) ([]byte, error) {
	files, err := Files(b)
	if err != nil {
		return nil, err
	}
	if b.Manifest.SecretsMode == SecretsOmit || b.Manifest.SecretsMode == "" {
		if err := LintSecretLeaks(files); err != nil {
			return nil, err
		}
	}
	packed, err := Pack(files)
	if err != nil {
		return nil, err
	}
	b.Meta.SHA256 = SHA256Hex(packed)
	metaBody, err := yaml.Marshal(b.Meta)
	if err != nil {
		return nil, fmt.Errorf("configbundle: marshal meta: %w", err)
	}
	files[path.Join(BundleRoot, "meta.yaml")] = metaBody
	return Pack(files)
}

// PackBundleEncrypted packs then seals with passphrase (mode C).
func PackBundleEncrypted(b *Bundle, passphrase string) ([]byte, error) {
	if b != nil {
		b.Manifest.SecretsMode = SecretsEncrypted
		b.Meta.SecretsMode = SecretsEncrypted
	}
	tarGz, err := PackBundle(b)
	if err != nil {
		return nil, err
	}
	enc, err := EncryptBundle(tarGz, passphrase)
	if err != nil {
		return nil, err
	}
	if b != nil {
		b.Meta.SHA256 = SHA256Hex(enc)
	}
	return enc, nil
}

// SelectAndPack resolves scope on inventory, builds bundle, packs tar.gz.
// For SecretsEncrypted, passphrase is required and secrets are kept inside the sealed payload.
func SelectAndPack(inv Inventory, scope Scope, mode SecretsMode, gratiaVersion, passphrase string) (*Bundle, []byte, error) {
	if mode == "" {
		mode = SecretsOmit
	}
	sel, err := ResolveSelection(inv, scope)
	if err != nil {
		return nil, nil, err
	}
	filtered := ApplySelection(inv, sel)
	b, err := BuildBundle(filtered, scope, mode, gratiaVersion)
	if err != nil {
		return nil, nil, err
	}
	if mode == SecretsEncrypted {
		data, err := PackBundleEncrypted(b, passphrase)
		if err != nil {
			return nil, nil, err
		}
		return b, data, nil
	}
	data, err := PackBundle(b)
	if err != nil {
		return nil, nil, err
	}
	return b, data, nil
}
