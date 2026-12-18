package adamic

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

func ambientFixture(test *testing.T, name string) map[string]string {
	test.Helper()
	files := map[string]string{}
	root := filepath.Join("testdata/ambient", name)
	walkError := filepath.WalkDir(root, func(path string, entry os.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() {
			return nil
		}
		data, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			return relativeError
		}
		files[filepath.ToSlash(relative)] = string(data)
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return files
}

func TestNoAmbientDeclarations(test *testing.T) {
	test.Parallel()
	for _, name := range []string{
		"const",
		"let",
		"var",
		"function",
		"class",
		"global-method",
		"global-value",
		"module",
		"reference",
		"reference-types",
		"reference-lib",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := ambientFixture(test, name)
			ambientCheckTypes(test, files)
			result := rule_testing.RunTypedFilesWithSetup(
				test,
				NoAmbientDeclarations,
				files,
				"Case.ts",
				ambientSetup(test, files),
			)
			rule_testing.ExpectFindings(test, result, "ambientDeclaration")
			expected := map[string]string{
				"const":           "limit",
				"let":             "limit",
				"var":             "limit",
				"function":        "missing",
				"class":           "Missing",
				"global-method":   "global",
				"global-value":    "global",
				"module":          "./value.js",
				"reference":       "./phantom.d.ts",
				"reference-types": "phantom",
				"reference-lib":   "dom",
			}[name]
			if !strings.Contains(strings.Join(spans(files["Case.ts"], result), ""), expected) {
				test.Errorf("finding does not name %q", expected)
			}
			if len(result.Diagnostics) == 1 {
				message := result.Diagnostics[0].Message.Description
				if !strings.Contains(message, "declar") ||
					!strings.Contains(message, "runtime") ||
					!strings.Contains(message, expected) {
					test.Errorf("message lacks reason: %s", message)
				}
			}
		})
	}
}

func TestNoAmbientDeclarationsNeighbours(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"runtime legal probe":           ambientFixture(test, "accepted")["Case.ts"],
		"defined value":                 `const limit = 1; limit.toFixed();`,
		"defined function":              `function present(): number { return 1; } present().toFixed();`,
		"defined class":                 `class Present { readonly value = 1; } new Present().value.toFixed();`,
		"backed field annotation":       `class Present { declare readonly value: number; constructor() { this.value = 1; } } new Present().value.toFixed();`,
		"inherited field annotation":    `class Base { readonly value: number = 1; } class Present extends Base { declare readonly value: number; } new Present().value.toFixed();`,
		"ordinary import export":        `import { Value } from "./value.js"; export const value = new Value();`,
		"narrowed write":                `let value: string | number = 1; if (typeof value === "number") { value = 2; }`,
		"value returning void callback": `const callback: () => void = () => 1; callback();`,
		"reference to defined import":   "/// <reference path=\"./value.ts\" />\nimport { Value } from \"./value.js\"; new Value().present.toFixed();",
		"unused reference":              "/// <reference path=\"./phantom.d.ts\" />\nconst present = 1; present.toFixed();",
		"type reference only":           "/// <reference path=\"./phantom.d.ts\" />\nlet value: typeof missing = 1; value.toFixed();",
		"unrelated runtime value":       "/// <reference path=\"./phantom.d.ts\" />\nconsole.log(\"present\");",
		"comment after statement":       "const present = 1;\n/// <reference path=\"./phantom.d.ts\" />\npresent.toFixed();",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"Case.ts":      source,
				"phantom.d.ts": "declare const missing: number; declare const unused: number;",
				"value.ts":     "export class Value { readonly present = 1; }",
			}
			ambientCheckTypes(test, files)
			rule_testing.ExpectClean(test, rule_testing.RunTypedFilesWithSetup(
				test,
				NoAmbientDeclarations,
				files,
				"Case.ts",
				ambientSetup(test, files),
			))
			// Plant a phantom ambient binding into every clean fixture. This makes
			// an accidentally disabled rule fail the clean test's own control.
			files["Case.ts"] += "\ndeclare const planted: number; planted.toFixed();"
			ambientCheckTypes(test, files)
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFilesWithSetup(
				test,
				NoAmbientDeclarations,
				files,
				"Case.ts",
				ambientSetup(test, files),
			), "ambientDeclaration")
		})
	}
}

