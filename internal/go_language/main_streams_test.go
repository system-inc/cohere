package go_language

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/testing/go_root"
)

// platformStreamPattern is the name of a platform's own expected stream.
var platformStreamPattern = regexp.MustCompile(`^expected\.[a-z0-9]+\.jsonl$`)

// expectedStreamPath is the expected stream of the case named name on this machine's platform: `expected.<GOOS>.jsonl`
// when the case has one, and expected.jsonl otherwise. A case keeps one per platform only where its stream honestly
// differs by platform, each with its reason in platformStreamReasons, which TestEveryPlatformStreamDiffersAndSaysWhy
// holds every such file to.
func expectedStreamPath(name string) string {
	platform := filepath.Join("testdata", name, "expected."+runtime.GOOS+".jsonl")
	if _, statError := os.Stat(platform); statError == nil {
		return platform
	}
	return filepath.Join("testdata", name, "expected.jsonl")
}

// platformStreamReasons is why each platform's own expected stream differs from its case's expected.jsonl, by its
// path under testdata: the platform fact the stream records. A platform stream is an escape from a fixture's one
// expectation, so each must say what on that platform makes cohere-go's honest record differ (#gj6rcxs).
var platformStreamReasons = map[string]string{
	"generated-rules-withheld/expected.linux.jsonl": "The generated file calls net/http, the one package the " +
		"response-status rule reads, and on linux net compiles cgo_unix.go, a dependency's cgo the types record " +
		"names as withheld (1 file, 24 declarations), where darwin's net compiles none (#dxn6y2z).",
}

// platformStreamProblems is what is wrong with the platform streams under testdata against reasons: a stream with no
// reason, or a blank one; a stream whose case has no expected.jsonl; a stream byte for byte its case's expected.jsonl,
// which needs no keeping; and a reason for a stream that no longer exists.
func platformStreamProblems(testdata string, reasons map[string]string) ([]string, error) {
	problems := []string{}
	found := map[string]bool{}
	cases, readError := os.ReadDir(testdata)
	if readError != nil {
		return nil, readError
	}
	for _, each := range cases {
		if !each.IsDir() {
			continue
		}
		files, filesError := os.ReadDir(filepath.Join(testdata, each.Name()))
		if filesError != nil {
			return nil, filesError
		}
		for _, file := range files {
			if !platformStreamPattern.MatchString(file.Name()) {
				continue
			}
			relative := each.Name() + "/" + file.Name()
			found[relative] = true
			if strings.TrimSpace(reasons[relative]) == "" {
				problems = append(problems, relative+": no reason in platformStreamReasons")
			}
			platform, platformError := os.ReadFile(filepath.Join(testdata, each.Name(), file.Name()))
			if platformError != nil {
				return nil, platformError
			}
			shared, sharedError := os.ReadFile(filepath.Join(testdata, each.Name(), "expected.jsonl"))
			switch {
			case sharedError != nil:
				problems = append(problems, relative+": its case has no expected.jsonl")
			case bytes.Equal(platform, shared):
				problems = append(problems, relative+": the same as expected.jsonl, so delete it")
			}
		}
	}
	for relative := range reasons {
		if !found[relative] {
			problems = append(problems, relative+": a reason for a stream that does not exist")
		}
	}
	slices.Sort(problems)
	return problems, nil
}

// Every platform stream in testdata differs from its case's expected.jsonl and has a reason, and every reason has its
// stream.
func TestEveryPlatformStreamDiffersAndSaysWhy(test *testing.T) {
	test.Parallel()
	problems, problemsError := platformStreamProblems("testdata", platformStreamReasons)
	if problemsError != nil {
		test.Fatal(problemsError)
	}
	for _, problem := range problems {
		test.Error(problem)
	}
}

