package output

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
)

// Format determines output mode.
type Format string

const (
	FormatTable Format = "table"
	FormatJSON  Format = "json"
	FormatYAML  Format = "yaml"
)

// PrintJSON prints data as JSON.
func PrintJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// PrintTable renders a simple table with automatic columns.
func PrintTable(headers []string, rows [][]string) {
	t := tablewriter.NewWriter(os.Stdout)
	t.SetHeader(headers)
	t.SetBorder(false)
	t.SetHeaderLine(false)
	t.SetColumnSeparator(" ")
	for _, r := range rows {
		t.Append(r)
	}
	t.Render()
}

// PrintBoolColored prints OK/FAIL with color.
func PrintBoolColored(label string, ok bool, detail string) {
	if ok {
		fmt.Printf("%s: %s", label, color.GreenString("OK"))
	} else {
		fmt.Printf("%s: %s", label, color.RedString("FAIL"))
	}
	if detail != "" {
		fmt.Printf(" (%s)", detail)
	}
	fmt.Println()
}
