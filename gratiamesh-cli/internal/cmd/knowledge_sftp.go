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

var (
	sftpHost           string
	sftpPort           int
	sftpUser           string
	sftpPasswordEnv    string
	sftpKeyFile        string
	sftpRemotePath     string
	sftpFilePattern    string
	sftpBlobMode       string
	sftpAck            string
	sftpDonePath       string
	sftpArchiveDays    int
	sftpArchiveMaxGB   float64
	sftpName           string
	sftpSlug           string
	sftpEmbeddingLLM   string
	sftpSchedule       string
	sftpSyncWait       bool
	sftpSyncTimeout    time.Duration
)

var knowledgeCreateSFTPCmd = &cobra.Command{
	Use:   "create-sftp",
	Short: "Create an SFTP knowledge collection (remote or mirror+ack)",
	Run: func(cmd *cobra.Command, args []string) {
		if strings.TrimSpace(sftpName) == "" {
			dief("--name required")
		}
		if strings.TrimSpace(sftpHost) == "" || strings.TrimSpace(sftpUser) == "" || strings.TrimSpace(sftpRemotePath) == "" {
			dief("--sftp-host, --sftp-user, --sftp-path required")
		}
		if strings.TrimSpace(sftpEmbeddingLLM) == "" {
			dief("--embedding-llm required (LLM id or name)")
		}
		embID := resolveLLMID(sftpEmbeddingLLM)

		password := ""
		if sftpPasswordEnv != "" {
			password = os.Getenv(sftpPasswordEnv)
		}
		key := ""
		if sftpKeyFile != "" {
			b, err := os.ReadFile(sftpKeyFile)
			if err != nil {
				die(err)
			}
			key = string(b)
		}
		if password == "" && key == "" {
			dief("provide --sftp-password-env or --sftp-key-file")
		}

		mode := strings.ToLower(strings.TrimSpace(sftpBlobMode))
		if mode == "" {
			mode = "remote"
		}
		ack := strings.ToLower(strings.TrimSpace(sftpAck))
		if mode == "mirror" && ack == "" {
			ack = "delete"
		}
		cfg := map[string]any{
			"host":               sftpHost,
			"port":               sftpPort,
			"username":           sftpUser,
			"password":           password,
			"private_key":        key,
			"remote_path":        sftpRemotePath,
			"file_pattern":       sftpFilePattern,
			"blob_mode":          mode,
			"ack":                ack,
			"remote_done_path":   sftpDonePath,
			"archive_after_days": sftpArchiveDays,
			"archive_max_bytes":  int64(sftpArchiveMaxGB * 1024 * 1024 * 1024),
			"archive_action":     "delete",
			"host_key_policy":    "accept_new",
		}
		body := map[string]any{
			"name":               sftpName,
			"source_type":        "sftp",
			"embedding_llm_id":   embID,
			"sftp_inline_config": cfg,
		}
		if sftpSlug != "" {
			body["slug"] = sftpSlug
		}
		if sftpSchedule != "" {
			body["sync_schedule"] = sftpSchedule
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/knowledge", body, &out); err != nil {
			die(err)
		}
		fmt.Println("Created SFTP knowledge collection")
		printValue(out)
	},
}

