//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// partedCodeRun is one source on one line, and two parts of it that stay, whatever the line breaks around them.
type partedCodeRun struct {
	name, source  string
	comment, code string
	// isElement is whether the source is JSX, which only a `.tsx` file holds, and rests on types whether its rule does,
	// which an editor's save leaves alone.
	isElement, restsOnTypes bool
}

// partedCodeSetup is what every source stands under.
const partedCodeSetup = "declare const width: number;\ndeclare const name: string;\n\n"

// partedCodeProject writes source as fileName in a project whose rules each have a fix.
func partedCodeProject(test *testing.T, fileName string, source string) string {
	test.Helper()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"esnext","moduleResolution":"bundler",` +
			`"strict":true,"noEmit":true,"jsx":"preserve"},"include":["*.ts","*.tsx"]}`,
		"Elements.d.ts": "declare namespace JSX {\n    interface IntrinsicElements {\n        [name: string]: " +
			"unknown;\n" +
			"    }\n}\n",
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":"./NexusCohere.jsonc","rules":{` +
			`"no-debugger":"error","prefer-template":"error","react/self-closing-comp":"error",` +
			`"@typescript-eslint/no-unnecessary-template-expression":"error"}}`),
		"NexusCohere.jsonc": `{"format":{"tabWidth":4,"singleQuote":true,"printWidth":120,"ignore":[]}}`,
		fileName:            partedCodeSetup + source,
	})
	return root
}

// withoutBlanks is source with every blank taken out, so a line break the formatter adds changes nothing.
func withoutBlanks(source string) string {
	return strings.Join(strings.Fields(source), "")
}

// TestFormattingKeepsTheCodeOfAOneLineDisable formats a line a comment covers so that its code moves to another line,
// under the real rules and the real printer. The code and the comment stay in one `--fix`, in `--format-only` and then
// `--fix`, and on an editor's save, the run says why, and a second run changes nothing. Without its comment the same
// code is fixed, so a row can't hold by finding nothing.
func TestFormattingKeepsTheCodeOfAOneLineDisable(test *testing.T) {
	test.Parallel()
	joined := "export const message = [String(width).padStart(12, '0'), 'a word and then the number ' + width, " +
		"'and another word here'].join(' ');"
	typed := "export const message = [name.padStart(12, '0'), 'a word and another word', `${name}`, " +
		"'and another word here', 'and one more'].join(' ');"
	for _, run := range []partedCodeRun{
		{name: "a block", source: "if(Date.now() > 1) { debugger; }",
			comment: "no-debugger -- kept on purpose", code: "debugger;"},
		{name: "two blocks", source: "if(Date.now() > 1) { debugger; } else { debugger; }",
			comment: "no-debugger -- kept on purpose", code: "{debugger;}else{debugger;}"},
		{name: "a long line", source: joined,
			comment: "prefer-template -- kept on purpose", code: "'a word and then the number ' + width"},
		{name: "a long line under a rule with types", source: typed, restsOnTypes: true,
			comment: "@typescript-eslint/no-unnecessary-template-expression -- kept on purpose", code: "`${name}`"},
		{name: "a comment that names no rule", source: "if(Date.now() > 1) { debugger; }", code: "debugger;"},
		{name: "an element", isElement: true,
			source: `<section title="a title long enough to make this line break, with a few more words in it" ` +
				`id="first"><div title="empty on purpose"></div></section>`,
			comment: "react/self-closing-comp -- kept on purpose", code: `<div title="empty on purpose"></div>`},
	} {
		for _, form := range []string{"next-line", "line"} {
			for _, fileName := range []string{"Probe.ts", "Probe.tsx"} {
				if run.isElement && fileName == "Probe.ts" {
					continue
				}
				test.Run(run.name+", "+form+", "+fileName, func(test *testing.T) {
					test.Parallel()
					expectPartedCodeKept(test, run, form, fileName)
				})
			}
		}
	}
}

