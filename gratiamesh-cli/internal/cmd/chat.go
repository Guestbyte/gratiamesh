package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/gratiamesh/cli/internal/client"
)

var (
	chatModel   string
	chatMessage string
	chatStream  bool
	chatSystem  string
)

var chatCmd = &cobra.Command{
	Use:   "chat",
	Short: "Send a chat completion (OpenAI-compatible /v1/chat/completions)",
	Long: `One-shot chat against an LLM or agent indicator (model=).

  gratiamesh chat --model poc-echo --message "4+8"
  gratiamesh chat --model gpt-4o-mini --message "hola" --stream
`,
	Run: func(cmd *cobra.Command, args []string) {
		if chatModel == "" || chatMessage == "" {
			dief("--model and --message required")
		}
		messages := []map[string]any{}
		if chatSystem != "" {
			messages = append(messages, map[string]any{"role": "system", "content": chatSystem})
		}
		messages = append(messages, map[string]any{"role": "user", "content": chatMessage})
		body := map[string]any{
			"model":    chatModel,
			"messages": messages,
			"stream":   chatStream,
		}
		c := newClient()
		if !chatStream {
			var out any
			if err := c.JSON(context.Background(), http.MethodPost, "/v1/chat/completions", body, &out); err != nil {
				die(err)
			}
			if m, ok := out.(map[string]any); ok {
				if content := extractChatContent(m); content != "" {
					fmt.Println(content)
					return
				}
			}
			printValue(out)
			return
		}
		if err := streamChat(context.Background(), c, body); err != nil {
			die(err)
		}
	},
}

func extractChatContent(m map[string]any) string {
	choices, _ := m["choices"].([]any)
	if len(choices) == 0 {
		return ""
	}
	ch, _ := choices[0].(map[string]any)
	msg, _ := ch["message"].(map[string]any)
	return asString(msg["content"])
}

func streamChat(ctx context.Context, c *client.Client, body map[string]any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	resp, err := c.Do(ctx, http.MethodPost, "/v1/chat/completions", strings.NewReader(string(b)))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			fmt.Println()
			return nil
		}
		var chunk map[string]any
		if json.Unmarshal([]byte(payload), &chunk) != nil {
			continue
		}
		choices, _ := chunk["choices"].([]any)
		if len(choices) == 0 {
			continue
		}
		ch, _ := choices[0].(map[string]any)
		delta, _ := ch["delta"].(map[string]any)
		if t := asString(delta["content"]); t != "" {
			fmt.Print(t)
		}
	}
	fmt.Println()
	return sc.Err()
}

func init() {
	rootCmd.AddCommand(chatCmd)
	chatCmd.Flags().StringVar(&chatModel, "model", "", "LLM name or agent indicator")
	chatCmd.Flags().StringVarP(&chatMessage, "message", "m", "", "User message")
	chatCmd.Flags().StringVar(&chatSystem, "system", "", "Optional system prompt")
	chatCmd.Flags().BoolVar(&chatStream, "stream", false, "SSE stream tokens to stdout")
}
