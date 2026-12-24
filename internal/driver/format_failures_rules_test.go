//go:build cohere_rules

package driver

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// plantedPanicText is a file the planted printer panics on.
const plantedPanicText = "cohere-test: panic here\n"

// A formatter that breaks on a file is cohere's bug, and a full run that meets one names the file, fails, and says the
// same when it's replayed (#rekp998). The run used to say nothing and end green, so a file cohere could never format
// read as a formatted one.
//
// The printer that breaks is planted (planted_panic_rule.go), for a file type only the test's binary formats.
func TestAFormatterThatFailsOnAFileFailsTheRunAndIsNamed(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	const failed = "cohere's formatter failed on this file (planted: slice bounds out of range [8:7]). " +
		"This is a bug in cohere, not in your code"

	for _, fixture := range []struct {
		name string
		body string
		// arguments are the run's beside its view.
		arguments []string
	}{
		{name: "a run that writes"},
		{name: "one that writes nothing", arguments: []string{"--no-fix"}},
		{name: "one without caches", arguments: []string{"--no-cache"}},
		{name: "one a type error stops before lint", body: "export const wrong: number = 'text';\n",
			arguments: []string{"--no-fix"}},
	} {
		for _, view := range []string{"", "--verbose", "--json"} {
			test.Run(strings.TrimSpace(fixture.name+" "+view), func(test *testing.T) {
				test.Parallel()
				root := plantedFormatProject(test, map[string]string{
					"broken.planted": plantedPanicText,
					"whole.planted":  "nothing planted\n",
					"Source.ts":      "export const value = 1;\n" + fixture.body,
				})
				arguments := fixture.arguments
				if view != "" {
					arguments = append(arguments[:len(arguments):len(arguments)], view)
				}
				// The second run is the first one's replay wherever the run cache records it, and says the same.
				for _, pass := range []string{"first", "second"} {
					output, code := runPlanted(test, binary, root, arguments...)
					if code != 1 {
						test.Fatalf("the %s run exited %d, want 1:\n%s", pass, code, output)
					}
					broken := filepath.Join(root, "broken.planted")
					if view == "--json" {
						requireOneCrashInJson(test, output, formatterRuleName, broken)
						continue
					}
					if said := strings.Count(output, "  crashed: "+broken+": "+failed); said != 1 {
						test.Errorf("the %s run names the file %d times, want once:\n%s", pass, said, output)
					}
					if strings.Contains(output, "whole.planted:") {
						test.Errorf("the %s run names a file that formatted:\n%s", pass, output)
					}
					lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
					footer := lines[len(lines)-1]
					if !strings.HasPrefix(footer, "✗ ☠️ ") ||
						!strings.Contains(footer, "⚠ 1 file the formatter failed on") {
						test.Errorf("the %s run's footer is %q, want it to fail and count the file", pass, footer)
					}
				}
			})
		}
	}
}

// A file that doesn't parse is the project's to fix, and the formatter is the only reader of most kinds, so a full run
// names each at the line where its parser stopped, once, and fails (#5cpafvg). A run used to end green over all of
// these but the last, which the types phase reports.
func TestAFileThatDoesNotParseFailsTheRunOnce(test *testing.T) {
	test.Parallel()
	const unparsed = " - the formatter could not check this file: it doesn't parse: "
	for _, fixture := range []struct {
		name string
		text string
		// said is the place and the opening words of the one finding the file gets.
		said string
	}{
		{name: "broken.json", text: "{\n    \"a\": 1,\n    \"b\" 2\n}\n", said: ":3:9" + unparsed},
		{name: "broken.css", text: ".whole {\n    color: red;\n}\n\n.broken {\n", said: ":5:1" + unparsed},
		{name: "broken.yaml", text: "a: 1\nb: [1, 2\nc: 3\n", said: ":3:1" + unparsed},
		{name: "broken.graphql", text: "type Broken {\n    field:\n}\n", said: ":3:1" + unparsed},
		// Outside the program, so the types phase never reads it.
		{name: "Outside.ts", text: "export const value = ;\n", said: ":1:22" + unparsed},
		// In the program, so the types phase reports it, and the formatter's refusal of the same file isn't said again.
		{name: "Source.ts", text: "export const value = ;\n", said: ":1:22 - error TS1109: "},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			root := plantedFormatProject(test, map[string]string{fixture.name: fixture.text})
			// The project's other files are formatted first, so nothing but the broken one is left to say.
			runCohereInProcess(test, root, "--format-only")
			broken := filepath.Join(root, fixture.name)
			// The second bare run replays the first.
			for _, arguments := range [][]string{{}, {}, {"--no-fix"}, {"--no-cache"}} {
				output, code := runCohereInProcess(test, root, arguments...)
				if said := strings.Count(output, broken+":"); code != 1 || said != 1 ||
					!strings.Contains(output, broken+fixture.said) {
					test.Errorf("%v exited %d and names the file %d times, want 1 and once at %q:\n%s",
						arguments, code, said, fixture.said, output)
				}
				if strings.Contains(output, "This is a bug in cohere") {
					test.Errorf("%v calls a broken file cohere's bug:\n%s", arguments, output)
				}
			}
			output, code := runCohereInProcess(test, root, "--json")
			if code != 1 || strings.Count(output, `"kind":"finding"`) != 1 ||
				!strings.Contains(output, `"verdict":"fail"`) {
				test.Errorf("--json exited %d, want 1, one finding and a failing verdict:\n%s", code, output)
			}
		})
	}
}