var knowledgeSyncCmd = &cobra.Command{
	Use:   "sync NAME|ID",
	Short: "Enqueue sync for a syncable knowledge collection (S3/Drive/Git/Web/RSS/M365/Azure Blob/SFTP)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveKnowledgeID(args[0])
		c := newClient()
		var detail map[string]any
		if err := c.GetJSON(context.Background(), "/api/v1/knowledge/"+id, &detail); err != nil {
			die(err)
		}
		st := strings.ToLower(field(detail, "sourceType", "source_type"))
		path := map[string]string{
			"s3":            "sync-s3",
			"drive":         "sync-drive",
			"git":           "sync-git",
			"web":           "sync-web",
			"rss":           "sync-rss",
			"microsoft365":  "sync-microsoft365",
			"azure_blob":    "sync-azure-blob",
			"sftp":          "sync-sftp",
		}[st]
		if path == "" {
			dief("source_type %q is not syncable", st)
		}
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/knowledge/"+id+"/"+path, nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Sync queued for", args[0])
		printValue(out)
		if sftpSyncWait {
			fmt.Println("Waiting for latest index-run to finish...")
			err := c.PollUntil(context.Background(), "/api/v1/knowledge/"+id+"/index-runs", 3*time.Second, sftpSyncTimeout, func(body []byte) bool {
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

var knowledgeTestSFTPCmd = &cobra.Command{
	Use:   "test-sftp",
	Short: "Probe an SFTP endpoint using the same flags as create-sftp (no collection created)",
	Run: func(cmd *cobra.Command, args []string) {
		password := ""
		if sftpPasswordEnv != "" {
			password = os.Getenv(sftpPasswordEnv)
		}
		key := ""
		if sftpKeyFile != "" {
			b, err := os.ReadFile(sftpKeyFile)
			if err != nil {
				die(err)
			}
			key = string(b)
		}
		cfg := map[string]any{
			"host":            sftpHost,
			"port":            sftpPort,
			"username":        sftpUser,
			"password":        password,
			"private_key":     key,
			"remote_path":     sftpRemotePath,
			"file_pattern":    sftpFilePattern,
			"blob_mode":       sftpBlobMode,
			"ack":             sftpAck,
			"remote_done_path": sftpDonePath,
			"host_key_policy": "accept_new",
		}
		if cfg["blob_mode"] == "" {
			cfg["blob_mode"] = "remote"
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/knowledge/sftp-probe", map[string]any{
			"sftp_inline_config": cfg,
		}, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

func resolveLLMID(ref string) string {
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), "/api/v1/llms", &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "items", "data")
	m, err := findByNameOrID(items, []string{"name"}, ref)
	if err != nil {
		// allow raw UUID
		if len(ref) == 36 {
			return ref
		}
		die(err)
	}
	id := field(m, "id")
	if id == "" {
		dief("llm %q has no id", ref)
	}
	return id
}

func init() {
	knowledgeCmd.AddCommand(knowledgeCreateSFTPCmd)
	knowledgeCmd.AddCommand(knowledgeSyncCmd)
	knowledgeCmd.AddCommand(knowledgeTestSFTPCmd)

	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpName, "name", "", "Collection name")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpSlug, "slug", "", "Optional slug")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpEmbeddingLLM, "embedding-llm", "", "Embedding LLM name or id")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpSchedule, "schedule", "", "Sync schedule (2m|15m|1h|6h|24h)")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpHost, "sftp-host", "", "SFTP host")
	knowledgeCreateSFTPCmd.Flags().IntVar(&sftpPort, "sftp-port", 22, "SFTP port")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpUser, "sftp-user", "", "SFTP username")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpPasswordEnv, "sftp-password-env", "", "Env var holding SFTP password")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpKeyFile, "sftp-key-file", "", "Path to SSH private key")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpRemotePath, "sftp-path", "", "Remote directory")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpFilePattern, "sftp-pattern", "*", "File basename glob")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpBlobMode, "blob-mode", "remote", "remote|mirror")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpAck, "sftp-ack", "delete", "delete|move (mirror only)")
	knowledgeCreateSFTPCmd.Flags().StringVar(&sftpDonePath, "sftp-done-path", "", "Remote done path when ack=move")
	knowledgeCreateSFTPCmd.Flags().IntVar(&sftpArchiveDays, "archive-after-days", 90, "Archive after N days (mirror; 0=off)")
	knowledgeCreateSFTPCmd.Flags().Float64Var(&sftpArchiveMaxGB, "archive-max-gb", 0, "Max collection size GB (mirror; 0=off)")

	knowledgeTestSFTPCmd.Flags().StringVar(&sftpHost, "sftp-host", "", "SFTP host")
	knowledgeTestSFTPCmd.Flags().IntVar(&sftpPort, "sftp-port", 22, "SFTP port")
	knowledgeTestSFTPCmd.Flags().StringVar(&sftpUser, "sftp-user", "", "SFTP username")
	knowledgeTestSFTPCmd.Flags().StringVar(&sftpPasswordEnv, "sftp-password-env", "", "Env var holding SFTP password")
	knowledgeTestSFTPCmd.Flags().StringVar(&sftpKeyFile, "sftp-key-file", "", "Path to SSH private key")
	knowledgeTestSFTPCmd.Flags().StringVar(&sftpRemotePath, "sftp-path", "/", "Remote directory")
	knowledgeTestSFTPCmd.Flags().StringVar(&sftpFilePattern, "sftp-pattern", "*", "File basename glob")
	knowledgeTestSFTPCmd.Flags().StringVar(&sftpBlobMode, "blob-mode", "remote", "remote|mirror")
	knowledgeTestSFTPCmd.Flags().StringVar(&sftpAck, "sftp-ack", "delete", "delete|move")
	knowledgeTestSFTPCmd.Flags().StringVar(&sftpDonePath, "sftp-done-path", "", "Done path")

	knowledgeSyncCmd.Flags().BoolVar(&sftpSyncWait, "wait", false, "Wait until an index-run reaches a terminal status")
	knowledgeSyncCmd.Flags().DurationVar(&sftpSyncTimeout, "timeout", 10*time.Minute, "Timeout for --wait")
}
