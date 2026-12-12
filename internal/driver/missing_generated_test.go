package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestAMissingGeneratedFileLeadsAsOneCause is #wxsqavy end to end, both ways. A Next project whose
// next-env.d.ts imports .next/types/routes.d.ts, which git ignores, before `next typegen` has written it:
// the run leads with that one file and its remedy, folds the type errors under it in the default view,
// prints every one under --verbose, names the gap in the footer and fails. With the file written, the same
// project runs clean.
//
// The cases around it hold the edges: a missing generated file with no type error following still fails,
// since what it declares was never checked; a writing run holds every lint fix while it is missing; a
// reference path is the same trigger as an import; and a missing file git does not ignore is a mistake in
// the source, left to its own type error.
//
// skipLibCheck is on, as create-next-app writes it. With it off the checker also reports the import itself
// (TS2882, next-env.d.ts being a declaration file it then checks), which folds with the rest.
func TestAMissingGeneratedFileLeadsAsOneCause(test *testing.T) {
	test.Parallel()
	routes := "declare global {\n    type PageProps<Route extends string> = { route: Route };\n}\nexport {};\n"
	project := func(test *testing.T, nextEnvironment string, page string) string {
		test.Helper()
		root := test.TempDir()
		writeTree(test, root, map[string]string{
			"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler","types":[],"lib":["es2022"],"skipLibCheck":true},"include":["next-env.d.ts","app"]}`,
			"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{}}`),
			".gitignore":    ".next/\n.cache/\n",
			"next-env.d.ts": nextEnvironment,
			"app/page.ts":   page,
		})
		// A repository, as the binary's fixture made one with git init; the ignore rules are its `.gitignore`.
		markRepository(test, root)
		return root
	}
	run := func(test *testing.T, root string, arguments ...string) (string, int) {
		test.Helper()
		return runInProcess(test, root, nil, append([]string{"--no-fix", "--no-format", "--no-cache"}, arguments...)...)
	}
	usesPageProperties := "export function title(props: PageProps<'/'>): string {\n    return props.route;\n}\n"

	test.Run("missing, then generated", func(test *testing.T) {
		test.Parallel()
		root := project(test, "import \"./.next/types/routes.d.ts\";\n", usesPageProperties)

		output, exitCode := run(test, root)
		if exitCode == 0 {
			test.Fatalf("a run missing a generated file passed:\n%s", output)
		}
		if !strings.Contains(
			output,
			"next-env.d.ts:1:8 error missing-generated-file ./.next/types/routes.d.ts does not exist",
		) ||
			!strings.Contains(output, "`next typegen` writes it") {
			test.Errorf("the cause and its remedy do not lead:\n%s", output)
		}
		if !strings.Contains(output, "1 type error folded under it, most likely its cascade (1 TS2304)") {
			test.Errorf("the type error is not folded under the cause:\n%s", output)
		}
		if strings.Contains(output, "Cannot find name 'PageProps'") {
			test.Errorf("the default view printed the folded type error:\n%s", output)
		}
		if !strings.Contains(output, "⚠ 1 generated file missing") {
			test.Errorf("the footer does not name the gap:\n%s", output)
		}
		if strings.Index(output, "missing-generated-file") > strings.Index(output, "folded under it") {
			test.Errorf("the cause does not come before the fold:\n%s", output)
		}

		verbose, _ := run(test, root, "--verbose")
		if !strings.Contains(verbose, "missing-generated-file") ||
			!strings.Contains(verbose, "error TS2304: Cannot find name 'PageProps'.") {
			test.Errorf("--verbose does not print the cause and every type error:\n%s", verbose)
		}
		jsonOutput, _ := run(test, root, "--json")
		if !strings.Contains(jsonOutput, `"rule":"missing-generated-file"`) ||
			!strings.Contains(jsonOutput, `"rule":"TS2304"`) ||
			!strings.Contains(jsonOutput, `"missingGenerated":[".next/types/routes.d.ts"]`) {
			test.Errorf("--json does not carry the cause, every type error and the gap:\n%s", jsonOutput)
		}

		writeTree(test, root, map[string]string{".next/types/routes.d.ts": routes})
		output, exitCode = run(test, root)
		if exitCode != 0 ||
			strings.Contains(output, "missing-generated-file") ||
			strings.Contains(output, "generated file missing") {
			test.Errorf("with the generated file present, exit %d:\n%s", exitCode, output)
		}
	})

	test.Run("missing, with no type error following", func(test *testing.T) {
		test.Parallel()
		root := project(test, "import \"./.next/types/routes.d.ts\";\n", "export const title = 'home';\n")
		output, exitCode := run(test, root)
		if exitCode == 0 ||
			!strings.Contains(output, "missing-generated-file") ||
			!strings.Contains(output, "⚠ 1 generated file missing") {
			test.Errorf("a missing generated file with nothing failing after it, exit %d:\n%s", exitCode, output)
		}
		if strings.Contains(output, "folded under it") {
			test.Errorf("a fold line with no type error to fold:\n%s", output)
		}
	})

	// #46ern7e: a writing run holds every lint fix while the file is missing, and applies them once it exists.
	test.Run("fixes held while missing, applied once generated", func(test *testing.T) {
		test.Parallel()
		inferrable := "export const answer: number = 1;\n"
		root := project(test, "import \"./.next/types/routes.d.ts\";\n", inferrable)
		write := func() string {
			test.Helper()
			output, _ := runInProcess(test, root, nil, "--no-format", "--no-cache")
			return output
		}
		page := func() string {
			test.Helper()
			contents, readError := os.ReadFile(filepath.Join(root, "app/page.ts"))
			if readError != nil {
				test.Fatal(readError)
			}
			return string(contents)
		}

		output := write()
		if page() != inferrable || !strings.Contains(output, "fixes held on ") {
			test.Errorf("a writing run with a generated file missing changed the page to %q:\n%s", page(), output)
		}

		writeTree(test, root, map[string]string{".next/types/routes.d.ts": routes})
		output = write()
		if page() != "export const answer = 1;\n" || strings.Contains(output, "fixes held") {
			test.Errorf("with the generated file present, the fix did not apply, page %q:\n%s", page(), output)
		}
	})

	test.Run("a reference path", func(test *testing.T) {
		test.Parallel()
		root := project(test, "/// <reference path=\"./.next/types/routes.d.ts\" />\n", usesPageProperties)
		output, exitCode := run(test, root)
		if exitCode == 0 || !strings.Contains(
			output,
			"next-env.d.ts:1:22 error missing-generated-file ./.next/types/routes.d.ts does not exist",
		) {
			test.Errorf("a missing reference path, exit %d:\n%s", exitCode, output)
		}
	})

	test.Run("missing, and not generated", func(test *testing.T) {
		test.Parallel()
		root := project(test, "import \"./types/routes.d.ts\";\n", usesPageProperties)
		output, exitCode := run(test, root)
		if exitCode == 0 ||
			strings.Contains(output, "missing-generated-file") ||
			strings.Contains(output, "folded under it") ||
			!strings.Contains(output, "Cannot find name 'PageProps'") {
			test.Errorf(
				"a missing file git does not ignore is the source's own mistake, exit %d:\n%s",
				exitCode,
				output,
			)
		}
		if _, statError := os.Stat(filepath.Join(root, "types")); statError == nil {
			test.Fatalf("the fixture's missing file exists")
		}
	})
}

