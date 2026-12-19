// Command generate writes the stub rule table (internal/typescript_language/stub_rules) from the real catalog. Run it
// from the module root:
//
//	go run ./internal/typescript_language/stub_rules/tools/generate          write the table
//	go run ./internal/typescript_language/stub_rules/tools/generate -check   exit 1 if it is stale, writing nothing
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"

	// Links cohere's TypeScript rules, which register themselves in the catalog this reads.
	_ "github.com/system-inc/cohere/internal/typescript_language/every_rule"
	"github.com/system-inc/cohere/internal/typescript_language/stub_rules"
)

// tablePath is the table file, from the module root.
const tablePath = "internal/typescript_language/stub_rules/table.go"

func main() {
	check := flag.Bool("check", false, "report a stale table and exit 1, writing nothing")
	flag.Parse()

	table, tableError := stub_rules.GenerateTable()
	if tableError != nil {
		exitWith(tableError)
	}
	// Ignored: a missing or unreadable file is not the table, so it is stale, and written afresh unless a check.
	existing, _ := os.ReadFile(tablePath)
	if bytes.Equal(existing, table) {
		return
	}
	if *check {
		exitWith(fmt.Errorf("stale: %s", tablePath))
	}
	if writeError := os.WriteFile(tablePath, table, 0o644); writeError != nil {
		exitWith(writeError)
	}
	if _, printError := os.Stdout.WriteString("wrote " + tablePath + "\n"); printError != nil {
		exitWith(printError)
	}
}

func exitWith(exitError error) {
	// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere else
	// to go.
	_, _ = os.Stderr.WriteString(exitError.Error() + "\n")
	os.Exit(1)
}