// The check finds each kind of problem it names, on streams planted in a testdata of its own: a stream with no
// reason, one identical to its case's expected.jsonl, one whose case has none, and a reason with no stream. A stream
// that differs and has its reason is no problem.
func TestPlatformStreamProblemsFindsEachKind(test *testing.T) {
	test.Parallel()
	testdata := test.TempDir()
	write := func(relative string, contents string) {
		test.Helper()
		path := filepath.Join(testdata, filepath.FromSlash(relative))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	write("honest/expected.jsonl", "shared\n")
	write("honest/expected.linux.jsonl", "linux\n")
	write("reasonless/expected.jsonl", "shared\n")
	write("reasonless/expected.windows.jsonl", "windows\n")
	write("identical/expected.jsonl", "shared\n")
	write("identical/expected.linux.jsonl", "shared\n")
	write("orphaned/expected.linux.jsonl", "linux\n")
	reasons := map[string]string{
		"honest/expected.linux.jsonl":    "a fact of linux",
		"identical/expected.linux.jsonl": "a fact of linux",
		"orphaned/expected.linux.jsonl":  "a fact of linux",
		"gone/expected.linux.jsonl":      "a fact of linux",
	}
	problems, problemsError := platformStreamProblems(testdata, reasons)
	if problemsError != nil {
		test.Fatal(problemsError)
	}
	want := []string{
		"gone/expected.linux.jsonl: a reason for a stream that does not exist",
		"identical/expected.linux.jsonl: the same as expected.jsonl, so delete it",
		"orphaned/expected.linux.jsonl: its case has no expected.jsonl",
		"reasonless/expected.windows.jsonl: no reason in platformStreamReasons",
	}
	if !slices.Equal(problems, want) {
		test.Errorf("problems:\n%s\nwant:\n%s", strings.Join(problems, "\n"), strings.Join(want, "\n"))
	}
}

// compareExpected compares what the run wrote with an expected file, line for line, or rewrites the file under
// -update.
func compareExpected(test *testing.T, path string, actual string) {
	test.Helper()
	if *update {
		if directoryError := os.MkdirAll(filepath.Dir(path), 0o755); directoryError != nil {
			test.Fatalf("updating %s: %v", path, directoryError)
		}
		if writeError := os.WriteFile(path, []byte(actual), 0o644); writeError != nil {
			test.Fatalf("updating %s: %v", path, writeError)
		}
		return
	}
	expected, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatalf("reading %s (run with -update to write it): %v", path, readError)
	}
	expectedLines := strings.Split(string(expected), "\n")
	actualLines := strings.Split(actual, "\n")
	for index := range max(len(expectedLines), len(actualLines)) {
		expectedLine, actualLine := lineAt(expectedLines, index), lineAt(actualLines, index)
		if expectedLine != actualLine {
			test.Errorf("%s line %d:\nwant %s\ngot  %s", path, index+1, expectedLine, actualLine)
		}
	}
}

func lineAt(lines []string, index int) string {
	if index < len(lines) {
		return lines[index]
	}
	return "(no line)"
}

