package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

var applyFile string

// applyManifest is the gratia/v1 document format.
type applyManifest struct {
	APIVersion string         `json:"apiVersion"`
	Kind       string         `json:"kind"`
	Metadata   map[string]any `json:"metadata"`
	Spec       map[string]any `json:"spec"`
}

var applyCmd = &cobra.Command{
	Use:   "apply",
	Short: "Apply gratia/v1 manifest(s) from JSON file (-f)",
	Long: `Apply one or more resources from a JSON file.

Single object or JSON array. Each document:

  {
    "apiVersion": "gratia/v1",
    "kind": "Knowledge",
    "metadata": { "name": "manuals" },
    "spec": { "description": "...", "source_type": "files" }
  }

Kinds: Agent, LLM, Knowledge, Tool, MCPServer, Sandbox, User.
Creates if name is new; updates (PUT) if name already exists.`,
	Run: func(cmd *cobra.Command, args []string) {
		if applyFile == "" {
			dief("--file/-f required")
		}
		raw, err := os.ReadFile(applyFile)
		if err != nil {
			die(err)
		}
		docs, err := parseApplyDocs(raw)
		if err != nil {
			die(err)
		}
		for i, doc := range docs {
			if err := applyOne(doc); err != nil {
				dief("document %d (%s): %v", i+1, doc.Kind, err)
			}
		}
	},
}

func parseApplyDocs(raw []byte) ([]applyManifest, error) {
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty file")
	}
	if raw[0] == '[' {
		var docs []applyManifest
		if err := json.Unmarshal(raw, &docs); err != nil {
			return nil, err
		}
		return docs, nil
	}
	var doc applyManifest
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	return []applyManifest{doc}, nil
}

func kindToResource(kind string) (resourceSpec, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "agent":
		return lookupResource("agents")
	case "llm":
		return lookupResource("llms")
	case "knowledge":
		return lookupResource("knowledge")
	case "tool":
		return lookupResource("tools")
	case "mcpserver", "mcp", "mcp-server":
		return lookupResource("mcp")
	case "sandbox":
		return lookupResource("sandboxes")
	case "user":
		return lookupResource("users")
	default:
		return resourceSpec{}, fmt.Errorf("unsupported kind %q", kind)
	}
}

func applyOne(doc applyManifest) error {
	if doc.APIVersion != "" && doc.APIVersion != "gratia/v1" {
		return fmt.Errorf("unsupported apiVersion %q (want gratia/v1)", doc.APIVersion)
	}
	spec, err := kindToResource(doc.Kind)
	if err != nil {
		return err
	}
	body := map[string]any{}
	for k, v := range doc.Spec {
		body[k] = v
	}
	name := ""
	if doc.Metadata != nil {
		name = asString(doc.Metadata["name"])
		if name == "" {
			name = asString(doc.Metadata["email"])
		}
	}
	if name != "" {
		if _, ok := body["name"]; !ok {
			body["name"] = name
		}
		if strings.EqualFold(doc.Kind, "User") {
			if _, ok := body["email"]; !ok && doc.Metadata["email"] != nil {
				body["email"] = doc.Metadata["email"]
			}
		}
	}

	c := newClient()
	var listRaw any
	if err := c.GetJSON(context.Background(), spec.ListPath, &listRaw); err != nil {
		return err
	}
	items := normalizeList(listRaw, spec.ListKeys...)
	existing, findErr := findByNameOrID(items, spec.NameKeys, name)
	if findErr == nil && name != "" {
		id := field(existing, "id")
		var out any
		if err := c.JSON(context.Background(), spec.updateMethod(), spec.idPath(id), body, &out); err != nil {
			return err
		}
		fmt.Printf("updated %s %s (%s)\n", doc.Kind, name, shortID(id))
		return nil
	}

	var out any
	if err := c.JSON(context.Background(), http.MethodPost, spec.createPath(), body, &out); err != nil {
		return err
	}
	fmt.Printf("created %s %s\n", doc.Kind, name)
	return nil
}

func init() {
	rootCmd.AddCommand(applyCmd)
	applyCmd.Flags().StringVarP(&applyFile, "file", "f", "", "Manifest JSON file")
	_ = applyCmd.MarkFlagRequired("file")
}
