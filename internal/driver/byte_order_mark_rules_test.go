//go:build cohere_rules && unix

// byteOrderMark and the UTF-16 helpers are finding_suggestions_json_rules_test.go's, which builds on Unix alone.

package driver

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	core_rules "github.com/system-inc/cohere/internal/typescript_language/rules/core"
)

// The compiler's reader drops a byte order mark, so a rule walks a file's text without it, while the fix phase reads
// the file's own bytes. Nearly every row here is a real run over a marked file, and most have a twin without the mark,
// which shows that what the row asks is asked of any file.

const (
	// typedMarkSource holds a finding only a rule with the type checker can make, so only the walk can propose its fix.
	typedMarkSource = "export function isReady(ready: boolean) {\n    return ready === true;\n}\n"
	typedMarkFixed  = "export function isReady(ready: boolean) {\n    return ready;\n}\n"
	plainMarkSource = "export const one = 1;\n"
	changedMidRun   = "changed during the run"
)

// markFixture is a project of files under source/, whose settings set unicode-bom to setting, a JSON value, beside the
// other rules the rows use.
func markFixture(test *testing.T, setting string, files map[string]string) string {
	test.Helper()
	root := realPathIn(test, test.TempDir(), ".")
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"esnext","moduleResolution":"bundler",` +
			`"strict":true,"noEmit":true,"types":[]},"include":["source"]}`,
		"package.json": `{"name":"fixture","private":true,"type":"module"}`,
		".gitignore":   ".cache/\nnode_modules/\n",
		"Cohere.ts":    markSettings(setting),
	})
	for name, contents := range files {
		writeTree(test, root, map[string]string{"source/" + name: contents})
	}
	return root
}

// markSettings is the fixture's settings with unicode-bom set to setting.
func markSettings(setting string) string {
	return settings_fixture.CohereTypeScript(`{"rules":{"unicode-bom":` + setting + `,"prefer-const":"error",` +
		`"eqeqeq":"error","no-extra-boolean-cast":"error",` +
		`"@typescript-eslint/no-unnecessary-boolean-literal-compare":"error"}}`)
}

// requireSources fails for each file under root's source/ that doesn't hold what want says.
func requireSources(test *testing.T, root string, output string, want map[string]string) {
	test.Helper()
	for name, contents := range want {
		if held := readForTest(test, filepath.Join(root, "source", name)); held != contents {
			test.Errorf("%s holds %q, want %q:\n%s", name, held, contents, output)
		}
	}
}

// requireSettled fails unless a run that writes nothing finds nothing left to say of root.
func requireSettled(test *testing.T, root string) {
	test.Helper()
	if output, exitCode := runCohereInProcess(test, root, "--no-fix", "--no-cache", "--no-format"); exitCode != 0 {
		test.Errorf("the run after the fix exited %d, want 0:\n%s", exitCode, output)
	}
}

func TestAFixTakesTheMarkOutAndPutsItIn(test *testing.T) {
	test.Parallel()
	both := byteOrderMark + byteOrderMark
	for _, testCase := range []struct {
		name, setting string
		files, want   map[string]string
	}{
		{
			name: "never, over a file whose only fault is the mark", setting: `"error"`,
			files: map[string]string{"Marked.ts": byteOrderMark + plainMarkSource, "Plain.ts": plainMarkSource},
			want:  map[string]string{"Marked.ts": plainMarkSource, "Plain.ts": plainMarkSource},
		},
		{
			name: "never, over a file with the mark twice", setting: `"error"`,
			files: map[string]string{"Marked.ts": both + plainMarkSource},
			want:  map[string]string{"Marked.ts": plainMarkSource},
		},
		{
			name: "never, beside a rule with types and one without", setting: `"error"`,
			files: map[string]string{
				"Marked.ts": byteOrderMark + "let four = 4;\nexport { four };\n" + typedMarkSource,
			},
			want: map[string]string{"Marked.ts": "const four = 4;\nexport { four };\n" + typedMarkFixed},
		},
		{
			name: "always, over files with and without it", setting: `["error","always"]`,
			files: map[string]string{
				"Marked.ts": byteOrderMark + plainMarkSource, "Plain.ts": plainMarkSource, "Empty.ts": "",
				"Typed.ts": typedMarkSource, "TypedMarked.ts": byteOrderMark + typedMarkSource,
			},
			want: map[string]string{
				"Marked.ts": byteOrderMark + plainMarkSource, "Plain.ts": byteOrderMark + plainMarkSource,
				"Empty.ts": byteOrderMark,
				"Typed.ts": byteOrderMark + typedMarkFixed, "TypedMarked.ts": byteOrderMark + typedMarkFixed,
			},
		},
		{
			name: "off, over a fix that needs types and one that doesn't", setting: `"off"`,
			files: map[string]string{
				"Typed.ts": typedMarkSource, "TypedMarked.ts": byteOrderMark + typedMarkSource,
				"Both.ts": byteOrderMark + "let four = 4;\nexport { four };\n" + typedMarkSource,
			},
			want: map[string]string{
				"Typed.ts": typedMarkFixed, "TypedMarked.ts": byteOrderMark + typedMarkFixed,
				"Both.ts": byteOrderMark + "const four = 4;\nexport { four };\n" + typedMarkFixed,
			},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := markFixture(test, testCase.setting, testCase.files)
			output, exitCode := runCohereInProcess(test, root, "--fix", "--no-format", "--no-cache")
			if exitCode != 0 {
				test.Errorf("the run exited %d, want 0:\n%s", exitCode, output)
			}
			requireSources(test, root, output, testCase.want)
			if strings.Contains(output, changedMidRun) {
				test.Errorf("nobody saved a file, and the run says one %s:\n%s", changedMidRun, output)
			}
			requireSettled(test, root)
		})
	}
}

// A run that writes nothing says the same of the mark, so `--no-fix` and `--fix` agree, and a file that has the mark a
// project asks for is not reported.
func TestARunThatWritesNothingSeesTheMark(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		setting, reported, unreported string
	}{
		{setting: `"error"`, reported: "Marked.ts", unreported: "Plain.ts"},
		{setting: `["error","always"]`, reported: "Plain.ts", unreported: "Marked.ts"},
	} {
		test.Run(testCase.setting, func(test *testing.T) {
			test.Parallel()
			root := markFixture(test, testCase.setting, map[string]string{
				"Marked.ts": byteOrderMark + plainMarkSource, "Plain.ts": plainMarkSource,
			})
			output, exitCode := runCohereInProcess(test, root, "--no-fix", "--no-format", "--no-cache")
			if exitCode != 1 {
				test.Errorf("the run exited %d, want 1:\n%s", exitCode, output)
			}
			if !strings.Contains(output, testCase.reported+":1:1 - ") {
				test.Errorf("%s is not reported at 1:1:\n%s", testCase.reported, output)
			}
			if strings.Contains(output, testCase.unreported+":1:1 - ") {
				test.Errorf("%s is reported:\n%s", testCase.unreported, output)
			}
		})
	}
}

// A pass asks the rules again about text no program holds, and they are told of its mark as the walk tells them. A run
// would hide a pass that didn't, since its next round reads the file again, so this asks the passes alone.
func TestAPassIsToldOfTheMarkInTheTextItAsksAbout(test *testing.T) {
	test.Parallel()
	rules := []rule.Entry{
		rule_testing.EntryOf(test, core_rules.NoDebugger),
		rule_testing.EntryOf(test, core_rules.UnicodeBom),
	}
	for _, testCase := range []struct {
		name  string
		rules []rule.Entry
		want  string
	}{
		{name: "the mark's own rule off", rules: rules[:1], want: byteOrderMark + plainMarkSource},
		{name: "never", rules: rules, want: plainMarkSource},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			asked := newRelinter(&program.Graph{}, testCase.rules, noCrash(test))
			source := byteOrderMark + plainMarkSource + "debugger;\n"
			result, fixError := edit.FixText("/Marked.ts", source, asked.proposals, 0)
			if fixError != nil {
				test.Fatal(fixError)
			}
			if got := strings.TrimRight(result.Text, "\n") + "\n"; got != testCase.want || result.ChangedDuringRun {
				test.Errorf("the passes leave %q, changed during the run %v, want %q", got, result.ChangedDuringRun,
					testCase.want)
			}
		})
	}
}

// `--explain` asks the rules of one file as a run does, and a rule that finds the mark says so there too.
func TestAnExplanationSeesTheMark(test *testing.T) {
	test.Parallel()
	root := markFixture(test, `"error"`, map[string]string{
		"Marked.ts": byteOrderMark + plainMarkSource, "Plain.ts": plainMarkSource,
	})
	for file, want := range map[string]bool{"Marked.ts": true, "Plain.ts": false} {
		output, _ := runInProcess(test, root, nil, "--explain", "source/"+file)
		// The run's own findings come first, and they are about every file.
		_, explanation, isExplained := strings.Cut(output, "explain: ")
		if !isExplained || strings.Contains(explanation, "This file starts with a byte order mark") != want {
			test.Errorf("%s: the mark is reported %v, want %v:\n%s", file, !want, want, output)
		}
	}
}

// Settings that open with a mark are mended like any others, and keep it.
func TestMarkedSettingsAreMendedAndKeepTheMark(test *testing.T) {
	test.Parallel()
	root := writeSettingsRepository(test, "{}", map[string]string{
		"NexusCohere.jsonc": settingsBelow,
		"Cohere.ts":         byteOrderMark + restatingSettings,
		"tsconfig.json": `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"], ` +
			`"exclude": ["Cohere.ts"]}`,
		"One.ts": plainMarkSource,
	})
	output, exitCode := runInProcess(test, root, nil, "--fix", "--no-format", "--verbose")
	if exitCode != 0 || strings.Contains(output, changedMidRun) {
		test.Errorf("exit %d:\n%s", exitCode, output)
	}
	requireContents(test, filepath.Join(root, "Cohere.ts"), byteOrderMark+restatesNothing)
}

