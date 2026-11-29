package main

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/packaging"
)

// A build from a modified tree says so wherever a person reads the run: the default view's footer carries the gap,
// and the verbose account the line that no commit reproduces its findings. Both are read from the provenance the run
// was handed (cohereRequest.provenance), so the same clean project run as a clean build says neither, which is what
// makes the modified run's lines the stamp's and not the project's.
func TestAModifiedBuildSaysSoInItsFooterAndItsAccount(test *testing.T) {
	test.Parallel()
	const footerGap = "⚠ built from a modified tree"
	const accountLine = "this binary was built from a modified tree, so no commit reproduces these findings"
	built := func(modified bool) inProcessRun {
		provenance := release.Current()
		provenance.SourceTreeModified = modified
		return inProcessRun{provenance: provenance}
	}
	for _, each := range []struct {
		name     string
		modified bool
	}{{"a modified build", true}, {"a clean build", false}} {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				"tsconfig.json": "{ \"compilerOptions\": { \"strict\": true }, \"include\": [\"*.ts\"] }\n",
				".gitignore":    ".cache/\n",
				"index.ts":      "export const value = 1;\n",
			})
			// The default view, so not runCohereInProcess, which asks for --verbose.
			footer, code := runInProcessAs(test, built(each.modified), root, nil, "--no-fix", "--no-cache")
			if code != 0 {
				test.Fatalf("exit %d over a clean project:\n%s", code, footer)
			}
			if strings.Contains(footer, footerGap) != each.modified {
				test.Errorf("%s: the footer's %q is %v, want %v:\n%s", each.name, footerGap,
					strings.Contains(footer, footerGap), each.modified, footer)
			}
			account, code := runInProcessAs(test, built(each.modified), root, nil,
				"--no-fix", "--no-cache", "--verbose")
			if code != 0 {
				test.Fatalf("exit %d over a clean project:\n%s", code, account)
			}
			if strings.Contains(account, accountLine) != each.modified {
				test.Errorf("%s: the account's %q is %v, want %v:\n%s", each.name, accountLine,
					strings.Contains(account, accountLine), each.modified, account)
			}
		})
	}
}