// The parts of a stream that vary from run to run and machine to machine.
var (
	elapsedPattern = regexp.MustCompile(`"elapsedMilliseconds":\d+`)
	packagesLoaded = regexp.MustCompile(`(holds its export data|restoring analysis only): \d+ packages`)
	// The packages the findings cache missed, wrote and could not store, the facts it dropped, the waves it
	// analyzed them in, and the records the builds' packs served, found stale and did not hold (#b2t9xmf), count the
	// toolchain's own packages, which a Go release changes, as it changes the packages loaded; the shard stamps the
	// builds read turn on which shards cohere-go's keys fall in, and which build asked first. Hit stays, since a fresh
	// copy hits nothing.
	// The milliseconds the cgo tool's load took vary like any elapsed time.
	cgoMillisecondsPattern = regexp.MustCompile(`("cgoTranslation":\{"packages":\d+,"milliseconds":)\d+`)
	cachePackagesPattern   = regexp.MustCompile(
		`"(missed|written|unstorable|factsDropped|factsSkipped|waves|records(Served|Stale|Missed)|shardReads)":\d+`)
	panicFramesPattern = regexp.MustCompile(`, at [^"]*"`)
	buildTargetPattern = regexp.MustCompile(`"target":"[^"]*"`)
	// buildTimingPattern is a build record's times and, under `--timing`, its heap holdings, each written only when not
	// 0, so one that took under a millisecond on one run and more on the next would appear and vanish: each is
	// normalized to 0, which the record writes by leaving it out.
	buildTimingPattern = regexp.MustCompile(
		`,"((load|lint|decide|keep|wait|shareGateWait|lintWait)Milliseconds|heldAt(LoadEnd|LintPeak)Bytes)":\d+`)
	// systemCacheCountsPattern is what the system cache restored and wrote, the run's and each build's (#syscache),
	// which count the toolchain's own packages, as the findings cache's do, and turn on what ran before over the same
	// system cache, and each build's hits whose body it took from the run's memo of decoded bodies (#qqyq61s), which
	// under `--no-cache` too count the standard library's bodies the host read from the system cache, and turn on
	// which build read a body first when builds run side by side, each written only when not 0: left out as the times
	// are. A test of what the memo shared reads the stream before this.
	systemCacheCountsPattern = regexp.MustCompile(
		`,"(standardLibraryFromSystemCache|systemCacheWritten|systemCacheRestored|sharedBodyHits)":\d+`)
	// lintWaitedPattern is whether an extra build's lint waited for its weight at the gate, which turns on how the
	// builds side by side fall in time and never reaches the verdict, so it is left out as the times are.
	lintWaitedPattern     = regexp.MustCompile(`,"lintWaited":true`)
	checkedByBuildPattern = regexp.MustCompile(`"reason":"checked by the [^"]* build"`)
	// buildsAtOncePattern is how many extra builds ran side by side, the host's live heap, the first build's holding
	// and the peak factor that was decided by, whether the slack added a build, whether the host's live heap alone
	// decided it at the share gate (#ghb3rcn), and the run's pool's size, one slot per core, which the machine decides
	// and the verdict never reads, so they are left out as the times are. The slack
	// sits between the factor and the pool's size, and a pattern that skipped it left both in whenever the measured
	// headroom added a build, a test process's heap under load deciding (#f0h29a2).
	buildsAtOncePattern = regexp.MustCompile(
		`,"buildsAtOnce":\d+(,"buildsWidthLiveBytes":\d+,"buildsWidthBuildBytes":\d+,"buildsWidthPeakFactor":[\d.]+)?` +
			`(,"buildsWidthSlack":true)?(,"buildsWidthFromHostLive":true)?(,"buildsPoolSize":\d+)?`)
	hostTarget           = " on " + runtime.GOOS + "/" + runtime.GOARCH
	normalizedProvenance = contract.ProvenanceRecord{
		Contract: contract.Version, Program: programName, Version: "test", Commit: "test", Toolchain: "test",
	}
)

// toolchainRoot is the toolchain's `GOROOT`, found once in this process, or "" when it can't be found, in which case
// no path is normalized for it and a stream naming the toolchain's files compares unnormalized.
var toolchainRoot = sync.OnceValue(func() string {
	root, findError := go_root.Find()
	if findError != nil {
		return ""
	}
	return root
})

// normalize makes a stream comparable across runs: the copy's root reads /project, every elapsed time 0, the
// provenance fixed, the inputs held to the copy's own paths (the toolchain's, the module cache's and the temporary
// directory's move with the machine), the standard library's package count (which moves with the toolchain) N, a
// panic's frames (which move with this file) left out, the host's target `host`, and each build's target in the lint
// record `target`, as in the reason the project record gives a file another build checks, since every build is made
// on the host's `GOOS` or `GOARCH` and its cgo.
func normalize(stream string, root string) string {
	lines := strings.SplitAfter(stream, "\n")
	for index, line := range lines {
		if strings.HasPrefix(line, `{"kind":"provenance"`) {
			var provenance bytes.Buffer
			if writeError := contract.NewWriter(&provenance).Write(normalizedProvenance); writeError == nil {
				lines[index] = provenance.String()
			}
		}
		if strings.HasPrefix(line, `{"kind":"inputs"`) {
			lines[index] = inputsInside(line, root)
		}
	}
	normalized := strings.Join(lines, "")
	normalized = strings.ReplaceAll(normalized, root, "/project")
	// The toolchain's own files, as a dependency's cgo the record names as withheld, sit where the machine keeps Go.
	if goroot := toolchainRoot(); goroot != "" {
		normalized = strings.ReplaceAll(normalized, goroot+string(filepath.Separator), "/goroot/")
	}
	normalized = elapsedPattern.ReplaceAllString(normalized, `"elapsedMilliseconds":0`)
	normalized = packagesLoaded.ReplaceAllString(normalized, "$1: N packages")
	normalized = cachePackagesPattern.ReplaceAllString(normalized, `"$1":0`)
	normalized = cgoMillisecondsPattern.ReplaceAllString(normalized, "${1}0")
	normalized = panicFramesPattern.ReplaceAllString(normalized, `, at <frames>"`)
	normalized = buildTargetPattern.ReplaceAllString(normalized, `"target":"target"`)
	normalized = buildTimingPattern.ReplaceAllString(normalized, "")
	normalized = systemCacheCountsPattern.ReplaceAllString(normalized, "")
	normalized = lintWaitedPattern.ReplaceAllString(normalized, "")
	normalized = buildsAtOncePattern.ReplaceAllString(normalized, "")
	normalized = checkedByBuildPattern.ReplaceAllString(normalized, `"reason":"checked by the target build"`)
	normalized = withHostArchitectureUnnamed(normalized, runtime.GOARCH)
	return strings.ReplaceAll(normalized, hostTarget, " on host")
}

