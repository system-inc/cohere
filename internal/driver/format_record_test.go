package driver

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// The format record decides what the default format scope holds, so each test below asserts the exact
// set it puts in scope, name by name. "Some files were in scope" is what a record that skips the wrong
// ones also produces.

// recordFixture is a project on disk with a declared submodule and an undeclared clone, and a child
// that walks it for real. The record lives in the real cache table, in the project's cache directory, read and
// written by a run of the test's own, so the tests share nothing and run in parallel.
type recordFixture struct {
	root       string
	formatter  *fakeFormatter
	invocation *cohereInvocation
}

func newRecordFixture(test *testing.T) recordFixture {
	test.Helper()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"A.ts":         "export const a = 1;\n",
		"B.ts":         "export const b = 2;\n",
		"notes.txt":    "not formatted by anything\n",
		".gitignore":   "ignored/\n",
		"ignored/C.ts": "export const c = 3;\n",
		".gitmodules":  "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
		// A submodule's `.git` is a gitlink file.
		"library/.git":     "gitdir: ../.git/modules/library\n",
		"library/Inner.ts": "export const inner = 4;\n",
		// A clone nobody declared.
		"projects/clone/.git/HEAD": "ref: refs/heads/main\n",
		"projects/clone/Outer.ts":  "export const outer = 5;\n",
	})
	formatter := &fakeFormatter{handled: []string{".ts"}}
	formatter.enumerate = func(directory string) (format_files.Enumeration, error) {
		return format_files.Enumerate(directory, formatter.Handles)
	}
	return recordFixture{root: root, formatter: formatter, invocation: testInvocationIn(root)}
}

func (fixture recordFixture) path(name string) string {
	return filepath.Join(fixture.root, filepath.FromSlash(name))
}

// scope loads the record the way a run does and returns the default scope's files, relative and
// sorted, with the universe and the record it read.
func (fixture recordFixture) scope(test *testing.T) ([]string, []string, *formatRecord, string) {
	test.Helper()
	record := loadFormatRecord(fixture.invocation, fixture.root)
	scope, universe := unformattedScope(fixture.invocation, fixture.formatter, record, fixture.root)
	return fixture.relative(test, scope.FileNames), universe, record, scope.Description
}

func (fixture recordFixture) relative(test *testing.T, files []string) []string {
	test.Helper()
	out := []string{}
	for _, file := range files {
		relative, relativePathError := filepath.Rel(fixture.root, file)
		if relativePathError != nil {
			test.Fatal(relativePathError)
		}
		out = append(out, filepath.ToSlash(relative))
	}
	return out
}

// formatEverything runs the files in scope through an observed transform the way the fix phase does,
// with a formatter that finds every file already formatted, and saves the record.
func (fixture recordFixture) formatEverything(test *testing.T) {
	test.Helper()
	record := loadFormatRecord(fixture.invocation, fixture.root)
	scope, universe := unformattedScope(fixture.invocation, fixture.formatter, record, fixture.root)
	transform := record.observe(formatTransform(fixture.formatter), fixture.formatter.OptionsFingerprint, nil)
	for _, fileName := range scope.FileNames {
		if _, transformError := transform(fileName, readForTest(test, fileName), nil); transformError != nil {
			test.Fatal(transformError)
		}
	}
	if saveError := record.save(universe); saveError != nil {
		test.Fatal(saveError)
	}
}

// aged moves the files' modification times into the past, and waits out the second inside which no signature is
// recorded, since nothing moves a change time back. The next read can be answered by stat alone.
func aged(test *testing.T, paths ...string) {
	test.Helper()
	old := time.Now().Add(-time.Minute)
	for _, path := range paths {
		if changeTimesError := os.Chtimes(path, old, old); changeTimesError != nil {
			test.Fatal(changeTimesError)
		}
	}
	time.Sleep(1100 * time.Millisecond)
}

func assertScope(test *testing.T, got []string, want ...string) {
	test.Helper()
	expected := want
	if want == nil {
		expected = []string{}
	}
	if !reflect.DeepEqual(got, expected) {
		test.Fatalf("in scope %v, expected %v", got, expected)
	}
}

