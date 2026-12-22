package rules

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// fingerprintRowConfiguration is one project for every row: TSX files, and Nexus and Structure reached by their
// aliases, as a Structure project reaches them.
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
	"include": ["**/*.ts", "**/*.tsx"]
}`

// The texts and paths the rows share: a Go module's go.mod, a theme with two variants, the Structure layout an entry
// imports and Nexus's Enter modules, each where the configuration's `paths` map its name, and an entry that enters
// first and one that does not.
const (
	fingerprintRowGoModule        = "module example.com/fixture\n\ngo 1.25\n"
	fingerprintRowButtonTheme     = "export interface ButtonVariantsInterface {\n    Ghost: string;\n    Outline: string;\n}\n"
	fingerprintRowRootLayout      = "libraries/structure/source/layouts/RootLayout.ts"
	fingerprintRowEnterBuild      = "libraries/nexus/source/environment/EnterBuildEnvironment.ts"
	fingerprintRowEnterCloudflare = "libraries/nexus/source/environment/EnterCloudflareWorkerEnvironment.ts"
	fingerprintRowUnentered       = "import { RootLayout } from '@structure/source/layouts/RootLayout';\n" +
		"export const Entry = RootLayout;\n"
	fingerprintRowEntered = "import '@nexus/source/environment/EnterBuildEnvironment';\n" + fingerprintRowUnentered
	// fingerprintRowNavigation is an anchor to the route a page at /about would define.
	fingerprintRowNavigation = "export const Navigation = () => <a href=\"/about\">About</a>;\n"
	// fingerprintRowValue is a judged file whose path, not its text, is what a folder rule reads.
	fingerprintRowValue = "export const Value = 1;\n"
)

// fingerprintRowWrangler is a Worker's wrangler config naming main as its entry.
func fingerprintRowWrangler(main string) string {
	return "name = \"orders\"\nmain = \"" + main + "\"\ncompatibility_date = \"2026-07-26\"\n"
}

// fingerprintRow is one kind of program data one derived rule's verdict reads: a project, the file judged, the
// rule's option element, and an edit to that data which leaves the judged file's bytes alone and gives the judged
// file a finding it did not have.
type fingerprintRow struct {
	rule string
	data string
	// folder is where under the temporary directory the project is written, empty for the directory itself.
	folder string
	files  map[string]string
	judged string
	// source is the judged file's text, which the rule reports only once the edit has moved its data.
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

// fingerprintRows are the rows, one for each kind of program data each derived rule that reads no types reads.
// Each edit moves the judged file's findings from none to one, so the file was recorded clean: a file whose finding
// carries a fix is never cached, and a row going the other way on such a rule would replay nothing.
var fingerprintRows = []fingerprintRow{
	{
		rule:   "@next/next/no-html-link-for-pages",
		data:   "a page in the pages directory",
		files:  map[string]string{"pages/index.tsx": "export {};\n"},
		judged: "components/Navigation.tsx",
		source: fingerprintRowNavigation,
		edit:   writing("pages/about.tsx", "export {};\n"),
	},
	{
		rule:   "@next/next/no-html-link-for-pages",
		data:   "a page in the app directory",
		files:  map[string]string{"app/page.tsx": "export {};\n"},
		judged: "components/Navigation.tsx",
		source: fingerprintRowNavigation,
		// A dynamic segment, since a static app route never matches: an href gains a trailing slash, and an app
		// route has none, as upstream reads them.
		edit: writing("app/[slug]/page.tsx", "export {};\n"),
	},
	{
		rule:   "nexus/consistency-require-kebab-case-folder-name",
		data:   "a Go file making the folder a package",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "markdown_blocks/blocks.go": "package blocks\n"},
		judged: "markdown_blocks/Heading.ts",
		source: fingerprintRowValue,
		edit:   removing("markdown_blocks/blocks.go"),
	},
	{
		rule:   "nexus/consistency-require-kebab-case-folder-name",
		data:   "the go.mod whose module holds the package",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "markdown_blocks/blocks.go": "package blocks\n"},
		judged: "markdown_blocks/Heading.ts",
		source: fingerprintRowValue,
		edit:   removing("go.mod"),
	},
	{
		rule:   "nexus/consistency-require-kebab-case-folder-name",
		data:   "an ignore directive in the go.mod",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "markdown_blocks/blocks.go": "package blocks\n"},
		judged: "markdown_blocks/Heading.ts",
		source: fingerprintRowValue,
		edit:   writing("go.mod", fingerprintRowGoModule+"\nignore ./markdown_blocks\n"),
	},
	{
		rule:   "nexus/consistency-require-kebab-case-folder-name",
		data:   "a route handler in a dotted App Router folder",
		files:  map[string]string{"app/products.csv/route.ts": "export const GET = 1;\n"},
		judged: "app/products.csv/data.ts",
		source: fingerprintRowValue,
		edit:   removing("app/products.csv/route.ts"),
	},
	{
		rule:   "nexus/consistency-require-separated-folder-words",
		data:   "a Go file making the folder a package",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "formatoptions/options.go": "package options\n"},
		judged: "formatoptions/Options.ts",
		source: fingerprintRowValue,
		edit:   removing("formatoptions/options.go"),
	},
	{
		rule:   "nexus/consistency-require-separated-folder-words",
		data:   "the go.mod whose module holds the package",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "formatoptions/options.go": "package options\n"},
		judged: "formatoptions/Options.ts",
		source: fingerprintRowValue,
		edit:   removing("go.mod"),
	},
	{
		rule:   "nexus/consistency-require-separated-folder-words",
		data:   "an ignore directive in the go.mod",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "formatoptions/options.go": "package options\n"},
		judged: "formatoptions/Options.ts",
		source: fingerprintRowValue,
		edit:   writing("go.mod", fingerprintRowGoModule+"\nignore ./formatoptions\n"),
	},
	{
		rule:   "nexus/correctness-require-environment-entered-first",
		data:   "the file EnterBuildEnvironment maps to",
		files:  map[string]string{},
		judged: "app/layout.tsx",
		source: fingerprintRowUnentered,
		edit:   writing(fingerprintRowEnterBuild, "export {};\n"),
	},
	{
		rule: "nexus/correctness-require-environment-entered-first",
		data: "the file EnterCloudflareWorkerEnvironment maps to",
		files: map[string]string{
			"workers/orders/wrangler.toml": fingerprintRowWrangler("OrdersWorkerMain.ts"),
		},
		judged: "workers/orders/OrdersWorkerMain.ts",
		source: fingerprintRowUnentered,
		edit:   writing(fingerprintRowEnterCloudflare, "export {};\n"),
	},
	{
		rule: "nexus/correctness-require-environment-entered-first",
		data: "a layout above the judged one",
		files: map[string]string{
			fingerprintRowEnterBuild: "export {};\n",
			"app/layout.tsx":         fingerprintRowEntered,
		},
		judged: "app/(main)/layout.tsx",
		source: fingerprintRowUnentered,
		edit:   removing("app/layout.tsx"),
	},
	{
		rule: "nexus/correctness-require-environment-entered-first",
		data: "the main a wrangler config names",
		files: map[string]string{
			fingerprintRowEnterCloudflare:  "export {};\n",
			"workers/orders/wrangler.toml": fingerprintRowWrangler("OtherWorkerMain.ts"),
			"workers/orders/OtherWorkerMain.ts": "import " +
				"'@nexus/source/environment/EnterCloudflareWorkerEnvironment';\nexport default {};\n",
		},
		judged: "workers/orders/OrdersWorkerMain.ts",
		source: fingerprintRowUnentered,
		edit:   writing("workers/orders/wrangler.toml", fingerprintRowWrangler("OrdersWorkerMain.ts")),
	},
	{
		// The rule's one datum past the file is where its repositoryRoot sits from the project: a root above the
		// project measures paths through folders the findings key never names, so renaming one moves the verdict.
		rule:   "nexus/import-require-path-alias",
		data:   "the folders between the repository root and the project",
		folder: "other/project",
		files:  map[string]string{"library/Thing.ts": "export const Thing = 1;\n"},
		judged: "application/screens/Screen.ts",
		source: "import { Thing } from '../../library/Thing';\nexport const Screen = Thing;\n",
		option: `{"repositoryRoot": "../..", "aliases": [{"directory": "inner/project/library", "alias": "@library"}]}`,
		edit:   renamingAbove("inner"),
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "a value of a theme interface",
		files: map[string]string{
			"libraries/structure/source/components/buttons/ButtonTheme.ts": fingerprintRowButtonTheme,
		},
		judged: "libraries/structure/source/components/buttons/UseButton.tsx",
		source: "export const a = <Button variant=\"Ghost\" />;\n",
		edit: writing("libraries/structure/source/components/buttons/ButtonTheme.ts",
			"export interface ButtonVariantsInterface {\n    Outline: string;\n}\n"),
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "a theme file",
		files: map[string]string{
			"libraries/structure/source/components/buttons/ButtonTheme.ts": fingerprintRowButtonTheme,
		},
		judged: "libraries/structure/source/components/cards/UseCard.tsx",
		source: "export const a = <Card variant=\"Ghost\" />;\n",
		edit: writing("libraries/structure/source/components/cards/CardTheme.ts",
			"export interface CardVariantsInterface {\n    Plain: string;\n}\n"),
	},
}

// Each derived rule that reads no types replays its findings on a file only while that rule's own program fingerprint
// holds, since its key is its alone and holds no type fingerprint to cover for a fingerprint that misses something
// (#b9t0ryq). For each kind of program data such a rule reads, its row edits that data and nothing the judged file
// holds, and requires the judged file's findings to move and a walk over the recorded cache to report exactly what a
// walk with no cache reports. The rules are read from the registry, so one added later fails here until it has rows.
func TestEachFingerprintedRuleThatReadsNoTypesRunsAgainWhenItsDataMoves(test *testing.T) {
	test.Parallel()
	_, _, _, derived, _ := program.CacheClasses(registry.All())
	selected := map[string]rule.Entry{}
	for _, entry := range derived {
		readsTypes := entry.NeedsTypeChecker || entry.ProgramReads&rule.ReadsModuleResolution != 0
		if entry.HasProgramFingerprint && !readsTypes {
			selected[entry.Name] = entry
		}
	}
	rowed := map[string]bool{}
	for _, row := range fingerprintRows {
		rowed[row.rule] = true
	}
	for name := range selected {
		if !rowed[name] {
			test.Errorf("%s is a derived rule that reads no types and has no row here; write one for each kind of "+
				"program data its fingerprint holds", name)
		}
	}

	for _, row := range fingerprintRows {
		test.Run(row.rule+": "+row.data, func(test *testing.T) {
			test.Parallel()
			entry, isSelected := selected[row.rule]
			if !isSelected {
				test.Fatalf("%s is not a derived rule that reads no types, so this row proves nothing of one",
					row.rule)
			}
			runFingerprintRow(test, entry, row)
		})
	}
}

// runFingerprintRow records a cache over the row's project, makes its edit, and walks again over the cache and with
// none, requiring the judged file's findings to go from none to one and the two walks to agree.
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

	recordedResult, recorded := walkFingerprintRow(test, entry, row, root, true, nil)
	moved := row.edit(test, root)
	unmoved, readAgainError := os.ReadFile(filepath.Join(moved, judgedPath))
	if readAgainError != nil || string(unmoved) != string(judgedBytes) {
		test.Fatalf("the edit moved the judged file's bytes (%v), so a miss on them would hide the fingerprint's",
			readAgainError)
	}
	warm, _ := walkFingerprintRow(test, entry, row, moved, true, carryFindings(test, recorded, root, moved))
	cold, _ := walkFingerprintRow(test, entry, row, moved, false, nil)

	before, after := judgedFindings(recordedResult, row.judged), judgedFindings(cold, row.judged)
	if len(before) != 0 || len(after) != 1 {
		test.Fatalf("the judged file's findings went from %d to %d across the edit, want 0 to 1, so the edit "+
			"does not move the data the verdict reads\n--- before\n%v\n--- after\n%v",
			len(before), len(after), before, after)
	}
	if !reflect.DeepEqual(warm, cold) {
		test.Errorf("after the edit the walk over the recorded cache differs from one with none\n--- warm\n%v\n"+
			"--- cold\n%v", warm, cold)
	}
}

// fingerprintRowIdentity is the cache table identity the rows record and read under.
var fingerprintRowIdentity = program.CacheTableIdentity{
	SelfCommit:     "test",
	CompilerCommit: "test",
	GoToolchain:    "go-test",
	Platform:       "test/test",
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
) ([]string, *program.LintCache) {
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
	if !cached {
		return keys, nil
	}
	return keys, reuse.Recorded()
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
