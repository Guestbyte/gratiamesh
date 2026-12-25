package cmd

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

func resolveGlossaryID(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if isUUID(ref) {
		return ref, nil
	}
	var raw any
	if err := newClient().GetJSON(context.Background(), "/api/v1/knowledge/catalog/glossary?status=all", &raw); err != nil {
		return "", err
	}
	for _, it := range normalizeList(raw, "items", "glossary", "data") {
		if m, ok := it.(map[string]any); ok && strings.EqualFold(field(m, "term"), ref) {
			return field(m, "id"), nil
		}
	}
	return "", fmt.Errorf("glossary term not found: %s", ref)
}

func getGlossary(ref string) {
	c := newClient()
	if strings.TrimSpace(ref) != "" {
		id, err := resolveGlossaryID(ref)
		if err != nil {
			die(err)
		}
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/knowledge/catalog/glossary/"+id, &raw); err != nil {
			die(err)
		}
		printValue(raw)
		return
	}
	q := url.Values{}
	if getStatus != "" {
		q.Set("status", getStatus)
	} else {
		q.Set("status", "all")
	}
	var raw any
	if err := c.GetJSON(context.Background(), "/api/v1/knowledge/catalog/glossary?"+q.Encode(), &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "items", "glossary", "data")
	headers := []string{"ID", "Term", "Status", "Owner", "DP"}
	var rows [][]string
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		rows = append(rows, []string{
			shortID(field(m, "id")),
			truncate(field(m, "term"), 30),
			field(m, "status"),
			truncate(field(m, "owner_function", "ownerFunction"), 20),
			shortID(field(m, "data_product_id", "dataProductId")),
		})
	}
	printTableOrJSON(headers, rows, raw)
}

func init() {
	glossaryCmd := &cobra.Command{
		Use:   "glossary",
		Short: "Manage certified glossary terms",
	}
	publishCmd := &cobra.Command{
		Use:   "publish <term|id>",
		Short: "Publish a glossary term to production",
		Args:  cobra.ExactArgs(1),
		Run: func(_ *cobra.Command, args []string) {
			id, err := resolveGlossaryID(args[0])
			if err != nil {
				die(err)
			}
			var out any
			if err := newClient().JSON(context.Background(), http.MethodPost, "/api/v1/knowledge/catalog/glossary/"+id+"/publish", map[string]any{}, &out); err != nil {
				die(err)
			}
			printValue(out)
		},
	}
	glossaryCmd.AddCommand(publishCmd)
	rootCmd.AddCommand(glossaryCmd)
}