// TestWithNoRecordEveryFileOfTheRepositoryIsInScopeAndNoSubmoduleIs: the universe stops at the
// repository's own boundary. Writes stay inside one repository (@system_cohere, 2026-10-03), so the
// declared submodule is formatted by a run inside it and only read from here, by the check (see
// checkNestedRepositories); it used to be walked into and written.
func TestWithNoRecordEveryFileOfTheRepositoryIsInScopeAndNoSubmoduleIs(test *testing.T) {
	test.Parallel()
	fixture := newRecordFixture(test)
	files, universe, _, description := fixture.scope(test)

	// The ignored file, the undeclared clone and the declared submodule are all outside the universe.
	assertScope(test, files, "A.ts", "B.ts")
	if len(universe) != 2 {
		test.Fatalf("universe %v, expected the two files in scope", fixture.relative(test, universe))
	}
	for _, want := range []string{
		"all 2 files, because no earlier check is on record",
		"skipped nested repositories library, projects/clone",
	} {
		if !strings.Contains(description, want) {
			test.Errorf("the scope line does not say %q:\n%s", want, description)
		}
	}
}

func TestTheRecordScopesWhatChangedSinceCohereLastLooked(test *testing.T) {
	test.Parallel()
	fixture := newRecordFixture(test)
	fixture.formatEverything(test)

	files, _, _, description := fixture.scope(test)
	assertScope(test, files)
	if !strings.Contains(description, "0 of 2 files not on record as formatted") {
		test.Errorf("an unchanged tree's scope line: %s", description)
	}

	original := readForTest(test, fixture.path("A.ts"))
	writeTree(test, fixture.root, map[string]string{"A.ts": "export const a = 10;\n"})
	files, _, _, _ = fixture.scope(test)
	assertScope(test, files, "A.ts")

	// Edited back to the bytes on record: unchanged, whatever its modification time says.
	writeTree(test, fixture.root, map[string]string{"A.ts": original})
	files, _, _, _ = fixture.scope(test)
	assertScope(test, files)

	// A new file nobody has formatted is in scope, untracked or not: nothing here asks git.
	writeTree(test, fixture.root, map[string]string{"New.ts": "export const fresh = 6;\n"})
	// An edit inside the submodule is the submodule's run's to format, not this one's: the project's
	// check reports it as the submodule's drift instead.
	writeTree(test, fixture.root, map[string]string{"library/Inner.ts": "export const inner = 40;\n"})
	files, _, _, _ = fixture.scope(test)
	assertScope(test, files, "New.ts")
}

func TestADeletedFileLeavesTheScopeAndTheRecord(test *testing.T) {
	test.Parallel()
	fixture := newRecordFixture(test)
	fixture.formatEverything(test)
	if removeError := os.Remove(fixture.path("B.ts")); removeError != nil {
		test.Fatal(removeError)
	}

	files, universe, record, _ := fixture.scope(test)
	assertScope(test, files)
	if saveError := record.save(universe); saveError != nil {
		test.Fatal(saveError)
	}
	stored := readFormatSection(fixture.invocation, fixture.root)
	if stored == nil {
		test.Fatal("the record was not written to the cache table")
	}
	if _, kept := stored.Entries[fixture.path("B.ts")]; kept {
		test.Fatal("the record kept an entry for a deleted file")
	}
	if len(stored.Entries) != 1 {
		test.Fatalf("the record holds %d entries, expected the one file that remains", len(stored.Entries))
	}
}

// An unformatted file checked under --no-fix records the text the formatter would write, which is not
// what is on disk, so the file stays in scope and keeps being reported until it is written.
func TestAnUnformattedFileStaysInScopeUntilItIsWritten(test *testing.T) {
	test.Parallel()
	fixture := newRecordFixture(test)
	fixture.formatter.format = func(fileName string, text string) (string, error) {
		return strings.ReplaceAll(text, "  ", " "), nil
	}
	writeTree(test, fixture.root, map[string]string{"A.ts": "export const a  = 1;\n"})
	fixture.formatEverything(test)

	files, _, _, _ := fixture.scope(test)
	assertScope(test, files, "A.ts")

	// Written as the formatter would write it, it is on record.
	writeTree(test, fixture.root, map[string]string{"A.ts": "export const a = 1;\n"})
	files, _, _, _ = fixture.scope(test)
	assertScope(test, files)
}

