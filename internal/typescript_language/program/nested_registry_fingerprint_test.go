package program_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// Two nested repositories that write the same relative option each get the program fingerprint of what the option
// means in their own folder, so an edit there runs the rule again where it should and replays nowhere stale
// (#54xcjd8). Each repository's settings decode through its own registry, which resolves the option against its own
// folder, and the walk's memo once keyed a fingerprint on the option's bytes alone, so the second repository took the
// first's fingerprint and replayed a clean verdict over its own marker's edit. Found by #1441's reviewer. The root
// repository has the option too, in a folder of its own, so the run's own registry is told from a nested one's.
func TestTwoRepositoriesWithTheSameRelativeOptionKeepTheirOwnFingerprints(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"esnext","moduleResolution":"bundler",` +
			`"strict":true,"noEmit":true},"include":["**/*.ts"]}`,
		"root/marker.ts": "export {}; // root\n",
		"c.ts":           "export const c = 3;\n",
		"one/marker.ts":  "export {}; // one\n",
		"two/marker.ts":  "export {}; // two\n",
		"one/a.ts":       "export const a = 1;\n",
		"two/b.ts":       "export const b = 2;\n",
	})
	// The rule reads the file its option names, as a path under the folder the option resolved against.
	subject := rule.Rule[string]{
		Name:         "test-nested",
		ProgramReads: rule.ReadsOtherFiles,
		ProgramFingerprint: func(view rule.Program, options rule.Given[string]) [sha256.Size]byte {
			return sha256.Sum256([]byte(nestedMarker(view, options)))
		},
		Run: func(ruleContext rule.Context, options rule.Given[string]) rule.Listeners {
			said := nestedMarker(ruleContext.Program, options)
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				ruleContext.ReportNode(node, rule.Message{Id: "marker", Description: said})
			}}
		},
	}
	registryIn := func(folder string) settings.OptionsRegistry {
		return settings.OptionsRegistry{"test-nested": {Decode: func(raw json.RawMessage) (rule.Bound, error) {
			var name string
			if decodeError := json.Unmarshal(raw, &name); decodeError != nil {
				return rule.Bound{}, decodeError
			}
			return rule.Bind(subject, rule.Configured(folder+"/"+name)), nil
		}}}
	}
	configurationAt := func(directory string) *settings.Configuration {
		return &settings.Configuration{Root: directory, Rules: map[string]settings.RuleSetting{
			"test-nested": {
				Severity: settings.SeverityError,
				Options:  []json.RawMessage{json.RawMessage(`"marker.ts"`)},
			},
		}}
	}
	one, two := filepath.Join(root, "one"), filepath.Join(root, "two")
	configuration := configurationAt(root)
	configuration.AttachNested([]settings.NestedRepository{
		{Directory: one, SettingsFile: filepath.Join(one, "Cohere.ts"), Configuration: configurationAt(one)},
		{Directory: two, SettingsFile: filepath.Join(two, "Cohere.ts"), Configuration: configurationAt(two)},
	})
	var recorded *program.LintCache
	walk := func(cached bool) program.Result {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
			CurrentDirectory:      root,
			Checkers:              1,
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		graph.LintConfiguration, graph.RuleOptions = configuration, registryIn("root")
		graph.NestedRuleOptions = map[string]settings.OptionsRegistry{
			filepath.Join(one, "Cohere.ts"): registryIn("one"),
			filepath.Join(two, "Cohere.ts"): registryIn("two"),
		}
		var reuse *program.FindingsReuse
		if cached {
			reuse = program.NewFindingsReuse(program.HashRuleSet([]string{"nested"}), recorded, program.PathAnchor{})
			graph.FindingsReuse = reuse
		}
		result, walkError := graph.Walk(
			context.Background(),
			graph.ProjectFiles(),
			[]rule.Entry{rule_testing.EntryOf(test, subject)},
		)
		if walkError != nil {
			test.Fatal(walkError)
		}
		if cached {
			recorded = roundTripLintCache(test, reuse.Recorded())
		}
		return result
	}

	walk(true)
	for _, name := range []string{"root", "one", "two"} {
		edited := "export {}; // " + name + " changed\n"
		if writeError := os.WriteFile(
			filepath.Join(root, name, "marker.ts"),
			[]byte(edited),
			0o644,
		); writeError != nil {
			test.Fatal(writeError)
		}
		warm, cold := walk(true), walk(false)
		if !reflect.DeepEqual(diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics)) {
			test.Errorf(
				"after %s/marker.ts changed the replay differs from an uncached walk\n--- warm\n%v\n--- cold\n%v",
				name,
				diagnosticKeys(warm.Diagnostics),
				diagnosticKeys(cold.Diagnostics),
			)
		}
		if !strings.Contains(strings.Join(diagnosticKeys(cold.Diagnostics), "\n"), name+" changed") {
			test.Fatalf("the uncached walk does not report %s's changed marker, so the comparison proves nothing", name)
		}
	}
}

// nestedMarker is the text of the file at the path the option names, read through the program's file list.
func nestedMarker(view rule.Program, options rule.Given[string]) string {
	suffix, configured := options.Read()
	if !configured {
		return ""
	}
	for _, sourceFile := range view.SourceFiles() {
		if strings.HasSuffix(sourceFile.FileName().AsString(), "/"+suffix) {
			return sourceFile.Text()
		}
	}
	return ""
}
