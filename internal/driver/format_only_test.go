package driver

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestTheFormatOnlyGateExitsOnFormattingAlone is the commit gate's command, run in process: `--no-fix
// --format-only` exits 0 over a tree whose only findings are lint's, and nonzero, naming the file, when
// formatting would change one in the repository or in a nested repository it reads, or when the formatter
// could not read one of the repository's own. One in a nested repository it could not read is a named gap.
func TestTheFormatOnlyGateExitsOnFormattingAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	debugged := "export function value(): number {\n  debugger;\n  return 1;\n}\n"
	writeTree(test, root, map[string]string{
		"tsconfig.json": fixScopeTsconfig,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		),
		"NexusCohere.jsonc": `{"format":{"ignore":["tsconfig.json"]}}`,
		".gitignore":        ".cache/\n",
		// Formatted, and a lint finding with a fix: the gate's verdict must not hear it.
		"Producer.ts":         debugged,
		".gitmodules":         "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
		"library/.git":        "gitdir: ../.git/modules/library\n",
		"library/Inner.ts":    "export const inner = 1;\n",
		"library/Debugged.ts": debugged,
	})
	// The settings files are formatted by a writing run first, which proposes no fixes either.
	if output, code := runCohereInProcess(test, root, "--format-only"); code != 0 {
		test.Fatalf("the writing format-only run exited %d:\n%s", code, output)
	}
	if got := readForTest(test, filepath.Join(root, "Producer.ts")); got != debugged {
		test.Fatalf("--format-only applied a lint fix:\n%s", got)
	}
	// A file formatting does change is re-linted on its next pass in a run that fixes. Here nothing may
	// propose: it is formatted, and its finding is left for the run that fixes.
	writeTree(
		test,
		root,
		map[string]string{"Reformatted.ts": "export function other(): number {\n  debugger;\n  return   2;\n}\n"},
	)
	if output, code := runCohereInProcess(test, root, "--format-only", "Reformatted.ts"); code != 0 {
		test.Fatalf("the writing format-only run exited %d:\n%s", code, output)
	}
	if got := readForTest(
		test,
		filepath.Join(root, "Reformatted.ts"),
	); got != "export function other(): number {\n  debugger;\n  return 2;\n}\n" {
		test.Fatalf("--format-only did not format the file, or fixed it once formatting changed it:\n%s", got)
	}

	gate := func(label string, wantExit int, wantLines ...string) {
		test.Helper()
		for _, arguments := range [][]string{
			{"--no-fix", "--format-only"},
			{"--no-fix", "--format-only", "--format-all"},
		} {
			output, code := runCohereInProcess(test, root, arguments...)
			if code != wantExit {
				test.Fatalf("%s, %v: exit %d, want %d:\n%s", label, arguments, code, wantExit, output)
			}
			for _, line := range wantLines {
				if !strings.Contains(output, line) {
					test.Fatalf("%s, %v: missing %q:\n%s", label, arguments, line, output)
				}
			}
			if !strings.Contains(output, "fix checked in") ||
				!strings.Contains(output, "(formatting only, no fixes proposed)") ||
				!strings.Contains(output, "types skipped (not requested) · lint skipped (not requested)") {
				test.Fatalf("%s, %v: the phase line does not say what ran:\n%s", label, arguments, output)
			}
		}
	}

	// Nothing to format, lint findings present here and in the library: 0. A whole run says otherwise.
	gate("lint findings and nothing to format", 0, "0 files would change")
	if _, code := runCohereInProcess(test, root, "--no-fix"); code == 0 {
		test.Fatalf("the lint finding was not a finding to a whole run, so this test proves nothing")
	}

	inner := filepath.Join(root, "library", "Inner.ts")
	writeTree(test, root, map[string]string{"library/Inner.ts": "export const inner   =   1;\n"})
	gate(
		"an unformatted file in a nested repository",
		1,
		inner+":1:1 - the formatter would rewrite this file in nested repository library",
	)
	writeTree(test, root, map[string]string{"library/Inner.ts": "export const inner = 1;\n"})

	ugly := filepath.Join(root, "Ugly.ts")
	writeTree(test, root, map[string]string{"Ugly.ts": "export const ugly   =   1;\n"})
	gate(
		"an unformatted file in the repository",
		1,
		ugly+":1:1 - --fix would rewrite this file: format [fix/would-change]",
	)
	removeForTest(test, ugly)

	broken := filepath.Join(root, "broken.json")
	writeTree(test, root, map[string]string{"broken.json": "{ \"a\": \n"})
	gate("a file the formatter cannot read in the repository", 1,
		broken+":1:1 - the formatter could not check this file: "+unparseableSkipReason+" [format/unchecked]")
	removeForTest(test, broken)

	nestedBroken := filepath.Join(root, "library", "broken.json")
	writeTree(test, root, map[string]string{"library/broken.json": "{ \"a\": \n"})
	// A gap the account names and the footer counts, never the verdict: the nested repository's own gate is the one
	// that fails on it (#zmt3tv5).
	gate("a file the formatter cannot read in a nested repository", 0,
		"note: "+nestedBroken+" not checked: in nested repository library, "+unparseableSkipReason,
		"⚠ 1 nested file not checked")
	removeForTest(test, nestedBroken)

	gate("neither", 0, "0 files would change")

	for _, other := range []string{"--fix", "--types", "--lint", "--unused"} {
		output, code := runCohereInProcess(test, root, "--no-fix", "--format-only", other)
		if code == 0 || !strings.Contains(output, "--format-only and "+other+" contradict each other") {
			test.Fatalf("--format-only with %s was not refused by name, exit %d:\n%s", other, code, output)
		}
	}
}

