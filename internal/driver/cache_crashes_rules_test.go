//go:build cohere_rules

package driver

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// plantedFingerprintPanic is the planted rule whose program fingerprint always panics (planted_panic_rule.go), which
// reports on a file while another file is marked.
const plantedFingerprintPanic = "cohere-test/panics-while-fingerprinted"

// plantedFingerprintPanicSettings turn that rule on and set nothing else.
const plantedFingerprintPanicSettings = `{"rules":{"` + plantedFingerprintPanic + `":"error"}}`

// footerFilesChecked is a footer's count of the files its run checked rather than read from the cache.
var footerFilesChecked = regexp.MustCompile(`[0-9] checked`)

// cacheCrashRun is what one run of a project whose rule can't be fingerprinted said, read from the view it was in.
type cacheCrashRun struct {
	exitCode   int
	isReplayed bool
	output     string
	// named is how many times the run named the crash, and footer whether its last line marks it. Under `--json` both
	// are read from the summary.
	named  int
	footer bool
}

// runWithCacheCrash runs binary in root and reads what it said of the planted crash.
func runWithCacheCrash(test *testing.T, binary string, root string, view string, arguments ...string) cacheCrashRun {
	test.Helper()
	given := append([]string{"--no-format"}, arguments...)
	if view != "" {
		given = append(given, view)
	}
	command := exec.Command(binary, given...)
	command.Dir = root
	combined, runError := command.CombinedOutput()
	ran := cacheCrashRun{output: string(combined)}
	if runError != nil {
		var exitError *exec.ExitError
		if !errors.As(runError, &exitError) {
			test.Fatalf("running cohere: %v\n%s", runError, combined)
		}
		ran.exitCode = childExitCode(test, exitError)
	}
	lines := strings.Split(strings.TrimRight(ran.output, "\n"), "\n")
	last := lines[len(lines)-1]
	if view == "--json" {
		var summary struct {
			Cache struct {
				Replayed bool `json:"replayed"`
			} `json:"cache"`
			Gaps struct {
				RuleCrashes  int          `json:"ruleCrashes"`
				CacheCrashes []cacheCrash `json:"cacheCrashes"`
			} `json:"gaps"`
		}
		if decodeError := json.Unmarshal([]byte(last), &summary); decodeError != nil {
			test.Fatalf("the last --json line is not JSON: %v\n%s", decodeError, ran.output)
		}
		ran.isReplayed = summary.Cache.Replayed
		ran.named = len(summary.Gaps.CacheCrashes)
		want := []cacheCrash{{Rule: plantedFingerprintPanic, Cause: "planted: no fingerprint"}}
		ran.footer = slices.Equal(summary.Gaps.CacheCrashes, want)
		if summary.Gaps.RuleCrashes != 0 {
			test.Errorf("the summary counts %d rule crashes, which say a verdict is missing, want none",
				summary.Gaps.RuleCrashes)
		}
		return ran
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "  crashed: ") {
			ran.named++
			for _, want := range []string{
				"cohere's rule " + plantedFingerprintPanic + " crashed while cohere prepared its cache",
				"(planted: no fingerprint)",
				"This is a bug in cohere, not in your code",
				reportBugsAt,
			} {
				if !strings.Contains(line, want) {
					test.Errorf("the crash line lacks %q:\n%s", want, line)
				}
			}
		}
	}
	ran.footer = strings.Contains(last, "1 rule crash while preparing the cache")
	ran.isReplayed = strings.Contains(last, "• replayed (")
	if view == "" {
		// The default view's footer doesn't say a run was replayed, only how many files it checked, and a replay
		// checks none. "formatting not checked" is in every footer here, so the count before the word is what's read.
		ran.isReplayed = !footerFilesChecked.MatchString(last)
	}
	return ran
}

// A rule that crashes while cohere prepares its cache is named in every view, by the run that met it and by its replay,
// and costs no verdict (#hx41vaa): its real finding is reported on a first run, on a replay, and after an edit in
// another file moved it, and the run passes or fails as it does with `--no-cache`, which never prepares a cache.
func TestARuleThatCrashesPreparingTheCacheIsNamedAndKeepsItsFindings(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	const marked = "// cohere-test: report elsewhere\nexport const marker = 1;\n"
	for _, view := range []string{"", "--verbose", "--json"} {
		test.Run("in the view "+view, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				"tsconfig.json": strings.Replace(fixScopeTsconfig, `"**/*.ts"`, `"marker.ts", "reads.ts"`, 1),
				"Cohere.ts":     settings_fixture.CohereTypeScript(plantedFingerprintPanicSettings),
				"marker.ts":     "export const marker = 1;\n",
				"reads.ts":      "export const reads = 1;\n",
			})
			for _, step := range []struct {
				name string
				// marker is what marker.ts is made to hold first, empty to leave it.
				marker     string
				isReplayed bool
				isReported bool
			}{
				{name: "a first run"},
				{name: "its replay", isReplayed: true},
				{name: "after an edit in another file", marker: marked, isReported: true},
				{name: "that run's replay", isReplayed: true, isReported: true},
				{name: "after another edit there", marker: "export const marker = 22;\n"},
			} {
				if step.marker != "" {
					if writeError := os.WriteFile(filepath.Join(root, "marker.ts"), []byte(step.marker),
						0o644); writeError != nil {
						test.Fatal(writeError)
					}
				}
				cached := runWithCacheCrash(test, binary, root, view)
				uncached := runWithCacheCrash(test, binary, root, view, "--no-cache")
				if cached.isReplayed != step.isReplayed {
					test.Fatalf("%s: the run was replayed: %t, want %t, so it doesn't show what it is for:\n%s",
						step.name, cached.isReplayed, step.isReplayed, cached.output)
				}
				if cached.named != 1 || !cached.footer {
					test.Errorf("%s: the run named the crash %d times and marked it: %t, want once and marked:\n%s",
						step.name, cached.named, cached.footer, cached.output)
				}
				if uncached.named != 0 {
					test.Errorf("%s: a run that prepares no cache named a crash:\n%s", step.name, uncached.output)
				}
				wantCode := 0
				if step.isReported {
					wantCode = 1
				}
				for name, ran := range map[string]cacheCrashRun{"with the cache": cached, "with --no-cache": uncached} {
					if isReported := strings.Contains(ran.output, "another file is marked"); isReported !=
						step.isReported || ran.exitCode != wantCode {
						test.Errorf("%s, %s: the finding is reported: %t with exit %d, want %t with exit %d:\n%s",
							step.name, name, isReported, ran.exitCode, step.isReported, wantCode, ran.output)
					}
				}
			}
		})
	}
}

// A type error ends the run before lint, and the crash is said all the same, since the fix phase's walk met it.
func TestARuleThatCrashesPreparingTheCacheIsNamedWhenTypesEndTheRun(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	for _, view := range []string{"", "--verbose", "--json"} {
		test.Run("in the view "+view, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				"tsconfig.json": strings.Replace(fixScopeTsconfig, `"**/*.ts"`, `"reads.ts"`, 1),
				"Cohere.ts":     settings_fixture.CohereTypeScript(plantedFingerprintPanicSettings),
				"reads.ts":      "export const reads: number = 'text';\n",
			})
			ran := runWithCacheCrash(test, binary, root, view)
			if ran.exitCode != 1 || ran.named != 1 || !ran.footer {
				test.Errorf("the run ended with exit %d, named the crash %d times and marked it: %t, want 1, once "+
					"and marked:\n%s", ran.exitCode, ran.named, ran.footer, ran.output)
			}
		})
	}
}