// TestAnInputThatDoesNotLoadHoldsEveryFix is #4jxsbzr end to end, both ways. Loom's wire project had no
// node_modules: its tsconfig's types entries and its package imports resolved to nothing, and a bare run
// still rewrote two files. A writing run over a project whose types entry, or whose package import, the
// compiler cannot resolve writes nothing, says the fixes were held and names the input. With the input
// installed, the same run applies the fix. An ambient declaration answers an import as a package does, and
// a type error in code that loaded holds nothing.
func TestAnInputThatDoesNotLoadHoldsEveryFix(test *testing.T) {
	test.Parallel()
	inferrable := "export const answer: number = 1;\n"
	fixed := "export const answer = 1;\n"
	project := func(test *testing.T, types string, page string) string {
		test.Helper()
		root := test.TempDir()
		writeTree(test, root, map[string]string{
			"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
				`"module":"esnext","moduleResolution":"bundler","types":[` + types + `],` +
				`"lib":["es2022"],"skipLibCheck":true},"include":["app"]}`,
			"Cohere.ts":   settings_fixture.CohereTypeScript(`{"rules":{}}`),
			".gitignore":  "node_modules/\n",
			"app/page.ts": page,
		})
		// A repository, as the binary's fixture made one with git init; the ignore rules are its `.gitignore`.
		markRepository(test, root)
		return root
	}
	write := func(test *testing.T, root string) string {
		test.Helper()
		output, _ := runInProcess(test, root, nil, "--no-format", "--no-cache")
		return output
	}
	page := func(test *testing.T, root string) string {
		test.Helper()
		contents, readError := os.ReadFile(filepath.Join(root, "app/page.ts"))
		if readError != nil {
			test.Fatal(readError)
		}
		return string(contents)
	}

	test.Run("a types entry that resolves to nothing, then installed", func(test *testing.T) {
		test.Parallel()
		root := project(test, `"fixture-globals"`, inferrable)

		output := write(test, root)
		if page(test, root) != inferrable ||
			!strings.Contains(output, "fixes held on ") ||
			!strings.Contains(output, "unresolved-input fixture-globals resolves to no type library") ||
			!strings.Contains(output, "tsconfig.json:1:") {
			test.Errorf(
				"a writing run with a types entry missing changed the page to %q, or did not say why:\n%s",
				page(test, root),
				output,
			)
		}
		if strings.Contains(output, "missing-generated-file") || strings.Contains(output, "generated file missing") {
			test.Errorf("a missing package is called a generated file:\n%s", output)
		}

		writeTree(test, root, map[string]string{
			"node_modules/@types/fixture-globals/index.d.ts": "declare const fixtureGlobal: number;\n",
		})
		output = write(test, root)
		if page(test, root) != fixed || strings.Contains(output, "fixes held") ||
			strings.Contains(output, "unresolved-input") {
			test.Errorf("with the types entry installed, the fix did not apply, page %q:\n%s", page(test, root), output)
		}
	})

	test.Run("a package import that resolves to nothing, then installed", func(test *testing.T) {
		test.Parallel()
		importing := "import type { Shape } from \"fixture-package\";\n\nexport type Local = Shape;\n"
		root := project(test, "", importing+inferrable)

		output := write(test, root)
		if page(test, root) != importing+inferrable ||
			!strings.Contains(output, "fixes held on ") ||
			!strings.Contains(output, "app/page.ts:1:28 warning unresolved-input fixture-package resolves to nothing") {
			test.Errorf(
				"a writing run with a package missing changed the page to %q, or did not say why:\n%s",
				page(test, root),
				output,
			)
		}

		writeTree(test, root, map[string]string{
			"node_modules/fixture-package/package.json": `{"name":"fixture-package","types":"index.d.ts"}`,
			"node_modules/fixture-package/index.d.ts":   "export type Shape = { side: number };\n",
		})
		output = write(test, root)
		if page(test, root) != importing+fixed || strings.Contains(output, "fixes held") ||
			strings.Contains(output, "unresolved-input") {
			test.Errorf("with the package installed, the fix did not apply, page %q:\n%s", page(test, root), output)
		}
	})

	test.Run("an ambient declaration answers the import", func(test *testing.T) {
		test.Parallel()
		importing := "import type { Shape } from \"fixture-package\";\n\nexport type Local = Shape;\n"
		root := project(test, "", importing+inferrable)
		writeTree(test, root, map[string]string{
			"app/ambient.d.ts": "declare module \"fixture-package\" {\n    export type Shape = { side: number };\n}\n",
		})
		output := write(test, root)
		if page(test, root) != importing+fixed || strings.Contains(output, "fixes held") {
			test.Errorf("an import an ambient module declares held the fixes, page %q:\n%s", page(test, root), output)
		}
	})

	test.Run("a type error in code that loaded holds nothing", func(test *testing.T) {
		test.Parallel()
		wrong := "export const wrong: string = 1;\n"
		root := project(test, "", wrong+inferrable)
		output := write(test, root)
		if page(test, root) != wrong+fixed || strings.Contains(output, "fixes held") ||
			!strings.Contains(output, "TS2322") {
			test.Errorf("a type error held the fixes, page %q:\n%s", page(test, root), output)
		}
	})
}