// TestTheFormatWalkChecksModuleAndCommonJsTypeScript: the walk offers `.mts` and `.cts` to the printer, so the
// gate names each when formatting would change it and a writing run leaves the fork's answer (#9v2x63d). They
// were declined as types no printer handles, so the gate read them as formatted whatever they held.
func TestTheFormatWalkChecksModuleAndCommonJsTypeScript(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	fixScopeProject(test, root, nil)
	// The settings files are formatted first, so the gate below hears only the two under test.
	if output, code := runCohereInProcess(test, root, "--format-only"); code != 0 {
		test.Fatalf("the writing format-only run exited %d:\n%s", code, output)
	}
	names := []string{"Module.mts", "Common.cts"}
	for _, name := range names {
		writeTree(test, root, map[string]string{name: moduleTypeScriptBuffer})
	}

	output, code := runCohereInProcess(test, root, "--no-fix", "--format-only", "--format-all")
	if code != 1 {
		test.Fatalf("the gate exited %d over two unformatted files, want 1:\n%s", code, output)
	}
	for _, name := range names {
		line := filepath.Join(root, name) + ":1:1 - --fix would rewrite this file: format [fix/would-change]"
		if !strings.Contains(output, line) {
			test.Errorf("the gate did not name %s:\n%s", name, output)
		}
	}

	if output, code := runCohereInProcess(test, root, "--format-only"); code != 0 {
		test.Fatalf("the writing format-only run exited %d:\n%s", code, output)
	}
	for _, name := range names {
		if got := readForTest(test, filepath.Join(root, name)); got != moduleTypeScriptFormatted {
			test.Errorf("%s was written as\n%s\nand the fork prints\n%s", name, got, moduleTypeScriptFormatted)
		}
	}
	if output, code := runCohereInProcess(test, root, "--no-fix", "--format-only", "--format-all"); code != 0 {
		test.Fatalf("the gate exited %d once both were formatted:\n%s", code, output)
	}
}

// TestTheFormatWalkChecksJsonWithComments: the walk offers a `.jsonc` file to the printer, so the gate names one
// formatting would change, a writing run leaves the fork's answer with its comments where they sat and its trailing
// commas as Prettier's jsonc writes them, and one that does not parse is named as unchecked (#z7d22mf). It was
// declined as a type no printer handles, counted under declined but never checked.
func TestTheFormatWalkChecksJsonWithComments(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	fixScopeProject(test, root, nil)
	// The settings files are formatted first, so the gate below hears only the file under test.
	if output, code := runCohereInProcess(test, root, "--format-only"); code != 0 {
		test.Fatalf("the writing format-only run exited %d:\n%s", code, output)
	}
	settings := filepath.Join(root, "Settings.jsonc")
	writeTree(test, root, map[string]string{"Settings.jsonc": "// The top.\n" +
		"{\"format\": {\"tabWidth\": 2,}, // After the block.\n" +
		"  /* What no phase reads. */ \"ignorePatterns\": [\"build/**\",],\n}\n"})

	output, code := runCohereInProcess(test, root, "--no-fix", "--format-only", "--format-all")
	if line := settings + ":1:1 - --fix would rewrite this file: format [fix/would-change]"; code != 1 ||
		!strings.Contains(output, line) {
		test.Fatalf("the gate exited %d and did not name %s as would-change:\n%s", code, settings, output)
	}
	if output, code := runCohereInProcess(test, root, "--format-only"); code != 0 {
		test.Fatalf("the writing format-only run exited %d:\n%s", code, output)
	}
	// The fork's answer under Prettier's defaults, which this project's format block leaves in place.
	const forkAnswer = "// The top.\n" +
		"{\n  \"format\": { \"tabWidth\": 2 }, // After the block.\n" +
		"  /* What no phase reads. */ \"ignorePatterns\": [\"build/**\"],\n}\n"
	if got := readForTest(test, settings); got != forkAnswer {
		test.Errorf("Settings.jsonc was written as\n%s\nand the fork prints\n%s", got, forkAnswer)
	}

	broken := filepath.Join(root, "Broken.jsonc")
	writeTree(test, root, map[string]string{"Broken.jsonc": "{ \"a\": // dangling\n"})
	output, code = runCohereInProcess(test, root, "--no-fix", "--format-only", "--format-all")
	if line := broken + ":1:1 - the formatter could not check this file: " + unparseableSkipReason +
		" [format/unchecked]"; code != 1 || !strings.Contains(output, line) {
		test.Fatalf("the gate exited %d and did not name %s as unchecked:\n%s", code, broken, output)
	}
}

