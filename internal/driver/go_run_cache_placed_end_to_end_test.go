//go:build unix

// The replay fixtures' helpers are in go_run_cache_end_to_end_test.go, which builds on Unix, so this file does too.

package driver

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// placedReplaySource is cohere-go's placed-packages case, whose oracles compile only as a package of its tool module
// (#hkd0np1), which the placed replay fixture copies.
var placedReplaySource = filepath.Join("..", "go_language", "testdata", "placed-packages")

// placedReplaySettings is the placed-packages case's settings with the settings file left out of the format walk, as
// goReplaySettings leaves it, and the tool module left out of discovery, as a submodule is in a repository that places
// a package in one, so a root of them is the one Go module whose run checks the placed package.
const placedReplaySettings = `{"go":{"rules":{},"placedPackages":[{` +
	`"files":["oracles/testdata/main.go","oracles/rules/*/oracle.go","oracles/rules/delta/*.go"],` +
	`"module":"tool","as":"placed_oracle","tags":["placedoracle"],` +
	`"reason":"Each oracle registers itself with the tool's internal registry."}]},` +
	`"ignorePatterns":["Cohere.ts","tool/**"]}`

// newPlacedReplayFixture is a replay fixture whose module is the placed-packages case's Go files and go.mod files,
// with its own settings, an empty go.sum and a `.gitignore` for the cache.
func newPlacedReplayFixture(test *testing.T) *goReplayFixture {
	test.Helper()
	parent := resolvedTemporaryDirectory(test)
	fixture := &goReplayFixture{
		test:        test,
		children:    buildCohere(test),
		parent:      parent,
		root:        filepath.Join(parent, "module"),
		environment: []string{"CGO_ENABLED=0", "GOENV=" + filepath.Join(parent, "go.env")},
	}
	walkError := filepath.WalkDir(placedReplaySource, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() || (filepath.Ext(path) != ".go" && entry.Name() != "go.mod") {
			return pathError
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		relative, relativeError := filepath.Rel(placedReplaySource, path)
		if relativeError != nil {
			return relativeError
		}
		fixture.write(relative, string(contents))
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	fixture.write("go.sum", "")
	fixture.write(".gitignore", ".cache/\n")
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(placedReplaySettings))
	return fixture
}

// placedOracle is an oracle of the placed package named name, whose initialism is the finding it carries.
func placedOracle(name string) string {
	return "//go:build placedoracle\n\npackage main\n\nimport \"example.com/tool/internal/thing\"\n\n// " + name +
		"URL is a fixture.\nvar " + name + "URL = \"" + name + "\"\n\nfunc init() {\n\tthing.Register(" + name +
		"URL)\n}\n"
}

// TestAPlacedGoRunReplays: a run that checked a placed package (#hkd0np1) is recorded, and with nothing changed the
// second plain run replays it without starting the child, its verdict a `--no-cache` run's and its exit the same.
func TestAPlacedGoRunReplays(test *testing.T) {
	test.Parallel()
	fixture := newPlacedReplayFixture(test)
	arguments := []string{"--no-fix", "--verbose"}
	recorded := fixture.run(true, arguments...)
	if recorded.exitCode != 1 || !strings.Contains(recorded.stdout, "consistency-no-uppercase-initialism") {
		test.Fatalf("the recording run exited %d without the placed package's finding, so it proves nothing:\n%s%s",
			recorded.exitCode, recorded.stdout, recorded.stderr)
	}
	replayed := fixture.run(true, arguments...)
	cold := fixture.run(false, arguments...)
	if !isGoReplay(replayed) {
		test.Fatalf("a run that checked a placed package did not replay:\n--- the recording run\n%s%s\n"+
			"--- the next run\n%s%s", recorded.stdout, recorded.stderr, replayed.stdout, replayed.stderr)
	}
	if replayed.exitCode != cold.exitCode || replayed.stderr != cold.stderr {
		test.Errorf("the replay exited %d and the cold run %d, stderr:\n--- replay\n%s\n--- cold\n%s",
			replayed.exitCode, cold.exitCode, replayed.stderr, cold.stderr)
	}
	if goReplayBody(replayed.stdout) != goVerdict(cold.stdout) {
		test.Fatalf("the replay is not the cold run's verdict:\n--- replay\n%s\n--- cold verdict\n%s",
			goReplayBody(replayed.stdout), goVerdict(cold.stdout))
	}
}

// TestAPlacedFilesFormattingIsChecked: gofmt reads a placed file of ours as it reads every file of ours (#wb98e07),
// so no output names its formatting as a gap. The account's format scope is the module's every Go file, the reason
// names the placed build alone, the footer marks nothing unchecked, and `--json`'s Go summary carries
// gaps.formattingNotChecked false.
func TestAPlacedFilesFormattingIsChecked(test *testing.T) {
	test.Parallel()
	fixture := newPlacedReplayFixture(test)
	verbose := fixture.run(false, "--no-fix", "--verbose")
	alpha := filepath.Join(fixture.root, "oracles", "rules", "alpha", "oracle.go")
	for _, said := range []string{
		"format scope: every Go file in the module\n",
		"  checked by the placed package tool/placed_oracle build: " + alpha + "\n",
	} {
		if !strings.Contains(verbose.stdout, said) {
			test.Errorf("the verbose run does not say %q:\n%s%s", said, verbose.stdout, verbose.stderr)
		}
	}
	if strings.Contains(verbose.stdout, "formatting not checked") {
		test.Errorf("the verbose run marks formatting not checked:\n%s%s", verbose.stdout, verbose.stderr)
	}
	asJson := fixture.run(false, "--no-fix", "--json")
	goSummaries := 0
	for line := range strings.Lines(asJson.stdout) {
		if !strings.HasPrefix(line, `{"kind":"summary"`) || !strings.Contains(line, `"language":"Go"`) {
			continue
		}
		goSummaries++
		if !strings.Contains(line, `"formattingNotChecked":false`) {
			test.Errorf("the Go summary marks formatting not checked:\n%s", line)
		}
	}
	if goSummaries != 1 {
		test.Errorf("%d Go summaries, want 1:\n%s%s", goSummaries, asJson.stdout, asJson.stderr)
	}
}

// TestAPlacedGoRunWithAStaleInputIsNeverReplayed: for each kind of input a placed package's verdict depends on beyond
// the workspace's own load, a module that replays is changed in that input alone, and the next run is not a replay
// and prints what a cold run prints: a file of the module's own package, which only the placed load reads; a placed
// file; and a file a placed pattern newly matches, in a directory only the pattern's listing names.
func TestAPlacedGoRunWithAStaleInputIsNeverReplayed(test *testing.T) {
	test.Parallel()
	scenarios := []struct {
		name   string
		change func(fixture *goReplayFixture)
	}{
		{"a file of the module's own package edited", func(fixture *goReplayFixture) {
			relative := filepath.Join("tool", "internal", "thing", "thing.go")
			contents, readError := os.ReadFile(filepath.Join(fixture.root, relative))
			if readError != nil {
				fixture.test.Fatal(readError)
			}
			time.Sleep(10 * time.Millisecond)
			added := "\n// Count is how many oracles registered.\nfunc Count() int {\n\treturn len(registered)\n}\n"
			fixture.write(relative, string(contents)+added)
		}},
		// The same size, its initialism spelled as the house spells it, so only the bytes and the time moved.
		{"a placed file edited", func(fixture *goReplayFixture) {
			relative := filepath.Join("oracles", "rules", "alpha", "oracle.go")
			contents, readError := os.ReadFile(filepath.Join(fixture.root, relative))
			if readError != nil {
				fixture.test.Fatal(readError)
			}
			time.Sleep(10 * time.Millisecond)
			fixture.write(relative, strings.ReplaceAll(string(contents), "alphaURL", "alphaUrl"))
		}},
		{"a file a placed pattern matches added", func(fixture *goReplayFixture) {
			fixture.write(filepath.Join("oracles", "rules", "epsilon", "oracle.go"), placedOracle("epsilon"))
		}},
	}
	for _, scenario := range scenarios {
		test.Run(scenario.name, func(test *testing.T) {
			test.Parallel()
			requireStaleInputNoticed(newPlacedReplayFixture(test), scenario.change)
		})
	}
}

// TestAPlacedPackagesDirectoryCreatedIsNeverReplayedOver: the package's directory in its module, where cohere-go
// places it through an overlay alone, is created after a run was recorded, and the next run is no replay: cohere-go
// refuses it, as it refuses every run with the directory on the disk, and says why.
func TestAPlacedPackagesDirectoryCreatedIsNeverReplayedOver(test *testing.T) {
	test.Parallel()
	fixture := newPlacedReplayFixture(test)
	arguments := []string{"--no-fix", "--verbose", "--host-build-only"}
	fixture.establishHit(arguments...)
	if makeError := os.Mkdir(filepath.Join(fixture.root, "tool", "placed_oracle"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for _, attempt := range []string{"the run after it", "the run after that"} {
		run := fixture.run(true, arguments...)
		if isGoReplay(run) {
			test.Fatalf("%s replayed a run recorded before the package's directory was created:\n%s", attempt,
				run.stdout)
		}
		if run.exitCode == 0 || !strings.Contains(run.stdout+run.stderr, "which is on the disk") {
			test.Errorf("%s exited %d without refusing the package's directory on the disk:\n%s%s", attempt,
				run.exitCode, run.stdout, run.stderr)
		}
	}
}

// placedFooterCounts is one count of placed packages in a footer, "1 placed package checked", its number and its word.
var placedFooterCounts = regexp.MustCompile(`(\d+) placed packages? (checked|cached)`)

// placedCountsOfFooter is the placed packages a default run's footer counts, as "checked 1, cached 0", read from the
// last line the run printed, which is its footer, a count it leaves out read as 0.
func placedCountsOfFooter(output string) string {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	counts := map[string]string{"checked": "0", "cached": "0"}
	for _, match := range placedFooterCounts.FindAllStringSubmatch(lines[len(lines)-1], -1) {
		counts[match[2]] = match[1]
	}
	return "checked " + counts["checked"] + ", cached " + counts["cached"]
}

// placedCountsOfJson is the placed packages a `--json` run's Go summary counts, as "checked 1, cached 0", or what
// the summary held instead when it held no such count.
func placedCountsOfJson(test *testing.T, output string) string {
	test.Helper()
	for line := range strings.Lines(output) {
		if !strings.HasPrefix(line, `{"kind":"summary"`) || !strings.Contains(line, `"language":"Go"`) {
			continue
		}
		var summary struct {
			PlacedPackages *placedPackagesUse `json:"placedPackages"`
		}
		if decodeError := json.Unmarshal([]byte(line), &summary); decodeError != nil {
			test.Fatalf("the Go summary does not decode: %v\n%s", decodeError, line)
		}
		if summary.PlacedPackages == nil {
			return "no placedPackages in " + line
		}
		return fmt.Sprintf("checked %d, cached %d", summary.PlacedPackages.Checked, summary.PlacedPackages.Cached)
	}
	test.Fatalf("no Go summary in:\n%s", output)
	return ""
}

// TestAPlacedGoRunSaysHowItsPlacedPackagesWereAnswered: the run's file counts are the host's files alone, so a run
// says apart how many placed packages it judged fresh and how many a replay took from the cache (#qabzp0w), in the
// footer and in `--json`. The first run checks the placed package; the second, nothing changed, replays it, cached; and
// after an edit to a placed file the run checks it again, since nothing caches a placed package below a replay of the
// whole run. The fixture places one package, so the edit leaves none cached beside it.
func TestAPlacedGoRunSaysHowItsPlacedPackagesWereAnswered(test *testing.T) {
	test.Parallel()
	views := []struct {
		name      string
		arguments []string
		counts    func(test *testing.T, run goReplayRun) string
	}{
		{"the footer", []string{"--no-fix"}, func(_ *testing.T, run goReplayRun) string {
			return placedCountsOfFooter(run.stdout)
		}},
		{"--json", []string{"--no-fix", "--json"}, func(test *testing.T, run goReplayRun) string {
			return placedCountsOfJson(test, run.stdout)
		}},
	}
	for _, view := range views {
		test.Run(view.name, func(test *testing.T) {
			test.Parallel()
			fixture := newPlacedReplayFixture(test)
			says := func(step string, want string) {
				test.Helper()
				run := fixture.run(true, view.arguments...)
				if got := view.counts(test, run); got != want {
					test.Errorf("%s says its placed packages %s, want %s:\n%s%s", step, got, want, run.stdout,
						run.stderr)
				}
			}
			says("the first run", "checked 1, cached 0")
			says("the second run", "checked 0, cached 1")
			relative := filepath.Join("oracles", "rules", "alpha", "oracle.go")
			contents, readError := os.ReadFile(filepath.Join(fixture.root, relative))
			if readError != nil {
				test.Fatal(readError)
			}
			time.Sleep(10 * time.Millisecond)
			fixture.write(relative, strings.ReplaceAll(string(contents), "alphaURL", "alphaUrl"))
			says("the run after a placed file's edit", "checked 1, cached 0")
		})
	}
}
