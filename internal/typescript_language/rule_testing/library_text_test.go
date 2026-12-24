package rule_testing

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/testing/library_names"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// libraryTsconfig is a project that maps Nexus and lints its own source alone, so a Nexus file is in the program only
// when a source file imports it.
const libraryTsconfig = `{
	"compilerOptions": {
		"strict": true, "target": "ES2022", "lib": ["ES2022"], "module": "ESNext", "moduleResolution": "bundler",
		"types": [], "noEmit": true, "paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["source/**/*.ts"]
}`

const (
	librarySubject = "source/Case.ts"
	libraryDelay   = "@nexus/source/coordination/Delay"
)

// librarySays is a rule that reports a file's first statement with what say makes of its context.
func librarySays(say func(ruleContext rule.Context) rule.Diagnostic) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:         "probe/names-a-library",
		ProgramReads: rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindVariableStatement: func(node *ast.Node) {
				diagnostic := say(ruleContext)
				diagnostic.Message.Id = "probe"
				diagnostic.Range = node.Loc
				ruleContext.Report(diagnostic)
			}}
		},
	}
}

// A finding that names a module of Nexus or Structure is complained of where the project can't import it, wherever it
// names it, and not where the project can, a module nothing imports yet among them. Each row is run as the harness
// runs every fixture, and the last run's findings are what the harness then asks about.
func TestAFindingThatNamesALibraryOutOfReachIsComplainedOf(test *testing.T) {
	test.Parallel()
	const plain = "export const value = 1;\n"
	always := func(rule.Context) rule.Diagnostic {
		return rule.Diagnostic{Message: rule.Message{Description: "Use `delay` from '" + libraryDelay + "'."}}
	}
	asks := func(ruleContext rule.Context) rule.Diagnostic {
		if mapped_module.CanImport(ruleContext.Program, libraryDelay) {
			return always(ruleContext)
		}
		return rule.Diagnostic{Message: rule.Message{Description: "Say how long the wait is."}}
	}
	inSuggestion := func(rule.Context) rule.Diagnostic {
		return rule.Diagnostic{
			Message: rule.Message{Description: "A plain message."},
			Suggestions: []rule.Suggestion{{
				Message: rule.Message{Description: "See " + libraryDelay + "."},
				Fixes:   []rule.Fix{{Text: "// said\n"}},
			}},
		}
	}
	inFix := func(rule.Context) rule.Diagnostic {
		return rule.Diagnostic{
			Message: rule.Message{Description: "A plain message."},
			Fixes:   []rule.Fix{{Text: "import '@structure/source/Thing';"}},
		}
	}
	mapped := func(more map[string]string) map[string]string {
		files := map[string]string{"tsconfig.json": libraryTsconfig, librarySubject: plain}
		for name, text := range more {
			files[name] = text
		}
		return files
	}
	delayFile := map[string]string{"libraries/nexus/source/coordination/Delay.ts": "export const delay = 1;\n"}
	for name, row := range map[string]struct {
		say   func(ruleContext rule.Context) rule.Diagnostic
		files map[string]string
		// named is each module complained of.
		named []string
	}{
		"in a message, with no library": {say: always, files: map[string]string{librarySubject: plain},
			named: []string{libraryDelay}},
		"in a suggestion": {say: inSuggestion, files: map[string]string{librarySubject: plain},
			named: []string{libraryDelay}},
		"in a fix, of Structure": {say: inFix, files: map[string]string{librarySubject: plain},
			named: []string{"@structure/source/Thing"}},
		"by a project whose Nexus lacks it":    {say: always, files: mapped(nil), named: []string{libraryDelay}},
		"by a project that has it, unimported": {say: always, files: mapped(delayFile)},
		"by the file itself": {say: always,
			files: map[string]string{librarySubject: "import '" + libraryDelay + "';\n" + plain}},
		"by a rule that asks first, with no library": {say: asks, files: map[string]string{librarySubject: plain}},
		"by a rule that asks first, with the module": {say: asks, files: mapped(delayFile)},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			subject := librarySays(row.say)
			run := runTypedFilesOnce(test, func(string) (rule.Bound, *capturedRun) {
				return rule.Bind(subject, rule.Given[rule.NoOptions]{}), nil
			}, row.files, librarySubject, nil, fixtureForm{}, nil)
			if len(run.result.Diagnostics) != 1 {
				test.Fatalf("the probe reported %d findings, want one", len(run.result.Diagnostics))
			}
			complaints := librariesOutOfReach(run)
			if len(complaints) != len(row.named) {
				test.Fatalf("complained %q, want one of each of %q", complaints, row.named)
			}
			got := library_names.Named(run.result.Diagnostics[0])
			if len(row.named) > 0 && !slices.Equal(got, row.named) {
				test.Errorf("the finding names %q, want %q", got, row.named)
			}
		})
	}
}

// A fixture that has the library is asked again without it, by its files or by its setup hook. So a rule that names the
// library and never asks is complained of there, once, and one that asks first is not.
func TestAProjectWithALibraryIsAskedAgainWithout(test *testing.T) {
	test.Parallel()
	byTheFiles := map[string]string{"tsconfig.json": libraryTsconfig, librarySubject: "export const value = 1;\n",
		"libraries/nexus/source/coordination/Delay.ts": "export const delay = 1;\n"}
	byTheHook := maps.Clone(byTheFiles)
	delete(byTheHook, "tsconfig.json")
	writeTsconfig := func(directory string) {
		if writeError := os.WriteFile(filepath.Join(directory, "tsconfig.json"), []byte(libraryTsconfig),
			0o644); writeError != nil {
			test.Error(writeError)
		}
	}
	for name, row := range map[string]struct {
		asks  bool
		files map[string]string
		setup func(directory string)
		want  int
	}{
		"a rule that never asks, by the files": {files: byTheFiles, want: 1},
		"a rule that never asks, by the hook":  {files: byTheHook, setup: writeTsconfig, want: 1},
		"a rule that asks, by the files":       {asks: true, files: byTheFiles},
		"a rule that asks, by the hook":        {asks: true, files: byTheHook, setup: writeTsconfig},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			subject := librarySays(func(ruleContext rule.Context) rule.Diagnostic {
				if row.asks && !mapped_module.CanImport(ruleContext.Program, libraryDelay) {
					return rule.Diagnostic{Message: rule.Message{Description: "plain"}}
				}
				return rule.Diagnostic{Message: rule.Message{Description: libraryDelay}}
			})
			run := func(files map[string]string, setup func(directory string)) fixtureRun {
				return runTypedFilesOnce(test, func(string) (rule.Bound, *capturedRun) {
					return rule.Bind(subject, rule.Given[rule.NoOptions]{}), nil
				}, files, librarySubject, setup, fixtureForm{}, nil)
			}
			written := run(row.files, row.setup)
			if first := librariesOutOfReach(written); len(first) != 0 {
				test.Fatalf("with the library: %q, want no complaint", first)
			}
			if got := libraryComplaints(test, written, row.files, row.setup, run); len(got) != row.want {
				test.Errorf("complained %q, want %d", got, row.want)
			}
		})
	}
}
