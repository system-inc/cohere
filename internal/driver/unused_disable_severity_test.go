//go:build cohere_rules

package driver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// unusedDisableFixture is a small TypeScript project for a run in process, the run cache scenarios' project
// (newRunCacheFixture) without its repository, since what a directive silences reads no git. Each test writes
// its own Cohere.ts.
func unusedDisableFixture(test *testing.T) string {
	test.Helper()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","incremental":true,"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo"},` +
			`"include":["source"]}`,
		"package.json":          `{"name":"fixture","private":true,"type":"module"}`,
		".gitignore":            ".cache/\nnode_modules/\n",
		"source/a.ts":           "export const a: number = 1;\n",
		"source/nested/b.ts":    "import { a } from \"../a\";\nexport const b = a + 1;\n",
		"documentation/keep.md": "keep\n",
	})
	return root
}

func unusedDisableRecords(test *testing.T, output string) ([]findingJson, summaryJson) {
	test.Helper()
	var findings []findingJson
	var summary summaryJson
	for _, line := range strings.Split(output, "\n") {
		var kind struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal([]byte(line), &kind) != nil {
			continue
		}
		switch kind.Kind {
		case "finding":
			var finding findingJson
			if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
				test.Fatal(decodeError)
			}
			findings = append(findings, finding)
		case "summary":
			if decodeError := json.Unmarshal([]byte(line), &summary); decodeError != nil {
				test.Fatal(decodeError)
			}
		}
	}
	if summary.Kind != "summary" {
		test.Fatalf("no summary in %s", output)
	}
	return findings, summary
}