func TestNoAmbientDeclarationsFileScope(test *testing.T) {
	test.Parallel()
	for _, extension := range []string{".ts", ".tsx", ".a", ".d.ts", ".d.mts", ".d.cts", ".mts", ".cts", ".js"} {
		test.Run(extension, func(test *testing.T) {
			test.Parallel()
			source := "declare const missing: number;"
			runtimeSource := source + " missing.toFixed();"
			if extension == ".ts" || extension == ".tsx" || extension == ".a" {
				source = runtimeSource
			}
			filename := "Case" + extension
			setup := func(directory string) {
				writeAdamicSupport(test)(directory)
				configuration := strings.Replace(
					strings.Replace(adamicConfiguration, `"strict": true`, `"strict": true, "allowJs": true`, 1),
					`"include": ["**/*.ts"]`,
					`"sourceExtensions": [".a"], "include": ["**/*"]`,
					1,
				)
				if writeError := os.WriteFile(
					filepath.Join(directory, "tsconfig.json"),
					[]byte(configuration),
					0o644,
				); writeError != nil {
					test.Fatal(writeError)
				}
			}
			result := rule_testing.RunTypedFilesWithSetup(
				test,
				NoAmbientDeclarations,
				map[string]string{filename: source},
				filename,
				setup,
			)
			if extension == ".ts" || extension == ".tsx" || extension == ".a" {
				rule_testing.ExpectFindings(test, result, "ambientDeclaration")
			} else {
				rule_testing.ExpectClean(test, result)
				// The same declaration in a source .ts file must report.
				rule_testing.ExpectFindings(
					test,
					runAdamic(test, NoAmbientDeclarations, runtimeSource),
					"ambientDeclaration",
				)
			}
		})
	}
}

func ambientCheckTypes(test *testing.T, files map[string]string) {
	test.Helper()
	if diagnostics := ambientSemanticDiagnostics(test, files); len(diagnostics) != 0 {
		test.Fatalf("semantic diagnostics: %d, want 0: %v", len(diagnostics), diagnostics)
	}
}

// ambientSemanticDiagnostics is what strict tsc says of a fixture under Adamic's
// options, after refusing any syntax error.
func ambientSemanticDiagnostics(test *testing.T, files map[string]string) []*ast.Diagnostic {
	test.Helper()
	directory := test.TempDir()
	ambientSetup(test, files)(directory)
	for name, source := range files {
		path := filepath.Join(directory, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(source), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	graph, buildError := program.Build(
		program.Options{ConfigurationFileName: filepath.Join(directory, "tsconfig.json"), CurrentDirectory: directory},
	)
	if buildError != nil {
		test.Fatal(buildError)
	}
	if diagnostics := graph.Program.GetSyntacticDiagnostics(context.Background(), nil); len(diagnostics) != 0 {
		test.Fatalf("syntactic diagnostics: %d, want 0", len(diagnostics))
	}
	return graph.Program.GetSemanticDiagnostics(context.Background(), nil)
}

// An augmentation of interfaces alone is sound where tsc holds every value to
// the merged interface: the interface is declared in checked source, so a
// construction lacking an added member fails to compile, or every added member
// is optional, so every read must test for it. The rest are reported at the
// module name. augment-declaration-required is the probe strict tsc accepts and
// Node fails: library.js returns no extra, and make().extra.length throws.
func TestNoAmbientDeclarationInterfaceAugmentations(test *testing.T) {
	test.Parallel()
	for name, reported := range map[string]bool{
		"augment-declaration-required":      true,
		"augment-declaration-mixed-members": true,
		"augment-declaration-heritage":      true,
		"augment-declaration-index":         true,
		"augment-declaration-call":          true,
		"augment-declaration-twice":         true,
		"augment-source-nocheck":            true,
		"augment-mixed-value":               true,
		"augment-source-class":              true,
		"module":                            true,
		"augment-source-required":           false,
		"augment-declaration-optional":      false,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := ambientFixture(test, name)
			if name == "augment-source-required" {
				// The twin's library is checked source, so tsc refuses make's return,
				// and only there, rather than trusting the augmentation.
				diagnostics := ambientSemanticDiagnostics(test, files)
				if len(diagnostics) == 0 {
					test.Fatal("tsc accepted a construction lacking the augmented member")
				}
				for _, diagnostic := range diagnostics {
					if diagnostic.File() == nil ||
						filepath.Base(diagnostic.File().FileName().AsString()) != "library.ts" {
						test.Errorf("diagnostic outside library.ts: %v", diagnostic)
					}
				}
			} else {
				ambientCheckTypes(test, files)
			}
			result := rule_testing.RunTypedFilesWithSetup(
				test,
				NoAmbientDeclarations,
				files,
				"Case.ts",
				ambientSetup(test, files),
			)
			if !reported {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "ambientDeclaration")
			// module merges its interface into a source class, which tsc never checks against it.
			span := `"./library.js"`
			if name == "module" {
				span = `"./value.js"`
			}
			expectSpans(test, files["Case.ts"], result, span)
		})
	}
}

