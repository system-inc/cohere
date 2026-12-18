package nexus

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/structure"
)

// What the tests of nexus/correctness-require-clock, nexus/correctness-require-random and
// nexus/correctness-require-working-directory share: a fix driven to its fixpoint, and the fixed program built to
// show it type-checks.

// asNexusAdapter is source made one of nexus's adapters for capability, as a nexus file it is: below it, the
// capability's adapter interface, declared in the file and so in nexus, a definition of the capability with it, typed
// as nexus's CapabilityDefinitionInterface, which the file declares too, and an exported value typed as the interface.
// A file is an adapter by what it exports, never by its name.
func asNexusAdapter(capability string, source string) string {
	return source + "interface CapabilityDefinitionInterface<AdapterInterface> {\n" +
		"    readonly currentAdapter: () => AdapterInterface;\n}\n" +
		"export interface " + capability + "AdapterInterface {\n    readonly probe: () => void;\n}\n" +
		"export declare const " + capability + "Definition: CapabilityDefinitionInterface<" + capability +
		"AdapterInterface>;\n" +
		"export const " + capability + "NativeAdapter: " + capability + "AdapterInterface = " +
		"{ probe: () => undefined };\n"
}

// fixedThroughTheFixPass is the subject after a capability rule's fixes are driven through the fix pass to its
// fixpoint, the rule asked again over each pass's text, as a run does, with no options. Where two findings each carry
// the import, this is what shows it is written once.
func fixedThroughTheFixPass[Options any](
	test *testing.T,
	capabilityRule rule.Rule[Options],
	files map[string]string,
	subject string,
) string {
	test.Helper()
	result, fixTextError := edit.FixText(
		"/"+subject,
		rule_testing.FixtureText(files[subject]),
		func(_ string, text string) ([]edit.Proposal, error) {
			next := map[string]string{}
			for name, contents := range files {
				next[name] = contents
			}
			next[subject] = text
			ran := rule_testing.RunTypedFiles(test, capabilityRule, next, subject)
			return edit.ProposalsFrom(ran.Diagnostics), nil
		},
		edit.DefaultMaximumPasses,
	)
	if fixTextError != nil {
		test.Fatalf("the fix pass failed: %v", fixTextError)
	}
	if !result.Converged {
		test.Fatalf("the fix pass did not converge in %d passes", result.Passes)
	}
	return result.Text
}

// expectFixedProgramTypeChecks builds the fixture with the subject's fixed text and fails the test on any type error,
// so a fix is shown to write code the compiler accepts: the call, and the import that brings its name in.
func expectFixedProgramTypeChecks(test *testing.T, files map[string]string, subject string, fixed string) {
	test.Helper()
	directory := test.TempDir()
	for name, contents := range files {
		if name == subject {
			contents = fixed
		}
		filePath := filepath.Join(directory, name)
		if createError := os.MkdirAll(filepath.Dir(filePath), 0o755); createError != nil {
			test.Fatalf("creating the folder for %s: %v", name, createError)
		}
		if writeError := os.WriteFile(filePath, []byte(rule_testing.FixtureText(contents)), 0o644); writeError != nil {
			test.Fatalf("writing %s: %v", name, writeError)
		}
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building the fixed program: %v", buildError)
	}
	diagnostics := graph.Program.GetSemanticDiagnostics(context.Background(), nil)
	for _, diagnostic := range diagnostics {
		test.Errorf("the fixed program has a type error: %s", diagnostic.String())
	}
	if len(diagnostics) > 0 {
		test.Fatalf("the fixed source:\n%s", fixed)
	}
}

