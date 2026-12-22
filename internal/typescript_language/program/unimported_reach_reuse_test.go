package program_test

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// reachRow is one way a type reaches consumer.ts from a file it doesn't import. `TYPE` in edited's text is the type,
// and every other file stays as it is when it changes.
type reachRow struct {
	files  map[string]string
	edited string

	// words are what `TYPE` turns between, "number" and "string" when empty.
	words [2]string

	// typesOnly is set for a row whose edit changes a type error and no finding of the lint rule's.
	typesOnly bool
}

// turns are a row's edits, each both ways: a stale replay hides a new finding one way and keeps a dead one the other.
func (row reachRow) turns() [][2]string {
	words := row.words
	if words[0] == "" {
		words = [2]string{"number", "string"}
	}
	return [][2]string{words, {words[1], words[0]}}
}

// kindByGlobal and kindByImport end each row's chain: `value` is of the type the row edits, negated for the lint rule
// and returned as a number for the type check.
const (
	kindByGlobal = "export function use(value: GlobalKind): number {\n  void -value;\n  return value;\n}\n"
	kindByImport = "import type { Kind } from \"FROM\";\n" +
		"export function use(value: Kind): number {\n  void -value;\n  return value;\n}\n"
	boxConsumer = "import type { Box } from \"./lib\";\n" +
		"export function use(box: Box): number {\n  void -box.value;\n  return box.value;\n}\n"
)

// nodeConfiguration is minimalConfiguration under Node's module rules, where a file's format decides what it may do.
const nodeConfiguration = `{"compilerOptions": {"target": "ES2022", "module": "node16", "moduleResolution": "node16",
	"strict": true, "noEmit": true}, "include": ["./*.ts"]}`

// keysModule exports the edited type, for the rows whose chain starts at a project file nothing else touches.
const keysModule = "export type Kind = TYPE;\n"

