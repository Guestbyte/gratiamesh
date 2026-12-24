package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var knowledgeCmd = &cobra.Command{
	Use:   "knowledge",
	Short: "Knowledge collections (upload, reindex, documents, index-runs)",
}

func resolveKnowledgeID(ref string) string {
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), "/api/v1/knowledge", &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "items", "data")
	m, err := findByNameOrID(items, []string{"name"}, ref)
	if err != nil {
		die(err)
	}
	id := field(m, "id")
	if id == "" {
		dief("knowledge %q has no id", ref)
	}
	return id
}

var knowledgeListCmd = &cobra.Command{
	Use:   "list",
	Short: "List knowledge collections",
	Run: func(cmd *cobra.Command, args []string) {
		getCmd.Run(cmd, []string{"knowledge"})
	},
}

var (
	knowledgeUploadName string
	knowledgeUploadDesc string
	knowledgeUploadID   string
)

var knowledgeUploadCmd = &cobra.Command{
	Use:   "upload FILE",
	Short: "Upload a document (multipart). Optional --knowledge NAME|ID to attach to existing collection",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		filePath := args[0]
		if _, err := os.Stat(filePath); err != nil {
			die(err)
		}
		fields := map[string]string{}
		if knowledgeUploadName != "" {
			fields["name"] = knowledgeUploadName
		}
		if knowledgeUploadDesc != "" {
			fields["description"] = knowledgeUploadDesc
		}
		if knowledgeUploadID != "" {
			fields["knowledge_id"] = resolveKnowledgeID(knowledgeUploadID)
		}
		c := newClient()
		raw, code, err := c.UploadFile(context.Background(), "/api/v1/knowledge/upload", "file", filePath, fields)
		if err != nil {
			die(err)
		}
		fmt.Printf("Upload OK (HTTP %d)\n", code)
		var out any
		if json.Unmarshal(raw, &out) == nil {
			printValue(out)
		} else {
			fmt.Println(string(raw))
		}
	},
}

var (
	knowledgeWait        bool
	knowledgeWaitTimeout time.Duration
)

var knowledgeReindexCmd = &cobra.Command{
	Use:   "reindex NAME|ID",
	Short: "Enqueue full reindex for a knowledge collection",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveKnowledgeID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/knowledge/"+id+"/reindex", nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Reindex queued for", args[0])
		printValue(out)
		if knowledgeWait {
			fmt.Println("Waiting for latest index-run to finish...")
			err := c.PollUntil(context.Background(), "/api/v1/knowledge/"+id+"/index-runs", 3*time.Second, knowledgeWaitTimeout, func(body []byte) bool {
				var raw any
				if json.Unmarshal(body, &raw) != nil {
					return false
				}
				items := normalizeList(raw, "items", "runs", "index_runs")
				if len(items) == 0 {
					return false
				}
				m, ok := items[0].(map[string]any)
				if !ok {
					return false
				}
				st := field(m, "status")
				return st == "completed" || st == "failed" || st == "done" || st == "error"
			})
			if err != nil {
				die(err)
			}
			fmt.Println("Index run finished (or timed out condition met).")
		}
	},
}

var knowledgeDocsCmd = &cobra.Command{
	Use:     "documents NAME|ID",
	Aliases: []string{"docs"},
	Short:   "List documents in a knowledge collection (or manage document ACL)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveKnowledgeID(args[0])
		c := newClient()
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/knowledge/"+id+"/documents", &raw); err != nil {
			die(err)
		}
		items := normalizeList(raw, "documents", "items")
		headers := []string{"ID", "Filename", "Status", "Updated"}
		var rows [][]string
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			rows = append(rows, []string{
				shortID(field(m, "id")),
				truncate(field(m, "filename", "name", "original_filename"), 36),
				field(m, "status", "ingest_status"),
				formatTime(field(m, "updated_at", "updatedAt")),
			})
		}
		printTableOrJSON(headers, rows, raw)
	},
}