// The mark is in what a run keeps for the next: a file that only gained or lost it is judged again, and one served from
// the content pack still has it when only the settings changed.
func TestTheMarkIsSeenThroughEveryCache(test *testing.T) {
	test.Parallel()
	root := markFixture(test, `"error"`, map[string]string{"One.ts": plainMarkSource, "Two.ts": plainMarkSource})
	reports := func(step string, want bool) {
		test.Helper()
		output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format")
		if got := strings.Contains(output, "One.ts:1:1 - "); got != want {
			test.Errorf("%s: One.ts reported %v, want %v:\n%s", step, got, want, output)
		}
	}
	reports("a first run", false)
	writeTree(test, root, map[string]string{"source/One.ts": byteOrderMark + plainMarkSource})
	reports("the mark put in", true)
	reports("the same again", true)
	writeTree(test, root, map[string]string{"source/Two.ts": "export const two = 2;\n"})
	reports("another file changed", true)
	writeTree(test, root, map[string]string{"Cohere.ts": markSettings(`["error","always"]`)})
	reports("the mark asked for", false)
	writeTree(test, root, map[string]string{"Cohere.ts": markSettings(`"error"`)})
	reports("the mark refused again", true)
	writeTree(test, root, map[string]string{"source/One.ts": plainMarkSource})
	reports("the mark taken out", false)
}

