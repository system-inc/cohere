// Command generate writes the settings reference and the Cohere.ts declaration
// (internal/settings/schema) into the module's schema/ directory. Run it from the module root:
//
//	go run ./internal/settings/schema/tools/generate          write the files
//	go run ./internal/settings/schema/tools/generate -check   exit 1 if any is stale, writing nothing
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/system-inc/cohere/internal/go_language"
	"github.com/system-inc/cohere/internal/settings/carried_sets"
	"github.com/system-inc/cohere/internal/settings/schema"
	// Links cohere's TypeScript rules, which register themselves in the catalog this reads.
	_ "github.com/system-inc/cohere/internal/typescript_language/every_rule"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

func main() {
	// The settings reader reads the sets cohere carries only once they are installed, so this is first.
	carried_sets.Install()
	check := flag.Bool("check", false, "report stale files and exit 1, writing nothing")
	flag.Parse()

	swiftRegistry, readError := os.ReadFile(filepath.Join("swift_language", "Rules.json"))
	if readError != nil {
		exitWith(readError)
	}
	swiftNames, swiftNamesError := schema.SwiftRuleNames(swiftRegistry)
	if swiftNamesError != nil {
		exitWith(swiftNamesError)
	}
	files, buildError := schema.Build(schema.RuleCatalogs{
		TypeScript: registry.Names(),
		Go:         go_language.RuleNames(),
		Swift:      swiftNames,
	})
	if buildError != nil {
		exitWith(buildError)
	}
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	stale := 0
	for _, path := range paths {
		// Ignored: a file missing or unreadable is not what Build produced, so it is stale, and written afresh
		// unless this is a check.
		existing, _ := os.ReadFile(path)
		if bytes.Equal(existing, files[path]) {
			continue
		}
		stale++
		if *check {
			if _, printError := fmt.Printf("stale: %s\n", path); printError != nil {
				exitWith(fmt.Errorf("naming a stale file: %w", printError))
			}
			continue
		}
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			exitWith(createDirectoryError)
		}
		if writeError := os.WriteFile(path, files[path], 0o644); writeError != nil {
			exitWith(writeError)
		}
		if _, printError := fmt.Printf("wrote %s\n", path); printError != nil {
			exitWith(fmt.Errorf("saying %s was written: %w", path, printError))
		}
	}
	if *check && stale > 0 {
		os.Exit(1)
	}
}

// exitWith says why the run failed, on standard error, and exits 1.
func exitWith(failure error) {
	// Ignored: the exit code below says the run failed even when standard error cannot.
	fmt.Fprintln(os.Stderr, failure)
	os.Exit(1)
}