// expectImportRulesAccept shows a fix's import lands where the house's import rules take it: the fixed file's names
// are in the order nexus/consistency-require-sorted-named-imports wants, and
// structure/consistency-require-organized-imports finds it organized when organized is true. One that is not, a file
// whose section the organized fix rewrites anyway, comes back clean under both after that one rewrite, so the fix
// pass settles it on the pass after the fix.
func expectImportRulesAccept(test *testing.T, files map[string]string, subject string, fixed string, organized bool) {
	test.Helper()
	next := map[string]string{}
	for name, contents := range files {
		next[name] = contents
	}
	next[subject] = fixed
	expectNamesSorted(test, next, subject)
	organizedResult := rule_testing.RunTypedFiles(test, structure.ConsistencyRequireOrganizedImports, next, subject)
	if organized {
		if len(organizedResult.Diagnostics) != 0 {
			test.Fatalf("the organized rendering reports the fixed file:\n%s", fixed)
		}
		return
	}
	if len(organizedResult.Diagnostics) != 1 || len(organizedResult.Diagnostics[0].Fixes) != 1 {
		test.Fatalf("want the organized rendering's one finding with its fix, got %d findings:\n%s",
			len(organizedResult.Diagnostics), fixed)
	}
	organizedFix := organizedResult.Diagnostics[0].Fixes[0]
	text := organizedResult.SourceFile.Text()
	next[subject] = text[:organizedFix.Range.Pos()] + organizedFix.Text + text[organizedFix.Range.End():]
	expectNamesSorted(test, next, subject)
	again := rule_testing.RunTypedFiles(test, structure.ConsistencyRequireOrganizedImports, next, subject)
	if len(again.Diagnostics) != 0 {
		test.Fatalf("the organized rendering's rewrite is reported again:\n%s", next[subject])
	}
}

// expectNamesSorted fails the test when nexus/consistency-require-sorted-named-imports reports the subject.
func expectNamesSorted(test *testing.T, files map[string]string, subject string) {
	test.Helper()
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireSortedNamedImports, files, subject)
	if len(result.Diagnostics) != 0 {
		test.Fatalf("the named imports are out of order: %s\n%s",
			result.Diagnostics[0].Message.Description, files[subject])
	}
}

// expectTypeOnlyImportMadeValue runs a capability rule over a subject that imports the capability type-only and
// reaches the world once, and shows the one finding's fix lands as fixed: the call through the capability, and the
// type-only import made a value import, organized, its names sorted, and type-checking. A fix that called the name
// and left the import type-only would fail to compile (TS1361), and one that imported it again beside that import
// would bind it twice (TS2300).
func expectTypeOnlyImportMadeValue[Options any](
	test *testing.T,
	capabilityRule rule.Rule[Options],
	files map[string]string,
	subject string,
	wantId string,
	fixed string,
) {
	test.Helper()
	result := rule_testing.RunTypedFiles(test, capabilityRule, files, subject)
	rule_testing.ExpectFindings(test, result, wantId)
	rule_testing.ExpectFixedSource(test, result, fixed)
	expectImportRulesAccept(test, files, subject, fixed, true)
	expectFixedProgramTypeChecks(test, files, subject, fixed)
}