func TestAnOptionsChangeSendsItsFilesBackThroughTheFormatter(test *testing.T) {
	test.Parallel()
	fixture := newRecordFixture(test)
	fixture.formatEverything(test)
	fixture.formatter.options = func(fileName string) (string, error) {
		if strings.HasSuffix(fileName, "B.ts") {
			return "printWidth 80", nil
		}
		return "fake options", nil
	}

	files, _, _, _ := fixture.scope(test)
	assertScope(test, files, "B.ts")
}

func TestARecordFromAnotherCohereSaysNothing(test *testing.T) {
	test.Parallel()
	fixture := newRecordFixture(test)
	fixture.formatEverything(test)

	stored := readFormatSection(fixture.invocation, fixture.root)
	stored.Key = "another cohere"
	if writeFormatSectionError := writeFormatSection(
		fixture.invocation,
		fixture.root,
		stored,
	); writeFormatSectionError != nil {
		test.Fatal(writeFormatSectionError)
	}

	// A test binary is a build nobody stamped, so it says its record is keyed on the binary file; a stamped build
	// says the formatter changed, which TestTheRecordFollowsTheFormatterNotTheBinary reads.
	files, _, _, description := fixture.scope(test)
	assertScope(test, files, "A.ts", "B.ts")
	if !strings.Contains(description, "this build carries no formatter identity, so its record is keyed on") {
		test.Errorf("the scope line does not say why every file is in scope: %s", description)
	}

	// An unreadable table is the same answer, never an error.
	if writeError := os.WriteFile(
		filepath.Join(cache_directory.For(fixture.root, "."), "format.gob"),
		[]byte("not a cache table"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	files, _, _, _ = fixture.scope(test)
	assertScope(test, files, "A.ts", "B.ts")
}

// The stat shortcut is only taken once the bytes were read and matched, and a file whose bytes change
// is caught whether or not its size does.
func TestAVerifiedFileIsAnsweredByStatAndAnEditIsStillSeen(test *testing.T) {
	test.Parallel()
	fixture := newRecordFixture(test)
	fixture.formatEverything(test)
	aged(test, fixture.path("A.ts"), fixture.path("B.ts"))

	// The first read verifies by content and records each signature.
	files, universe, record, _ := fixture.scope(test)
	assertScope(test, files)
	if saveError := record.save(universe); saveError != nil {
		test.Fatal(saveError)
	}
	reloaded := loadFormatRecord(fixture.invocation, fixture.root)
	if entry := reloaded.entries[fixture.path("A.ts")]; entry.ModifiedNanoseconds == 0 {
		test.Fatal("a file read and matched was given no signature, so every run reads it again")
	}

	// Same size, new bytes.
	writeTree(test, fixture.root, map[string]string{"A.ts": "export const a = 9;\n"})
	files, _, _, _ = fixture.scope(test)
	assertScope(test, files, "A.ts")
}

// A file put in another's place under the size and modification time it had is read again, and so is one written over
// under them. Only its change time or its inode says so.
func TestAFileReplacedUnderItsOldSizeAndTimeIsStillSeen(test *testing.T) {
	test.Parallel()
	const other = "export const a = 9;\n"
	for name, replace := range map[string]func(test *testing.T, path string){
		"written over": func(test *testing.T, path string) {
			if writeError := os.WriteFile(path, []byte(other), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		},
		"another file moved there": func(test *testing.T, path string) {
			if writeError := os.WriteFile(path+".new", []byte(other), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			if renameError := os.Rename(path+".new", path); renameError != nil {
				test.Fatal(renameError)
			}
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newRecordFixture(test)
			fixture.formatEverything(test)
			path := fixture.path("A.ts")
			aged(test, path)
			// Signed by the run that reads it, which finds its bytes on record.
			fixture.formatEverything(test)
			before, statError := os.Stat(path)
			if statError != nil {
				test.Fatal(statError)
			}
			if !loadFormatRecord(fixture.invocation, fixture.root).entries[path].IsSignedAs(path, before) {
				test.Fatal("the file was given no signature, so it would be read again whatever took its place")
			}

			replace(test, path)
			if changeTimesError := os.Chtimes(path, before.ModTime(), before.ModTime()); changeTimesError != nil {
				test.Fatal(changeTimesError)
			}
			after, statError := os.Stat(path)
			if statError != nil {
				test.Fatal(statError)
			}
			if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
				test.Fatalf("its size and time moved, which says it changed: %v and %v", before, after)
			}
			files, _, _, _ := fixture.scope(test)
			assertScope(test, files, "A.ts")
		})
	}
}

func TestDeclaredSubmodulesReadsTheGitmodulesPaths(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeTree(test, directory, map[string]string{".gitmodules": "" +
		"[submodule \"libraries/structure\"]\n" +
		"\tpath = libraries/structure\n" +
		"\turl = git@github.com:example/structure.git\n" +
		"\tbranch = main\n" +
		"[submodule \"quoted\"]\n" +
		"\tpath = \"libraries/with space\"\n"})

	declared, declaredSubmodulesError := declaredSubmodules(directory)
	if declaredSubmodulesError != nil {
		test.Fatal(declaredSubmodulesError)
	}
	want := map[string]struct{}{"libraries/structure": {}, "libraries/with space": {}}
	if !reflect.DeepEqual(declared, want) {
		test.Fatalf("declared %v, expected %v", declared, want)
	}

	if none, declaredSubmodulesError := declaredSubmodules(
		test.TempDir(),
	); declaredSubmodulesError != nil || len(none) != 0 {
		test.Fatalf("a repository with no .gitmodules declared %v (err %v)", none, declaredSubmodulesError)
	}
}

// The record follows the formatter, not the binary. Three builds of this command, each handed to a run in this
// process as the stamps its linker would have written and keyed on a binary file of its own: two from different
// commits stamped with the same formatter identity, and a third whose formatter differs. The second must read what
// the first recorded, though its binary is another file, and the third must start over. This is the property that
// keeps a lint-only cohere commit from reformatting the tree, and the one that must not keep a record across a printer
// change. It used to link three binaries, most of its 9 seconds (#nxgt2ca). The stamp's own way in, the linker's
// variable to provenance.Current, is TestCurrentCarriesTheStampedFormatterIdentity's.
func TestTheRecordFollowsTheFormatterNotTheBinary(test *testing.T) {
	test.Parallel()
	// Each build's binary, a file of its own size, which the run cache and the format record stat and never start.
	binaries := test.TempDir()
	writeTree(test, binaries, map[string]string{
		"first/cohere":           "the first build\n",
		"lint-only/cohere":       "a build from a lint-only commit\n",
		"printer-changed/cohere": "a build whose printer changed\n",
	})
	stamped := func(selfCommit string, formatter string, binary string) inProcessRun {
		provenance := provenance.Current()
		provenance.SelfCommit, provenance.FormatterIdentity = selfCommit, formatter
		return inProcessRun{provenance: provenance, executable: filepath.Join(binaries, binary, "cohere")}
	}
	first := stamped(strings.Repeat("1", 40), "formatterA", "first")
	lintOnly := stamped(strings.Repeat("2", 40), "formatterA", "lint-only")
	printerChanged := stamped(strings.Repeat("2", 40), "formatterB", "printer-changed")

	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": fixScopeTsconfig,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			"{ \"extends\": \"./NexusCohere.jsonc\", \"rules\": {} }\n",
		),
		"NexusCohere.jsonc": "{ \"format\": { \"ignore\": [] } }\n",
		"Tidy.ts":           "export const tidy = 1;\n",
		"Ugly.ts":           "export const ugly   =   1\n",
	})
	run := func(build inProcessRun, arguments ...string) string {
		test.Helper()
		output, _ := runInProcessAs(test, build, root, nil, verboseArguments(arguments)...)
		return output
	}

	run(first, "--fix", "--format")
	if output := run(
		lintOnly,
		"--no-fix",
		"--format",
	); !strings.Contains(output, "0 of 5 files not on record as formatted") {
		test.Fatalf("a build from another commit with the same formatter did not read the record:\n%s", output)
	}
	if output := run(
		printerChanged,
		"--no-fix",
		"--format",
	); !strings.Contains(output, "all 5 files, because the formatter changed since the last check") {
		test.Fatalf("a build with another formatter trusted the record:\n%s", output)
	}
}