// The DOM probe brings its own console. The ordinary Adamic harness supplies a
// minimal console only when there is no DOM library, avoiding a duplicate binding.
func ambientSetup(test *testing.T, files map[string]string) func(string) {
	test.Helper()
	return func(directory string) {
		writeAdamicSupport(test)(directory)
		if strings.Contains(files["Case.ts"], `<reference lib="dom"`) {
			if removeError := os.Remove(filepath.Join(directory, "console.d.ts")); removeError != nil {
				test.Fatal(removeError)
			}
		}
	}
}

func TestNoAmbientDeclarationFields(test *testing.T) {
	test.Parallel()
	for _, name := range []string{"field-unbacked", "field-same", "field-narrow"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := ambientFixture(test, name)
			ambientCheckTypes(test, files)
			run := func() rule_testing.Result {
				return rule_testing.RunTypedFilesWithSetup(
					test,
					NoAmbientDeclarations,
					files,
					"Case.ts",
					ambientSetup(test, files),
				)
			}
			if name == "field-same" {
				rule_testing.ExpectClean(test, run())
				// Plant the Node-failing narrowing into the same inherited field slot.
				files["Case.ts"] = strings.Replace(
					files["Case.ts"],
					"readonly x: number = 1",
					`readonly x: number | string = "s"`,
					1,
				)
				ambientCheckTypes(test, files)
			}
			result := run()
			rule_testing.ExpectFindings(test, result, "ambientField")
			expectSpans(test, files["Case.ts"], result, "x")
			if len(result.Diagnostics) == 1 {
				message := result.Diagnostics[0].Message.Description
				for _, text := range []string{"x", "number", "runtime"} {
					if !strings.Contains(message, text) {
						test.Errorf("message %q lacks %q", message, text)
					}
				}
			}
		})
	}
}

