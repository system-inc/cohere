package go_language

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/cgo_testing"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// childProcessesPattern is the go commands the lint record counts started after the first load began, which a listing
// the store kept spares the lister's of (#sktb2y8): with the record's cache counts (withoutJsonObject), all a cached
// run may change in the stream once the elapsed times are normalized.
var childProcessesPattern = regexp.MustCompile(
	`,"childProcessesAfterLoad":\d+,"childProcessesAfterLoadNamed":\[[^\]]*\]`)

// withoutJsonObject is stream with every object under field left out, with the comma before it, each to its own
// closing brace: an object nested in it, as the cache counts' packs and their refusals (#b2t9xmf), is left out with it
// rather than end it. A brace within a string is the string's.
func withoutJsonObject(stream string, field string) string {
	opening := `,"` + field + `":{`
	var kept strings.Builder
	// remaining is what of stream is still to be read, past every object left out so far.
	remaining := stream
	for {
		start := strings.Index(remaining, opening)
		if start < 0 {
			kept.WriteString(remaining)
			return kept.String()
		}
		kept.WriteString(remaining[:start])
		depth, inString, escaped := 0, false, false
		end := len(remaining)
		for index := start + len(opening) - 1; index < len(remaining); index++ {
			character := remaining[index]
			switch {
			case escaped:
				escaped = false
			case inString && character == '\\':
				escaped = true
			case character == '"':
				inString = !inString
			case inString:
			case character == '{':
				depth++
			case character == '}':
				depth--
			}
			if depth == 0 {
				end = index + 1
				break
			}
		}
		remaining = remaining[end:]
	}
}

// cachedRun is one cohere-go run over root with extra after the contract and root, its stream normalized, its stream
// without the cache counts and the files the cache answered for (filesReplayedPattern), its lint record's cache
// counts, and its exit code.
type cachedRun struct {
	stream        string
	withoutCounts string
	counts        contract.LintCache
	exitCode      int
}

// runCached runs cohere-go over root, in process, and fails the test unless it exits with a summary, 0 or 1,
// says nothing on stderr and writes a lint record.
func runCached(test *testing.T, root string, extra ...string) cachedRun {
	test.Helper()
	return runWith(test, root, standardLibrarySource{}, rules.All(), extra...)
}

// runWith is runCached with source as where its standard library comes from and goes and registered as
// the rules.
func runWith(
	test *testing.T,
	root string,
	source standardLibrarySource,
	registered []rule.Rule,
	extra ...string,
) cachedRun {
	test.Helper()
	return runAnsweringInPart(test, root, source, registered, nil, extra...)
}

// runAnsweringInPart is runWith writing the entries of the packages answersInPart names, by import path,
// with only the answers the run's questions computed in them (see check.Caching's AnswersInPart).
func runAnsweringInPart(
	test *testing.T,
	root string,
	source standardLibrarySource,
	registered []rule.Rule,
	answersInPart map[string]bool,
	extra ...string,
) cachedRun {
	test.Helper()
	ran, standardError := runNoting(test, root, source, registered, answersInPart, extra...)
	if standardError != "" {
		test.Fatalf("want nothing on stderr, got:\n%s", standardError)
	}
	return ran
}

// runNoting is runAnsweringInPart with what the run said on stderr, which it leaves to the test.
func runNoting(
	test *testing.T,
	root string,
	source standardLibrarySource,
	registered []rule.Rule,
	answersInPart map[string]bool,
	extra ...string,
) (cachedRun, string) {
	test.Helper()
	arguments := append([]string{"--contract", fmt.Sprint(contract.Version), "--root", root, "--no-fix"}, extra...)
	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	exitCode := runOverlapping(arguments, nil, &standardOutput, &standardError, registered, nil,
		isolatedSource(test, source), true, answersInPart)
	if exitCode != exitClean && exitCode != exitFindings {
		test.Fatalf("exit %d, want %d or %d; stderr:\n%s", exitCode, exitClean, exitFindings, standardError.String())
	}
	stream := elapsedPattern.ReplaceAllString(standardOutput.String(), `"elapsedMilliseconds":0`)
	withoutCounts := childProcessesPattern.ReplaceAllString(withoutJsonObject(stream, "cache"), "")
	ran := cachedRun{
		stream:        stream,
		withoutCounts: filesReplayedPattern.ReplaceAllString(withoutCounts, ""),
		exitCode:      exitCode,
	}
	for line := range strings.Lines(stream) {
		if !strings.HasPrefix(line, `{"kind":"lint"`) {
			continue
		}
		var record struct {
			Cache contract.LintCache `json:"cache"`
		}
		if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
			test.Fatalf("reading the lint record %s: %v", line, decodeError)
		}
		ran.counts = record.Cache
		return ran, standardError.String()
	}
	test.Fatalf("no lint record in\n%s", stream)
	return ran, standardError.String()
}