var knowledgeIndexRunsCmd = &cobra.Command{
	Use:   "index-runs NAME|ID",
	Short: "List index runs for a knowledge collection",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveKnowledgeID(args[0])
		c := newClient()
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/knowledge/"+id+"/index-runs", &raw); err != nil {
			die(err)
		}
		items := normalizeList(raw, "items", "runs", "index_runs")
		headers := []string{"ID", "Status", "Created", "Error"}
		var rows [][]string
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			rows = append(rows, []string{
				shortID(field(m, "id")),
				field(m, "status"),
				formatTime(field(m, "created_at", "createdAt")),
				truncate(field(m, "error", "message"), 40),
			})
		}
		printTableOrJSON(headers, rows, raw)
	},
}

var knowledgeDIMode string

var knowledgeDIRunCmd = &cobra.Command{
	Use:   "di-run NAME|ID",
	Short: "Enqueue Data Intelligence discovery (mode=full|schema_only)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveKnowledgeID(args[0])
		mode := knowledgeDIMode
		if mode == "" {
			mode = "full"
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/knowledge/"+id+"/discover", map[string]any{"mode": mode}, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var knowledgeRediscoverSchemaCmd = &cobra.Command{
	Use:   "rediscover-schema NAME|ID",
	Short: "Enqueue schema-only Data Intelligence rediscovery",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveKnowledgeID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/knowledge/"+id+"/discover", map[string]any{"mode": "schema_only"}, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var (
	knowledgeDocACLGroups string
	knowledgeDocACLClear  bool
)

var knowledgeDocACLCmd = &cobra.Command{
	Use:   "acl KNOWLEDGE DOC",
	Short: "Set allowed groups on a knowledge document (--groups g1,g2 or --clear)",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		if knowledgeDocACLClear && knowledgeDocACLGroups != "" {
			dief("--clear cannot be combined with --groups")
		}
		if !knowledgeDocACLClear && knowledgeDocACLGroups == "" {
			dief("provide --groups g1,g2 or --clear")
		}
		kid := resolveKnowledgeID(args[0])
		docID := strings.TrimSpace(args[1])
		groups := []string{}
		if !knowledgeDocACLClear {
			for _, g := range strings.Split(knowledgeDocACLGroups, ",") {
				if p := strings.TrimSpace(g); p != "" {
					groups = append(groups, p)
				}
			}
		}
		var out any
		if err := newClient().JSON(context.Background(), http.MethodPut, "/api/v1/knowledge/"+kid+"/documents/"+docID+"/acl", map[string]any{"allowed_groups": groups}, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

func init() {
	rootCmd.AddCommand(knowledgeCmd)
	knowledgeDocsCmd.AddCommand(knowledgeDocACLCmd)
	knowledgeDocACLCmd.Flags().StringVar(&knowledgeDocACLGroups, "groups", "", "Comma-separated group names or UUIDs")
	knowledgeDocACLCmd.Flags().BoolVar(&knowledgeDocACLClear, "clear", false, "Clear document allowed_groups (inherit collection ACL)")
	knowledgeCmd.AddCommand(knowledgeListCmd)
	knowledgeCmd.AddCommand(knowledgeUploadCmd)
	knowledgeCmd.AddCommand(knowledgeReindexCmd)
	knowledgeCmd.AddCommand(knowledgeDocsCmd)
	knowledgeCmd.AddCommand(knowledgeIndexRunsCmd)
	knowledgeCmd.AddCommand(knowledgeDIRunCmd)
	knowledgeCmd.AddCommand(knowledgeRediscoverSchemaCmd)

	knowledgeUploadCmd.Flags().StringVar(&knowledgeUploadName, "name", "", "Collection/document name")
	knowledgeUploadCmd.Flags().StringVar(&knowledgeUploadDesc, "description", "", "Description")
	knowledgeUploadCmd.Flags().StringVar(&knowledgeUploadID, "knowledge", "", "Existing knowledge NAME|ID")

	knowledgeReindexCmd.Flags().BoolVar(&knowledgeWait, "wait", false, "Wait until an index-run reaches a terminal status")
	knowledgeReindexCmd.Flags().DurationVar(&knowledgeWaitTimeout, "timeout", 10*time.Minute, "Timeout for --wait")
	knowledgeDIRunCmd.Flags().StringVar(&knowledgeDIMode, "mode", "full", "Discovery mode: full|schema_only")
}