// withHostArchitectureUnnamed is stream with architecture, the host's, written `architecture` in the two reasons that
// name a platform cohere-go made on the host's own architecture (#h7cztk1): the project record's reason for a file
// only a cgo build of another platform compiles, which cohere-go reaches only for a platform on the host's
// architecture (one on another architecture is given its own reason first, project.BuildsFor), and the lint record's
// reason an extra build linted none of a file, which names the build. The fixtures that hold them name no target
// platform, so each such build is made on the host's `GOARCH`, and the architecture in them is always the machine's.
func withHostArchitectureUnnamed(stream string, architecture string) string {
	return strings.NewReplacer(
		"/"+architecture+" cgo builds it, and cgo is on only for the host's own platform",
		"/architecture cgo builds it, and cgo is on only for the host's own platform",
		"/"+architecture+" build compiles it, and its load found",
		"/architecture build compiles it, and its load found",
	).Replace(stream)
}

// The two reasons that name the host's architecture read alike whichever architecture the machine has (#h7cztk1): a
// line written on an arm64 host and the same line written on an amd64 host normalize to one, so the goldens hold on
// either, and a line that names another architecture than the host's is left as it was.
func TestTheHostsArchitectureReadsAlikeInEveryReasonThatNamesIt(test *testing.T) {
	test.Parallel()
	lineOn := func(architecture string) string {
		return `{"reason":"only windows/` + architecture + ` cgo builds it, and cgo is on only for the host's own ` +
			`platform"},{"notLintedReason":"the windows/` + architecture + ` build compiles it, and its load found ` +
			`a type error"}`
	}
	fromArm, fromAmd := withHostArchitectureUnnamed(
		lineOn("arm64"),
		"arm64",
	), withHostArchitectureUnnamed(lineOn("amd64"),
		"amd64")
	if fromArm != fromAmd || strings.Contains(fromArm, "arm64") {
		test.Errorf(
			"the line from an arm64 host normalizes to\n%s\nand from an amd64 host to\n%s\nwant one, naming no "+
				"architecture",
			fromArm,
			fromAmd,
		)
	}
	if other := lineOn("amd64"); withHostArchitectureUnnamed(other, "arm64") != other {
		test.Errorf(
			"a line naming amd64 on an arm64 host was rewritten to %s",
			withHostArchitectureUnnamed(other, "arm64"),
		)
	}
}

// inputsInside is an inputs record's line with only the paths at or below root kept, or the line as it was when it
// does not decode, so the comparison shows it.
func inputsInside(line string, root string) string {
	var record contract.InputsRecord
	if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
		return line
	}
	keep := func(paths []string) []string {
		kept := []string{}
		for _, path := range paths {
			if insideScope(path, []string{root}) {
				kept = append(kept, path)
			}
		}
		return kept
	}
	record = contract.InputsRecord{
		Files: keep(record.Files), Directories: keep(record.Directories), Absent: keep(record.Absent),
	}
	var written bytes.Buffer
	writer := contract.NewWriter(&written)
	if writeError := writer.Write(normalizedProvenance); writeError != nil {
		return line
	}
	written.Reset()
	if writeError := writer.Write(record); writeError != nil {
		return line
	}
	return written.String()
}