// The CLI is the contract: a dead directive fails lint and --no-fix by default (#9137dhp), and
// --fix removes it. Warning-only directives fail neither, though --fix still removes them. Explicit
// warn, error and off, and per-file overrides, are controls in both directions.
func TestUnusedDisableSeverity(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct {
		name, level, override, wantSeverity string
		wantExit                            int
	}{
		{"default", "", "", "error", 1},
		{"warn", "warn", "", "warn", 0},
		{"error", "error", "", "error", 1},
		{"off", "off", "", "", 0},
		{"override off", "error", "off", "", 0},
		{"override error", "off", "error", "error", 1},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			root := unusedDisableFixture(test)
			rules := map[string]string{
				"nexus/consistency-no-ambiguous-identifier": "off", "@typescript-eslint/no-inferrable-types": "off",
				"no-debugger": "error",
			}
			if fixture.level != "" {
				rules["unused-disable"] = fixture.level
			}
			settings := map[string]any{"rules": rules}
			if fixture.override != "" {
				settings["overrides"] = []any{map[string]any{
					"files": []string{"source/a.ts"},
					"rules": map[string]string{"unused-disable": fixture.override},
				}}
			}
			// Ignored: maps and lists of strings, which always encode.
			encoded, _ := json.Marshal(settings)
			writeTree(test, root, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(string(encoded))})
			source := "// cohere-disable-next-line no-debugger -- stale\nexport const a: number = 1;\n"
			writeTree(test, root, map[string]string{"source/a.ts": source})
			output, exit := runCohereInProcess(test, root, "--format-only", "--no-cache")
			if exit != 0 {
				test.Fatalf("format fixture exit %d:\n%s", exit, output)
			}
			for _, mode := range []string{"--lint", "--no-fix"} {
				output, exit := runCohereInProcess(test, root, mode, "--no-cache", "--json")
				findings, summary := unusedDisableRecords(test, output)
				if exit != fixture.wantExit || (summary.Verdict == "fail") != (fixture.wantExit != 0) {
					test.Fatalf(
						"%s exit=%d verdict=%s, want exit %d:\n%s",
						mode,
						exit,
						summary.Verdict,
						fixture.wantExit,
						output,
					)
				}
				count := 0
				for _, finding := range findings {
					if finding.Rule == "unused-disable" {
						count++
						if finding.Severity != fixture.wantSeverity {
							test.Fatalf("%s severity=%s, want %s", mode, finding.Severity, fixture.wantSeverity)
						}
					} else if fixture.wantExit == 0 {
						test.Fatalf("unexpected finding: %+v", finding)
					}
				}
				want := 0
				if fixture.wantSeverity != "" {
					want = 1
				}
				if count != want {
					test.Fatalf("%s reported %d unused directives, want %d", mode, count, want)
				}
				// At error the check does not withhold the repair: --no-fix names the file --fix would
				// rewrite. At warn it does, which the unexpected-finding test above already holds.
				if mode == "--no-fix" && fixture.wantSeverity == "error" {
					wouldChange := false
					for _, finding := range findings {
						wouldChange = wouldChange ||
							finding.Rule == "fix" && strings.HasSuffix(finding.Path, "source/a.ts")
					}
					if !wouldChange {
						test.Fatalf("--no-fix withheld the repair at error:\n%s", output)
					}
				}
				bytes, readError := os.ReadFile(filepath.Join(root, "source/a.ts"))
				if readError != nil {
					test.Fatal(readError)
				}
				if string(bytes) != source {
					test.Fatal("read-only run rewrote the comment")
				}
			}
			for pass := 0; pass < 2; pass++ {
				output, exit := runCohereInProcess(test, root, "--no-fix", "--json")
				_, summary := unusedDisableRecords(test, output)
				if exit != fixture.wantExit || (summary.Verdict == "fail") != (fixture.wantExit != 0) {
					test.Fatalf(
						"cached check exit=%d verdict=%s, want %d:\n%s",
						exit,
						summary.Verdict,
						fixture.wantExit,
						output,
					)
				}
				if pass == 1 && !summary.Cache.Replayed {
					test.Fatalf("second check did not replay:\n%s", output)
				}
			}
			verbose, _ := runCohereInProcess(test, root, "--lint", "--coverage", "--verbose", "--no-cache")
			if !strings.Contains(verbose, "1 disable comments silenced nothing where their rule ran or is off") {
				test.Fatalf("coverage lost the dead count:\n%s", verbose)
			}
			if strings.Contains(verbose, "parity:") {
				test.Fatalf("linter setting was treated as unported:\n%s", verbose)
			}
			output, exit = runCohereInProcess(test, root, "--fix", "--no-format", "--no-cache", "--json")
			if exit != 0 {
				test.Fatalf("--fix exit %d:\n%s", exit, output)
			}
			bytes, readError := os.ReadFile(filepath.Join(root, "source/a.ts"))
			if readError != nil {
				test.Fatal(readError)
			}
			want := strings.TrimPrefix(source, "// cohere-disable-next-line no-debugger -- stale\n")
			if fixture.wantSeverity == "" {
				want = source
			}
			if string(bytes) != want {
				test.Fatalf("--fix wrote %q, want %q", bytes, want)
			}
			if fixture.wantSeverity == "" {
				writeTree(test, root, map[string]string{"source/a.ts": source + "debugger;\n"})
				_, exit = runCohereInProcess(test, root, "--fix", "--no-format", "--no-cache", "--json")
				bytes, readError = os.ReadFile(filepath.Join(root, "source/a.ts"))
				if readError != nil {
					test.Fatal(readError)
				}
				if exit != 0 ||
					!strings.HasPrefix(string(bytes), source) ||
					strings.Contains(string(bytes), "debugger;") {
					test.Fatalf("off did not survive relint: exit=%d text=%q", exit, bytes)
				}
			}
		})
	}
}

// SeverityWarn's report-without-failing contract applies to ordinary lint diagnostics too.
func TestLintWarningVerdict(test *testing.T) {
	test.Parallel()
	for _, level := range []string{"warn", "error"} {
		test.Run(level, func(test *testing.T) {
			test.Parallel()
			root := unusedDisableFixture(test)
			writeTree(test, root, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(fmt.Sprintf(
				`{"rules":{"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off","no-debugger":%q}}`,
				level,
			))})
			writeTree(test, root, map[string]string{"source/a.ts": "export const a: number = 1;\ndebugger;\n"})
			output, exit := runCohereInProcess(test, root, "--lint", "--no-cache", "--json")
			findings, summary := unusedDisableRecords(test, output)
			wantExit := 0
			if level == "error" {
				wantExit = 1
			}
			if exit != wantExit ||
				len(findings) != 1 ||
				findings[0].Severity != level ||
				(summary.Verdict == "fail") != (wantExit == 1) {
				test.Fatalf("%s exit=%d findings=%+v verdict=%s", level, exit, findings, summary.Verdict)
			}
		})
	}
}