// Front matter that isn't YAML refuses nothing: the printer keeps it as written and formats the rest, as Prettier does.
// People write such front matter every day, in the shapes below, and a rule, a line of prose and a rule read as front
// matter though they are none, so a run that failed on these would be wrong of the last and unkind of the others.
func TestFrontMatterThatIsNotYamlIsKeptAndItsFileFormatted(test *testing.T) {
	test.Parallel()
	for name, frontMatter := range map[string]string{
		"fix.md": "---\ndescription: Fix an issue\nargument-hint: [issue-number] [priority]\n---\n",
		"reviewer.md": "---\nname: reviewer\n" +
			"description: Use this to review. Examples: <example>Context: a new file.</example>\n---\n",
		"colon.md":  "---\ntitle: Part 2: The Return\n---\n",
		"rule.md":   "---\nNote: the word \"quoted\": read it twice.\n---\n",
		"theme.css": "---\ntitle: Part 2: The Return\n---\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			unformatted, formatted := "\nText.\n\n\n\nMore.\n", "\nText.\n\nMore.\n"
			if filepath.Ext(name) == ".css" {
				unformatted, formatted = ".a {color:red}\n", ".a {\n    color: red;\n}\n"
			}
			root := plantedFormatProject(test, map[string]string{name: frontMatter + unformatted})
			for _, arguments := range [][]string{{}, {}, {"--no-fix", "--no-cache"}} {
				if output, code := runCohereInProcess(test, root, arguments...); code != 0 {
					test.Fatalf("%v exited %d, want 0:\n%s", arguments, code, output)
				}
			}
			written := readForTest(test, filepath.Join(root, name))
			if !strings.HasPrefix(written, frontMatter) || !strings.HasSuffix(written, formatted) {
				test.Errorf("the file was written as %q, want its front matter kept and its body %q",
					written, formatted)
			}
		})
	}
}

// A run asked not to format says formatting went unchecked, and nothing of files only the formatter reads.
func TestARunWithoutFormattingSaysNothingOfUnparsedFiles(test *testing.T) {
	test.Parallel()
	root := plantedFormatProject(test, map[string]string{"broken.css": ".broken {\n"})
	output, code := runCohereInProcess(test, root, "--no-format")
	if code != 0 || strings.Contains(output, "broken.css") {
		test.Errorf("the run exited %d, want 0 and nothing of the stylesheet:\n%s", code, output)
	}
}

// A folder whose format options are refused is the project's to fix, so each of its files is a finding that says so and
// never a crash of cohere's.
func TestAFileWhoseFormatOptionsAreRefusedIsAFinding(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	root := plantedFormatProject(test, map[string]string{
		"below/.prettierrc":   "{}\n",
		"below/whole.planted": "nothing planted\n",
	})
	output, code := runPlanted(test, binary, root)
	if code != 1 || strings.Contains(output, "crashed") {
		test.Errorf("the run exited %d, want 1 and no crash:\n%s", code, output)
	}
	if !strings.Contains(output, "below/whole.planted") || !strings.Contains(output, ".prettierrc") {
		test.Errorf("the run doesn't name the file and what refused its options:\n%s", output)
	}
}

// plantedFormatProject is a project of files, clean but for what they plant.
func plantedFormatProject(test *testing.T, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	tree := map[string]string{
		"tsconfig.json": strings.Replace(fixScopeTsconfig, `"**/*.ts"`, `"Source.ts"`, 1),
		"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`),
		"Source.ts":     "export const value = 1;\n",
	}
	for name, text := range files {
		tree[name] = text
	}
	writeTree(test, root, tree)
	return root
}

// runPlanted is binary's output and exit in root.
func runPlanted(test *testing.T, binary string, root string, arguments ...string) (string, int) {
	test.Helper()
	command := exec.Command(binary, arguments...)
	command.Dir = root
	output, runError := command.CombinedOutput()
	var exitError *exec.ExitError
	if runError != nil && !errors.As(runError, &exitError) {
		test.Fatalf("running cohere: %v\n%s", runError, output)
	}
	if exitError == nil {
		return string(output), 0
	}
	return string(output), childExitCode(test, exitError)
}
