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