// A plain file's findings are kept under its text alone, and so are a marked file's by a build that sees no marks. Such
// an entry, clean and replayed, doesn't answer for the file with its mark.
func TestAFileKeptAsCleanIsReadAgainWithItsMark(test *testing.T) {
	test.Parallel()
	root := markFixture(test, `"error"`, map[string]string{"Kept.ts": plainMarkSource, "Other.ts": plainMarkSource})
	run := func(step string, wantCounts string, wantReported bool) {
		test.Helper()
		output, _ := runCohereInProcess(test, root, "--no-fix")
		if !strings.Contains(output, wantCounts) || strings.Contains(output, "Kept.ts:1:1 - ") != wantReported {
			test.Errorf("%s: want %q, and Kept.ts reported %v:\n%s", step, wantCounts, wantReported, output)
		}
	}
	run("a first run", "2 checked", false)
	run("the same again", "2 cached", false)
	writeTree(test, root, map[string]string{"source/Kept.ts": byteOrderMark + plainMarkSource})
	run("the file has its mark", "1 checked • 1 cached", true)
	run("the same again, with its mark", "2 cached", true)
}

// The character a mark is made of is no mark anywhere but at a file's first byte, so there this rule neither reports
// nor touches it. no-irregular-whitespace, which does report it, is off.
func TestTheMarksCharacterElsewhereIsNoMark(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"String.ts":    "export const text = 'one" + byteOrderMark + "two';\n",
		"Comment.ts":   "// one" + byteOrderMark + "two\nexport const one = 1;\n",
		"Directive.ts": "#!" + byteOrderMark + "/usr/bin/env node\nexport const two = 2;\n",
		"Below.ts":     "#!/usr/bin/env node\n" + byteOrderMark + "export const three = 3;\n",
	}
	root := markFixture(test, `"error"`, files)
	writeTree(test, root, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules":{"unicode-bom":"error","no-irregular-whitespace":"off"}}`),
	})
	for _, mode := range []string{"--no-fix", "--fix"} {
		output, exitCode := runCohereInProcess(test, root, mode, "--no-format", "--no-cache")
		if exitCode != 0 || strings.Contains(output, "[unicode-bom/") {
			test.Errorf("%s exited %d, want 0 and nothing said of a mark:\n%s", mode, exitCode, output)
		}
		requireSources(test, root, output, files)
	}
}

