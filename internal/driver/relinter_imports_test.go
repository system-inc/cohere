package driver

import (
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// caselessFileSystem is a file system that takes two spellings of a name for one, as a Mac's does.
type caselessFileSystem struct{ *program.MemoryFileSystem }

func (caselessFileSystem) CaseSensitivity() tspath.CaseSensitivity { return tspath.CaseInsensitive }

const importsProbe = "/Repository/pages/Probe"

// importsProject is a project that maps a folder, holds a package whose types differ for an import and a `require`, and
// has a file of each module format.
var importsProject = map[string]string{
	"/Repository/tsconfig.json": `{"compilerOptions":{"module":"nodenext","moduleResolution":"nodenext","types":[],` +
		`"noEmit":true,"paths":{"@shelf/*":["./shelf/*"]}},"include":["pages/*"]}`,
	importsProbe + ".mts":                           "export const shown = 1;\n",
	importsProbe + ".cts":                           "export const shown = 1;\n",
	"/Repository/shelf/Paint.ts":                    "export const mix = 1;\n",
	"/Repository/node_modules/colors/Import.d.mts":  "export const mix: 1;\n",
	"/Repository/node_modules/colors/Require.d.cts": "export const mix: 2;\n",
	"/Repository/node_modules/colors/package.json": `{"name":"colors","version":"1.0.0","exports":{".":{` +
		`"import":{"types":"./Import.d.mts"},"require":{"types":"./Require.d.cts"}}}}`,
}

// leadsRule tells found where each text in quotes leads, by the program a rule is handed.
func leadsRule(found func(name string, leads string)) rule.Entry {
	traits := rule.Traits{Name: "test-imports", ProgramReads: rule.ReadsModuleResolution}
	run := func(context rule.Context) rule.Listeners {
		return rule.Listeners{ast.KindStringLiteral: func(node *ast.Node) {
			found(node.Text(), context.Program.ResolveModule(context.SourceFile, node).ResolvedFileName)
		}}
	}
	return rule.Entry{Traits: traits, Unconfigured: rule.Bound{Traits: traits, Run: run}}
}

// importsGraph is the program of importsProject with overlay's texts in place of its own.
func importsGraph(
	test *testing.T, isCaseless bool, overlay map[string]string, inputs *program.InputRecorder,
) *program.Graph {
	test.Helper()
	files := maps.Clone(importsProject)
	maps.Copy(files, overlay)
	options := program.Options{
		ConfigurationFileName: "/Repository/tsconfig.json", CurrentDirectory: "/Repository", Inputs: inputs,
		FileSystem: program.NewMemoryFileSystem(files),
	}
	if isCaseless {
		options.FileSystem = caselessFileSystem{program.NewMemoryFileSystem(files)}
	}
	graph, buildError := program.Build(options)
	if buildError != nil {
		test.Fatal(buildError)
	}
	return graph
}

// TestARelinterKnowsWhereAnImportLeads: a rule asked about a text a fix has written is told of each name in it what a
// program built over that text says, whether the disk tells two spellings of a file's name apart or not.
func TestARelinterKnowsWhereAnImportLeads(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ name, extension, text, module, want string }{
		{"a file by its path", ".mts", "import '../shelf/Paint.js';\n", "../shelf/Paint.js",
			"/Repository/shelf/Paint.ts"},
		{"a mapped name", ".mts", "import '@shelf/Paint.js';\n", "@shelf/Paint.js", "/Repository/shelf/Paint.ts"},
		{"a package, of a module", ".mts", "import 'colors';\n", "colors",
			"/Repository/node_modules/colors/Import.d.mts"},
		{"a package, of a CommonJS file", ".cts", "import 'colors';\n", "colors",
			"/Repository/node_modules/colors/Require.d.cts"},
		{"a package, loaded in a CommonJS file", ".cts", "void import('colors');\n", "colors",
			"/Repository/node_modules/colors/Import.d.mts"},
		{"a package's types, by the format they're asked in", ".cts",
			"import type {} from 'colors' with { 'resolution-mode': 'import' };\n", "colors",
			"/Repository/node_modules/colors/Import.d.mts"},
		{"a file that isn't there", ".mts", "import './Missing.js';\n", "./Missing.js", ""},
		{"a name in a call that is no import", ".mts", "declare function require(name: string): void;\n" +
			"require('colors');\n", "colors", ""},
	} {
		for _, isCaseless := range []bool{false, true} {
			test.Run(fmt.Sprintf("%s, case ignored %t", row.name, isCaseless), func(test *testing.T) {
				test.Parallel()
				fileName := importsProbe + row.extension
				leadsIn := func(graph *program.Graph) []string {
					var leads []string
					asked := newRelinter(graph, []rule.Entry{leadsRule(func(name string, there string) {
						if name == row.module {
							leads = append(leads, there)
						}
					})}, noCrash(test))
					if _, askError := asked.proposals(fileName, row.text); askError != nil {
						test.Fatal(askError)
					}
					return leads
				}
				before := leadsIn(importsGraph(test, isCaseless, nil, nil))
				over := leadsIn(importsGraph(test, isCaseless, map[string]string{fileName: row.text}, nil))
				if len(before) == 0 || !slices.Equal(before, over) || before[0] != row.want {
					test.Errorf("it leads to %q, and to %q in a program over the text, want %q", before, over, row.want)
				}
			})
		}
	}
}

// TestALaterLookupIsOnTheRunsRecord: a path looked for where a fix's import leads, and missing, is an input of the run,
// so an answer kept from it doesn't outlive the file that comes to stand there.
func TestALaterLookupIsOnTheRunsRecord(test *testing.T) {
	test.Parallel()
	const missing = "/Repository/pages/Missing.ts"
	inputs := program.NewInputRecorder()
	graph := importsGraph(test, false, nil, inputs)
	if _, absent, _ := inputs.Inputs(); slices.Contains(absent, missing) {
		test.Fatal("the program looked for it already")
	}
	asked := newRelinter(graph, []rule.Entry{leadsRule(func(name string, there string) {
		if there != "" {
			test.Errorf("%s leads to %q", name, there)
		}
	})}, noCrash(test))
	if _, askError := asked.proposals(importsProbe+".mts", "import './Missing.js';\n"); askError != nil {
		test.Fatal(askError)
	}
	if _, absent, _ := inputs.Inputs(); !slices.Contains(absent, missing) {
		test.Errorf("%s isn't on record as missing: %q", missing, absent)
	}
}

// TestRelintersAskOneProgramAtOnce: the workers that settle files each ask the one program where new imports lead.
func TestRelintersAskOneProgramAtOnce(test *testing.T) {
	test.Parallel()
	graph := importsGraph(test, true, nil, nil)
	var workers sync.WaitGroup
	for worker := range 16 {
		workers.Go(func() {
			extension, want := ".mts", "/Repository/node_modules/colors/Import.d.mts"
			if worker%2 == 1 {
				extension, want = ".cts", "/Repository/node_modules/colors/Require.d.cts"
			}
			asked := newRelinter(graph, []rule.Entry{leadsRule(func(name string, there string) {
				if name == "colors" && there != want {
					test.Errorf("in %s it leads to %q, want %q", extension, there, want)
				}
			})}, noCrash(test))
			for turn := range 20 {
				text := fmt.Sprintf("import 'colors';\nimport './Missing%d.js';\n", turn)
				if _, askError := asked.proposals(importsProbe+extension, text); askError != nil {
					test.Error(askError)
				}
			}
		})
	}
	workers.Wait()
}