// TestCapabilityFixMakesATypeOnlyImportAValueForEveryCapability: the shared fix reads a name the file imports
// type-only as out of scope, so every capability rule's fix makes that import a value import, where a statement-level
// `import type` or a name marked inline holds it. nexus/correctness-require-clock's own cases hold each shape of the
// import and each one the fix leaves.
func TestCapabilityFixMakesATypeOnlyImportAValueForEveryCapability(test *testing.T) {
	test.Parallel()
	test.Run("nexus/correctness-require-random", func(test *testing.T) {
		test.Parallel()
		source := "// Dependencies - Nexus\nimport type { Random } from '@nexus/source/security/Random';\n\n" +
			"export function draws(random: typeof Random): [number, number] {\n" +
			"    return [random.fraction(), Math.random()];\n}\n"
		fixed := "// Dependencies - Nexus\nimport { Random } from '@nexus/source/security/Random';\n\n" +
			"export function draws(random: typeof Random): [number, number] {\n" +
			"    return [random.fraction(), Random.fraction()];\n}\n"
		files := randomFiles(randomSubject, source, nil)
		expectTypeOnlyImportMadeValue(test, CorrectnessRequireRandom, files, randomSubject, "mathRandom", fixed)
	})
	test.Run("nexus/correctness-require-working-directory", func(test *testing.T) {
		test.Parallel()
		source := "// Dependencies - Nexus\nimport type { Process } from '@nexus/source/system/Process';\n\n" +
			"export function move(standIn: typeof Process, directory: string): void {\n" +
			"    standIn.changeWorkingDirectory(directory);\n    process.chdir(directory);\n}\n"
		fixed := "// Dependencies - Nexus\nimport { Process } from '@nexus/source/system/Process';\n\n" +
			"export function move(standIn: typeof Process, directory: string): void {\n" +
			"    standIn.changeWorkingDirectory(directory);\n    Process.changeWorkingDirectory(directory);\n}\n"
		files := workingDirectoryFiles(workingDirectorySubject, source)
		expectTypeOnlyImportMadeValue(
			test,
			CorrectnessRequireWorkingDirectory,
			files,
			workingDirectorySubject,
			"changeWorkingDirectory",
			fixed,
		)
	})
	test.Run("nexus/correctness-require-environment-variable", func(test *testing.T) {
		test.Parallel()
		source := "// Dependencies - Nexus\nimport type { EnvironmentVariables } " +
			"from '@nexus/source/environment/EnvironmentVariables';\n\n" +
			"export function paths(variables: typeof EnvironmentVariables): string {\n" +
			"    return (variables.get('HOME') ?? '') + process.env.PATH;\n}\n"
		fixed := environmentVariableImport +
			"export function paths(variables: typeof EnvironmentVariables): string {\n" +
			"    return (variables.get('HOME') ?? '') + EnvironmentVariables.get('PATH');\n}\n"
		files := environmentVariableFiles(environmentVariableSubject, source)
		expectTypeOnlyImportMadeValue(
			test,
			CorrectnessRequireEnvironmentVariable,
			files,
			environmentVariableSubject,
			"environmentVariable",
			fixed,
		)
	})
	test.Run("nexus/correctness-require-standard-streams", func(test *testing.T) {
		test.Parallel()
		source := "// Dependencies - Nexus\nimport type { Log } from '@nexus/source/log/Log';\n\n" +
			standardStreamsFunction("log: typeof Log", "log.error('one');\n    console.warn('two');")
		fixed := standardStreamsLogImport +
			standardStreamsFunction("log: typeof Log", "log.error('one');\n    Log.warning('two');")
		files := standardStreamsFiles(standardStreamsSubject, source)
		expectTypeOnlyImportMadeValue(
			test,
			CorrectnessRequireStandardStreams,
			files,
			standardStreamsSubject,
			"log",
			fixed,
		)
	})
	test.Run("nexus/correctness-no-call-through-current-capability", func(test *testing.T) {
		test.Parallel()
		source := "// Dependencies - Nexus\nimport { type Clock, currentClock } from '@nexus/source/time/Clock';\n\n" +
			"export function later(work: () => void, wall: typeof Clock): number {\n" +
			"    currentClock().schedule(work, 10);\n    return wall.nowInMilliseconds();\n}\n"
		fixed := importedClockCurrentClock +
			"export function later(work: () => void, wall: typeof Clock): number {\n" +
			"    Clock.schedule(work, 10);\n    return wall.nowInMilliseconds();\n}\n"
		files := currentCapabilityFiles(currentCapabilitySubject, source, nil)
		expectTypeOnlyImportMadeValue(
			test,
			CorrectnessNoCallThroughCurrentCapability,
			files,
			currentCapabilitySubject,
			"callThrough",
			fixed,
		)
	})
}

// capabilityModuleFormatTsconfig is the standard-streams fixture's project with JavaScript in it, so a `.cjs`, `.js`
// or `.mjs` file is in the program and judged.
var capabilityModuleFormatTsconfig = strings.NewReplacer(
	`"strict": true,`, `"strict": true,
		"allowJs": true,`,
	`"include": ["**/*.ts"]`, `"include": ["**/*.ts", "**/*.cts", "**/*.mts", "**/*.js", "**/*.cjs", "**/*.mjs"]`,
).Replace(standardStreamsTsconfig)

// capabilityModuleFormatCase is one console call in a file of a module format: at subject, with a package.json of
// packageType at the root where it is set, and whether its fix is declined for want of a place for the import.
type capabilityModuleFormatCase struct {
	name        string
	subject     string
	packageType string
	declined    bool
}

