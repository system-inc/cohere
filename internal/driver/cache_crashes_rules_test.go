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

// A rule that can't be fingerprinted, a rule that crashes on a file and a formatter that fails on one are three bugs
// of cohere's, and one run that meets all three says each of them once, in its lines and in its footer, and says the
// same when it's run again and when it's replayed (#hx41vaa). The last two leave something unchecked and fail the
// run, and stay counted apart from the first, which leaves nothing unchecked.
func TestACacheCrashARuleCrashAndAFormatterFailureInOneRunAreEachSaid(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	const plantedOnFile = "cohere-test/panics-on-marked-file"
	const settings = `{"rules":{"` + plantedFingerprintPanic + `":"error","` + plantedOnFile +
		`":"error","no-debugger":"error"}}`
	const fixable = "// cohere-test: panic once fixed\nexport function check(flag: boolean): boolean {\n" +
		"    debugger;\n    return !flag;\n}\n"
	const wrong = "export const wrong: number = 'text';\n"

	for _, fixture := range []struct {
		name   string
		source string
		// isWritten is whether the run writes what it would change. The run after it then checks the files as written,
		// and the run after one that writes nothing is its replay.
		isWritten bool
		// said is the words of the rule's crash line, and counted the footer's.
		said    string
		counted string
	}{
		{name: "a rule that crashes in lint", source: "// cohere-test: panic here\nexport const value = 1;\n",
			said: "crashed on this file (planted", counted: "1 rule crash left a file's verdict missing"},
		{name: "the same on a run that writes", source: "// cohere-test: panic here\nexport const value = 1;\n",
			isWritten: true, said: "crashed on this file (planted",
			counted: "1 rule crash left a file's verdict missing"},
		{name: "a rule that crashes on the text its file's fixes leave", source: fixable,
			said: "crashed on this file as its fixes leave it", counted: "1 rule crash while fixing"},
		{name: "that where a type error stops the run before lint",
			source: fixable + wrong,
			said:   "crashed on this file as its fixes leave it", counted: "1 rule crash while fixing"},
		// The walk that finds nothing left to fix is of the files as written, so it is the one that names the crash.
		{name: "one that writes a fix and stops at a type error", source: fixable + wrong,
			isWritten: true, said: "crashed on this file (planted",
			counted: "1 rule crash left a file's verdict missing"},
	} {
		for _, view := range []string{"", "--verbose", "--json"} {
			test.Run(strings.TrimSpace(fixture.name+" "+view), func(test *testing.T) {
				test.Parallel()
				root := plantedFormatProject(test, map[string]string{
					// The tsconfig ends as cohere leaves it, since a run that formats its tsconfig may prepare no cache
					// after it. Cohere.ts is the one file each run that writes has to format.
					"tsconfig.json":  strings.Replace(fixScopeTsconfig, `"**/*.ts"`, `"Source.ts"`, 1) + "\n",
					"Cohere.ts":      settings_fixture.CohereTypeScript(settings),
					"Source.ts":      fixture.source,
					"broken.planted": plantedPanicText,
				})
				source, broken := filepath.Join(root, "Source.ts"), filepath.Join(root, "broken.planted")
				arguments := []string{}
				if !fixture.isWritten {
					arguments = append(arguments, "--no-fix")
				}
				if view != "" {
					arguments = append(arguments, view)
				}
				for _, pass := range []string{"first", "second"} {
					output, code := runPlanted(test, binary, root, arguments...)
					if code != 1 {
						test.Fatalf("the %s run exited %d, want 1:\n%s", pass, code, output)
					}
					if view == "--json" {
						requireThreeCrashesInJson(test, output, pass == "second" && !fixture.isWritten, [][2]string{
							{plantedOnFile, source}, {formatterRuleName, broken},
						})
						continue
					}
					requireThreeCrashLines(test, output, []string{
						"cohere's rule " + plantedFingerprintPanic + " crashed while cohere prepared its cache",
						source + ": cohere's rule " + plantedOnFile + " " + fixture.said,
						broken + ": cohere's formatter failed on this file",
					})
					lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
					for _, want := range []string{
						"⚠ 1 rule crash while preparing the cache",
						"⚠ " + fixture.counted + ", 1 file the formatter failed on",
					} {
						if footer := lines[len(lines)-1]; !strings.Contains(footer, want) {
							test.Errorf("the %s run's footer is %q, want it to say %q", pass, footer, want)
						}
					}
				}
			})
		}
	}
}

// requireThreeCrashLines fails test unless output's crash lines are one for each of wants, in any order.
func requireThreeCrashLines(test *testing.T, output string, wants []string) {
	test.Helper()
	crashLines := []string{}
	for line := range strings.Lines(output) {
		if strings.HasPrefix(line, "  crashed: ") {
			crashLines = append(crashLines, line)
		}
	}
	if len(crashLines) != len(wants) {
		test.Errorf("the run printed %d crash lines, want %d:\n%s", len(crashLines), len(wants), output)
	}
	for _, want := range wants {
		if !slices.ContainsFunc(crashLines, func(line string) bool { return strings.Contains(line, want) }) {
			test.Errorf("no crash line says %q:\n%s", want, output)
		}
	}
}

// requireThreeCrashesInJson fails test unless a `--json` run lists crashes, each a rule and its file, both as lines and
// in its summary, and the planted fingerprint's crash apart from them, and says whether it was a replay.
func requireThreeCrashesInJson(test *testing.T, output string, isReplay bool, crashes [][2]string) {
	test.Helper()
	printed := [][2]string{}
	summaries := 0
	for line := range strings.Lines(output) {
		var record struct {
			runCrash
			Kind    string `json:"kind"`
			Verdict string `json:"verdict"`
			Cache   struct {
				Replayed bool `json:"replayed"`
			} `json:"cache"`
			Gaps struct {
				RuleCrashes  int          `json:"ruleCrashes"`
				Crashes      []runCrash   `json:"crashes"`
				CacheCrashes []cacheCrash `json:"cacheCrashes"`
			} `json:"gaps"`
		}
		if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
			test.Fatalf("a --json line is not JSON: %v\n%s", decodeError, line)
		}
		switch record.Kind {
		case "crash":
			printed = append(printed, [2]string{record.Rule, record.Path})
		case "summary":
			summaries++
			listed := [][2]string{}
			for _, crash := range record.Gaps.Crashes {
				listed = append(listed, [2]string{crash.Rule, crash.Path})
			}
			wantCache := []cacheCrash{{Rule: plantedFingerprintPanic, Cause: "planted: no fingerprint"}}
			if record.Verdict != "fail" || record.Gaps.RuleCrashes != len(crashes) || !slices.Equal(listed, crashes) ||
				!slices.Equal(record.Gaps.CacheCrashes, wantCache) {
				test.Errorf("the summary says %s, counts %d crashes, lists %v and the cache crashes %v, want fail, %v "+
					"and %v", record.Verdict, record.Gaps.RuleCrashes, listed, record.Gaps.CacheCrashes, crashes,
					wantCache)
			}
			if record.Cache.Replayed != isReplay {
				test.Errorf("the run was replayed: %t, want %t, so it doesn't show what it is for",
					record.Cache.Replayed, isReplay)
			}
		}
	}
	if summaries != 1 || !slices.Equal(printed, crashes) {
		test.Errorf("--json printed the crashes %v and %d summaries, want %v and one:\n%s", printed, summaries, crashes,
			output)
	}
}