// entriesIn is each entry in root's store by its path in the store, with its modification time, so a run that wrote
// or rewrote one shows. The store keeps its entries in directories below its own.
func entriesIn(test *testing.T, root string) map[string]string {
	test.Helper()
	directory := filepath.Join(root, ".cache", "cohere", "go")
	entries := map[string]string{}
	walkError := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() {
			return nil
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		entries[path] = information.ModTime().String()
		return nil
	})
	if walkError != nil && !errors.Is(walkError, fs.ErrNotExist) {
		test.Fatalf("listing %s: %v", directory, walkError)
	}
	return entries
}

// A warm run writes the cold run's stream but for the cache counts, restoring every package the cold run wrote and
// running nothing on them. After an edit to the project's one file only that package misses, and printf's finding in
// it, which needs the fact fmt.Sprintf has, comes back from fmt's restored facts. `--no-cache` reads nothing and
// writes nothing: it hits nothing, and leaves the store as it was. Every run is without the system cache, so the store
// is the one cache, the standard library's packages among what it holds, as the counts below take it.
func TestTheFindingsCacheChangesNoRecord(test *testing.T) {
	test.Parallel()

	root := copyFixture(test, filepath.Join("testdata", "vet-finding"))
	cold := runCached(test, root, "--no-system-cache")
	if !cold.counts.On || cold.counts.Hit != 0 || cold.counts.Written == 0 ||
		cold.counts.Written+cold.counts.Unstorable > cold.counts.Missed {
		test.Fatalf("want a cold run that hit nothing and wrote what it missed, got %+v", cold.counts)
	}
	// Each entry has its export data beside it, but unsafe's, whose types are the type checker's own, and every
	// entry's alias under its second key, since every output below each package is known on a cold run, is kept in the
	// build's one alias table (#m7w1ncy), and go list's answer and gofmt's verdicts are kept beside them, with the
	// identity's used file the run marks as it opens the store (cache.Store.MarkIdentityUsed).
	written := entriesIn(test, root)
	if len(written) != 2*cold.counts.Written+3 {
		test.Fatalf("want the %d entries written in the store with their export data, one alias table and the "+
			"identity's used file, found %d files", cold.counts.Written, len(written))
	}

	warm := runCached(test, root, "--no-system-cache")
	if warm.counts.Hit != cold.counts.Written || warm.counts.Missed != cold.counts.Missed-cold.counts.Written {
		test.Fatalf("want every package written cold hit warm and the rest missed, cold %+v, warm %+v", cold.counts,
			warm.counts)
	}
	if warm.withoutCounts != cold.withoutCounts {
		test.Fatalf("warm\n%s\ncold\n%s", warm.withoutCounts, cold.withoutCounts)
	}

	file := filepath.Join(root, "vet.go")
	contents, readError := os.ReadFile(file)
	if readError != nil {
		test.Fatalf("reading %s: %v", file, readError)
	}
	if writeError := os.WriteFile(file, append(contents, []byte("\n// Edited, so its package misses.\n")...),
		0o644); writeError != nil {
		test.Fatalf("editing %s: %v", file, writeError)
	}
	edited := runCached(test, root, "--no-system-cache")
	if edited.counts.Hit != cold.counts.Written-1 || edited.counts.Written != 1 {
		test.Fatalf("want only the edited package missed and written, cold %+v, edited %+v", cold.counts,
			edited.counts)
	}
	if !strings.Contains(edited.stream, `"rule":"cohere-go/printf"`) {
		test.Fatalf("want printf's finding from fmt's restored facts, got\n%s", edited.stream)
	}

	before := entriesIn(test, root)
	uncached := runCached(test, root, "--no-cache", "--no-system-cache")
	if uncached.counts != (contract.LintCache{SystemCacheOff: true}) {
		test.Fatalf("want a run under --no-cache to count nothing, got %+v", uncached.counts)
	}
	if uncached.withoutCounts != edited.withoutCounts {
		test.Fatalf("under --no-cache\n%s\ncached\n%s", uncached.withoutCounts, edited.withoutCounts)
	}
	after := entriesIn(test, root)
	if fmt.Sprint(after) != fmt.Sprint(before) {
		test.Fatalf("want the store untouched under --no-cache, before %v, after %v", before, after)
	}

	fresh := copyFixture(test, filepath.Join("testdata", "vet-finding"))
	runCached(test, fresh, "--no-cache", "--no-system-cache")
	if _, statError := os.Stat(filepath.Join(fresh, ".cache", "cohere", "go")); !os.IsNotExist(statError) {
		test.Fatalf("want no store made under --no-cache, got %v", statError)
	}
}

