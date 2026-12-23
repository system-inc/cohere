package program_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/locale"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/schema"
)

const batchRoot = "/batchfixture"

// batchOverlayMarker is in every overlaid text, so a test can tell whether a cache holds one.
const batchOverlayMarker = "overlaid_by_a_record"

const batchCompilerOptions = `"target": "es2022", "module": "esnext", "moduleResolution": "bundler", "strict": true, "noEmit": true`

// batchFixture is one project read by every record of a batch, under several tsconfigs that differ in what a parse
// reads (moduleDetection, jsx) and in what only a checker reads (strict, target).
var batchFixture = map[string]string{
	"tsconfig.json": `{"compilerOptions": {` + batchCompilerOptions + `, "jsx": "preserve"}, ` +
		`"include": ["src/**/*.ts", "src/**/*.tsx", "Cohere.ts"]}`,
	"tsconfig.force.json": `{"extends": "./tsconfig.json", "compilerOptions": {"moduleDetection": "force"}}`,
	"tsconfig.jsx.json":   `{"extends": "./tsconfig.json", "compilerOptions": {"jsx": "react-jsx"}}`,
	"tsconfig.loose.json": `{"extends": "./tsconfig.json", "compilerOptions": {"strict": false, "target": "es2015"}}`,

	// A global script, and a neighbour that uses what it declares: a module under moduleDetection force.
	"src/script.ts":    "declare const scriptGlobal: number;\ninterface ScriptShape { a: number }\n",
	"src/useScript.ts": "export const n: number = scriptGlobal;\nexport const s: ScriptShape = { a: 1 };\n",

	// A file with a JSX tag and no import, a script unless jsx is react-jsx, and a neighbour that uses it.
	"src/jsx.d.ts":    "declare namespace JSX { interface IntrinsicElements { div: {} } }\n",
	"src/view.tsx":    "const element = <div />;\ndeclare const viewGlobal: number;\n",
	"src/useView.ts":  "export const v: number = viewGlobal;\n",
	"src/main.ts":     "import { base } from './base';\nimport { missing } from './nowhere';\nexport const bad: number = 'x';\nexport const total: number = base;\n",
	"src/base.ts":     "export const base: number = 1;\n",
	"src/loose.ts":    "export function loose(x) { return [1, 2, 3].at(x); }\n",
	"src/mutual_a.ts": "import { fromB } from './mutual_b';\nexport const fromA: number = 1;\nexport const useB: number = fromB;\n",
	"src/mutual_b.ts": "import { fromA } from './mutual_a';\nexport const fromB: number = 2;\nexport const useA: number = fromA;\n",

	// No package is installed that declares this module, so a build uses the declaration the binary carries.
	"Cohere.ts": cohereSettings(schema.ConfigurationModule, `'no-debuger': 'Off'`),
}

// batchRecord is one stdin record's build: a tsconfig, and the buffer it overlays.
type batchRecord struct {
	name          string
	configuration string
	overlay       map[string]string
	fallbacks     bool
}

func batchRecords() []batchRecord {
	return []batchRecord{
		{name: "plain", configuration: "tsconfig.json"},
		{name: "force makes the script a module", configuration: "tsconfig.force.json"},
		{name: "react-jsx makes the view a module", configuration: "tsconfig.jsx.json"},
		{name: "loose checker settings", configuration: "tsconfig.loose.json"},
		{
			name:          "one path overlaid with text the disk lacks",
			configuration: "tsconfig.json",
			overlay: map[string]string{
				batchRoot + "/src/base.ts": "export const base: string = '" + batchOverlayMarker + "';\n",
			},
		},
		{
			name:          "the same path overlaid with other text under another tsconfig",
			configuration: "tsconfig.loose.json",
			overlay: map[string]string{
				batchRoot + "/src/base.ts": "export const base: boolean = true; // " + batchOverlayMarker + "\n",
			},
		},
		{
			name:          "overlay of a imports b",
			configuration: "tsconfig.json",
			overlay: map[string]string{
				batchRoot + "/src/mutual_a.ts": "import { fromB } from './mutual_b';\n" +
					"export const fromA: string = '" + batchOverlayMarker + "';\nexport const useB: number = fromB;\n",
			},
		},
		{
			name:          "overlay of b imports a",
			configuration: "tsconfig.json",
			overlay: map[string]string{
				batchRoot + "/src/mutual_b.ts": "import { fromA } from './mutual_a';\n" +
					"export const fromB: string = '" + batchOverlayMarker + "';\nexport const useA: number = fromA;\n",
			},
		},
		{
			name:          "a Cohere.ts with no package, answered by the carried declaration",
			configuration: "tsconfig.json",
			fallbacks:     true,
		},
		{name: "a Cohere.ts with no package and no fallback", configuration: "tsconfig.json"},
		{
			name:          "a buffer that does not parse",
			configuration: "tsconfig.json",
			overlay: map[string]string{
				batchRoot + "/src/loose.ts": "export const = ; // " + batchOverlayMarker + "\n",
			},
		},
	}
}