// One rule's fix lands in a marked file and leaves the same rule more to do on its first line, beside a finding
// nobody fixes. The file comes out as its plain twin does, everything `--json` says of the two is the same, places
// included, and the mark's own fix is told of once.
func TestAMarkedFileFixedTwiceOverComesOutAsItsPlainTwin(test *testing.T) {
	test.Parallel()
	const source = "export const pick = (a: string, b: string) => { if (!!!!a) { return a == b; } return false; };\n"
	for setting, mark := range map[string]string{`"off"`: byteOrderMark, `"error"`: ""} {
		test.Run(setting, func(test *testing.T) {
			test.Parallel()
			root := markFixture(test, setting, map[string]string{
				"Marked.ts": byteOrderMark + source, "Plain.ts": source,
			})
			output, _ := runInProcess(test, root, nil, "--lint", "--fix", "--no-format", "--no-cache", "--json")
			plain := readForTest(test, filepath.Join(root, "source", "Plain.ts"))
			if !strings.Contains(plain, "if (a)") {
				test.Fatalf("the plain file holds %q, so this asks nothing of two passes:\n%s", plain, output)
			}
			requireSources(test, root, output, map[string]string{"Marked.ts": mark + plain})
			said := map[string][]string{}
			marksFixed := 0
			for line := range strings.Lines(output) {
				// The summary's `rules` is a count.
				if !strings.HasPrefix(line, `{"kind":"finding"`) && !strings.HasPrefix(line, `{"kind":"fixed"`) {
					continue
				}
				var record struct {
					Kind, Path, Rule string
					Line, Column     int
					Rules            []string
				}
				if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
					test.Fatalf("a --json line is not JSON: %v\n%s", decodeError, line)
				}
				file := filepath.Base(record.Path)
				switch record.Kind {
				case "finding":
					said[file] = append(said[file], fmt.Sprintf("%s %d:%d", record.Rule, record.Line, record.Column))
				case "fixed":
					for _, fixedBy := range record.Rules {
						if fixedBy == "unicode-bom" {
							marksFixed++
							continue
						}
						said[file] = append(said[file], "fixed by "+fixedBy)
					}
				}
			}
			slices.Sort(said["Marked.ts"])
			slices.Sort(said["Plain.ts"])
			left := fmt.Sprintf("eqeqeq 1:%d", strings.Index(plain, "==")+1)
			if !slices.Equal(said["Marked.ts"], said["Plain.ts"]) || !slices.Contains(said["Plain.ts"], left) {
				test.Errorf("the marked file is told of as %q and the plain one as %q, want the same and %q:\n%s",
					said["Marked.ts"], said["Plain.ts"], left, output)
			}
			if wantFixed := len(byteOrderMark) - len(mark); marksFixed*len(byteOrderMark) != wantFixed {
				test.Errorf("the mark's fix is told of %d times with the rule %s:\n%s", marksFixed, setting, output)
			}
			if strings.Contains(output, changedMidRun) {
				test.Errorf("nobody saved a file, and the run says one %s:\n%s", changedMidRun, output)
			}
		})
	}
}