// capabilityModuleFormatCases are a `.cjs` and a `.cts` file, CommonJS by their extension, each declined, beside the
// files that keep the fix: an ES module by its extension or its package, a file with no package type, and a `.js` and
// a `.ts` file whose package says CommonJS, which the fix can't tell apart by the file's name and so keeps for now.
func capabilityModuleFormatCases() []capabilityModuleFormatCase {
	return []capabilityModuleFormatCase{
		{"a .ts file", "source/orders/Orders.ts", "", false},
		{"a .js file", "source/orders/Orders.js", "", false},
		{"a .mts file", "source/orders/Orders.mts", "", false},
		{"a .mjs file", "source/orders/Orders.mjs", "", false},
		{"a .js file its package makes an ES module", "source/orders/Orders.js", "module", false},
		{"a .js file its package makes CommonJS, kept for now", "source/orders/Orders.js", "commonjs", false},
		{"a .ts file its package makes CommonJS, kept for now", "source/orders/Orders.ts", "commonjs", false},
		{"a .cjs file", "source/startup/CachingTranspiler.cjs", "", true},
		{"a .cjs file its package makes an ES module", "source/startup/CachingTranspiler.cjs", "module", true},
		{"a .cts file", "source/startup/RegisterRuntime.cts", "", true},
	}
}

// TestCapabilityFixDeclinesTheImportInACommonJsFile: a capability fix that writes an import is declined in a file
// CommonJS by its extension, `.cjs` or `.cts`, under the note, since a `.cjs` file with an ES `import` in it fails to
// load, and the finding stays. Every other file keeps the fix, which lands with its import: the positive baselines,
// an ES module and a file whose package alone says CommonJS among them.
func TestCapabilityFixDeclinesTheImportInACommonJsFile(test *testing.T) {
	test.Parallel()
	for _, formatCase := range capabilityModuleFormatCases() {
		test.Run(formatCase.name, func(test *testing.T) {
			test.Parallel()
			body := "console.error(envelope);"
			typed := strings.HasSuffix(formatCase.subject, "ts")
			parameters := "envelope"
			if typed {
				parameters = "envelope: string"
			}
			source := "export function announce(" + parameters + ") {\n    " + body + "\n}\n"
			files := standardStreamsFiles(formatCase.subject, source)
			files["tsconfig.json"] = capabilityModuleFormatTsconfig
			if formatCase.packageType != "" {
				files["package.json"] = `{ "name": "orders", "type": "` + formatCase.packageType + `" }`
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, formatCase.subject)
			rule_testing.ExpectFindings(test, result, "log")
			note := result.Notes["no fix: a CommonJS file by its extension"]
			if formatCase.declined {
				if len(result.Diagnostics[0].Fixes) != 0 {
					test.Errorf("the finding carries a fix: %+v", result.Diagnostics[0].Fixes)
				}
				if note != 1 {
					test.Errorf("want the note on the finding, got notes %v", result.Notes)
				}
				return
			}
			if note != 0 {
				test.Errorf("want no note where the fix is offered, got notes %v", result.Notes)
			}
			rule_testing.ExpectFixedSource(
				test,
				result,
				standardStreamsLogImport+strings.Replace(source, "console.error(", "Log.error(", 1),
			)
		})
	}
}

// TestCapabilityFixDeclinesTheImportInACommonJsFileForEveryCapability: the decline is the shared fix's, so another
// capability's fix is declined the same way: nexus/correctness-require-environment-variable's read in a `.cts` file,
// beside the same read in a `.ts` file, fixed, as the baseline.
func TestCapabilityFixDeclinesTheImportInACommonJsFileForEveryCapability(test *testing.T) {
	test.Parallel()
	source := "export function home(): string | undefined {\n    return process.env.HOME;\n}\n"
	baseline := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireEnvironmentVariable,
		environmentVariableFiles(environmentVariableSubject, source),
		environmentVariableSubject,
	)
	rule_testing.ExpectFindings(test, baseline, "environmentVariable")
	rule_testing.ExpectFixedSource(test, baseline, environmentVariableImport+
		"export function home(): string | undefined {\n    return EnvironmentVariables.get('HOME');\n}\n")

	subject := "source/startup/RegisterRuntime.cts"
	files := environmentVariableFiles(subject, source)
	files["tsconfig.json"] = strings.Replace(environmentVariableTsconfig, `"**/*.ts"`, `"**/*.ts", "**/*.cts"`, 1)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireEnvironmentVariable, files, subject)
	rule_testing.ExpectFindings(test, result, "environmentVariable")
	if len(result.Diagnostics[0].Fixes) != 0 {
		test.Errorf("the finding carries a fix: %+v", result.Diagnostics[0].Fixes)
	}
	if result.Notes["no fix: a CommonJS file by its extension"] != 1 {
		test.Errorf("want the note on the finding, got notes %v", result.Notes)
	}
}