// reachRows are the ways, by name.
func reachRows() map[string]reachRow {
	consumerOf := func(specifier string) string { return strings.ReplaceAll(kindByImport, "FROM", specifier) }
	augmentation := func(declaration string) string {
		return "import type { Kind } from \"./keys\";\n" + declaration +
			"\n  interface Box {\n    value: Kind;\n  }\n}\n"
	}
	spelledGlobal := func(declaration string) reachRow {
		return reachRow{edited: "global.ts", files: map[string]string{
			"global.ts":   "export {};\n" + declaration + "\n  type GlobalKind = TYPE;\n}\n",
			"consumer.ts": kindByGlobal,
		}}
	}
	spelledModule := func(declaration string) reachRow {
		return reachRow{edited: "augment.ts", files: map[string]string{
			"lib.ts":      "export interface Box {\n  kind: string;\n}\n",
			"augment.ts":  "export {};\n" + declaration + "\n  interface Box {\n    value: TYPE;\n  }\n}\n",
			"consumer.ts": boxConsumer,
		}}
	}
	// Both declarations stay in the program whichever one the package names, so only where an import resolves moves.
	packageNaming := func(files map[string]string) reachRow {
		for name, contents := range map[string]string{
			"keep.ts":                       "import type {} from \"pkg/number\";\nimport type {} from \"pkg/string\";\n",
			"node_modules/pkg/package.json": "{\"name\": \"pkg\", \"types\": \"TYPE.d.ts\"}\n",
			"node_modules/pkg/number.d.ts":  "export type Kind = number;\n",
			"node_modules/pkg/string.d.ts":  "export type Kind = string;\n",
		} {
			files[name] = contents
		}
		return reachRow{edited: "node_modules/pkg/package.json", files: files}
	}

	formats := [2]string{"module", "commonjs"}

	// Two files declare one name, and loader.ts loads the one `TYPE` names first.
	loadedInOrder := func(first string, second string, consumer string) reachRow {
		return reachRow{edited: "loader.ts", words: [2]string{"one", "two"}, files: map[string]string{
			"loader.ts":      "import \"./types/TYPE\";\nimport \"./types/one\";\nimport \"./types/two\";\n",
			"types/one.d.ts": first,
			"types/two.d.ts": second,
			"consumer.ts":    consumer,
		}}
	}
	pickerOf := func(result string) string { return "interface Picker {\n  pick(value: number): " + result + ";\n}\n" }
	augmentedPickerOf := func(result string) string {
		return "export {};\ndeclare global {\n  " + pickerOf(result) + "}\n"
	}
	namespaceOf := func(kind string) string {
		return "export type Kind = " + kind + ";\nexport as namespace Shared;\n"
	}
	textFirst := func(name string) string {
		return "declare const " + name + ": { (input: string): number; (input: unknown): string };\n"
	}
	textLast := func(name string) string {
		return "declare const " + name + ": { (input: unknown): string; (input: string): number };\n"
	}
	const unionConsumer = "export function use(flag: boolean): number {\n  const chosen = flag ? mike : zulu;\n" +
		"  void -chosen(\"one\");\n  return chosen(\"one\");\n}\n"
	const pickerConsumer = "export function use(picker: Picker): number {\n  void -picker.pick(1);\n" +
		"  return picker.pick(1);\n}\n"

	return map[string]reachRow{
		// No text and no resolution moves, only a module format, which a package.json's `type` decides (#b10vhyg).
		"a file's own module format": {
			edited: "package.json", words: formats, typesOnly: true, files: map[string]string{
				"tsconfig.json": nodeConfiguration,
				"package.json":  "{\"type\": \"TYPE\"}\n",
				"consumer.ts":   "export const awaited = await Promise.resolve(1);\n",
			}},
		"an imported file's module format": {
			edited: "inner/package.json", words: formats, typesOnly: true, files: map[string]string{
				"tsconfig.json":      nodeConfiguration,
				"package.json":       "{\"type\": \"commonjs\"}\n",
				"inner/package.json": "{\"type\": \"TYPE\"}\n",
				"inner/keys.ts":      "export const key = 1;\n",
				"consumer.ts":        "import { key } from \"./inner/keys.js\";\nexport const used = key;\n",
			}},
		"an installed package's module format": {
			edited: "node_modules/pkg/package.json", words: formats, files: map[string]string{
				"tsconfig.json": nodeConfiguration,
				"package.json":  "{\"type\": \"module\"}\n",
				"node_modules/pkg/package.json": "{\"name\": \"pkg\", \"version\": \"1.0.0\", " +
					"\"type\": \"TYPE\", \"main\": \"index.js\", \"types\": \"index.d.ts\"}\n",
				"node_modules/pkg/index.d.ts": "declare const value: number;\nexport default value;\n",
				"consumer.ts": "import value from \"pkg\";\n" +
					"export function use(): number {\n  void -value;\n  return value;\n}\n",
			}},

		// The order files load in is the order what they declare merges in, which picks the overload tried first.
		"the load order of two scripts": loadedInOrder(pickerOf("number"), pickerOf("string"), pickerConsumer),
		"the load order of two augmentations": loadedInOrder(
			augmentedPickerOf("number"), augmentedPickerOf("string"), pickerConsumer,
		),
		"the load order of two global namespaces": loadedInOrder(namespaceOf("number"), namespaceOf("string"),
			strings.ReplaceAll(kindByGlobal, "GlobalKind", "Shared.Kind")),

		// A union's unnamed types stand in the order of the files that declare them, which picks the overload here, and
		// a_first.ts, which later.ts never reaches, moves it by importing one (#9t3vd5s).
		"the load order of two modules in a union": {
			edited: "a_first.ts", words: [2]string{"mike", "zulu"}, files: map[string]string{
				"a_first.ts": "import \"./TYPE\";\n",
				"mike.ts":    "export " + textFirst("mike"),
				"zulu.ts":    "export " + textLast("zulu"),
				"later.ts":   "import { mike } from \"./mike\";\nimport { zulu } from \"./zulu\";\n" + unionConsumer,
			}},
		"the load order of a module and a global in a union": {
			edited: "a_first.ts", words: [2]string{"mike", "other"}, files: map[string]string{
				"a_first.ts":    "import \"./TYPE\";\n",
				"b_global.d.ts": textLast("zulu"),
				"mike.ts":       "export " + textFirst("mike"),
				"other.ts":      "export const other = 1;\n",
				"later.ts":      "import { mike } from \"./mike\";\n" + unionConsumer,
			}},

		// One file, reached through a pattern that holds its `.ts` and through one that leaves it to the import.
		"the pattern an import resolved through": {
			edited: "package.json", words: [2]string{".ts", ""}, typesOnly: true, files: map[string]string{
				"tsconfig.json": nodeConfiguration,
				"package.json":  "{\"type\": \"module\", \"imports\": {\"#inner/*TYPE\": \"./inner/*TYPE\"}}\n",
				"inner/keys.ts": "export const key = 1;\n",
				"consumer.ts":   "import { key } from \"#inner/keys.ts\";\nexport const used = key;\n",
			}},

		// A file that reaches everyone, and what it imports (#jxw8act).
		"a global's type is imported": {edited: "keys.ts", files: map[string]string{
			"keys.ts":     keysModule,
			"global.ts":   "import type { Kind } from \"./keys\";\ndeclare global {\n  type GlobalKind = Kind;\n}\n",
			"consumer.ts": kindByGlobal,
		}},
		"a global's type is imported through a re-export": {edited: "keys.ts", files: map[string]string{
			"keys.ts":     keysModule,
			"barrel.ts":   "export type * from \"./keys\";\n",
			"global.ts":   "import type { Kind } from \"./barrel\";\ndeclare global {\n  type GlobalKind = Kind;\n}\n",
			"consumer.ts": kindByGlobal,
		}},
		"a module augmentation's type is imported": {edited: "keys.ts", files: map[string]string{
			"keys.ts":     keysModule,
			"lib.ts":      "export interface Box {\n  kind: string;\n}\n",
			"augment.ts":  augmentation("declare module \"./lib\" {"),
			"consumer.ts": boxConsumer,
		}},
		"a declaration file's global is of an imported type": {edited: "keys.ts", files: map[string]string{
			"keys.ts":      keysModule,
			"globals.d.ts": "import type { Kind } from \"./keys\";\ndeclare global {\n  type GlobalKind = Kind;\n}\n",
			"consumer.ts":  kindByGlobal,
		}},
		"an ambient module's type is imported": {edited: "keys.ts", files: map[string]string{
			"keys.ts":      keysModule,
			"virtual.d.ts": "declare module \"virtual\" {\n  export type Kind = import(\"./keys\").Kind;\n}\n",
			"consumer.ts":  consumerOf("virtual"),
		}},
		"a script's type is an import type": {edited: "keys.ts", files: map[string]string{
			"keys.ts":     keysModule,
			"script.ts":   "type GlobalKind = import(\"./keys\").Kind;\n",
			"consumer.ts": kindByGlobal,
		}},
		"a referenced declaration file imports the type": {edited: "keys.ts", files: map[string]string{
			"keys.ts":   keysModule,
			"loader.ts": "/// <reference types=\"extra\" />\nexport {};\n",
			"node_modules/@types/extra/index.d.ts": "import type { Kind } from \"../../../keys\";\n" +
				"declare global {\n  type GlobalKind = Kind;\n}\n",
			"consumer.ts": kindByGlobal,
		}},

		// The words that say so, however they are spaced. The one-space rows are the control. A line break between
		// them, or no `declare`, has no row: the compiler then merges nothing, so an edit there changes no verdict.
		"declare global with one space":  spelledGlobal("declare global {"),
		"declare global with two spaces": spelledGlobal("declare  global {"),
		"declare global with a comment":  spelledGlobal("declare /* why */ global {"),
		"declare module with one space":  spelledModule("declare module \"./lib\" {"),
		"declare module with two spaces": spelledModule("declare  module \"./lib\" {"),
		"declare module with a comment":  spelledModule("declare /* why */ module \"./lib\" {"),

		// A chain through a file the tsconfig doesn't name, whose include is the root's own files (#ypr5dgf).
		"through a module outside the tsconfig": {edited: "keys.ts", files: map[string]string{
			"keys.ts":          keysModule,
			"shared/middle.ts": "export type { Kind } from \"../keys\";\n",
			"consumer.ts":      consumerOf("./shared/middle"),
		}},
		"through two modules outside the tsconfig": {edited: "keys.ts", files: map[string]string{
			"keys.ts":          keysModule,
			"shared/inner.ts":  "export type { Kind } from \"../keys\";\n",
			"shared/middle.ts": "export type { Kind } from \"./inner\";\n",
			"consumer.ts":      consumerOf("./shared/middle"),
		}},
		"through an installed declaration": {edited: "keys.ts", files: map[string]string{
			"keys.ts":                         keysModule,
			"node_modules/outer/package.json": "{\"name\": \"outer\", \"types\": \"index.d.ts\"}\n",
			"node_modules/outer/index.d.ts":   "export type { Kind } from \"../../keys\";\n",
			"consumer.ts":                     consumerOf("outer"),
		}},
		"through a module outside the tsconfig and an installed declaration": {
			edited: "keys.ts", files: map[string]string{
				"keys.ts":                         keysModule,
				"node_modules/outer/package.json": "{\"name\": \"outer\", \"types\": \"index.d.ts\"}\n",
				"node_modules/outer/index.d.ts":   "export type { Kind } from \"../../keys\";\n",
				"shared/middle.ts":                "export type { Kind } from \"outer\";\n",
				"consumer.ts":                     consumerOf("./shared/middle"),
			}},
		"a global outside the tsconfig imports the type": {edited: "keys.ts", files: map[string]string{
			"keys.ts": keysModule,
			"shared/global.ts": "import type { Kind } from \"../keys\";\n" +
				"declare global {\n  type GlobalKind = Kind;\n}\n",
			"loader.ts":   "import \"./shared/global\";\n",
			"consumer.ts": kindByGlobal,
		}},

		// No text moves, only where an import of a file that isn't the consumer's own resolves.
		"a project module's import resolves elsewhere": packageNaming(map[string]string{
			"middle.ts":   "export type { Kind } from \"pkg\";\n",
			"consumer.ts": consumerOf("./middle"),
		}),
		"a global's import resolves elsewhere": packageNaming(map[string]string{
			"global.ts":   "import type { Kind } from \"pkg\";\ndeclare global {\n  type GlobalKind = Kind;\n}\n",
			"consumer.ts": kindByGlobal,
		}),
		"an outside module's import resolves elsewhere": packageNaming(map[string]string{
			"shared/middle.ts": "export type { Kind } from \"pkg\";\n",
			"consumer.ts":      consumerOf("./shared/middle"),
		}),
		"an installed declaration's import resolves elsewhere": packageNaming(map[string]string{
			"node_modules/outer/package.json": "{\"name\": \"outer\", \"types\": \"index.d.ts\"}\n",
			"node_modules/outer/index.d.ts":   "export type { Kind } from \"pkg\";\n",
			"consumer.ts":                     consumerOf("outer"),
		}),
	}
}