// A run keys each file in scope by the bytes it holds, the bytes its load parsed, never by the disk's when they part
// (#1sxhadk). The first run's tree is read, then vet.go is changed on disk before the run starts, so the run checks
// the bytes it read and the disk holds others. Put back as it was, the next run hits every entry the first wrote: the
// first keyed vet's package by what it checked. Keyed by the disk's bytes, that package would miss.
func TestAKeyNamesTheBytesTheRunCheckedNotTheDisks(test *testing.T) {
	test.Parallel()

	root := copyFixture(test, filepath.Join("testdata", "vet-finding"))
	file := filepath.Join(root, "vet.go")
	checked, readError := os.ReadFile(file)
	if readError != nil {
		test.Fatalf("reading %s: %v", file, readError)
	}
	changeDisk := func(*pipeline) {
		if writeError := os.WriteFile(file, append(slices.Clone(checked),
			[]byte("\n// Written after the run read the tree.\n")...), 0o644); writeError != nil {
			test.Fatalf("changing %s: %v", file, writeError)
		}
	}
	_, stream := runOverConfigured(test, root, exitFindings, changeDisk, "--no-fix")
	var cold contract.LintCache
	for line := range strings.Lines(stream) {
		if !strings.HasPrefix(line, `{"kind":"lint"`) {
			continue
		}
		var record struct {
			Cache contract.LintCache `json:"cache"`
		}
		if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
			test.Fatalf("reading the lint record %s: %v", line, decodeError)
		}
		cold = record.Cache
	}
	if !cold.On || cold.Written == 0 {
		test.Fatalf("want a cold run that wrote entries, got %+v", cold)
	}
	if writeError := os.WriteFile(file, checked, 0o644); writeError != nil {
		test.Fatalf("putting %s back: %v", file, writeError)
	}
	warm := runCached(test, root)
	if warm.counts.Hit != cold.Written || warm.counts.Missed != cold.Missed-cold.Written {
		test.Fatalf("want every entry the first run wrote hit with vet.go put back, cold %+v, warm %+v", cold,
			warm.counts)
	}
}

// A staticcheck.conf in a directory above a package is among the package's inputs, since staticcheck's config
// analyzer reads every one from the package's directory up: planting one that allows the fixture's dot import
// misses the package and drops ST1001's finding, and removing it again brings the finding back, each run writing
// what a run under `--no-cache` writes. Were the file outside the key, the run after planting it would restore the
// finding it no longer has.
func TestAStaticcheckConfAboveAPackageIsInItsKey(test *testing.T) {
	test.Parallel()

	root := copyFixture(test, filepath.Join("testdata", "staticcheck-conf"))
	configuration := filepath.Join(root, "staticcheck.conf")
	for _, state := range []struct {
		name     string
		contents string
		reported bool
	}{
		{name: "no staticcheck.conf", reported: true},
		{name: "one allowing the dot import", contents: "dot_import_whitelist = [\"strings\"]\n"},
		{name: "it removed again", reported: true},
	} {
		if state.contents == "" {
			if removeError := os.Remove(configuration); removeError != nil && !os.IsNotExist(removeError) {
				test.Fatalf("%s: removing %s: %v", state.name, configuration, removeError)
			}
		} else if writeError := os.WriteFile(configuration, []byte(state.contents), 0o644); writeError != nil {
			test.Fatalf("%s: writing %s: %v", state.name, configuration, writeError)
		}
		cached := runCached(test, root)
		uncached := runCached(test, root, "--no-cache")
		if cached.withoutCounts != uncached.withoutCounts {
			test.Fatalf("%s: cached\n%s\nunder --no-cache\n%s", state.name, cached.withoutCounts,
				uncached.withoutCounts)
		}
		if reported := strings.Contains(cached.stream, `"rule":"cohere-go/ST1001"`); reported != state.reported {
			test.Fatalf("%s: want ST1001 reported %t, got %t in\n%s", state.name, state.reported, reported,
				cached.stream)
		}
	}
}