// batchReport is everything a build says that a record's answer is made from: its files, the files it calls its
// own, and every diagnostic with its file, position, code and text, sorted.
func batchReport(graph *program.Graph) string {
	relative := func(fileName string) string { return strings.TrimPrefix(fileName, batchRoot+"/") }
	var lines []string
	for _, sourceFile := range graph.SourceFiles() {
		lines = append(lines, "file "+relative(sourceFile.FileName().AsString()))
	}
	for _, sourceFile := range graph.ProjectFiles() {
		lines = append(lines, "own "+relative(sourceFile.FileName().AsString()))
	}
	background := context.Background()
	parts := graph.AllDiagnosticParts(background)
	for _, diagnostic := range slices.Concat(parts.All(), parts.Global, graph.ConfigurationDiagnostics()) {
		location := "(no file)"
		if diagnostic.File() != nil {
			location = fmt.Sprintf("%s@%d", relative(diagnostic.File().FileName().AsString()), diagnostic.Loc().Pos())
		}
		text := diagnostic.Localize(locale.Locale{})
		lines = append(lines, fmt.Sprintf("%s TS%d %s", location, diagnostic.Code(), text))
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func batchOptions(record batchRecord) program.Options {
	options := program.Options{
		ConfigurationFileName: batchRoot + "/" + record.configuration,
		CurrentDirectory:      batchRoot,
		Checkers:              2,
		Overlay:               record.overlay,
	}
	if record.fallbacks {
		options.FallbackModules = cohereFallbacks()
	}
	return options
}

// buildBatch builds every record in parallel, as a batch does, with the given layer and cache, and returns each
// record's graph, by name. With no layer each record builds alone over a memory file system of its own.
func buildBatch(
	test *testing.T,
	records []batchRecord,
	batch *program.BatchFiles,
	parses *program.BatchParses,
) map[string]*program.Graph {
	test.Helper()
	graphs := map[string]*program.Graph{}
	var mutex sync.Mutex
	var group sync.WaitGroup
	for _, record := range records {
		group.Go(func() {
			options := batchOptions(record)
			options.Batch, options.BatchParses = batch, parses
			if batch == nil {
				options.FileSystem = program.NewMemoryFileSystem(inMemory(batchRoot, batchFixture))
			}
			graph, buildError := program.Build(options)
			if buildError != nil {
				test.Errorf("%s: building: %v", record.name, buildError)
				return
			}
			mutex.Lock()
			graphs[record.name] = graph
			mutex.Unlock()
		})
	}
	group.Wait()
	return graphs
}

func batchReports(graphs map[string]*program.Graph) map[string]string {
	reports := map[string]string{}
	for name, graph := range graphs {
		reports[name] = batchReport(graph)
	}
	return reports
}

// A batch answers each record as the record's own build does, with the layer alone and with the layer and the parse
// cache, built in parallel, twice over one cache (the second round parses nothing). The fixture is made so that a cache
// which shared a parse it should not, or served one record's buffer to another, changes a record's diagnostics: a
// script that is a module under moduleDetection force, a tsx that is a module under react-jsx, a file overlaid
// with different text by two records, two records whose overlays import each other, and a Cohere.ts answered by
// the carried declaration.
func TestABatchAnswersEachRecordAsItsOwnBuildDoes(test *testing.T) {
	test.Parallel()
	records := batchRecords()
	singles := batchReports(buildBatch(test, records, nil, nil))
	for _, record := range records {
		if singles[record.name] == "" {
			test.Fatalf("%s: a build said nothing, so the comparison below would pass on emptiness", record.name)
		}
	}
	// The controls: the fixture's records differ where a shared parse would blur them.
	for _, pair := range [][2]string{
		{"plain", "force makes the script a module"},
		{"plain", "react-jsx makes the view a module"},
		{"plain", "one path overlaid with text the disk lacks"},
		{"one path overlaid with text the disk lacks", "the same path overlaid with other text under another tsconfig"},
		{"overlay of a imports b", "overlay of b imports a"},
		{
			"a Cohere.ts with no package, answered by the carried declaration",
			"a Cohere.ts with no package and no fallback",
		},
	} {
		if singles[pair[0]] == singles[pair[1]] {
			test.Errorf("%q and %q report alike, so they test nothing about sharing", pair[0], pair[1])
		}
	}

	layerOnly := batchReports(buildBatch(test, records, program.NewBatchFiles(program.NewMemoryFileSystem(
		inMemory(batchRoot, batchFixture),
	)), nil))
	parses := program.NewBatchParses()
	batch := program.NewBatchFiles(program.NewMemoryFileSystem(inMemory(batchRoot, batchFixture)))
	cached := batchReports(buildBatch(test, records, batch, parses))
	again := batchReports(buildBatch(test, records, batch, parses))

	for _, record := range records {
		for mode, reports := range map[string]map[string]string{
			"layer":       layerOnly,
			"cache":       cached,
			"cache again": again,
		} {
			if reports[record.name] != singles[record.name] {
				test.Errorf("%s, %s: the batch answers differently from the record's own build:\nown   %s\nbatch %s",
					record.name, mode, singles[record.name], reports[record.name])
			}
		}
	}

	if parses.Length() == 0 {
		test.Fatal("the cache parsed nothing")
	}
	for _, file := range parses.Files() {
		if strings.Contains(file.Text(), batchOverlayMarker) {
			test.Errorf("the cache holds %s with a record's overlaid text", file.FileName())
		}
	}
}

// Two programs of one batch hold one tree of a file whose parse reads nothing that differs between them, and two
// trees of a file whose parse does: a script under moduleDetection force, a tsx under react-jsx. An overlaid file is
// parsed for its program alone, and the disk's text is still served to a record that does not overlay it.
func TestABatchSharesATreeExactlyWhereItsParseIsTheSame(test *testing.T) {
	test.Parallel()
	records := batchRecords()
	parses := program.NewBatchParses()
	graphs := buildBatch(test, records, program.NewBatchFiles(program.NewMemoryFileSystem(
		inMemory(batchRoot, batchFixture),
	)), parses)

	treeOf := func(record string, name string) *ast.SourceFile {
		test.Helper()
		for _, file := range graphs[record].SourceFiles() {
			if file.FileName().AsString() == batchRoot+"/"+name {
				return file
			}
		}
		test.Fatalf("%s holds no %s", record, name)
		return nil
	}
	if treeOf("plain", "src/main.ts") != treeOf("loose checker settings", "src/main.ts") {
		test.Error("two programs that differ only in checker settings parsed one file twice")
	}
	if treeOf("plain", "src/script.ts") == treeOf("force makes the script a module", "src/script.ts") {
		test.Error("a script and a module share one tree")
	}
	if treeOf("plain", "src/view.tsx") == treeOf("react-jsx makes the view a module", "src/view.tsx") {
		test.Error("a tsx read as a script and as a module share one tree")
	}
	if treeOf("plain", "src/base.ts") == treeOf("one path overlaid with text the disk lacks", "src/base.ts") {
		test.Error("an overlaid file shares the disk file's tree")
	}
	if got := treeOf("overlay of a imports b", "src/mutual_b.ts").Text(); strings.Contains(got, batchOverlayMarker) {
		test.Error("a record that overlays a was handed the other record's overlay of b")
	}
	if treeOf("overlay of a imports b", "src/mutual_b.ts") != treeOf("plain", "src/mutual_b.ts") {
		test.Error("a record that overlays a parsed the disk's b again")
	}
}