// The record holds in a copy of the project taken with its cache, as a commit gate's extract is, and still follows the
// formatter (#cqzwpnc). A release carries no formatter identity, so it keys on its version and commits: a copy at
// another path read by the same release reads what the original recorded, and another release over the same bytes
// and options starts over. A build that can name neither keys on its binary file, which under the project is named
// from the root, so a copy with its installed binary reads the record too.
func TestTheRecordHoldsInACopyAndFollowsTheRelease(test *testing.T) {
	test.Parallel()
	tree := map[string]string{
		"tsconfig.json": fixScopeTsconfig,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			"{ \"extends\": \"./NexusCohere.jsonc\", \"rules\": {} }\n",
		),
		"NexusCohere.jsonc":                   "{ \"format\": { \"ignore\": [] } }\n",
		".gitignore":                          ".cache/\nnode_modules/\n",
		"Tidy.ts":                             "export const tidy = 1;\n",
		"Ugly.ts":                             "export const ugly   =   1\n",
		"node_modules/@system-inc/cohere/bin": "an installed build\n",
	}
	released := func(version string, commit string, root string) inProcessRun {
		stamp := provenance.Current()
		stamp.Version, stamp.SelfCommit, stamp.SourceTreeModified, stamp.FormatterIdentity = version, commit, false, ""
		return inProcessRun{provenance: stamp, executable: filepath.Join(root, "node_modules/@system-inc/cohere/bin")}
	}
	unstamped := func(root string) inProcessRun {
		stamp := provenance.Current()
		stamp.Version, stamp.FormatterIdentity = "dev", ""
		return inProcessRun{provenance: stamp, executable: filepath.Join(root, "node_modules/@system-inc/cohere/bin")}
	}
	run := func(build inProcessRun, root string, arguments ...string) string {
		test.Helper()
		output, _ := runInProcessAs(test, build, root, nil, verboseArguments(arguments)...)
		return output
	}
	const onRecord = "0 of 5 files not on record as formatted"

	for _, scenario := range []struct {
		name  string
		build func(root string) inProcessRun
	}{
		{"a release", func(root string) inProcessRun { return released("0.2.1298", strings.Repeat("1", 40), root) }},
		{"an unstamped build keyed on its installed binary", unstamped},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			test.Parallel()
			original := filepath.Join(test.TempDir(), "lane")
			writeTree(test, original, tree)
			run(scenario.build(original), original, "--fix", "--format")
			copied := filepath.Join(test.TempDir(), "extract", "deeper", "tree")
			copyTree(test, original, copied)
			output := run(scenario.build(copied), copied, "--no-fix", "--format")
			if !strings.Contains(output, onRecord) {
				test.Fatalf("a copy taken with its cache did not read the record:\n%s", output)
			}
		})
	}

	// Each pair is a build that records and another over the same bytes and options, which must format every file:
	// either its formatter can differ from the first's, or it cannot say. Each part of a release's key is varied
	// alone, and a build whose release fields cannot vouch for its formatter keys on its binary, which here differs
	// only in its modification time. The compiler and toolchain are held twice: the cache table refuses a file
	// another compiler or toolchain wrote before the key is read, so those two rows pass without the key's fields.
	const base = "0.2.1298"
	commit := strings.Repeat("1", 40)
	stamped := func(root string, change func(*provenance.Provenance)) inProcessRun {
		build := released(base, commit, root)
		change(&build.provenance)
		return build
	}
	// unchanged leaves a release as stamped: the first build of a pair that varies one field in the second.
	unchanged := func(*provenance.Provenance) {
		// Nothing to change: the release as released is the build being compared against.
	}
	dirty := func(stamp *provenance.Provenance) { stamp.SourceTreeModified = true }
	embedded := func(stamp *provenance.Provenance) { stamp.Module = "example.com/host v1.0.0 h1:sum" }
	for _, pair := range []struct {
		name          string
		first, second func(*provenance.Provenance)
		touchBinary   bool
	}{
		{"another version", unchanged, func(stamp *provenance.Provenance) { stamp.Version = "0.2.1299" }, false},
		{"another commit", unchanged, func(stamp *provenance.Provenance) {
			stamp.SelfCommit = strings.Repeat("2", 40)
		}, false},
		{"another compiler", unchanged, func(stamp *provenance.Provenance) {
			stamp.CompilerCommit = strings.Repeat("3", 40)
		}, false},
		{"another toolchain", unchanged, func(stamp *provenance.Provenance) { stamp.GoToolchain = "go0.0.0" }, false},
		{"two builds from modified trees at one version and commit", dirty, dirty, true},
		{"two builds of a host that embeds cohere at one version and commit", embedded, embedded, true},
	} {
		test.Run(pair.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, tree)
			run(stamped(root, pair.first), root, "--fix", "--format")
			if pair.touchBinary {
				later := time.Now().Add(time.Hour)
				binary := filepath.Join(root, "node_modules/@system-inc/cohere/bin")
				if touchError := os.Chtimes(binary, later, later); touchError != nil {
					test.Fatal(touchError)
				}
			}
			if output := run(stamped(root, pair.second), root, "--no-fix", "--format"); !strings.Contains(
				output,
				"all 5 files, because",
			) {
				test.Fatalf("a build whose formatter can differ trusted the record:\n%s", output)
			}
		})
	}
}