// TestAHoldSaysHowMuchItHolds is #zhgt22a: adamic's root project imported four modules its loader serves and that
// resolve to nothing here, every lint finding and fix of the project was held, and the run counted 62 findings where
// there were 4,126. A hold now says its size and its cause, in the footer and in --json, and fails the run, so the
// count it gives can't be read as the project's: here one unresolved import holds files whose lint would find
// three inferrable annotations, beside one unformatted file. The run names the four files, the import, and that
// lint was held, never a count of findings that reads as the whole; the unformatted file is still counted, since
// formatting reads no names. With the import answered, lint runs and finds the three.
func TestAHoldSaysHowMuchItHolds(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	inferrable := "export const answer: number = 1;\n"
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
			`"module":"esnext","moduleResolution":"bundler","types":[],` +
			`"lib":["es2022"],"skipLibCheck":true},"include":["app"]}`,
		"Cohere.ts":   settings_fixture.CohereTypeScript(`{"rules":{},"ignorePatterns":["app/vendored.ts"]}`),
		".gitignore":  "node_modules/\n",
		"app/page.ts": "import type { View } from \"apple/appkit/view\";\n\nexport type Local = View;\n" + inferrable,
		"app/one.ts":  inferrable,
		"app/two.ts":  inferrable,
		"app/ugly.ts": "export   const   ugly   =   1\n",
		// In the program and left out by an ignore pattern, so it is no file in scope and the hold never counts it.
		"app/vendored.ts": "export const vendored = 1;\n",
	})
	markRepository(test, root)

	output, exitCode := runInProcess(test, root, nil, "--no-fix", "--no-cache")
	// Formatting reads no names, so it is checked under a hold and its finding counted.
	if !strings.Contains(output, "app/ugly.ts:1:1 error fix --fix would rewrite this file: format") {
		test.Errorf("a hold kept the unformatted file from being counted:\n%s", output)
	}
	if exitCode == 0 ||
		!strings.Contains(output, "⚠ 🪄 lint and fixes held on 4 files, not counted while 1 input resolves to "+
			"nothing (apple/appkit/view)") {
		test.Errorf("a hold did not say its size, or the run passed, exit %d:\n%s", exitCode, output)
	}
	if strings.Contains(output, "no-inferrable-types") {
		test.Errorf("a held run reported lint findings it never ran:\n%s", output)
	}

	summary := heldSummaryOf(test, root)
	want := heldGap{Files: 4, Lint: true, By: []heldInput{{Input: "apple/appkit/view", Importer: "app/page.ts"}}}
	if summary.Verdict != "fail" || summary.Gaps.Held == nil || !reflect.DeepEqual(*summary.Gaps.Held, want) ||
		summary.Gaps.Held.Files != summary.FilesInScope {
		test.Errorf("--json's summary holds %+v of %d files in scope with verdict %q, want %+v, every file in "+
			"scope, and fail", summary.Gaps.Held, summary.FilesInScope, summary.Verdict, want)
	}

	writeTree(test, root, map[string]string{
		"app/ambient.d.ts": "declare module \"apple/appkit/view\" {\n    export type View = { width: number };\n}\n",
	})
	answered, _ := runInProcess(test, root, nil, "--no-fix", "--no-cache")
	if strings.Contains(answered, "held") ||
		strings.Count(answered, "error @typescript-eslint/no-inferrable-types") != 3 {
		test.Errorf("with the import answered, lint did not find the three findings the hold kept:\n%s", answered)
	}
}