// expectEnvironmentFolderReadFromTheRoot holds a capability rule to reading nexus's environment folder from the
// project root (#cqzwpnc): source reaching the world reports in the product's file at subject, under a root planted
// in a folder named like the environment folder as under a plain one, and stays silent in the environment folder
// inside the root, wherever the root sits. files builds the rule's fixture program around a file.
func expectEnvironmentFolderReadFromTheRoot[Options any](
	test *testing.T,
	capabilityRule rule.Rule[Options],
	files func(subject string, source string) map[string]string,
	subject string,
	source string,
) {
	test.Helper()
	planted := []string{"work/libraries/nexus/source/environment/project"}
	environmentFile := "libraries/nexus/source/environment/BuildEnvironment.ts"
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, capabilityRule, planted, files(subject, source),
		subject, rule.Given[Options]{}, true)
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, capabilityRule, planted,
		files(environmentFile, source), environmentFile, rule.Given[Options]{}, false)
}

// TestEveryCapabilityRuleReadsTheEnvironmentFolderFromTheRoot: each rule that leaves nexus's environment folder alone
// (isAdapterOrEnvironmentFile) hands it the file's path from the project root, so a checkout under a folder named
// libraries/nexus/source/environment exempts none of the project's files.
func TestEveryCapabilityRuleReadsTheEnvironmentFolderFromTheRoot(test *testing.T) {
	test.Parallel()
	test.Run("nexus/correctness-require-clock", func(test *testing.T) {
		test.Parallel()
		expectEnvironmentFolderReadFromTheRoot(test, CorrectnessRequireClock,
			func(subject string, source string) map[string]string { return clockFiles(subject, source, nil) },
			clockSubject, "export function stamp(): number {\n    return Date.now();\n}\n")
	})
	test.Run("nexus/correctness-require-random", func(test *testing.T) {
		test.Parallel()
		expectEnvironmentFolderReadFromTheRoot(test, CorrectnessRequireRandom,
			func(subject string, source string) map[string]string { return randomFiles(subject, source, nil) },
			randomSubject, "export function jitter(): number {\n    return Math.random() * 100;\n}\n")
	})
	test.Run("nexus/correctness-require-standard-streams", func(test *testing.T) {
		test.Parallel()
		expectEnvironmentFolderReadFromTheRoot(test, CorrectnessRequireStandardStreams, standardStreamsFiles,
			standardStreamsSubject, standardStreamsFunction("", "console.log('ready');"))
	})
	test.Run("nexus/correctness-require-working-directory", func(test *testing.T) {
		test.Parallel()
		expectEnvironmentFolderReadFromTheRoot(test, CorrectnessRequireWorkingDirectory, workingDirectoryFiles,
			workingDirectorySubject, "export function root(): string {\n    return process.cwd();\n}\n")
	})
	test.Run("nexus/correctness-require-process-end", func(test *testing.T) {
		test.Parallel()
		expectEnvironmentFolderReadFromTheRoot(test, CorrectnessRequireProcessEnd, processEndFiles, processEndSubject,
			processEndFail)
	})
	test.Run("nexus/correctness-require-environment-variable", func(test *testing.T) {
		test.Parallel()
		expectEnvironmentFolderReadFromTheRoot(test, CorrectnessRequireEnvironmentVariable,
			environmentVariableFiles, environmentVariableSubject,
			"export function home(): string | undefined {\n    return process.env.HOME;\n}\n")
	})
}