// A run that learned nothing of any file leaves the record's own file as it was, and one that learned something writes
// it (#krx0yrx). The write replaces the file, so a file that is still the same one was not written.
func TestARunThatLearnedNothingLeavesTheRecordAsItWas(test *testing.T) {
	test.Parallel()
	fixture := newRecordFixture(test)
	recorded := func() os.FileInfo {
		test.Helper()
		information, statError := os.Stat(filepath.Join(cache_directory.For(fixture.root, "."), "format.gob"))
		if statError != nil {
			test.Fatal(statError)
		}
		return information
	}
	for _, name := range []string{"A.ts", "B.ts"} {
		aged(test, fixture.path(name))
	}
	steps := []struct {
		name      string
		change    func()
		isWritten bool
	}{
		{"nothing changed, and each file's size and time are learned", func() {
			// The files are as they were when the record was first written.
		}, true},
		{"nothing changed", func() {
			// The files are as the record has them.
		}, false},
		{"a file formats under other options", func() {
			fixture.formatter.options = func(string) (string, error) { return "printWidth 80", nil }
		}, true},
		{"nothing changed, and each file's size and time are learned again", func() {
			// New options left new entries, which have neither yet.
		}, true},
		{"nothing changed under the other options", func() {
			// The files are as the record has them.
		}, false},
		{"a file is gone", func() {
			if removeError := os.Remove(fixture.path("B.ts")); removeError != nil {
				test.Fatal(removeError)
			}
		}, true},
		{"the record is another formatter's, and no file is left to format", func() {
			stored := readFormatSection(fixture.invocation, fixture.root)
			stored.Key = "another cohere"
			if writeError := writeFormatSection(fixture.invocation, fixture.root, stored); writeError != nil {
				test.Fatal(writeError)
			}
			if removeError := os.Remove(fixture.path("A.ts")); removeError != nil {
				test.Fatal(removeError)
			}
		}, true},
		{"no file is left to format, and the record says so", func() {
			// The record is this formatter's now, with nothing in it.
		}, false},
	}
	fixture.formatEverything(test)
	for _, step := range steps {
		step.change()
		before := recorded()
		fixture.formatEverything(test)
		if isWritten := !os.SameFile(before, recorded()); isWritten != step.isWritten {
			test.Errorf("%s: the record is written: %t, want %t", step.name, isWritten, step.isWritten)
		}
	}
}
