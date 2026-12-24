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
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/program_facts"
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
	// alsoOn names the rules the settings turn on beside the row's, which a rule can ask after
	// (rule.Context.RuleAsSevereEverywhere). None of them runs.
	alsoOn []string
	// heldByText is the files, or folders ending in a slash, whose whole text the rule's fingerprint holds, so a
	// comment there moves its key.
	heldByText []string
	// nested is a folder holding a repository of its own, whose settings write the rule's option as the root's do and
	// resolve it against that folder, and whose project is a library. Empty for a project of one repository.
	nested string
	// movesTypes says the edit is to data the judged file's own type fingerprint holds: a file it imports, directly or
	// through others, where one of its imports resolves, or a global declaration. That fingerprint moving is what runs
	// the rule again, so the row holds the rule to being keyed on types and says nothing of its program fingerprint.
	movesTypes bool
	// foldsCase builds the project as on a disk that tells no two file names apart by case, macOS's and Windows's, so a
	// row for what only such a disk does runs on every host (foldingFileSystem).
	foldsCase bool
	// edit changes the project at root and returns the project's root afterward, which only a move changes.
	edit func(test *testing.T, root string) string
}

// foldingFileSystem is the real disk, answering that it ignores the case of a file's name, as macOS's does and Linux's
// doesn't. The compiler keys every file by its name lowercased under that answer, and finds one by any spelling of it.
// It serves files by the names on disk alone, so a project built over it spells each path as it is written.
type foldingFileSystem struct{ vfs.FS }

func (foldingFileSystem) CaseSensitivity() tspath.CaseSensitivity { return tspath.CaseInsensitive }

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