// expectPartedCodeKept makes the four runs of one row.
func expectPartedCodeKept(test *testing.T, run partedCodeRun, form string, fileName string) {
	test.Helper()
	words := strings.TrimSpace("cohere-disable-" + form + " " + run.comment)
	comment := "// " + words
	if run.isElement {
		comment = "{/* " + words + " */}"
	}
	place := func(comment string) string {
		source := comment + "\n" + run.source
		if form == "line" {
			source = run.source + " " + comment
		}
		if run.isElement {
			return "export const view = (\n    <main>\n        " + source + "\n    </main>\n);\n"
		}
		return source + "\n"
	}
	expectKept := func(way string, written string) {
		test.Helper()
		if !strings.Contains(written, words) || !strings.Contains(withoutBlanks(written), withoutBlanks(run.code)) {
			test.Errorf("%s lost the comment or its code:\n%s", way, written)
		}
	}

	root := partedCodeProject(test, fileName, place(comment))
	path := filepath.Join(root, fileName)
	output, code := runCohereInProcess(test, root, "--fix", "--format", fileName)
	once := readForTest(test, path)
	expectKept("--fix --format", once)
	if code != 1 || !strings.Contains(output, "may be meant for this code") ||
		!strings.Contains(output, "It covers only line") {
		test.Errorf("the run exited %d and should say at both ends what it left:\n%s", code, output)
	}
	if once == partedCodeSetup+place(comment) {
		test.Errorf("the file wasn't formatted, so nothing was parted:\n%s", once)
	}
	runCohereInProcess(test, root, "--fix", "--format", fileName)
	if twice := readForTest(test, path); twice != once {
		test.Errorf("a second run changed the file from\n%s\nto\n%s", once, twice)
	}

	root = partedCodeProject(test, fileName, place(comment))
	path = filepath.Join(root, fileName)
	runCohereInProcess(test, root, "--format-only", fileName)
	runCohereInProcess(test, root, "--fix", "--format", fileName)
	expectKept("--format-only and then --fix", readForTest(test, path))

	saved, _, _ := runCohereWithStdin(test, inProcessRun{}, root, partedCodeSetup+place(comment), "--fix", "--format",
		"--stdin-filepath", fileName)
	expectKept("an editor's save", saved)

	root = partedCodeProject(test, fileName, place(""))
	runCohereInProcess(test, root, "--fix", "--format", fileName)
	written := readForTest(test, filepath.Join(root, fileName))
	if strings.Contains(withoutBlanks(written), withoutBlanks(run.code)) {
		test.Errorf("without its comment the code wasn't fixed, so the row shows nothing:\n%s", written)
	}
}

// TestAStaleDisableOverALongFunctionIsStillTakenOut is the other side: the comment goes by itself, and the rest of the
// function is fixed, in one run.
func TestAStaleDisableOverALongFunctionIsStillTakenOut(test *testing.T) {
	test.Parallel()
	root := partedCodeProject(test, "Probe.ts", "// cohere-disable-next-line no-debugger -- kept on purpose\n"+
		"export function long(): number {\n    const first = Date.now();\n\n    debugger;\n    return first;\n}\n")
	output, code := runCohereInProcess(test, root, "--fix", "--format", "Probe.ts")
	want := partedCodeSetup + "export function long(): number {\n    const first = Date.now();\n\n    return " +
		"first;\n}\n"
	if written := readForTest(test, filepath.Join(root, "Probe.ts")); code != 0 || written != want {
		test.Errorf("the run exited %d and wrote\n%s\nwant\n%s\noutput:\n%s", code, written, want, output)
	}
}

// TestFormattingAddsNoBlankLineToAStatement is what lets a blank line say that two pieces of code never shared a line
// (program.statementReach): a statement on one line is broken up with no blank line in it, class members and chained
// calls among them.
func TestFormattingAddsNoBlankLineToAStatement(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"class members": "export class Holder { first = 1; second(): number { return this.first; } static third = 2; " +
			"static { Holder.third = 3; } get fourth(): number { return 4; } constructor() { this.first = 2; } }",
		"a class expression": "export const holder = class { first = 1; second(): void {} third(): void {} };",
		"interface members": "export interface Holder { first: number; second(): void; third: { fourth: string; " +
			"fifth: string }; new (): Holder; [name: string]: unknown }",
		"an enumeration": "export enum Holder { First = 'a long value to break on', Second = 'another long value', " +
			"Third = 'and one more long value' }",
		"a namespace": "export namespace Holder { export const first = 1; export function second(): void {} " +
			"export class Third {} }",
		"a chain": "export const chained = [width].map((one) => one + 1).filter((one) => one > 2).map(function(one) " +
			"{ const two = one; return two; }).flatMap((one) => [one, one]).join(' and ');",
		"a chain of computed calls": "export const chained = Promise.resolve(width).then((one) => { if(one) { " +
			"return 1; } " +
			"return 2; }).catch(() => 3).finally(() => { Date.now(); });",
		"a switch": "switch(width) { case 1: { Date.now(); break; } case 2: Date.now(); break; default: Date.now(); }",
		"a try":    "try { Date.now(); } catch(error) { Date.now(); throw error; } finally { Date.now(); }",
		"a function with directives": "export function first(): void { 'use strict'; const one = 1; function two(): " +
			"void {} " +
			"class Three {} two(); new Three(); Date.now() + one; }",
		"an object with methods": "export const holder = { first() { return 1; }, get second() { return 2; }, " +
			"third: function() { return 3; }, fourth: class { fifth = 1; sixth(): void {} } };",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := partedCodeProject(test, "Probe.ts", source+"\n")
			output, code := runCohereInProcess(test, root, "--format-only", "Probe.ts")
			written := strings.TrimPrefix(readForTest(test, filepath.Join(root, "Probe.ts")), partedCodeSetup)
			if code != 0 || strings.Count(written, "\n") < 2 {
				test.Fatalf("the statement wasn't broken up, exit %d:\n%s\noutput:\n%s", code, written, output)
			}
			if strings.Contains(written, "\n\n") {
				test.Errorf("a blank line was added inside the statement:\n%s", written)
			}
		})
	}
}