// writeReachRow writes a row's tree with its type as given, beside enough files nothing reaches that an edit to one
// file leaves most of the project to replay, as the type check needs before it replays at all.
func writeReachRow(test *testing.T, row reachRow, typeText string) string {
	test.Helper()
	files := map[string]string{"tsconfig.json": minimalConfiguration}
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		files["unreached_"+name+".ts"] = "export const " + name + " = 1;\n"
	}
	for name, contents := range row.files {
		files[name] = strings.ReplaceAll(contents, "TYPE", typeText)
	}
	// The root's real path, since the compiler holds a file it found through node_modules under its real path: from a
	// symlinked root, as macOS gives, a project file reached that way is loaded twice, and the second is hashed as an
	// installed file whatever the edges say.
	root, realPathError := filepath.EvalSymlinks(writeProject(test, files))
	if realPathError != nil {
		test.Fatal(realPathError)
	}
	return root
}

// editReachRow turns a row's type into another in the tree at root.
func editReachRow(test *testing.T, root string, row reachRow, typeText string) {
	test.Helper()
	contents := strings.ReplaceAll(row.files[row.edited], "TYPE", typeText)
	if writeError := os.WriteFile(filepath.Join(root, row.edited), []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// A type can reach a file through one it never imports: a global or a module augmentation, whatever those import, or a
// module the tsconfig doesn't name. Its type-aware findings are judged again when that type changes, rather than
// replayed, whether the rule is keyed on contents or on shapes.
func TestATypeAwareRuleSeesATypeThatReachesItsFileUnimported(test *testing.T) {
	test.Parallel()
	for name, row := range reachRows() {
		if row.typesOnly {
			continue
		}
		for reachName, reach := range map[string]rule.TypeReach{
			"contents": rule.TypeReachContents,
			"shapes":   rule.TypeReachShapes,
		} {
			for _, turn := range row.turns() {
				test.Run(name+"/"+reachName+"/"+turn[0]+" to "+turn[1], func(test *testing.T) {
					test.Parallel()
					root := writeReachRow(test, row, turn[0])
					typeAware := typeAwareRule(test)
					typeAware.TypeReach = reach
					rules := append(findingsReuseRules(test), typeAware)

					before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
					editReachRow(test, root, row, turn[1])
					after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
					cold := diagnosticKeys(plainWalk(test, root, rules).Diagnostics)

					if reflect.DeepEqual(diagnosticKeys(before.Diagnostics), cold) {
						test.Fatalf("the edit changed no finding, so a replay would prove nothing: %v", cold)
					}
					if after.FilesReplayed == 0 {
						test.Fatal("nothing was replayed, so this proves nothing about a replay")
					}
					if cached := diagnosticKeys(after.Diagnostics); !reflect.DeepEqual(cached, cold) {
						test.Errorf("a stale replay:\n cached %v\n cold   %v", cached, cold)
					}
				})
			}
		}
	}
}

// A package.json's `type` can make a file a module with nothing in its text saying so, and a rule that reads no types
// walks another parse then: the file is strict without its directive, and a top-level `await (x)` is an await rather
// than a call. Its findings are judged again rather than replayed on the text alone (#b10vhyg).
func TestARuleThatReadsNoTypesSeesAFileBecomeAModule(test *testing.T) {
	test.Parallel()
	configuration := strings.NewReplacer("\"strict\"", "\"moduleDetection\": \"auto\", \"allowJs\": true, \"strict\"",
		"[\"./*.ts\"]", "[\"./*.ts\", \"./*.js\"]").Replace(nodeConfiguration)
	for ruleName, script := range map[string]string{
		"strict":           "function plain() {\n  'use strict';\n  return 1;\n}\nplain();\n",
		"no-await-in-loop": "for (let index = 0; index < 2; index++) {\n  await (Promise.resolve(index));\n}\n",
	} {
		rules := slices.DeleteFunc(slices.Clone(registry.All()), func(entry rule.Entry) bool {
			return entry.Name != ruleName
		})
		if len(rules) != 1 || rules[0].NeedsTypeChecker {
			test.Fatalf("%s is not one registered rule that reads no types, so this proves nothing", ruleName)
		}
		row := reachRow{edited: "package.json", words: [2]string{"module", "commonjs"}, files: map[string]string{
			"tsconfig.json": configuration,
			"package.json":  "{\"type\": \"TYPE\"}\n",
			"script.js":     script,
		}}
		for _, turn := range row.turns() {
			test.Run(ruleName+"/"+turn[0]+" to "+turn[1], func(test *testing.T) {
				test.Parallel()
				root := writeReachRow(test, row, turn[0])
				before, recorded := walkAndRecord(test, root, rules, nil)
				editReachRow(test, root, row, turn[1])
				after, _ := walkAndRecord(test, root, rules, recorded)
				cold := diagnosticKeys(plainWalk(test, root, rules).Diagnostics)

				if reflect.DeepEqual(diagnosticKeys(before.Diagnostics), cold) {
					test.Fatalf("the edit changed no finding, so a replay would prove nothing: %v", cold)
				}
				if after.FilesReplayed != 6 {
					test.Errorf("%d files were replayed, want the 6 the edit doesn't reach", after.FilesReplayed)
				}
				if cached := diagnosticKeys(after.Diagnostics); !reflect.DeepEqual(cached, cold) {
					test.Errorf("a stale replay:\n cached %v\n cold   %v", cached, cold)
				}
			})
		}
	}
}

// The same rows for the type check, whose replay would hide a type error the edit makes.
func TestATypeCheckSeesATypeThatReachesItsFileUnimported(test *testing.T) {
	test.Parallel()
	for name, row := range reachRows() {
		for _, turn := range row.turns() {
			test.Run(name+"/"+turn[0]+" to "+turn[1], func(test *testing.T) {
				test.Parallel()
				root := writeReachRow(test, row, turn[0])
				requireTypeCheckReplaysTheTruth(test, root, func() { editReachRow(test, root, row, turn[1]) })
			})
		}
	}
}

// An import that must write its extension names the file it may have meant, which the checker finds on disk: a file
// added beside the importer changes the words of an error in a file whose key it doesn't move (#b10vhyg).
func TestATypeCheckNamesAFileAddedForAnImportThatNeedsItsExtension(test *testing.T) {
	test.Parallel()
	row := reachRow{edited: "late.ts", files: map[string]string{
		"tsconfig.json": nodeConfiguration,
		"package.json":  "{\"type\": \"module\"}\n",
		"consumer.ts":   "import { late } from \"./late\";\nexport const used: unknown = late;\n",
	}}
	root := writeReachRow(test, row, "")
	requireTypeCheckReplaysTheTruth(test, root, func() {
		late := []byte("export const late = 1;\n")
		if writeError := os.WriteFile(filepath.Join(root, "late.ts"), late, 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	})
}

// requireTypeCheckReplaysTheTruth records a check of the project at root, runs edit, and holds a check that replays
// the record to what a check of every file says. The edit has to change that, and the record has to replay whole
// before it, or neither proves anything. It answers whether the check after the edit replayed any file.
func requireTypeCheckReplaysTheTruth(test *testing.T, root string, edit func()) (replayed bool) {
	test.Helper()
	key := sha256.Sum256([]byte("compiler options"))
	backgroundContext := context.Background()
	build := func(previous map[string]program.SignatureEntry) *program.Graph {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
			CurrentDirectory:      root,
		})
		if buildError != nil {
			test.Fatalf("build: %v", buildError)
		}
		baseline := previous
		if baseline == nil {
			baseline = program.RecordedRealSignatures(graph)
		}
		graph.Shapes, _ = graph.Signatures(backgroundContext, baseline)
		return graph
	}

	recording := build(nil)
	reuse := program.NewTypeDiagnosticsReuse(nil, key)
	before := recording.AllDiagnosticParts(backgroundContext)
	recording.RecordFull(backgroundContext, reuse, before)
	reuse.FinishGlobals(true)
	unedited := program.NewTypeDiagnosticsReuse(reuse.Recorded(), key)
	if _, reused := build(recording.Shapes).CheckReusing(backgroundContext, unedited); !reused ||
		unedited.Replayed() < len(recording.ProjectFiles())-1 {
		test.Fatal("control: the unedited tree did not replay, so this proves nothing about a replay")
	}

	edit()
	cold := renderedFully(build(recording.Shapes).AllDiagnosticParts(backgroundContext).All())
	if slices.Equal(renderedFully(before.All()), cold) {
		test.Fatalf("the edit changed no type error, so a replay would prove nothing: %v", cold)
	}
	replaying := program.NewTypeDiagnosticsReuse(reuse.Recorded(), key)
	parts, reused := build(recording.Shapes).CheckReusing(backgroundContext, replaying)
	// An edit that reaches every file replays none, and the command then checks them all.
	if !reused {
		return false
	}
	if cached := renderedFully(parts.All()); !slices.Equal(cached, cold) {
		test.Errorf("a stale replay:\n cached %v\n cold   %v", cached, cold)
	}
	return replaying.Replayed() > 0
}