// realTemporaryDirectory is a temporary directory by its real path, as a run makes its root one before anything is
// read (projectLocation.resolveRoot in internal/driver). The compiler names an installed package's file by its real
// path, and macOS's temporary directory is a link, so under the link such a file would sit outside the root, and what a
// rule kept that names it would be refused.
func realTemporaryDirectory(test *testing.T) string {
	test.Helper()
	directory, linkError := filepath.EvalSymlinks(test.TempDir())
	if linkError != nil {
		test.Fatal(linkError)
	}
	return directory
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

// withPaths is fingerprintRowConfiguration mapping one more name, paths' first entry as JSON writes it.
func withPaths(paths string) string {
	return strings.Replace(fingerprintRowConfiguration, `"paths": { `, `"paths": { `+paths+`, `, 1)
}

// withoutFiles is fingerprintRowConfiguration leaving out the files pattern matches, so they are on disk and in no
// program.
func withoutFiles(pattern string) string {
	return strings.Replace(fingerprintRowConfiguration, `"exclude": [`, `"exclude": ["`+pattern+`", `, 1)
}

// fingerprintRows are every row, each plugin's in a file of its own.
var fingerprintRows = slices.Concat(
	adamicFingerprintRows,
	adamicCopyFingerprintRows,
	adamicWideningFingerprintRows,
	baseFingerprintRows,
	nextFingerprintRows,
	nexusCapabilityFingerprintRows,
	nexusEntryFingerprintRows,
	nexusFolderFingerprintRows,
	nexusImportFingerprintRows,
	nexusInstantFingerprintRows,
	nexusLocalizationFingerprintRows,
	nexusProgramFactsFingerprintRows,
	nexusSchemaFingerprintRows,
	nexusSerializationFingerprintRows,
	nexusTestMaterialFingerprintRows,
	timeClassFingerprintRows(),
	nexusWorkerFingerprintRows,
	reactCompilerFingerprintRows,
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
// replays the rule everywhere, the judged file among them: a fingerprint that panics leaves its rule walked on every
// run, which agrees with an uncached walk whatever the fingerprint leaves out. The judged file's bytes stay put. And
// its type fingerprint, where the rule reads types, does as the row says: it stays put too, since its moving runs the
// rule again with the program fingerprint unasked, or, in a row that says it moves, it moves.
func runFingerprintRow(test *testing.T, entry rule.Entry, row fingerprintRow) {
	test.Helper()
	root := filepath.Join(realTemporaryDirectory(test), filepath.FromSlash(row.folder))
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
	if !unedited.judgedReplayed {
		test.Fatalf("with nothing edited, the judged file was walked again, so it holds no recorded finding for the "+
			"edit to leave stale; its findings before are %v", judgedFindings(recorded.keys, row.judged))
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
	typesMoved := recorded.judgedTypes != cold.judgedTypes
	switch {
	case row.movesTypes && !readsTypes:
		test.Fatal("the row says the type fingerprint carries its edit, and the rule reads no types, so its key " +
			"holds none")
	case row.movesTypes && !typesMoved:
		test.Fatal("the row says the edit moves the judged file's type fingerprint, and it held still")
	case !row.movesTypes && readsTypes && typesMoved:
		test.Fatal("the edit moved the judged file's type fingerprint, which runs the rule again whatever its " +
			"program fingerprint holds; edit a file the judged one doesn't import, and declare nothing global in it, " +
			"or say the row movesTypes where the data is always in the judged file's own imports")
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

// A rule with a program fingerprint that claims TypeReachShapes keys both halves of it on shapes: what its file sees of
// the files it imports, and the files its fingerprint covers. So over each of its rows a plain comment above every
// other file leaves the judged file replaying, and what replays is what a walk with no cache reports (#b9t0ryq), but
// for a file whose whole text the fingerprint holds, which a row names (fingerprintRow.heldByText). The
// rows above hold the other half, that an edit to those files' syntax runs it again.
func TestAPlainCommentElsewhereLeavesAFingerprintedRuleOnShapesReplaying(test *testing.T) {
	test.Parallel()
	onShapes := map[string]rule.Entry{}
	for _, entry := range registry.All() {
		if entry.HasProgramFingerprint && entry.TypeReach == rule.TypeReachShapes {
			onShapes[entry.Name] = entry
		}
	}
	if len(onShapes) == 0 {
		test.Fatal("no rule with a program fingerprint claims TypeReachShapes, so this proved nothing")
	}
	hasRow := map[string]bool{}
	for _, row := range fingerprintRows {
		entry, isOnShapes := onShapes[row.rule]
		if !isOnShapes {
			continue
		}
		hasRow[row.rule] = true
		test.Run(row.rule+": "+row.data, func(test *testing.T) {
			test.Parallel()
			root := filepath.Join(realTemporaryDirectory(test), filepath.FromSlash(row.folder))
			files := withShared(row.files)
			files[row.judged] = row.source
			for name, text := range files {
				writeRowFile(test, root, name, text)
			}
			recorded := walkFingerprintRow(test, entry, row, root, true, nil)
			judged := filepath.ToSlash(root) + "/" + row.judged
			commented := 0
			for _, fileName := range recorded.commentable {
				isHeldByText := slices.ContainsFunc(row.heldByText, func(held string) bool {
					heldPath := filepath.ToSlash(root) + "/" + held
					return fileName == heldPath || strings.HasSuffix(held, "/") && strings.HasPrefix(fileName, heldPath)
				})
				if fileName == judged || isHeldByText {
					continue
				}
				text, readError := os.ReadFile(fileName)
				if readError != nil {
					test.Fatal(readError)
				}
				commentedText := append([]byte("// A plain comment, which no shape holds.\n"), text...)
				if writeError := os.WriteFile(fileName, commentedText, 0o644); writeError != nil {
					test.Fatal(writeError)
				}
				commented++
			}
			if commented == 0 {
				test.Fatal("the row's project holds no other file a comment could go in, so this proved nothing")
			}
			warm := walkFingerprintRow(test, entry, row, root, true, carryFindings(test, recorded.cache, root, root))
			cold := walkFingerprintRow(test, entry, row, root, false, nil)
			if !warm.judgedReplayed || warm.result.DerivedRerun != 0 {
				test.Errorf("after a comment in %d other files the judged file replayed %v and the rule ran again on "+
					"%d replayed files, want it replayed everywhere", commented, warm.judgedReplayed,
					warm.result.DerivedRerun)
			}
			before, after := judgedFindings(warm.keys, row.judged), judgedFindings(cold.keys, row.judged)
			if !reflect.DeepEqual(before, after) {
				test.Errorf("the judged file replayed %v, and a walk with no cache reports %v", before, after)
			}
		})
	}
	for name := range onShapes {
		if !hasRow[name] {
			test.Errorf("%s has a program fingerprint and claims TypeReachShapes, and no row covers it", name)
		}
	}
}

// fingerprintRowIdentity is the cache table identity the rows record and read under.
var fingerprintRowIdentity = program.CacheTableIdentity{
	SelfCommit:     "test",
	CompilerCommit: "test",
	GoToolchain:    "go-test",
	Platform:       "test/test",
}

// fingerprintRowWalk is one walk of a row's project: its findings and notes, keyed by path from the root, its result,
// what the rule's key holds of the judged file's types and whether the cache answered for it, the files a plain comment
// moves no shape of, and the cache the walk recorded, nil for a walk with none.
type fingerprintRowWalk struct {
	keys           []string
	result         program.Result
	judgedTypes    [sha256.Size]byte
	judgedReplayed bool
	commentable    []string
	cache          *program.CacheTable
}

// walkFingerprintRow walks the project at root with the row's rule alone, bound to its option as a config at root
// writing it would bind it, and the workers the project's wrangler configs name and the folders its package.json gives
// Base, as a run hands them. When cached it reads previous and returns what it recorded. The findings are keyed by
// their path from root, so a walk of a moved project compares with one where it was, and each by its message and how
// many fixes it carries, since an edit can move either alone. A rule's notes on a file are keyed beside them.
func walkFingerprintRow(
	test *testing.T,
	entry rule.Entry,
	row fingerprintRow,
	root string,
	cached bool,
	previous *program.CacheTable,
) fingerprintRowWalk {
	test.Helper()
	options := program.Options{ConfigurationFileName: filepath.Join(root, "tsconfig.json"), CurrentDirectory: root}
	// One checker walks the files in order, so whichever repository's file comes first asks for its fingerprint first.
	if row.nested != "" {
		options.Checkers = 1
	}
	if row.foldsCase {
		options.FileSystem = foldingFileSystem{osvfs.FS()}
	}
	graph, buildError := program.Build(options)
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
	baseFolders := settings_file.ReadBaseFolders(root, graph.Program.Host().FS())
	base := rule.OptionsBase{
		ConfigurationDirectory: root,
		ProjectRoot:            root,
		Workers:                workers.Entries,
		BaseModulesFolder:      baseFolders.Modules,
		BaseWorkersFolder:      baseFolders.Workers,
	}
	graph.RuleOptions = registry.OptionsAt(base)
	setting := settings.RuleSetting{Severity: settings.SeverityError}
	if row.option != "" {
		setting.Options = []json.RawMessage{json.RawMessage(row.option)}
	}
	ruleSettings := map[string]settings.RuleSetting{entry.Name: setting}
	for _, name := range row.alsoOn {
		ruleSettings[name] = settings.RuleSetting{Severity: settings.SeverityError}
	}
	configuration := &settings.Configuration{Root: root, Rules: ruleSettings}
	if row.nested != "" {
		directory := filepath.Join(root, filepath.FromSlash(row.nested))
		settingsFile := filepath.Join(directory, "Cohere.ts")
		configuration.AttachNested([]settings.NestedRepository{{
			Directory:     directory,
			SettingsFile:  settingsFile,
			Configuration: &settings.Configuration{Root: directory, Rules: ruleSettings},
		}})
		base.ConfigurationDirectory, base.ProjectKind = directory, project_kind.Library
		graph.NestedRuleOptions = map[string]settings.OptionsRegistry{settingsFile: registry.OptionsAt(base)}
	}
	graph.LintConfiguration = configuration
	graph.Shapes, _ = graph.FileShapes(nil)
	var reuse *program.FindingsReuse
	if cached {
		table := previous
		if table == nil {
			table = program.NewCacheTable()
		}
		reuse = program.NewFindingsReuse(program.HashRuleSet([]string{entry.Name}), table.Findings,
			program.NewPathAnchor(root))
		reuse.KeepParts(func() *program.KeptPartsSection { return table.Parts })
		graph.FindingsReuse = reuse
	}
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), []rule.Entry{entry})
	if walkError != nil {
		test.Fatal(walkError)
	}
	keys := make([]string, 0, len(result.Diagnostics))
	prefix := filepath.ToSlash(root) + "/"
	for _, diagnostic := range result.Diagnostics {
		// What each edit writes is a part of what the rule found, and a fix can rest on another file as a message can.
		edits := fmt.Sprintf("%+v", diagnostic.Fixes)
		for _, suggestion := range diagnostic.Suggestions {
			edits += fmt.Sprintf("|%+v", suggestion)
		}
		keys = append(keys, fmt.Sprintf("%s|%s|%d-%d|%s|%s|%s",
			strings.TrimPrefix(diagnostic.SourceFile.FileName().AsString(), prefix),
			diagnostic.RuleName,
			diagnostic.Range.Pos(),
			diagnostic.Range.End(),
			diagnostic.Message.Id,
			diagnostic.Message.Description,
			edits,
		))
	}
	for _, fileName := range slices.Sorted(maps.Keys(result.Notes)) {
		for _, note := range slices.Sorted(maps.Keys(result.Notes[fileName][entry.Name])) {
			keys = append(keys, fmt.Sprintf("%s|%s|noted %s|%d", strings.TrimPrefix(fileName, prefix), entry.Name,
				note, result.Notes[fileName][entry.Name][note]))
		}
	}
	walked := fingerprintRowWalk{keys: keys, result: result}
	types := graph.TypeFingerprints()
	if entry.TypeReach == rule.TypeReachShapes {
		types = graph.ShapeFingerprints(graph.Shapes)
	}
	for _, sourceFile := range graph.ProjectFiles() {
		// A declaration file's shape is its whole text, and a file whose declarations every file sees is held by its
		// text in every fingerprint.
		if !sourceFile.IsDeclarationFile && !program_facts.DeclaresBeyondItsImports(sourceFile) {
			walked.commentable = append(walked.commentable, sourceFile.FileName().AsString())
		}
		if strings.TrimPrefix(sourceFile.FileName().AsString(), prefix) == row.judged {
			walked.judgedTypes = types[sourceFile.PathKey()]
			walked.judgedReplayed = result.ReplayedFiles[sourceFile.FileName().AsString()]
		}
	}
	if cached {
		walked.cache = program.NewCacheTable()
		walked.cache.Findings, walked.cache.Parts = reuse.Recorded(), reuse.RecordedParts()
	}
	return walked
}

// carryFindings writes table as a run at from records it, with the parts a rule kept, and reads it back as a run at to
// does, the one way a findings cache reaches the next run.
func carryFindings(test *testing.T, table *program.CacheTable, from string, to string) *program.CacheTable {
	test.Helper()
	directory := test.TempDir()
	sections := program.CacheTableSections{Findings: true, Parts: table.Parts != nil}
	if writeError := program.WriteCacheTable(directory, table, fingerprintRowIdentity, sections,
		program.NewPathAnchor(from)); writeError != nil {
		test.Fatal(writeError)
	}
	read, readError := program.ReadCacheTable(directory, fingerprintRowIdentity, sections, program.NewPathAnchor(to))
	if readError != nil || read.Findings == nil {
		test.Fatalf("reading the table back: %v", readError)
	}
	return read
}

// judgedFindings are the findings and notes among keys on the judged file.
func judgedFindings(keys []string, judged string) []string {
	var found []string
	for _, key := range keys {
		if strings.HasPrefix(key, judged+"|") {
			found = append(found, key)
		}
	}
	return found
}