// TestAHoldWhileLintRunsCountsTheFilesInScope is #zhgt22a's other path: a missing generated file holds every fix
// while the type check passes, so lint runs, its findings are counted, and only its fixes are held. The hold then
// takes its count from lint's files in scope, not the type check's: four of the program's five files, since an ignore
// pattern leaves one out. The missing file is named relative to the project, as its gap names it.
func TestAHoldWhileLintRunsCountsTheFilesInScope(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	inferrable := "export const answer: number = 1;\n"
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
			`"module":"esnext","moduleResolution":"bundler","types":[],` +
			`"lib":["es2022"],"skipLibCheck":true},"include":["next-env.d.ts","app"]}`,
		"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{},"ignorePatterns":["app/vendored.ts"]}`),
		".gitignore":    ".next/\n",
		"next-env.d.ts": "import \"./.next/types/routes.d.ts\";\n",
		"app/page.ts":   inferrable,
		"app/one.ts":    inferrable,
		"app/two.ts":    inferrable,
		// In the program and left out by an ignore pattern, so it is no file in scope and the hold never counts it.
		"app/vendored.ts": "export const vendored = 1;\n",
	})
	markRepository(test, root)

	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-cache")
	if strings.Count(output, "error @typescript-eslint/no-inferrable-types") != 3 ||
		!strings.Contains(output, "⚠ 🪄 fixes held on 4 files, not counted while 1 input resolves to nothing "+
			"(.next/types/routes.d.ts)") {
		test.Errorf("a hold while lint runs did not count lint's findings, or did not say its size:\n%s", output)
	}

	summary := heldSummaryOf(test, root)
	want := heldGap{Files: 4, By: []heldInput{{Input: ".next/types/routes.d.ts", Importer: "next-env.d.ts"}}}
	if summary.Verdict != "fail" || summary.Gaps.Held == nil || !reflect.DeepEqual(*summary.Gaps.Held, want) ||
		summary.Gaps.Held.Files != summary.FilesInScope {
		test.Errorf("--json's summary holds %+v of %d files in scope with verdict %q, want %+v, every file in "+
			"scope, and fail", summary.Gaps.Held, summary.FilesInScope, summary.Verdict, want)
	}
}