// The staticcheck.conf a package's findings are decided by is in its key when no file the load compiled is in the
// directory it is read from. The config analyzer starts from where the package clauses say they are, `//line`
// directives followed, and the key is made before any file is parsed. One package's every file imports "C", so all it
// compiles is the cgo tool's output in the build cache, each naming the file it came from, and the other's one file
// names a grammar beside it, as a generated parser does. Each starts under a staticcheck.conf allowing its dot import,
// is restored whole by a second run, and has the file edited in place: the run after says what a run under
// `--no-cache` says. Were the file outside the key, that run would restore the package as clean. The edit is one each
// package can show: an emptied list reports the parser's dot import, and a list that does not parse fails the rules
// that read it over the cgo package, whose own dot import they leave alone, since the cgo tool marks its output
// generated.
func TestAStaticcheckConfReadPastTheCompiledFilesIsInThePackagesKey(test *testing.T) {
	test.Parallel()

	const allowed = "dot_import_whitelist = [\"strings\"]\n"
	for _, shape := range []struct {
		name     string
		needsCgo bool
		files    map[string]string
		// configuration is the staticcheck.conf the analyzer reads for the package, by its path from the root.
		configuration string
		// edited is what the file is edited to, and said what a run that reads it then says.
		edited string
		said   string
	}{
		{
			name:     "a package whose every file imports C",
			needsCgo: true,
			files: map[string]string{
				"project/native/native.go": "// Package native calls C.\npackage native\n\n" +
					"// static int one(void) { return 1; }\nimport \"C\"\n\nimport . \"strings\"\n\n" +
					"// Shout is the dot import's one use.\nfunc Shout(text string) string {\n" +
					"\treturn Repeat(ToUpper(text), int(C.one()))\n}\n",
			},
			configuration: "native/staticcheck.conf",
			edited:        "dot_import_whitelist = [\n",
			said:          "error loading staticcheck.conf",
		},
		{
			name: "a package whose file names a grammar elsewhere",
			files: map[string]string{
				"project/parser/parser.go": "//line ../grammar/grammar.y:1\npackage parser\n\n" +
					"import . \"strings\"\n\n// Shout is the dot import's one use.\n" +
					"func Shout(text string) string {\n\treturn ToUpper(text)\n}\n",
				"project/grammar/grammar.y": "%%\n",
			},
			configuration: "grammar/staticcheck.conf",
			edited:        "dot_import_whitelist = []\n",
			said:          `"rule":"cohere-go/ST1001"`,
		},
	} {
		test.Run(shape.name, func(test *testing.T) {
			test.Parallel()
			if shape.needsCgo {
				cgo_testing.RequireTranslation(test)
			}
			shape.files["project/go.mod"] = "module example.com/configured\n\ngo 1.24\n"
			shape.files["project/"+shape.configuration] = allowed
			root, resolveError := filepath.EvalSymlinks(writtenFixture(test, shape.files))
			if resolveError != nil {
				test.Fatalf("resolving the fixture: %v", resolveError)
			}
			configuration := filepath.Join(root, filepath.FromSlash(shape.configuration))

			loaded, loadError := load.Packages(root, []string{"./..."}, nil, nil)
			if loadError != nil || len(loaded.Packages) != 1 {
				test.Fatalf("want the fixture's one package, got %v, %v", loaded, loadError)
			}
			// As it is when its key is made: its files named and none of them parsed.
			unparsed := &packages.Package{GoFiles: loaded.Packages[0].GoFiles,
				CompiledGoFiles: loaded.Packages[0].CompiledGoFiles}
			inputs, inputsError := newStaticcheckConfigurationInputs(nil).inputs(unparsed)
			if inputsError != nil {
				test.Fatalf("reading the key's inputs: %v", inputsError)
			}
			named := "staticcheck.conf at " + filepath.Dir(configuration) + ": "
			if !slices.ContainsFunc(inputs, func(input string) bool { return strings.HasPrefix(input, named) }) {
				test.Errorf("want %s among the key's inputs, compiled from %q, got %q", configuration,
					unparsed.CompiledGoFiles, inputs)
			}

			isSaid := func(run cachedRun) bool { return strings.Contains(run.stream, shape.said) }
			first := runCached(test, root)
			second := runCached(test, root)
			if first.exitCode != exitClean || isSaid(first) || second.counts.Hit == 0 || second.counts.Written != 0 {
				test.Fatalf("want a clean run and the next restoring it, got %+v, then %+v, in\n%s", first.counts,
					second.counts, first.stream)
			}
			if writeError := os.WriteFile(configuration, []byte(shape.edited), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			cached := runCached(test, root)
			uncached := runCached(test, root, "--no-cache")
			if !isSaid(uncached) {
				test.Fatalf("the edit proves nothing: want %q under --no-cache after it, got\n%s", shape.said,
					uncached.stream)
			}
			if !isSaid(cached) || cached.exitCode != uncached.exitCode {
				test.Fatalf("after the edit, cached, exit %d, %+v\n%s\nunder --no-cache, exit %d\n%s", cached.exitCode,
					cached.counts, cached.withoutCounts, uncached.exitCode, uncached.withoutCounts)
			}
		})
	}
}

// A `//lint:` directive is in its package's key, since U1000 reads the package's directives through its own analyzer
// and the findings cache is keyed per package: adding `//lint:ignore U1000` above the fixture's one unused function
// misses the package and drops U1000's finding, and removing it again brings the finding back, each run writing what a
// run under `--no-cache` writes. Were the directive outside the key, the run after adding it would restore the finding
// it no longer has.
func TestALintDirectiveIsInItsPackagesKey(test *testing.T) {
	test.Parallel()

	root := copyFixture(test, filepath.Join("testdata", "lint-directive"))
	file := filepath.Join(root, "unused", "unused.go")
	original, readError := os.ReadFile(file)
	if readError != nil {
		test.Fatalf("reading %s: %v", file, readError)
	}
	function := []byte("func kept() {}")
	ignored := bytes.Replace(original, function,
		append([]byte("//lint:ignore U1000 kept to show the directive keys the package\n"), function...), 1)
	if bytes.Equal(ignored, original) {
		test.Fatalf("%s holds no %s to put the directive above", file, function)
	}
	for _, state := range []struct {
		name     string
		contents []byte
		reported bool
	}{
		{name: "no directive", contents: original, reported: true},
		{name: "a //lint:ignore U1000 above the function", contents: ignored},
		{name: "the directive removed again", contents: original, reported: true},
	} {
		if writeError := os.WriteFile(file, state.contents, 0o644); writeError != nil {
			test.Fatalf("%s: writing %s: %v", state.name, file, writeError)
		}
		cached := runCached(test, root)
		uncached := runCached(test, root, "--no-cache")
		if cached.withoutCounts != uncached.withoutCounts {
			test.Fatalf("%s: cached\n%s\nunder --no-cache\n%s", state.name, cached.withoutCounts,
				uncached.withoutCounts)
		}
		if reported := strings.Contains(cached.stream, `"rule":"cohere-go/U1000"`); reported != state.reported {
			test.Fatalf("%s: want U1000 reported %t, got %t in\n%s", state.name, state.reported, reported,
				cached.stream)
		}
	}
}

// goEnvironmentIn is go env's answer in root under environment as the findings cache reads it
// (load.GoEnvironment.Values), failing the test when go env fails.
func goEnvironmentIn(test *testing.T, root string, environment []string) map[string]string {
	test.Helper()
	goEnvironment, environmentError := load.ReadGoEnvironment(root, environment, nil, nil)
	if environmentError != nil {
		test.Fatalf("reading the build context under %q: %v", environment, environmentError)
	}
	return goEnvironment.Values()
}

// The build context names the process's own `GOOS`, `GOARCH` and `BURNTSUSHI_TOML_110`, set or unset, apart from what
// go env reports, since asmdecl and framepointer read the target from the process and staticcheck's TOML parser reads
// the last: a run under another value keys every package apart.
//
// Not parallel: it sets the process's own `GOARCH` and `BURNTSUSHI_TOML_110`, which every test in the process reads.
func TestTheBuildContextNamesTheProcessVariablesAnAnalyzerReads(test *testing.T) {
	root, absoluteError := filepath.Abs(filepath.Join("testdata", "vet-finding"))
	if absoluteError != nil {
		test.Fatalf("resolving the fixture: %v", absoluteError)
	}
	test.Setenv("GOARCH", "arm64")
	test.Setenv("BURNTSUSHI_TOML_110", "1")
	set := cacheBuild(goEnvironmentIn(test, root, nil))
	for _, expected := range []string{"process GOARCH=arm64", "process BURNTSUSHI_TOML_110=1"} {
		if !slices.Contains(set, expected) {
			test.Errorf("want %q in %q", expected, set)
		}
	}
	if unsetError := os.Unsetenv("BURNTSUSHI_TOML_110"); unsetError != nil {
		test.Fatalf("unsetting BURNTSUSHI_TOML_110: %v", unsetError)
	}
	unset := cacheBuild(goEnvironmentIn(test, root, nil))
	if !slices.Contains(unset, "process BURNTSUSHI_TOML_110 unset") {
		test.Errorf("want BURNTSUSHI_TOML_110 named unset in %q", unset)
	}
}

// A go flag no verdict reads stays out of the build context, so two runs that differ only in it key every package
// alike: steward's pool sets -p to each token's share, and a run under another share missed everything. A flag a
// verdict can read, as -tags, still keys apart.
func TestAFlagNoVerdictReadsStaysOutOfTheBuildContext(test *testing.T) {
	test.Parallel()

	root, absoluteError := filepath.Abs(filepath.Join("testdata", "vet-finding"))
	if absoluteError != nil {
		test.Fatalf("resolving the fixture: %v", absoluteError)
	}
	contextUnder := func(goFlags string) []string {
		test.Helper()
		return cacheBuild(goEnvironmentIn(test, root, []string{"GOFLAGS=" + goFlags}))
	}
	threeThreads := contextUnder("-trimpath -p=3 -tags=probe -buildvcs=false -v")
	if !slices.Contains(threeThreads, "GOFLAGS=-trimpath -tags=probe -buildvcs=false") {
		test.Errorf("want GOFLAGS keyed as -trimpath -tags=probe -buildvcs=false, got %q", threeThreads)
	}
	sameShareOtherThreads := contextUnder("-trimpath --p=9 -tags=probe -buildvcs=false -x -work")
	if !slices.Equal(threeThreads, sameShareOtherThreads) {
		test.Errorf("want -p, -v, -x and -work left out, got %q and %q", threeThreads, sameShareOtherThreads)
	}
	// -buildvcs can decide whether go builds a main package at all, so it keys apart, as -n would.
	withoutStamping := contextUnder("-trimpath -p=3 -tags=probe")
	if slices.Equal(threeThreads, withoutStamping) {
		test.Errorf("want -buildvcs=false to key apart from no -buildvcs, got %q for both", threeThreads)
	}
	otherTags := contextUnder("-trimpath -p=3 -tags=other")
	if slices.Equal(threeThreads, otherTags) {
		test.Errorf("want -tags to key apart, got %q for both", threeThreads)
	}
}

// The standard library's build context is the target, cgo, the toolchain and its experiments, and the go flags but
// those no verdict reads and those that change nothing of the standard library: -trimpath, the module flags and
// -buildvcs drop out, while -n, -tags, -race and every other flag stay and key apart. It names none of the process's
// own variables but `GODEBUG`, and go env's `GOROOT`, which the standard library's keys name each file below, is read
// beside it and is in neither context.
//
// Not parallel: it sets the process's own `GOARCH` and `GODEBUG`, which every test in the process reads.
func TestTheStandardLibraryBuildContextNarrowsOnlyWhatTheStandardLibraryCannotSee(test *testing.T) {
	root, absoluteError := filepath.Abs(filepath.Join("testdata", "vet-finding"))
	if absoluteError != nil {
		test.Fatalf("resolving the fixture: %v", absoluteError)
	}
	test.Setenv("GOARCH", "arm64")
	test.Setenv("GODEBUG", "probe=1")
	contextUnder := func(goFlags string) []string {
		test.Helper()
		return standardLibraryBuild(goEnvironmentIn(test, root, []string{"GOFLAGS=" + goFlags,
			"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=1", "GOEXPERIMENT="}))
	}
	keptFlags := "-n -tags=probe -race -gcflags=all=-N"
	narrowed := contextUnder("-trimpath -mod=mod -modfile=other.mod -modcacherw -buildvcs=false -p=3 -v " +
		keptFlags)
	values := goEnvironmentIn(test, root, nil)
	want := []string{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=1", "GOFLAGS=" + keptFlags,
		"GOVERSION=" + values["GOVERSION"], "GOEXPERIMENT=", "process GODEBUG=probe=1"}
	if !slices.Equal(narrowed, want) {
		test.Errorf("want\n%q\ngot\n%q", want, narrowed)
	}
	if bare := contextUnder(keptFlags); !slices.Equal(narrowed, bare) {
		test.Errorf("want -trimpath, the module flags, -buildvcs, -p and -v left out, got %q and %q", narrowed, bare)
	}
	for _, kept := range strings.Fields(keptFlags) {
		without := strings.Join(slices.DeleteFunc(strings.Fields(keptFlags), func(field string) bool {
			return field == kept
		}), " ")
		if slices.Equal(narrowed, contextUnder(without)) {
			test.Errorf("want %s to key apart, got %q for both", kept, narrowed)
		}
	}
	if values["GOROOT"] == "" || !filepath.IsAbs(values["GOROOT"]) {
		test.Errorf("want go env's GOROOT read, absolute, got %q", values["GOROOT"])
	}
	for _, entry := range narrowed {
		if strings.HasPrefix(entry, "process ") && !strings.HasPrefix(entry, "process GODEBUG") {
			test.Errorf("want no process variable but GODEBUG in the standard library's build context, got %q", entry)
		}
	}
	for _, entry := range slices.Concat(narrowed, cacheBuild(values)) {
		if strings.HasPrefix(entry, "GOROOT=") {
			test.Errorf("want GOROOT in neither build context, got %q", entry)
		}
	}
}

// Both build contexts, the project's and the standard library's, hold the process's own `GODEBUG`, which can change
// what go/types makes of a package, so the machine-wide store never hands one shell's entries to a run under
// another's: two contexts that differ only in it key apart, and so does one where it is unset.
//
// Not parallel: it sets the process's own `GODEBUG`, which every test in the process reads.
func TestBothKeysHoldTheProcesssGodebug(test *testing.T) {
	values := map[string]string{"GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "1", "GOFLAGS": "",
		"GOVERSION": "go1.27.0", "GOEXPERIMENT": ""}
	contextsUnder := func(godebug string) ([]string, []string) {
		test.Helper()
		test.Setenv("GODEBUG", godebug)
		return standardLibraryBuild(values), cacheBuild(values)
	}
	firstStandard, firstProject := contextsUnder("probe=1")
	secondStandard, secondProject := contextsUnder("probe=2")
	if slices.Equal(firstStandard, secondStandard) {
		test.Errorf("two GODEBUG values give the standard library one build context %q", firstStandard)
	}
	if slices.Equal(firstProject, secondProject) {
		test.Errorf("two GODEBUG values give the project one build context %q", firstProject)
	}
	test.Setenv("GODEBUG", "")
	if unsetError := os.Unsetenv("GODEBUG"); unsetError != nil {
		test.Fatal(unsetError)
	}
	if unset := standardLibraryBuild(values); slices.Equal(unset, firstStandard) ||
		!slices.Contains(unset, "process GODEBUG unset") {
		test.Errorf("want an unset GODEBUG named unset in the standard library's build context, got %q", unset)
	}
}

// The inputs record, which the driver's replay keys on, is byte for byte the same whether the load asked go list
// or kept its answer from an earlier run: the cached run that keeps it writes the record a --no-cache run writes.
func TestTheInputsRecordIsTheSameWithAKeptListing(test *testing.T) {
	test.Parallel()

	root := copyFixture(test, filepath.Join("testdata", "vet-finding"))
	inputsLine := func(run cachedRun) string {
		for line := range strings.Lines(run.stream) {
			if strings.HasPrefix(line, `{"kind":"inputs"`) {
				return line
			}
		}
		test.Fatalf("no inputs record in\n%s", run.stream)
		return ""
	}
	asked := inputsLine(runCached(test, root))
	kept := inputsLine(runCached(test, root))
	fresh := inputsLine(runCached(test, root, "--no-cache"))
	if kept != fresh || asked != fresh {
		test.Fatalf("the inputs record\nwith a kept listing %s\nasking go list     %s", kept, fresh)
	}
}

// A run that restored every package names the inputs a run that analyzed each does, path for path. The census and the
// look for a generated file's generator read the disk in every run, restored or not, and nothing a restored package
// spared the run is left out: a record that shrank as the cache warmed would replay past an edit the first would have
// seen. The generator is in a module of its own below the root's, which only that look ever enters.
func TestARestoredRunNamesTheInputsAColdRunDoes(test *testing.T) {
	test.Parallel()
	root, resolveError := filepath.EvalSymlinks(writtenFixture(test, map[string]string{
		"project/go.mod":         "module example.com/named\n\ngo 1.24\n",
		"project/named.go":       "// Package named is named.\npackage named\n",
		"project/.gitignore":     "ignored.go\n",
		"project/.git/HEAD":      "ref: refs/heads/main\n",
		"project/sub/ignored.go": "package sub\n",
		"project/table_generated.go": "// Code generated by make_table. DO NOT EDIT.\n\npackage named\n\n" +
			"// Answer is generated.\nconst Answer = 42\n",
		"project/tools/go.mod":              "module example.com/tools\n\ngo 1.24\n",
		"project/tools/make_table/table.go": "package make_table\n",
	}))
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	inputsLine := func(run cachedRun) string {
		for line := range strings.Lines(run.stream) {
			if strings.HasPrefix(line, `{"kind":"inputs"`) {
				return line
			}
		}
		test.Fatalf("no inputs record in\n%s", run.stream)
		return ""
	}
	first := runCached(test, root)
	restored := runCached(test, root)
	uncached := runCached(test, root, "--no-cache")
	if restored.counts.Hit == 0 || restored.counts.Missed != 0 {
		test.Fatalf("want the second run to restore every package, got %+v after %+v", restored.counts, first.counts)
	}
	cold := inputsLine(uncached)
	if warm := inputsLine(restored); warm != cold {
		test.Errorf("a run that restored every package names\n%s\nand one that kept nothing\n%s", warm, cold)
	}
	if generator := filepath.Join(root, "tools", "make_table", "table.go"); !strings.Contains(cold, `"`+generator+`"`) {
		test.Errorf("the record does not name the generator %s:\n%s", generator, cold)
	}
}

// A run under `--no-fix` keeps gofmt's verdict that the long-lines fixture is formatted, and a run that writes after it
// still wraps the file's long lines: gofmt's verdict says nothing of the wrap, so the run that wraps reads past it,
// and only a verdict the wrap gave is trusted again. Trusting the first would leave every long line of a file gofmt
// once found clean a finding for as long as its bytes stay the same.
func TestACleanVerdictWithoutTheWrapStillWraps(test *testing.T) {
	test.Parallel()

	root := copyFixture(test, filepath.Join("testdata", "long-lines"))
	file := filepath.Join(root, "long_lines.go")
	original, readError := os.ReadFile(file)
	if readError != nil {
		test.Fatalf("reading %s: %v", file, readError)
	}
	checked := runCached(test, root)
	if !checked.counts.On {
		test.Fatalf("want the findings cache on, so gofmt's verdict is kept, got %+v", checked.counts)
	}
	unwrapped, readError := os.ReadFile(file)
	if readError != nil || !bytes.Equal(unwrapped, original) {
		test.Fatalf("the --no-fix run changed %s (%v)", file, readError)
	}

	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	runIsolated(test, []string{"--contract", fmt.Sprint(contract.Version), "--root", root}, &standardOutput,
		&standardError, rules.All(), nil)
	if !strings.Contains(standardOutput.String(), `"fixedBy":{"cohere-go/consistency-no-long-line":3}`) {
		test.Fatalf("want the run that writes to wrap three lines after gofmt's verdict was kept, got\n%s\n%s",
			standardOutput.String(), standardError.String())
	}
	wrapped, readError := os.ReadFile(file)
	if readError != nil || bytes.Equal(wrapped, original) {
		test.Fatalf("the run that writes left %s as it was (%v)", file, readError)
	}
}

// A renaming run leaves the findings cache as the run after a hand edit of the same bytes would (#2w1kt0r): it lints
// what it wrote through the cache, which misses on the packages it wrote and on every package whose key reaches them
// and keeps them, so the next run restores every package. A copy edited by hand to the renamed bytes shows how many the
// rename's write moved: its next run misses on that many. A package's key holds the keys of the packages it imports
// (see cache.Keys), so the command and the external tests, which import the renamed package, are among them. The
// renamed copy's findings are a --no-cache run's.
func TestARenamingRunLeavesTheCacheAsTheRunAfterAnEditWould(test *testing.T) {
	test.Parallel()

	renamed := copyFixture(test, filepath.Join("testdata", "rename"))
	edited := copyFixture(test, filepath.Join("testdata", "rename"))
	// One system cache for every run of both copies, as a person's, so each restores the standard library alike and
	// the counts compare the project's own packages.
	shared := standardLibrarySource{systemCacheRoot: test.TempDir()}
	runWith(test, renamed, shared, rules.All())
	runWith(test, edited, shared, rules.All())

	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	runWithStandardLibrary([]string{"--contract", fmt.Sprint(contract.Version), "--root", renamed}, &standardOutput,
		&standardError, rules.All(), nil, shared)
	var record contract.FixRecord
	for line := range strings.Lines(standardOutput.String()) {
		if strings.HasPrefix(line, `{"kind":"fix"`) {
			if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
				test.Fatalf("reading the fix record %s: %v", line, decodeError)
			}
		}
	}
	if record.FilesRewritten == 0 {
		test.Fatalf("want the run to rename, got\n%s\n%s", standardOutput.String(), standardError.String())
	}
	for _, changed := range record.ChangedFiles {
		contents, readError := os.ReadFile(changed.File)
		if readError != nil {
			test.Fatalf("reading %s: %v", changed.File, readError)
		}
		relative, relativeError := filepath.Rel(renamed, changed.File)
		if relativeError != nil {
			test.Fatal(relativeError)
		}
		if writeError := os.WriteFile(filepath.Join(edited, relative), contents, 0o644); writeError != nil {
			test.Fatalf("editing %s by hand: %v", relative, writeError)
		}
	}

	next := runWith(test, renamed, shared, rules.All())
	byHand := runWith(test, edited, shared, rules.All())
	if byHand.counts.Hit == 0 || byHand.counts.Missed == 0 || next.counts.Missed != 0 ||
		next.counts.Hit != byHand.counts.Hit+byHand.counts.Missed {
		test.Fatalf(
			"want the run after the rename to restore every package the run after the same edit by hand hits and "+
				"misses, after the rename %+v, by hand %+v",
			next.counts,
			byHand.counts,
		)
	}
	uncached := runWith(test, renamed, shared, rules.All(), "--no-cache")
	if next.withoutCounts != uncached.withoutCounts {
		test.Fatalf("after the rename, cached\n%s\nunder --no-cache\n%s", next.withoutCounts, uncached.withoutCounts)
	}
}