func TestNoAmbientDeclarationTypeOnlyBindings(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"unused":           `declare const missing: number;`,
		"type-only export": `declare const missing: number; export type { missing };`,
		"brand":            ambientFixture(test, "brand-types")["Case.ts"],
		"brand shorthand":  ambientFixture(test, "brand-types")["Case.ts"],
		"class heritage":   `declare class Missing { value: number } type Instance = Missing; export type { Instance };`,
		"function":         `declare function missing(): number; type Callback = typeof missing; export type { Callback };`,
		"class":            `declare class Missing { value: number } type Instance = Missing; type Constructor = typeof Missing; export type { Instance, Constructor };`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"Case.ts": source}
			ambientCheckTypes(test, files)
			rule_testing.ExpectClean(test, rule_testing.RunTypedFilesWithSetup(
				test,
				NoAmbientDeclarations,
				files,
				"Case.ts",
				ambientSetup(test, files),
			))
			plant := map[string]string{
				"unused":           "missing.toFixed();",
				"type-only export": "missing.toFixed();",
				"brand":            "translationSlotsBrand.toString();",
				"function":         "missing().toFixed();",
				"class":            "new Missing().value.toFixed();",
				"brand shorthand":  "const value = { translationSlotsBrand }; value.translationSlotsBrand.toString();",
				"class heritage":   "class D extends Missing {} new D();",
			}[name]
			files["Case.ts"] += "\n" + plant
			ambientCheckTypes(test, files)
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFilesWithSetup(
				test,
				NoAmbientDeclarations,
				files,
				"Case.ts",
				ambientSetup(test, files),
			), "ambientDeclaration")
		})
	}
	for _, name := range []string{
		"brand-value",
		"brand-other-file",
		"brand-import-only",
		"brand-export-value",
		"brand-type-import",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := ambientFixture(test, name)
			ambientCheckTypes(test, files)
			if name == "brand-type-import" {
				rule_testing.ExpectClean(test, rule_testing.RunTypedFilesWithSetup(
					test,
					NoAmbientDeclarations,
					files,
					"Case.ts",
					ambientSetup(test, files),
				))
				files["Read.ts"] = strings.Replace(files["Read.ts"], "import type", "import", 1)
				ambientCheckTypes(test, files)
			}
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFilesWithSetup(
				test,
				NoAmbientDeclarations,
				files,
				"Case.ts",
				ambientSetup(test, files),
			), "ambientDeclaration")
		})
	}
}

// A `/// <reference lib>` claims a default library, which the program says it is, never a project file whose name ends
// like one (#cqzwpnc). A project's own lib.dom.d.ts brought in by a path reference is judged by that reference, and
// the lib directive beside it, whose library nothing here reads, is not reported in its place.
func TestNoAmbientDeclarationsReadsTheDefaultLibraryFromTheProgram(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"Case.ts":      "/// <reference lib=\"dom\" />\n/// <reference path=\"./lib.dom.d.ts\" />\nmissing.toFixed();\n",
		"lib.dom.d.ts": "declare const missing: number;\n",
	}
	result := rule_testing.RunTypedFilesWithSetup(test, NoAmbientDeclarations, files, "Case.ts",
		ambientSetup(test, files))
	rule_testing.ExpectFindings(test, result, "ambientDeclaration")
	expectSpans(test, files["Case.ts"], result, `./lib.dom.d.ts`)
}

// A `/// <reference types>` claims a file of the `@types` package it names, by the program's answer that the file is
// installed, never a project file whose path holds that package's folder (#cqzwpnc). Under a root planted in
// node_modules/@types/phantom, the project's own local.d.ts is judged by the path reference that brings it in, and
// the types directive beside it, whose package declares something else, is not reported in its place, as under a
// plain root.
func TestNoAmbientDeclarationsReadsTheTypesPackageFromTheProgram(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"Case.ts": "/// <reference types=\"phantom\" />\n/// <reference path=\"./local.d.ts\" />\n" +
			"missing.toFixed();\n",
		"local.d.ts": "declare const missing: number;\n",
		"node_modules/@types/phantom/package.json": `{"name":"@types/phantom","types":"index.d.ts"}`,
		"node_modules/@types/phantom/index.d.ts":   "declare const other: number;\n",
	}
	for name, contents := range adamicSupport {
		files[name] = contents
	}
	for _, folder := range []string{rule_testing.PlainProjectFolder, "work/node_modules/@types/phantom/project"} {
		test.Run(strings.ReplaceAll(folder, "/", "-"), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFilesUnderFolder(test, NoAmbientDeclarations, folder, files, "Case.ts",
				rule.Given[rule.NoOptions]{})
			rule_testing.ExpectFindings(test, result, "ambientDeclaration")
			expectSpans(test, files["Case.ts"], result, `./local.d.ts`)
		})
	}
}