// With the mark's own rule off, a run makes the fix an editor's save makes, and both keep the mark.
func TestARunFixesAMarkedFileAsAnEditorsSaveDoes(test *testing.T) {
	test.Parallel()
	source := byteOrderMark + "let bare1 = 2;\nf(bare1);\nexport const last = 1;\n"
	fixed := strings.Replace(source, "let", "const", 1)
	root := markFixture(test, `"off"`, map[string]string{
		"One.ts": source, "Declared.d.ts": "declare function f(value: number): void;\n",
	})
	writeTree(test, root, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{"unicode-bom":"off","prefer-const":"error"}}`),
	})
	saved, errors, _ := runInProcessApartAs(test, inProcessRun{input: source}, root, nil,
		"--fix", "--no-format", "--stdin-filepath", filepath.Join(root, "source", "One.ts"))
	if saved != fixed {
		test.Errorf("a save answers %q, want %q:\n%s", saved, fixed, errors)
	}
	output, exitCode := runCohereInProcess(test, root, "--fix", "--no-format", "--no-cache")
	if exitCode != 0 || strings.Contains(output, changedMidRun) {
		test.Errorf("exit %d:\n%s", exitCode, output)
	}
	requireSources(test, root, output, map[string]string{"One.ts": fixed})
}

// The formatter is the only one to write either file, and each keeps the mark it had or lacked.
func TestFormattingAloneKeepsTheMark(test *testing.T) {
	test.Parallel()
	const ugly = "export  const one = 1;\n"
	for _, arguments := range [][]string{{"--fix"}, {"--format-only"}} {
		test.Run(strings.Join(arguments, " "), func(test *testing.T) {
			test.Parallel()
			root := markFixture(test, `"off"`, map[string]string{"Marked.ts": byteOrderMark + ugly, "Plain.ts": ugly})
			output, exitCode := runCohereInProcess(test, root, append(arguments, "--no-cache")...)
			if exitCode != 0 || strings.Contains(output, changedMidRun) {
				test.Errorf("exit %d:\n%s", exitCode, output)
			}
			requireSources(test, root, output, map[string]string{
				"Marked.ts": byteOrderMark + plainMarkSource, "Plain.ts": plainMarkSource,
			})
		})
	}
}

// Fixing and formatting one marked file in a run: the mark goes, and the typed fix and the printer's work stay.
func TestAFixAndTheFormatterShareAMarkedFile(test *testing.T) {
	test.Parallel()
	const ugly = "export  function isReady(ready: boolean) {\n    return ready === true;\n}\n"
	root := markFixture(test, `"error"`, map[string]string{"Marked.ts": byteOrderMark + ugly})
	output, exitCode := runCohereInProcess(test, root, "--fix", "--no-cache")
	if exitCode != 0 || strings.Contains(output, changedMidRun) {
		test.Errorf("exit %d:\n%s", exitCode, output)
	}
	requireSources(test, root, output, map[string]string{"Marked.ts": typedMarkFixed})
}

// A marked file somebody does save under every write is still left as saved and named.
func TestAMarkedFileSavedUnderEveryWriteIsStillNamed(test *testing.T) {
	test.Parallel()
	source := byteOrderMark + "export  const saved = 1;\n"
	root := markFixture(test, `"off"`, map[string]string{"Saved.ts": source})
	saved := filepath.Join(root, "source", "Saved.ts")
	output, exitCode := runCohereInProcessWithEnvironment(
		test, root, []string{"COHERE_TEST_SAVE_DURING_FORMAT=" + saved}, "--fix")
	if held := readForTest(test, saved); !strings.HasPrefix(held, source) || held == source {
		test.Errorf("the file holds %q, want what it held and each save after it:\n%s", held, output)
	}
	if exitCode != 1 {
		test.Errorf("the run exited %d over a file it could not finish, want 1:\n%s", exitCode, output)
	}
	assertNamedLeftAsSaved(test, output, saved, false)
}

// An editor's save answers what a run would write, from a buffer that opens with the mark or lacks it, whatever the
// file on disk has.
func TestAnEditorsSaveSeesTheBuffersMark(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name, setting, onDisk, buffer, want string
	}{
		{"never", `"error"`, plainMarkSource, byteOrderMark + plainMarkSource, plainMarkSource},
		{"never, a mark on disk alone", `"error"`, byteOrderMark + plainMarkSource, plainMarkSource, plainMarkSource},
		{"never, beside a typed fix", `"error"`, plainMarkSource, byteOrderMark + typedMarkSource, typedMarkFixed},
		{"always", `["error","always"]`, plainMarkSource, plainMarkSource, byteOrderMark + plainMarkSource},
		{
			"always, a mark on disk alone", `["error","always"]`, byteOrderMark + plainMarkSource, plainMarkSource,
			byteOrderMark + plainMarkSource,
		},
		{
			"always, a marked buffer", `["error","always"]`, plainMarkSource, byteOrderMark + plainMarkSource,
			byteOrderMark + plainMarkSource,
		},
		{"off, a typed fix", `"off"`, plainMarkSource, byteOrderMark + typedMarkSource, byteOrderMark + typedMarkFixed},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := markFixture(test, testCase.setting, map[string]string{"One.ts": testCase.onDisk})
			output, errors, exitCode := runInProcessApartAs(test, inProcessRun{input: testCase.buffer}, root, nil,
				"--fix", "--no-format", "--stdin-filepath", filepath.Join(root, "source", "One.ts"))
			if exitCode != 0 || output != testCase.want {
				test.Errorf("exit %d, answered %q, want %q:\n%s", exitCode, output, testCase.want, errors)
			}
		})
	}
}

// `--json` keeps its shape with unicode-bom on: the mark's finding offers nothing, and another rule's edit in a marked
// file still counts the mark's three bytes.
func TestJsonStillCountsTheMarksBytes(test *testing.T) {
	test.Parallel()
	const compared = "declare const a: unknown;\nexport const b = 'c' == a;\n"
	root := markFixture(test, `"error"`, map[string]string{"Marked.ts": byteOrderMark + compared, "Plain.ts": compared})
	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--json")
	starts, marks := map[string]int{}, 0
	for line := range strings.Lines(output) {
		var finding jsonFinding
		if json.Unmarshal([]byte(line), &finding) != nil || finding.Kind != "finding" {
			continue
		}
		if finding.Suggestions == nil {
			test.Errorf("a finding with no suggestions key: %s", line)
			continue
		}
		if finding.Rule == "unicode-bom" {
			marks++
			if len(*finding.Suggestions) != 0 || filepath.Base(finding.Path) != "Marked.ts" {
				test.Errorf("the mark's finding: %s", line)
			}
		}
		for _, suggestion := range *finding.Suggestions {
			starts[filepath.Base(finding.Path)] = suggestion.Edits[0].Start
		}
	}
	at := strings.Index(compared, "==")
	if marks != 1 || starts["Plain.ts"] != at || starts["Marked.ts"] != at+byteOrderMarkLength {
		test.Errorf("%d findings of the mark, want 1; edits start at %v, want %d and 3 more in the marked file:\n%s",
			marks, starts, at, output)
	}
}

// An edit in `--json` counts from the file's first byte, so one that takes the mark out covers its three bytes, one
// that puts it in is an insertion at 0, and one of the text behind the mark counts the mark.
func TestAnEditOfTheMarkInJsonCountsFromTheFirstByte(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{"Marked.ts": byteOrderMark + "var a;\n", "Plain.ts": "var a;\n"})
	text := rule.ReplaceRange(core.NewTextRange(0, 3), "let")
	for _, testCase := range []struct {
		name, file string
		fixes      []rule.Fix
		want       []contract.Edit
	}{
		{"taken out", "Marked.ts", []rule.Fix{rule.RemoveByteOrderMark()}, []contract.Edit{{Start: 0, End: 3}}},
		{"put in", "Plain.ts", []rule.Fix{rule.InsertByteOrderMark()}, []contract.Edit{{Text: byteOrderMark}}},
		{"left behind the mark", "Marked.ts", []rule.Fix{text}, []contract.Edit{{Start: 3, End: 6, Text: "let"}}},
		{
			"taken out beside the text", "Marked.ts", []rule.Fix{text, rule.RemoveByteOrderMark()},
			[]contract.Edit{{Start: 0, End: 3}, {Start: 3, End: 6, Text: "let"}},
		},
		{"none", "Marked.ts", nil, []contract.Edit{}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			path := filepath.ToSlash(filepath.Join(root, testCase.file))
			sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
				FileName: tspath.RootedFilePath(path), PathKey: tspath.PathKey(path),
			}, "var a;\n", core.ScriptKindTS)
			offered := ruleSuggestions(rule.Diagnostic{
				SourceFile: sourceFile, Suggestions: []rule.Suggestion{{Fixes: testCase.fixes}},
			})
			if !reflect.DeepEqual(offered[0].Edits, testCase.want) {
				test.Errorf("the edits are %+v, want %+v", offered[0].Edits, testCase.want)
			}
		})
	}
}

// A UTF-16 file has its own mark, which says how to read it, so neither setting reports it or writes it.
func TestAUtf16FileKeepsItsOwnMark(test *testing.T) {
	test.Parallel()
	contents := asUtf16LittleEndian(byteOrderMark + plainMarkSource)
	for _, setting := range []string{`"error"`, `["error","always"]`} {
		test.Run(setting, func(test *testing.T) {
			test.Parallel()
			root := markFixture(test, setting, map[string]string{"Wide.ts": contents})
			for _, run := range []string{"a first run", "a second"} {
				output, _ := runCohereInProcess(test, root, "--fix", "--no-format")
				if strings.Contains(output, "[unicode-bom/") {
					test.Errorf("%s reports the file:\n%s", run, output)
				}
				requireSources(test, root, output, map[string]string{"Wide.ts": contents})
			}
		})
	}
}