// heldSummary is the part of a run's --json summary a hold's tests read.
type heldSummary struct {
	Verdict      string `json:"verdict"`
	FilesInScope int    `json:"filesInScope"`
	Gaps         struct {
		Held *heldGap `json:"held"`
	} `json:"gaps"`
}

// heldSummaryOf runs a check over root with --json and returns its summary.
func heldSummaryOf(test *testing.T, root string) heldSummary {
	test.Helper()
	jsonOutput, _ := runInProcess(test, root, nil, "--no-fix", "--no-cache", "--json")
	var summary heldSummary
	for line := range strings.Lines(jsonOutput) {
		if strings.HasPrefix(line, `{"kind":"summary"`) {
			if decodeError := json.Unmarshal([]byte(line), &summary); decodeError != nil {
				test.Fatal(decodeError)
			}
		}
	}
	return summary
}

// A hold fails the verdict on its own, whatever else the run found, so no run passes while one is in force
// (#zhgt22a). TypeScript's holds come with a type error today, which fails the run too, so the hold's own term is
// held here alone.
func TestAHoldAloneFailsTheVerdict(test *testing.T) {
	test.Parallel()
	held := runSummary{Gaps: runGaps{Held: &heldGap{Files: 1}}}
	if !held.failed() {
		test.Error("a summary holding a file passed")
	}
	if (runSummary{}).failed() {
		test.Error("a summary with nothing held, found or missed failed")
	}
}
