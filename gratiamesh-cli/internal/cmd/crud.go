package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

var (
	crudFile string
	crudData string
	crudYes  bool
	crudName string
)

func loadJSONBody() (map[string]any, error) {
	var raw []byte
	switch {
	case crudFile != "":
		b, err := os.ReadFile(crudFile)
		if err != nil {
			return nil, err
		}
		raw = b
	case crudData != "":
		raw = []byte(crudData)
	default:
		return nil, fmt.Errorf("provide --file/-f or --data/-d")
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	return body, nil
}

func confirmDanger(msg string) bool {
	if crudYes {
		return true
	}
	fmt.Fprintf(os.Stderr, "%s [y/N] ", msg)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	line = strings.TrimSpace(strings.ToLower(line))
	return line == "y" || line == "yes"
}

var createCmd = &cobra.Command{
	Use:   "create RESOURCE",
	Short: "Create a resource from JSON (-f/--data)",
	Args:  cobra.ExactArgs(1),
	ValidArgs: resourceNames(),
	Run: func(cmd *cobra.Command, args []string) {
		spec, err := lookupResource(args[0])
		if err != nil {
			die(err)
		}
		var body map[string]any
		if crudFile != "" || crudData != "" {
			body, err = loadJSONBody()
			if err != nil {
				die(err)
			}
		} else if crudName != "" {
			body = map[string]any{"name": crudName}
		} else {
			dief("provide --file/-f, --data/-d, or --name")
		}
		if crudName != "" {
			if _, ok := body["name"]; !ok {
				body["name"] = crudName
			}
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, spec.createPath(), body, &out); err != nil {
			die(err)
		}
		fmt.Println("Created", args[0])
		printValue(out)
	},
}

var updateCmd = &cobra.Command{
	Use:   "update RESOURCE NAME|ID",
	Short: "Update a resource (PUT) from JSON (-f/--data)",
	Args:  cobra.ExactArgs(2),
	ValidArgs: resourceNames(),
	Run: func(cmd *cobra.Command, args []string) {
		spec, err := lookupResource(args[0])
		if err != nil {
			die(err)
		}
		body, err := loadJSONBody()
		if err != nil {
			die(err)
		}
		id := resolveResourceID(spec, args[1])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), spec.updateMethod(), spec.idPath(id), body, &out); err != nil {
			die(err)
		}
		fmt.Println("Updated", args[0], shortID(id))
		printValue(out)
	},
}

var deleteCmd = &cobra.Command{
	Use:   "delete RESOURCE NAME|ID",
	Short: "Delete a resource (requires --yes in non-interactive use)",
	Args:  cobra.ExactArgs(2),
	ValidArgs: resourceNames(),
	Run: func(cmd *cobra.Command, args []string) {
		spec, err := lookupResource(args[0])
		if err != nil {
			die(err)
		}
		id := resolveResourceID(spec, args[1])
		if !confirmDanger(fmt.Sprintf("Delete %s %s?", args[0], args[1])) {
			fmt.Println("Cancelled")
			return
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodDelete, spec.idPath(id), nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Deleted", args[0], shortID(id))
		if out != nil {
			printValue(out)
		}
	},
}

func resolveResourceID(spec resourceSpec, ref string) string {
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), spec.ListPath, &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, spec.ListKeys...)
	m, err := findByNameOrID(items, spec.NameKeys, ref)
	if err != nil {
		die(err)
	}
	id := field(m, "id")
	if id == "" {
		dief("resource %q has no id", ref)
	}
	return id
}

func init() {
	rootCmd.AddCommand(createCmd)
	rootCmd.AddCommand(updateCmd)
	rootCmd.AddCommand(deleteCmd)

	for _, c := range []*cobra.Command{createCmd, updateCmd} {
		c.Flags().StringVarP(&crudFile, "file", "f", "", "JSON file body")
		c.Flags().StringVarP(&crudData, "data", "d", "", "JSON body string")
	}
	createCmd.Flags().StringVar(&crudName, "name", "", "Shortcut: set name (and body {\"name\":...} if no -f/-d)")
	deleteCmd.Flags().BoolVarP(&crudYes, "yes", "y", false, "Skip confirmation")
}
