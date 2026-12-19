//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// assertWroteOnlyNamed checks the control and the boundary together.
func assertWroteOnlyNamed(test *testing.T, root string, before map[string]string, written string, output string) {
	test.Helper()
	if after := readForTest(
		test,
		filepath.Join(root, written),
	); after == before[written] || strings.Contains(after, "debugger") {
		test.Fatalf("the control failed: %s was named and still carries its violation, so the fixer never ran:\n%s\n%s",
			written, after, output)
	}
	for name, contents := range before {
		if name == written {
			continue
		}
		if after := readForTest(test, filepath.Join(root, name)); after != contents {
			test.Errorf(
				"%s was not named and was rewritten:\nbefore:\n%s\nafter:\n%s\noutput:\n%s",
				name,
				contents,
				after,
				output,
			)
		}
	}
}

func TestAFixRunWritesOnlyWhatWasNamed(test *testing.T) {
	test.Parallel()

	// Within the closure limit: the consumer is checked because it imports the named file, and it
	// is not written because nobody named it.
	test.Run("a dependent is checked and not written", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		fixScopeProject(test, root, nil)
		before := map[string]string{
			"Producer.ts": readForTest(test, filepath.Join(root, "Producer.ts")),
			"Consumer.ts": readForTest(test, filepath.Join(root, "Consumer.ts")),
			"Sibling.ts":  readForTest(test, filepath.Join(root, "Sibling.ts")),
		}

		output, code := runCohereInProcess(test, root, "--fix", "Producer.ts")
		if code != 0 {
			test.Fatalf("exit %d:\n%s", code, output)
		}
		assertWroteOnlyNamed(test, root, before, "Producer.ts", output)
		// The withheld repair is named rather than dropped, so a reader knows a fixable finding sits
		// outside what they asked about.
		if !strings.Contains(output, "Consumer.ts") || !strings.Contains(output, "not rewritten") {
			test.Errorf("the withheld repair was not reported:\n%s", output)
		}
	})

	// Past the closure limit the whole tree is checked, which used to make the whole tree writable.
	test.Run("the whole-tree fallback checks everything and writes only the named file", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		consumers := map[string]string{}
		for index := 0; index <= program.DependentClosureLimit; index++ {
			consumers[filepath.Join("consumers", "Consumer"+itoaForTest(index)+".ts")] =
				"import { value } from '../Producer';\nexport const used" + itoaForTest(index) + " = value();\n"
		}
		fixScopeProject(test, root, consumers)
		before := map[string]string{
			"Producer.ts": readForTest(test, filepath.Join(root, "Producer.ts")),
			"Consumer.ts": readForTest(test, filepath.Join(root, "Consumer.ts")),
			"Sibling.ts":  readForTest(test, filepath.Join(root, "Sibling.ts")),
		}

		output, code := runCohereInProcess(test, root, "--fix", "Producer.ts")
		if code != 0 {
			test.Fatalf("exit %d:\n%s", code, output)
		}
		// The premise: this run really did take the fallback. Without it the case would pass on a
		// closure that stayed inside the limit and prove nothing about the fallback.
		if !strings.Contains(output, "so the whole tree is checked") {
			test.Fatalf("the fixture did not reach the whole-tree fallback:\n%s", output)
		}
		assertWroteOnlyNamed(test, root, before, "Producer.ts", output)
	})

	// The control on the boundary: with nothing named, the whole project is the caller's, and every
	// file with a repair is written as it always was.
	test.Run("with nothing named, every repair lands", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		fixScopeProject(test, root, nil)

		output, code := runCohereInProcess(test, root, "--fix")
		if code != 0 {
			test.Fatalf("exit %d:\n%s", code, output)
		}
		for _, name := range []string{"Producer.ts", "Consumer.ts", "Sibling.ts"} {
			if strings.Contains(readForTest(test, filepath.Join(root, name)), "debugger") {
				test.Errorf("%s kept its violation on a run that named nothing:\n%s", name, output)
			}
		}
	})
}

