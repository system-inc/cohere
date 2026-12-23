package go_language

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// flagsOverlayFixture is a module whose greeting package a go flags overlay places two virtual files in, each replaced
// by a file below adapters/testdata, which no walk of go's or the census's enters (#b5shc3f).
var flagsOverlayFixture = filepath.Join("testdata", "flags-overlay")

// flagsOverlayFiles are the fixture's virtual files at root, each by its replacement's path there.
func flagsOverlayFiles(root string) map[string]string {
	return map[string]string{
		filepath.Join(root, "greeting", "one_adapter.go"): filepath.Join(root, "adapters", "testdata", "one.go"),
		filepath.Join(root, "greeting", "two_adapter.go"): filepath.Join(root, "adapters", "testdata", "two.go"),
	}
}

// withFlagsOverlay writes the fixture's overlay at root to a file of the test's own, outside root, and sets the
// process's `GOFLAGS` to name it, as a run under `GOFLAGS='-overlay=<overlay.json>'` is started. It returns the file.
func withFlagsOverlay(test *testing.T, root string) string {
	test.Helper()
	return setFlagsOverlay(test, flagsOverlayFiles(root))
}

// setFlagsOverlay is withFlagsOverlay for an overlay of replace, each virtual file by its replacement's path.
func setFlagsOverlay(test *testing.T, replace map[string]string) string {
	test.Helper()
	encoded, encodeError := json.Marshal(map[string]map[string]string{"Replace": replace})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	overlay := filepath.Join(test.TempDir(), "overlay.json")
	if writeError := os.WriteFile(overlay, encoded, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("GOFLAGS", strings.TrimSpace(os.Getenv("GOFLAGS")+" -overlay="+overlay))
	return overlay
}

// runUnderFlagsOverlay runs cohere-go over root with `--no-fix` and extra, in process, and returns its stream and
// what it said on stderr, failing the test unless it exits with a summary: a run whose types bail writes no lint
// record, which runNoting holds every run to.
func runUnderFlagsOverlay(test *testing.T, root string, extra ...string) (string, string) {
	test.Helper()
	arguments := append([]string{"--contract", fmt.Sprint(contract.Version), "--root", root, "--no-fix"}, extra...)
	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	exitCode := runOverlapping(arguments, nil, &standardOutput, &standardError, rules.All(), nil,
		isolatedSource(test, standardLibrarySource{}), true, nil)
	if exitCode != exitClean && exitCode != exitFindings {
		test.Fatalf("exit %d; stderr:\n%s", exitCode, standardError.String())
	}
	return standardOutput.String(), standardError.String()
}

// A go flags overlay's virtual files are members of the census, each judged from its replacement's bytes, so the
// load reaching them is no file the census never counted: the run counts both, reports the planted initialism at its
// replacement's real path and never at the virtual one, and its inputs record names the overlay file and both
// replacements, so a replay misses when either moves (#b5shc3f).
// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
func TestAFlagsOverlaysVirtualFilesAreCountedAndJudgedAtTheirRealPaths(test *testing.T) {
	root := copyFixture(test, flagsOverlayFixture)
	overlay := withFlagsOverlay(test, root)
	ran, noted := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	if strings.Contains(noted, "census never counted") {
		test.Fatalf("the census never counted the overlay's virtual files:\n%s", noted)
	}
	one := filepath.Join(root, "adapters", "testdata", "one.go")
	finding := `"file":"` + one + `","line":4`
	if !strings.Contains(ran.stream, finding) || !strings.Contains(ran.stream, "oneURL") {
		test.Errorf("the planted initialism is not reported at its replacement's path, %s:\n%s", finding, ran.stream)
	}
	for virtual, real := range flagsOverlayFiles(root) {
		// The inputs record names each replacement; no record names a virtual file but beside its real one.
		if !strings.Contains(ran.stream, `"`+real+`"`) {
			test.Errorf("no record names the replacement %s:\n%s", real, ran.stream)
		}
		for line := range strings.Lines(ran.stream) {
			if strings.Contains(line, `"file":"`+virtual+`"`) {
				test.Errorf("a record names the virtual %s as its file:\n%s", virtual, line)
			}
		}
	}
	if !strings.Contains(ran.stream, `"`+overlay+`"`) {
		test.Errorf("the inputs record names no overlay file %s:\n%s", overlay, ran.stream)
	}
	var project contract.ProjectRecord
	var inputs contract.InputsRecord
	for line := range strings.Lines(ran.stream) {
		var decodeError error
		switch {
		case strings.HasPrefix(line, `{"kind":"project"`):
			decodeError = json.Unmarshal([]byte(line), &project)
		case strings.HasPrefix(line, `{"kind":"inputs"`):
			decodeError = json.Unmarshal([]byte(line), &inputs)
		}
		if decodeError != nil {
			test.Fatal(decodeError)
		}
	}
	// Each virtual name is watched for, so a file written there, which the census refuses, misses a replay.
	for virtual := range flagsOverlayFiles(root) {
		if !watchesForAbsent(inputs, virtual) {
			test.Errorf("the inputs record would replay once %s appears: absent %q, listed %q", virtual, inputs.Absent,
				inputs.Directories)
		}
	}
	// greeting.go and the two virtual files.
	if project.FilesInPackage != 3 || project.FilesOurs != 3 || project.FilesInScope != 3 {
		test.Errorf("want 3 files counted, ours and in scope, the two virtual among them, got %+v", project)
	}
	if !strings.Contains(ran.stream, `"complete":true`) {
		test.Errorf("the run is not complete:\n%s\n%s", ran.stream, noted)
	}
}

// A run that fixes under a go flags overlay refuses outright, in words, before its first record: a fix in a virtual
// file would write to a name no disk holds (#b5shc3f).
// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
func TestAFixingRunUnderAFlagsOverlayRefusesInWords(test *testing.T) {
	root := copyFixture(test, flagsOverlayFixture)
	withFlagsOverlay(test, root)
	arguments := []string{"--contract", fmt.Sprint(contract.Version), "--root", root}
	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	exitCode := runOverlapping(arguments, nil, &standardOutput, &standardError, rules.All(), nil,
		isolatedSource(test, standardLibrarySource{}), true, nil)
	if exitCode != exitRefused {
		test.Errorf("exit %d, want %d", exitCode, exitRefused)
	}
	if !strings.Contains(standardError.String(), "--no-fix") ||
		!strings.Contains(standardError.String(), filepath.Join(root, "greeting", "one_adapter.go")) {
		test.Errorf("the refusal does not say why in words:\n%s", standardError.String())
	}
	if standardOutput.Len() != 0 {
		test.Errorf("a refused run wrote records:\n%s", standardOutput.String())
	}
}

// A listing kept under a go flags overlay is never replayed (#b5shc3f): the listing's key holds the overlay's path
// alone, and its fingerprint walks no replacement, below testdata here as Adamic's are, so a replacement's new import
// would read the old import list. Two runs with the store over one overlay file, a used import added to a replacement
// between them, and the second run's findings are a cold run's.
// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
func TestAListingUnderAFlagsOverlayIsNeverReplayed(test *testing.T) {
	root := copyFixture(test, flagsOverlayFixture)
	withFlagsOverlay(test, root)
	runUnderFlagsOverlay(test, root)
	two := filepath.Join(root, "adapters", "testdata", "two.go")
	importing := "package greeting\n\nimport \"strings\"\n\n// Two is the second adapter's greeting, and " +
		"nothing in it is wrong.\nfunc Two() string {\n\treturn strings.ToUpper(Hello()) + \" two\"\n}\n"
	if writeError := os.WriteFile(two, []byte(importing), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	warm, warmNoted := runUnderFlagsOverlay(test, root)
	cold, coldNoted := runUnderFlagsOverlay(test, root, "--no-cache")
	if !slices.Equal(findingLines(warm), findingLines(cold)) {
		test.Errorf("the run with the store read a stale listing:\n%s\n%s\ncold:\n%s\n%s", warm, warmNoted, cold,
			coldNoted)
	}
	if strings.Contains(warm, `"source":"compiler"`) || !strings.Contains(warm, `"complete":true`) {
		test.Errorf("the run with the store is not a clean, complete check:\n%s\n%s", warm, warmNoted)
	}
}

// go list's own error in a virtual file, here an import nothing provides, is a compiler finding at its replacement's
// path, and no record names the virtual file, though go prints the error's position relative to its working directory
// (#b5shc3f).
// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
func TestGoListsErrorInAFlagsOverlaysFileIsAtItsRealPath(test *testing.T) {
	root := copyFixture(test, flagsOverlayFixture)
	one := filepath.Join(root, "adapters", "testdata", "one.go")
	missing := "package greeting\n\nimport \"example.com/flags/missing\"\n\n// One is the first adapter's name.\n" +
		"func One() string {\n\treturn missing.Name\n}\n"
	if writeError := os.WriteFile(one, []byte(missing), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	withFlagsOverlay(test, root)
	stream, noted := runUnderFlagsOverlay(test, root)
	if !strings.Contains(stream, `"source":"compiler","file":"`+one+`","line":3,"column":8,"severity":"error",`+
		`"rule":"","messageId":"List"`) {
		test.Errorf("go list's error is not a compiler finding at %s:3:\n%s\n%s", one, stream, noted)
	}
	for line := range strings.Lines(stream + noted) {
		if strings.Contains(line, "one_adapter.go") && !strings.HasPrefix(line, `{"kind":"inputs"`) {
			test.Errorf("a record names the virtual file:\n%s", line)
		}
	}
}

// An editor's save of a go flags overlay member's file, at its replacement's path or its virtual name, is refused in
// words before anything is read: it would be loaded apart from the package go reads it in. A save of any other file
// under the same overlay is described as ever (#81c012z).
// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
func TestASaveOfAFlagsOverlaysFileIsRefusedInWords(test *testing.T) {
	root := copyFixture(test, flagsOverlayFixture)
	withFlagsOverlay(test, root)
	describe := func(saved string) error {
		request, parseError := parseInvocation([]string{"--contract", fmt.Sprint(contract.Version), "--root", root,
			"--fix", "--stdin-filepath", saved})
		if parseError != nil {
			test.Fatal(parseError)
		}
		described, describeError := describeProject(request)
		if described != nil {
			test.Cleanup(described.awaitStarted)
		}
		return describeError
	}
	for virtual, real := range flagsOverlayFiles(root) {
		for _, saved := range []string{real, virtual} {
			describeError := describe(saved)
			if describeError == nil || !strings.Contains(describeError.Error(), "--no-fix") ||
				!strings.Contains(describeError.Error(), real) {
				test.Errorf("a save of %s was not refused in words naming %s: %v", saved, real, describeError)
			}
		}
	}
	if describeError := describe(filepath.Join(root, "greeting", "greeting.go")); describeError != nil {
		test.Errorf("a save of a file the overlay leaves alone was refused: %v", describeError)
	}
}

// A go flags overlay entry outside the workspace's modules for a file on the disk, here the toolchain's strings.go, is
// neither a member nor a refusal: the run names it in words, since go compiles its replacement where the load parses
// the disk's bytes, and its inputs record names the file and the replacement, so a replay misses when either moves
// (#81c012z).
// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
func TestAFlagsOverlayEntryOutsideTheWorkspaceIsNamed(test *testing.T) {
	root := copyFixture(test, flagsOverlayFixture)
	goroot := toolchainRoot()
	if goroot == "" {
		test.Fatal("go env named no GOROOT")
	}
	standardFile := filepath.Join(goroot, "src", "strings", "strings.go")
	contents, readError := os.ReadFile(standardFile)
	if readError != nil {
		test.Fatal(readError)
	}
	replacement := filepath.Join(test.TempDir(), "strings.go")
	if writeError := os.WriteFile(replacement, contents, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	replace := flagsOverlayFiles(root)
	replace[standardFile] = replacement
	encoded, encodeError := json.Marshal(map[string]map[string]string{"Replace": replace})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	overlay := filepath.Join(test.TempDir(), "overlay.json")
	if writeError := os.WriteFile(overlay, encoded, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("GOFLAGS", strings.TrimSpace(os.Getenv("GOFLAGS")+" -overlay="+overlay))
	// Named in the root's resolved form, as every overlay path is read, so a temporary directory reached through a link
	// is named where the link leads.
	replacement, resolveError := filepath.EvalSymlinks(replacement)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	stream, noted := runUnderFlagsOverlay(test, root)
	if !strings.Contains(noted, "replaces "+standardFile+", outside the workspace's modules, with "+replacement) {
		test.Errorf("the run does not name %s's replacement in words:\n%s", standardFile, noted)
	}
	for line := range strings.Lines(stream) {
		if !strings.HasPrefix(line, `{"kind":"inputs"`) {
			continue
		}
		for _, file := range []string{standardFile, replacement} {
			if !strings.Contains(line, `"`+file+`"`) {
				test.Errorf("the inputs record names no %s:\n%s", file, line)
			}
		}
		return
	}
	test.Errorf("the run wrote no inputs record:\n%s", stream)
}

// Under a tree reached through a link, an overlay naming its members by absolute paths in the link form is judged
// whole (#rtdekb1): go is handed a copy in the root's resolved form, written once in the temporary directory, so the
// run is complete, judges each member at its replacement's real path, and reads line for line as the same overlay
// written in resolved form under the root itself, which writes no copy and leaves `GOFLAGS` as given. A warm rerun of
// the linked one replays, the copy's name holding every key still. A save of a member by its link-form path is
// refused (#81c012z).
// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
func TestAFlagsOverlayInALinkedTreeNamesItsMembers(test *testing.T) {
	root := copyFixture(test, flagsOverlayFixture)
	link := filepath.Join(test.TempDir(), "linked")
	if linkError := os.Symlink(filepath.Dir(root), link); linkError != nil {
		test.Fatal(linkError)
	}
	linkedRoot := filepath.Join(link, filepath.Base(root))
	temporary := test.TempDir()
	test.Setenv("TMPDIR", temporary)
	givenGoFlags := os.Getenv("GOFLAGS")
	copies := func() []string {
		matches, globError := filepath.Glob(filepath.Join(temporary, "cohere-go-overlay-*.json"))
		if globError != nil {
			test.Fatal(globError)
		}
		return matches
	}
	// Each run's stream but its inputs record, which names each run's own overlay file, as both roots resolve alike.
	withoutInputs := func(stream string) string {
		var kept []string
		for line := range strings.Lines(stream) {
			if !strings.HasPrefix(line, `{"kind":"inputs"`) {
				kept = append(kept, line)
			}
		}
		return strings.Join(kept, "")
	}

	withFlagsOverlay(test, linkedRoot)
	linked, noted := runNoting(test, linkedRoot, standardLibrarySource{}, rules.All(), nil, "--no-cache")
	if strings.Contains(noted, "outside the workspace's modules") {
		test.Errorf("the run read a member named through the link as outside the workspace:\n%s", noted)
	}
	one := filepath.Join(root, "adapters", "testdata", "one.go")
	if !strings.Contains(linked.stream, `"file":"`+one+`","line":4`) || !strings.Contains(linked.stream, "oneURL") ||
		!strings.Contains(linked.stream, `"complete":true`) {
		test.Errorf("the linked run is not complete with the planted initialism at %s:\n%s", one, linked.stream)
	}
	if len(copies()) != 1 {
		test.Errorf("the linked run left %v in the temporary directory, want one copy", copies())
	}

	test.Setenv("GOFLAGS", givenGoFlags)
	withFlagsOverlay(test, root)
	direct := os.Getenv("GOFLAGS")
	directRun, _ := runNoting(test, root, standardLibrarySource{}, rules.All(), nil, "--no-cache")
	if withoutInputs(directRun.stream) != withoutInputs(linked.stream) {
		test.Errorf("under the root itself\n%s\nthrough the link\n%s", directRun.stream, linked.stream)
	}
	if os.Getenv("GOFLAGS") != direct || len(copies()) != 1 {
		test.Errorf("an overlay already resolved moved GOFLAGS to %q from %q or wrote a copy: %v",
			os.Getenv("GOFLAGS"), direct, copies())
	}

	test.Setenv("GOFLAGS", givenGoFlags)
	withFlagsOverlay(test, linkedRoot)
	runNoting(test, linkedRoot, standardLibrarySource{}, rules.All(), nil)
	warm, _ := runNoting(test, linkedRoot, standardLibrarySource{}, rules.All(), nil)
	if warm.counts.Hit == 0 || warm.counts.Missed != 0 {
		test.Errorf("a warm rerun through the link replayed %d and missed %d, want every package replayed",
			warm.counts.Hit, warm.counts.Missed)
	}

	test.Setenv("GOFLAGS", givenGoFlags)
	withFlagsOverlay(test, linkedRoot)
	request, parseError := parseInvocation([]string{"--contract", fmt.Sprint(contract.Version), "--root",
		linkedRoot, "--fix", "--stdin-filepath", filepath.Join(linkedRoot, "adapters", "testdata", "one.go")})
	if parseError != nil {
		test.Fatal(parseError)
	}
	described, describeError := describeProject(request)
	if described != nil {
		test.Cleanup(described.awaitStarted)
	}
	if describeError == nil || !strings.Contains(describeError.Error(), "--no-fix") {
		test.Errorf("a save of a member by its link-form path was not refused: %v", describeError)
	}
}