// TestOnlyAFileTheFormatterCouldNotReadIsUnchecked: a skip that is about the file (it does not parse) or a
// formatter that broke on it is a file nobody checked; a skip about the run (outside the named paths, a
// type the formatter does not handle) is a file that was never the run's to check.
func TestOnlyAFileTheFormatterCouldNotReadIsUnchecked(test *testing.T) {
	test.Parallel()
	summary := edit.Summary{
		NotTransformed: []edit.NotTransformedFile{
			{FileName: "/a/Broken.json", Reason: unparseableSkipReason, Outcome: edit.NotTransformedSkipped},
			{
				FileName: "/a/Crashed.ts",
				Reason:   "the whole-text transform failed (boom)",
				Outcome:  edit.NotTransformedFailed,
			},
			{
				FileName: "/a/Elsewhere.ts",
				Reason:   "outside the format scope, 1 named path",
				Outcome:  edit.NotTransformedSkipped,
			},
			{
				FileName: "/a/notes.txt",
				Reason:   ".txt is not a file type the formatter handles",
				Outcome:  edit.NotTransformedSkipped,
			},
		},
		FilesFailed:  []string{"/a/Unreadable.ts"},
		FilesRefused: []edit.RefusedFile{{FileName: "/a/Reprinted.ts", Rules: []string{"format"}}},
	}
	got := []string{}
	for _, file := range formatOnlyUnchecked(summary, formatScope{}) {
		got = append(got, filepath.Base(file.FileName))
	}
	if strings.Join(got, ", ") != "Broken.json, Crashed.ts, Unreadable.ts, Reprinted.ts" {
		test.Fatalf("unchecked %v", got)
	}

	failed := formatOnlyUnchecked(edit.Summary{}, formatScope{failure: os.ErrPermission})
	if len(failed) != 1 || failed[0].FileName != "" || !strings.Contains(failed[0].Reason, "the format walk failed") {
		test.Fatalf("a failed walk was not a finding: %+v", failed)
	}
}

func removeForTest(test *testing.T, fileName string) {
	test.Helper()
	if removeError := os.Remove(fileName); removeError != nil {
		test.Fatal(removeError)
	}
}