// A whole-tree fix run writes into a repository of its own below the root, as it writes the project's own files
// (Kirk's ruling, #s1jv8bs), unless the root's ignorePatterns name it. Before the ruling it wrote none, and every
// library needed a run of its own (#sqc145r).
//
// Each case carries the project's own violations beside the nested one, so the project's files being fixed is
// the control that proves the fixer ran. Both shapes a nested repository takes are covered: a clone, whose `.git`
// is a directory, and a submodule, whose `.git` is a gitlink file. The ignored case is the boundary: the same
// nested file, its repository named in the root's ignorePatterns, stays byte-identical.
func TestAFixRunWritesIntoANestedRepositoryTheRootDoesNotIgnore(test *testing.T) {
	test.Parallel()
	nestedViolation := "export function inside(): number {\n    debugger;\n    return 4;\n}\n"

	shapes := []struct {
		name  string
		plant func(test *testing.T, nested string)
	}{
		{"a clone", plantClone},
		{"a submodule's gitlink", func(test *testing.T, nested string) {
			writeTree(test, nested, map[string]string{".git": "gitdir: ../.git/modules/nested\n"})
		}},
	}
	for _, shape := range shapes {
		for _, ignored := range []bool{false, true} {
			caseName := shape.name + ": a whole-tree run fixes it"
			settings := `{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`
			if ignored {
				caseName = shape.name + ": ignored by the root, a whole-tree run leaves it alone"
				settings = `{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"},` +
					`"ignorePatterns":[{"pattern":"nested/**","reason":"Somebody else's code.","kind":"ThirdParty"}]}`
			}
			test.Run(caseName, func(test *testing.T) {
				test.Parallel()
				root := test.TempDir()
				fixScopeProject(test, root, map[string]string{
					"nested/Inside.ts": nestedViolation,
					"Cohere.ts":        settings_fixture.CohereTypeScript(settings),
				})
				shape.plant(test, filepath.Join(root, "nested"))

				output, code := runCohereInProcess(test, root, "--fix")
				if code != 0 {
					test.Fatalf("exit %d:\n%s", code, output)
				}
				for _, name := range []string{"Producer.ts", "Consumer.ts", "Sibling.ts"} {
					if strings.Contains(readForTest(test, filepath.Join(root, name)), "debugger") {
						test.Fatalf(
							"the control failed: the project's own %s kept its violation, so the fixer never ran:\n%s",
							name,
							output,
						)
					}
				}
				after := readForTest(test, filepath.Join(root, "nested", "Inside.ts"))
				if ignored && after != nestedViolation {
					test.Errorf("a nested repository the root ignores was rewritten:\n%s\noutput:\n%s", after, output)
				}
				if !ignored && strings.Contains(after, "debugger") {
					test.Errorf("a nested repository's fix was not written:\n%s\noutput:\n%s", after, output)
				}
				if strings.Contains(output, "not applied: in") {
					test.Errorf("a fix was reported as withheld:\n%s", output)
				}
			})
		}
	}

	test.Run("naming a path inside it writes it", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		fixScopeProject(test, root, map[string]string{"nested/Inside.ts": nestedViolation})
		plantClone(test, filepath.Join(root, "nested"))

		output, code := runCohereInProcess(test, root, "--fix", "nested/Inside.ts")
		if code != 0 {
			test.Fatalf("exit %d:\n%s", code, output)
		}
		if strings.Contains(readForTest(test, filepath.Join(root, "nested", "Inside.ts")), "debugger") {
			test.Errorf("a named file inside a nested repository was not written:\n%s", output)
		}
		if strings.Contains(output, "not applied: in") {
			test.Errorf("a named file was reported as withheld:\n%s", output)
		}
	})
}

// A format candidate the walk never linted is formatted and never fixed (#xn1k1gz). angular/angular keeps a
// 2.8 MB esbuild bundle beside a tsconfig that does not include it, so no rule runs over it and no finding is
// reported for it. The format pass printed it, and every later fix pass re-linted the printed text with every
// rule and applied what they proposed: a vendored file rewritten by repairs nobody was told about, and 26
// minutes of re-linting on one core.
//
// The project's own files losing their violation is the control that proves the fixer ran; the bundle being
// reformatted proves the format pass reached it; its `debugger` surviving is the boundary.
func TestAFileTheWalkNeverLintedIsFormattedAndNeverFixed(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	fixScopeProject(test, root, map[string]string{"bundle.js": "var first=1\nfunction run(){debugger;return first}\n"})

	output, code := runCohereInProcess(test, root, "--fix")
	if code != 0 {
		test.Fatalf("exit %d:\n%s", code, output)
	}
	for _, name := range []string{"Producer.ts", "Consumer.ts", "Sibling.ts"} {
		if strings.Contains(readForTest(test, filepath.Join(root, name)), "debugger") {
			test.Fatalf(
				"the control failed: the project's own %s kept its violation, so the fixer never ran:\n%s",
				name,
				output,
			)
		}
	}
	bundle := readForTest(test, filepath.Join(root, "bundle.js"))
	if !strings.Contains(bundle, "var first = 1;") {
		test.Fatalf(
			"the bundle was not formatted, so the format pass never reached it and the boundary is untested:\n%s\noutput:\n%s",
			bundle,
			output,
		)
	}
	if !strings.Contains(bundle, "debugger") {
		test.Errorf("a file no rule was run over had a rule's fix applied to it:\n%s\noutput:\n%s", bundle, output)
	}
}
