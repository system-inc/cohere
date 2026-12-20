// Command generate_libraries writes the library sets (internal/settings/library_sets) into internal/settings/sets/
// system-inc: the strictest reading every consumer chain gives Nexus, Phi's nexus-project, Base and Structure, each
// from the library's own root (#c8hbhd2). Run it from the module root:
//
//	go run ./internal/settings/sets/tools/generate_libraries          write the files, and say what each holds
//	go run ./internal/settings/sets/tools/generate_libraries -check   exit 1 if any is stale, writing nothing
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/settings/carried_sets"
	"github.com/system-inc/cohere/internal/settings/library_sets"
	// Links cohere's TypeScript rules, which register themselves in the catalog this reads.
	_ "github.com/system-inc/cohere/internal/typescript_language/every_rule"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

func main() {
	// The settings reader reads the sets cohere carries only once they are installed, so this is first.
	carried_sets.Install()
	check := flag.Bool("check", false, "report stale files and exit 1, writing nothing")
	flag.Parse()

	scratch, temporaryDirectoryError := os.MkdirTemp("", "cohere-library-sets-")
	if temporaryDirectoryError != nil {
		exitWith(temporaryDirectoryError)
	}
	files, reports, buildError := library_sets.Build(scratch, registry.Names())
	// Ignored: Build removes the one file it writes there, and an empty temporary directory left behind costs
	// nothing.
	_ = os.Remove(scratch)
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
			say("stale: %s\n", path)
			continue
		}
		if writeError := os.WriteFile(path, files[path], 0o644); writeError != nil {
			exitWith(writeError)
		}
		say("wrote %s\n", path)
	}
	if *check {
		if stale > 0 {
			os.Exit(1)
		}
		return
	}
	for _, report := range reports {
		say("%s: %d rules on, %d written over cohere:typescript\n", report.SetFile, report.RulesOn, report.Written)
		if len(report.On) > 0 {
			say("  on by Ons, each with its reason:\n    %s\n", strings.Join(report.On, "\n    "))
		}
		if len(report.Off) > 0 {
			say("  off by Offs, each with its reason:\n    %s\n", strings.Join(report.Off, "\n    "))
		}
		if len(report.Dropped) > 0 {
			say("  left out, since not every consumer chain gives it:\n    %s\n",
				strings.Join(report.Dropped, "\n    "))
		}
	}
}

// say prints a line of the run's account, or exits saying it could not.
func say(format string, arguments ...any) {
	if _, printError := fmt.Printf(format, arguments...); printError != nil {
		exitWith(fmt.Errorf("printing the run's account: %w", printError))
	}
}

// exitWith says why the run failed, on standard error, and exits 1.
func exitWith(failure error) {
	// Ignored: the exit code below says the run failed even when standard error cannot.
	fmt.Fprintln(os.Stderr, failure)
	os.Exit(1)
}