// TestFormatOnlyBuildsNoGraph: `--format-only` reads the disk, never the program (#m0dktbn). Its tsconfig
// here cannot build a program at all (kept out of the format scope, so only a build would read it), so a
// whole run fails building the graph, and a format-only run must not notice: it checks, formats and says
// it built no graph.
func TestFormatOnlyBuildsNoGraph(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": "{ \"compilerOptions\": \n",
		// Formatted text, as the printer's defaults write it (this project's format settings change none), since this
		// test counts the files a format-only run would change.
		"Cohere.ts": "import type { CohereConfigurationInterface } from " +
			"\"@system-inc/cohere/CohereConfiguration\";\n\n" +
			"export default {\n  extends: \"./NexusCohere.jsonc\",\n} satisfies CohereConfigurationInterface;\n",
		"NexusCohere.jsonc": "{ \"format\": { \"ignore\": [\"tsconfig.json\"] } }\n",
		".gitignore":        ".cache/\n",
		"Tidy.ts":           "export const tidy = 1;\n",
	})
	if output, code := runCohereInProcess(
		test,
		root,
		"--no-fix",
	); code == 0 || !strings.Contains(output, "Building the type graph") {
		test.Fatalf("the tsconfig built a program, so this test proves nothing, exit %d:\n%s", code, output)
	}

	output, code := runCohereInProcess(test, root, "--no-fix", "--format-only")
	if code != 0 ||
		!strings.Contains(output, "graph not built: --format-only reads the disk, not the program") ||
		strings.Contains(output, "graph built in") ||
		!strings.Contains(output, "no graph built (formatting reads none)") {
		test.Fatalf("--format-only built the graph or did not say it did not, exit %d:\n%s", code, output)
	}

	writeTree(test, root, map[string]string{"Ugly.ts": "export const ugly   =   1;\n"})
	output, code = runCohereInProcess(test, root, "--no-fix", "--format-only")
	if code == 0 ||
		!strings.Contains(output, filepath.Join(root, "Ugly.ts")+":1:1 - --fix would rewrite this file: format") {
		test.Fatalf("with no graph, an unformatted file was not reported, exit %d:\n%s", code, output)
	}
	if output, code = runCohereInProcess(
		test,
		root,
		"--format-only",
		"Ugly.ts",
	); code != 0 || readForTest(test, filepath.Join(root, "Ugly.ts")) != "export const ugly = 1;\n" {
		test.Fatalf("with no graph, the writing run did not format the named file, exit %d:\n%s", code, output)
	}
}

// TestANamedDirectoryNeverFormatsWhatTheIgnoreLayersKeepOut: a directory the caller names is a scope to walk, never a
// reason to enter what the settings' ignorePatterns or .gitignore keep out (#wax4mdn). In every mode that
// writes or reports, a misformatted file of each kind inside the named directory is left byte for byte as it was and
// never reported, while the named directory's own misformatted file is formatted, or reported under --no-fix, which
// is the control that the run looked. A file named by itself is the caller's own choice, and is formatted.
func TestANamedDirectoryNeverFormatsWhatTheIgnoreLayersKeepOut(test *testing.T) {
	test.Parallel()
	misformatted := "export const value   =   1\n"
	formatted := "export const value = 1;\n"
	kept := map[string]string{
		"source/gaps/Gap.ts":        misformatted,
		"source/gaps/oracle.json":   "{ \"a\":1 }\n",
		"source/generated/Built.ts": misformatted,
	}
	for _, mode := range [][]string{{"--format-only"}, {"--fix"}, {}, {"--no-fix"}} {
		test.Run(strings.Join(append([]string{"cohere"}, mode...), " "), func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			files := map[string]string{
				"tsconfig.json": fixScopeTsconfig,
				"Cohere.ts": settings_fixture.CohereTypeScript(
					"{ \"extends\": \"./NexusCohere.jsonc\", \"ignorePatterns\": [\"source/gaps/**\"] }\n",
				),
				"NexusCohere.jsonc": "{ \"format\": { \"ignore\": [] } }\n",
				".gitignore":        ".cache/\nsource/generated/\n",
				"source/Kept.ts":    misformatted,
			}
			for name, contents := range kept {
				files[name] = contents
			}
			writeTree(test, root, files)

			output, _ := runCohereInProcess(test, root, append(slices.Clone(mode), "source")...)
			for name, contents := range kept {
				if got := readForTest(test, filepath.Join(root, name)); got != contents {
					test.Errorf("%s was rewritten to %q:\n%s", name, got, output)
				}
				if strings.Contains(output, filepath.Join(root, name)) {
					test.Errorf("%s was reported:\n%s", name, output)
				}
			}
			ownFile := readForTest(test, filepath.Join(root, "source/Kept.ts"))
			if slices.Contains(mode, "--no-fix") {
				if ownFile != misformatted || !strings.Contains(output, filepath.Join(root, "source/Kept.ts")) {
					test.Errorf("--no-fix did not report the named directory's own file, or wrote it:\n%s", output)
				}
				return
			}
			if ownFile != formatted {
				test.Errorf("the named directory's own file is %q, want it formatted:\n%s", ownFile, output)
			}

			named := filepath.Join("source", "gaps", "Gap.ts")
			if output, code := runCohereInProcess(test, root, append(slices.Clone(mode), named)...); code > 1 {
				test.Fatalf("naming the ignored file exited %d:\n%s", code, output)
			}
			if got := readForTest(test, filepath.Join(root, named)); got != formatted {
				test.Errorf("a file named by itself is %q, want it formatted as the caller asked", got)
			}
		})
	}
}
