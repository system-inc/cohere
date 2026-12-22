package rules

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// fingerprintRowRootLayout is the Structure layout an entry imports, where the configuration's `paths` map its name.
const fingerprintRowRootLayout = "libraries/structure/source/layouts/RootLayout.ts"

// fingerprintRowConfiguration is one project for every row: TSX files, and Nexus and Structure reached by their
// aliases, as a Structure project reaches them. A file in the outside folder is one the tsconfig doesn't name, in the
// program only when another file imports it.
const fingerprintRowConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "ESNext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"allowImportingTsExtensions": true,
		"jsx": "preserve",
		"noEmit": true,
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"], "@structure/*": ["./libraries/structure/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx"],
	"exclude": ["outside/**", "node_modules/**"]
}`

// fingerprintRow is one kind of program data one derived rule's verdict reads: a project, the file judged, the
// rule's option element, and an edit to that data which leaves the judged file's bytes alone and moves the judged
// file's findings.
type fingerprintRow struct {
	rule string
	data string
	// folder is where under the temporary directory the project is written, empty for the directory itself.
	folder string
	files  map[string]string
	judged string
	// source is the judged file's text.
	source string
	// option is the rule's one option element as JSON, empty for a bare severity.
	option string
	// edit changes the project at root and returns the project's root afterward, which only a move changes.
	edit func(test *testing.T, root string) string
}

// writing is an edit that writes text to the project's file name.
func writing(name string, text string) func(test *testing.T, root string) string {
	return func(test *testing.T, root string) string {
		test.Helper()
		writeRowFile(test, root, name, text)
		return root
	}
}

// removing is an edit that deletes the project's file name.
func removing(name string) func(test *testing.T, root string) string {
	return func(test *testing.T, root string) string {
		test.Helper()
		if removeError := os.Remove(filepath.Join(root, filepath.FromSlash(name))); removeError != nil {
			test.Fatal(removeError)
		}
		return root
	}
}

// renamingAbove is an edit that renames the folder two levels above the project to name, and returns where the
// project sits then.
func renamingAbove(name string) func(test *testing.T, root string) string {
	return func(test *testing.T, root string) string {
		test.Helper()
		folder := filepath.Dir(root)
		moved := filepath.Join(filepath.Dir(folder), name)
		if renameError := os.Rename(folder, moved); renameError != nil {
			test.Fatal(renameError)
		}
		return filepath.Join(moved, filepath.Base(root))
	}
}

// writeRowFile writes text to name under root, making its folders.
func writeRowFile(test *testing.T, root string, name string, text string) {
	test.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if writeError := os.WriteFile(path, []byte(text), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// withShared is files with the configuration and the Structure layout an entry imports beside them.
func withShared(files map[string]string) map[string]string {
	shared := map[string]string{
		"tsconfig.json":          fingerprintRowConfiguration,
		fingerprintRowRootLayout: "export const RootLayout = 1;\n",
	}
	maps.Copy(shared, files)
	return shared
}

// fingerprintRows are every row, each plugin's in a file of its own. A file whose finding carries a fix is never
// cached, so where the rule offers one its rows start from no finding, or from a finding that carries none.
var fingerprintRows = slices.Concat(
	adamicFingerprintRows,
	nextFingerprintRows,
	nexusCapabilityFingerprintRows,
	nexusEntryFingerprintRows,
	nexusFolderFingerprintRows,
	nexusSchemaFingerprintRows,
	structureFingerprintRows,
)

// A rule with a program fingerprint replays its findings on a file only while that fingerprint holds, so the
// fingerprint has to cover all the rule's verdict reads beyond the file and the types it sees (#d7vh72f). A row runs
// its rule alone, since beside another a neighbour's key could move and hide a miss, edits one kind of program data
// the rule reads and nothing the judged file holds, and requires the judged file's findings to move and a walk over
// the recorded cache to report exactly what a walk with no cache reports.
//
// A green here says each edit written down reaches its verdict, and no more. A row covers the data someone thought of,
// never the whole fingerprint: a rule can read something no row edits, and this can't tell one kind of data from
// another or say a rule is short of a row for one. Only reading what the rule's verdict rests on finds that.
func TestAFingerprintedRuleRunsAgainWhenItsDataMoves(test *testing.T) {
	test.Parallel()
	fingerprinted := map[string]rule.Entry{}
	for _, entry := range registry.All() {
		if entry.HasProgramFingerprint {
			fingerprinted[entry.Name] = entry
		}
	}
	for _, row := range fingerprintRows {
		test.Run(row.rule+": "+row.data, func(test *testing.T) {
			test.Parallel()
			entry, isFingerprinted := fingerprinted[row.rule]
			if !isFingerprinted {
				test.Fatalf("%s is not a rule with a program fingerprint, so this row proves nothing of one", row.rule)
			}
			runFingerprintRow(test, entry, row)
		})
	}
}

// runFingerprintRow records a cache over the row's project, makes its edit, and walks again over the cache and with
// none, requiring the judged file's findings to move and the two walks to agree.
//
// Three more things have to hold for that to say anything of the fingerprint. A walk over the cache before the edit
// replays the rule everywhere, since a fingerprint that panics leaves its rule walked on every run, which agrees with
// an uncached walk whatever the fingerprint leaves out. The judged file's bytes stay put, and so does its type
// fingerprint, where the rule reads types: either moving runs the rule again with the program fingerprint unasked.
func runFingerprintRow(test *testing.T, entry rule.Entry, row fingerprintRow) {
	test.Helper()
	root := filepath.Join(test.TempDir(), filepath.FromSlash(row.folder))
	files := withShared(row.files)
	files[row.judged] = row.source
	for name, text := range files {
		writeRowFile(test, root, name, text)
	}
	judgedPath := filepath.FromSlash(row.judged)
	judgedBytes, readError := os.ReadFile(filepath.Join(root, judgedPath))
	if readError != nil {
		test.Fatal(readError)
	}

	recorded := walkFingerprintRow(test, entry, row, root, true, nil)
	unedited := walkFingerprintRow(test, entry, row, root, true, carryFindings(test, recorded.cache, root, root))
	if unedited.result.FilesReplayed == 0 || unedited.result.DerivedRerun != 0 {
		test.Fatalf("with nothing edited, %d files replayed and the rule ran again on %d of them, want every one "+
			"replayed, so the fingerprint fails or differs between two walks of one tree",
			unedited.result.FilesReplayed, unedited.result.DerivedRerun)
	}

	moved := row.edit(test, root)
	unmoved, readAgainError := os.ReadFile(filepath.Join(moved, judgedPath))
	if readAgainError != nil || string(unmoved) != string(judgedBytes) {
		test.Fatalf("the edit moved the judged file's bytes (%v), so a miss on them would hide the fingerprint's",
			readAgainError)
	}
	warm := walkFingerprintRow(test, entry, row, moved, true, carryFindings(test, recorded.cache, root, moved))
	cold := walkFingerprintRow(test, entry, row, moved, false, nil)
	readsTypes := entry.NeedsTypeChecker || entry.ProgramReads&rule.ReadsModuleResolution != 0
	if readsTypes && recorded.judgedTypes != cold.judgedTypes {
		test.Fatal("the edit moved the judged file's type fingerprint, which runs the rule again whatever its " +
			"program fingerprint holds; edit a file the judged one doesn't import, and declare nothing global in it")
	}

	before, after := judgedFindings(recorded.keys, row.judged), judgedFindings(cold.keys, row.judged)
	if reflect.DeepEqual(before, after) {
		test.Fatalf("the judged file's findings are the same across the edit, so the edit does not move the data the "+
			"verdict reads: %v", before)
	}
	if !reflect.DeepEqual(warm.keys, cold.keys) {
		test.Errorf("after the edit the walk over the recorded cache differs from one with none\n--- warm\n%v\n"+
			"--- cold\n%v", warm.keys, cold.keys)
	}
}

// fingerprintRowIdentity is the cache table identity the rows record and read under.
var fingerprintRowIdentity = program.CacheTableIdentity{
	SelfCommit:     "test",
	CompilerCommit: "test",
	GoToolchain:    "go-test",
	Platform:       "test/test",
}

// fingerprintRowWalk is one walk of a row's project: its findings, keyed by path from the root, its result, the judged
// file's type fingerprint, and the cache it recorded, nil for a walk with none.
type fingerprintRowWalk struct {
	keys        []string
	result      program.Result
	judgedTypes [sha256.Size]byte
	cache       *program.LintCache
}

// walkFingerprintRow walks the project at root with the row's rule alone, bound to its option as a config at root
// writing it would bind it, and the workers the project's wrangler configs name, as a run hands them. When cached it
// reads previous and returns what it recorded. The findings are keyed by their path from root, so a walk of a moved
// project compares with one where it was.
func walkFingerprintRow(
	test *testing.T,
	entry rule.Entry,
	row fingerprintRow,
	root string,
	cached bool,
	previous *program.LintCache,
) fingerprintRowWalk {
	test.Helper()
	graph, buildError := program.Build(
		program.Options{ConfigurationFileName: filepath.Join(root, "tsconfig.json"), CurrentDirectory: root},
	)
	if buildError != nil {
		test.Fatal(buildError)
	}
	fileNames := []string{}
	for _, sourceFile := range graph.ProjectFiles() {
		fileNames = append(fileNames, sourceFile.FileName().AsString())
	}
	workers, findWorkersError := settings_file.FindWorkers(root, fileNames, graph.Program.Host().FS(),
		func(fileName string) bool { return graph.Program.GetSourceFile(tspath.RootedFilePath(fileName)) != nil })
	if findWorkersError != nil {
		test.Fatal(findWorkersError)
	}
	graph.RuleOptions = registry.OptionsAt(
		rule.OptionsBase{ConfigurationDirectory: root, ProjectRoot: root, Workers: workers.Entries},
	)
	setting := settings.RuleSetting{Severity: settings.SeverityError}
	if row.option != "" {
		setting.Options = []json.RawMessage{json.RawMessage(row.option)}
	}
	graph.LintConfiguration = &settings.Configuration{Root: root, Rules: map[string]settings.RuleSetting{
		entry.Name: setting,
	}}
	var reuse *program.FindingsReuse
	if cached {
		reuse = program.NewFindingsReuse(program.HashRuleSet([]string{entry.Name}), previous,
			program.NewPathAnchor(root))
		graph.FindingsReuse = reuse
	}
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), []rule.Entry{entry})
	if walkError != nil {
		test.Fatal(walkError)
	}
	keys := make([]string, 0, len(result.Diagnostics))
	prefix := filepath.ToSlash(root) + "/"
	for _, diagnostic := range result.Diagnostics {
		keys = append(keys, fmt.Sprintf("%s|%s|%d-%d|%s|%s",
			strings.TrimPrefix(diagnostic.SourceFile.FileName().AsString(), prefix),
			diagnostic.RuleName,
			diagnostic.Range.Pos(),
			diagnostic.Range.End(),
			diagnostic.Message.Id,
			diagnostic.Message.Description,
		))
	}
	walked := fingerprintRowWalk{keys: keys, result: result}
	types := graph.TypeFingerprints()
	for _, sourceFile := range graph.ProjectFiles() {
		if strings.TrimPrefix(sourceFile.FileName().AsString(), prefix) == row.judged {
			walked.judgedTypes = types[sourceFile.PathKey()]
		}
	}
	if cached {
		walked.cache = reuse.Recorded()
	}
	return walked
}

// carryFindings writes cache's table as a run at from records it, and reads it back as a run at to does, the one way
// a findings cache reaches the next run.
func carryFindings(test *testing.T, cache *program.LintCache, from string, to string) *program.LintCache {
	test.Helper()
	table := program.NewCacheTable()
	table.Findings = cache
	directory := test.TempDir()
	sections := program.CacheTableSections{Findings: true}
	if writeError := program.WriteCacheTable(directory, table, fingerprintRowIdentity, sections,
		program.NewPathAnchor(from)); writeError != nil {
		test.Fatal(writeError)
	}
	read, readError := program.ReadCacheTable(directory, fingerprintRowIdentity, sections, program.NewPathAnchor(to))
	if readError != nil || read.Findings == nil {
		test.Fatalf("reading the table back: %v", readError)
	}
	return read.Findings
}

// judgedFindings are the findings among keys on the judged file.
func judgedFindings(keys []string, judged string) []string {
	var found []string
	for _, key := range keys {
		if strings.HasPrefix(key, judged+"|") {
			found = append(found, key)
		}
	}
	return found
}
