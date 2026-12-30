//go:build cohere_rules

package driver

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// movedCodeRow is one source where a rule's fix meets a disable comment in use.
type movedCodeRow struct {
	name, fileName string
	// rules is the settings of the fixing rules and of the silenced one, and silenced its name.
	rules, silenced string
	source          string
	// fixed is what a run with fixes leaves, or empty where it changes nothing.
	fixed string
	// saved is what an editor's save leaves, where a rule that needs types finds its comment stale only in a run.
	saved string
	// held is the rule whose fix isn't made, or in a row whose fixes are made the one a check holds a fix of, and empty
	// where every fix is made. says is how the reason starts.
	held, says string
	// isMetLater is whether the fix is first offered over what another has written, which no check can see.
	isMetLater bool
}

const (
	movedCodeWould = "not fixed: the fix would move the code on line "
	movedCodeMay   = "not fixed: the fix may move the code on line "
	movedCard      = "interface CardProperties {\n    title: string;\n}\n" +
		"function Card(properties: CardProperties) {\n    return <p>{properties.title}</p>;\n}\n"
	movedSums     = "first = second;\nsecond += first;\nexport const sum = first + second;\n"
	movedLongCall = "find(text, ['title', 'author', 'publisher', 'edition', 'language', 'subjectsOfTheBook']).then("
	movedReduce   = "export function count(rows: string[]): object {\n    return rows.reduce(\n" +
		"        function(all, row) {\n            return { ...all, [row]: 1 };\n        },\n" +
		"        {} as Record<string, any>, // cohere-disable-line @typescript-eslint/no-explicit-any -- why\n" +
		"    );\n}\n"
	movedReads = "\nexport function read(stats: Stats): string {\n    return readFileSync(String(stats.size));\n}\n"
)

// heldMoveRows is each fix that would part the comment from its code.
func heldMoveRows() []movedCodeRow {
	const separate = `"@typescript-eslint/consistent-type-imports":["error",{"fixStyle":"separate-type-imports"}]`
	// restricted reports the whole import, so each half of one made into two.
	const restricted = `,"no-restricted-imports":["error",{"paths":["node:fs"]}]`
	return []movedCodeRow{
		{name: "types exported apart", fileName: "Probe.tsx",
			rules:    `"@typescript-eslint/consistent-type-exports":"error"`,
			silenced: "structure/react-component-no-separate-named-export",
			source: movedCard + "// cohere-disable-next-line SILENCED -- kept on purpose\n" +
				"export { Card, CardProperties };\n",
			held: "@typescript-eslint/consistent-type-exports", says: movedCodeWould + "8 "},
		{name: "variables sorted", rules: `"sort-vars":"error","one-var":"off"`,
			silenced: "@typescript-eslint/no-inferrable-types",
			source: "let second: number = 2, // cohere-disable-line SILENCED -- kept on purpose\n    first = 1;\n" +
				"first += second;\nsecond += first;\nexport const sum = first + second;\n",
			held: "sort-vars", says: movedCodeWould + "1 "},
		{name: "types imported apart, a silenced rule that needs types", rules: separate,
			silenced: "@typescript-eslint/no-unused-vars",
			source: "// cohere-disable-next-line SILENCED -- kept on purpose\n" +
				"import { existsSync, readFileSync, Stats } from 'node:fs';\n" + movedReads,
			held: "@typescript-eslint/consistent-type-imports", says: movedCodeWould + "2 "},
		{name: "a silenced import made into two, its comment above", rules: separate + restricted,
			silenced: "no-debugger",
			source: "// cohere-disable-next-line no-restricted-imports -- kept on purpose\n" +
				"import { readFileSync, Stats } from 'node:fs';\n" + movedReads,
			held: "@typescript-eslint/consistent-type-imports", says: movedCodeWould + "2 "},
		{name: "a silenced import made into two, its comment behind", rules: separate + restricted,
			silenced: "no-debugger",
			source: "import { readFileSync, Stats } from 'node:fs'; // cohere-disable-line no-restricted-imports -- " +
				"kept on purpose\n" + movedReads,
			held: "@typescript-eslint/consistent-type-imports", says: movedCodeMay + "1 "},
		{name: "a name spelled as its module, imported as a type apart", rules: separate +
			`,"no-restricted-imports":["error",{"paths":["paint"]}]`, silenced: "no-debugger",
			source: "import { paint, tint } from 'paint'; // cohere-disable-line no-restricted-imports -- why\n" +
				"\nexport function show(value: paint): string {\n    return tint(value);\n}\n",
			held: "@typescript-eslint/consistent-type-imports", says: movedCodeMay + "1 "},
		{name: "a default import spelled as its module, imported as a type apart", rules: separate +
			`,"no-restricted-imports":["error",{"paths":["paint"]}]`, silenced: "no-debugger",
			source: "import paint, { tint } from 'paint'; // cohere-disable-line no-restricted-imports -- why\n" +
				"\nexport function show(value: paint): string {\n    return tint(value);\n}\n",
			held: "@typescript-eslint/consistent-type-imports", says: movedCodeMay + "1 "},
		{name: "the same, its comment above", rules: separate +
			`,"no-restricted-imports":["error",{"paths":["paint"]}]`, silenced: "no-debugger",
			source: "// cohere-disable-next-line no-restricted-imports -- why\n" +
				"import paint, { tint } from 'paint';\n" +
				"\nexport function show(value: paint): string {\n    return tint(value);\n}\n",
			held: "@typescript-eslint/consistent-type-imports", says: movedCodeMay + "2 "},
		{name: "variables sorted once another fix lets them be", rules: `"sort-vars":"error","no-undef-init":"error",` +
			`"one-var":"off"`, silenced: "@typescript-eslint/no-inferrable-types",
			source: "let second: number = 2, // cohere-disable-line SILENCED -- kept on purpose\n" +
				"    first: number | undefined = undefined;\n" + movedSums,
			fixed: "let second: number = 2, // cohere-disable-line SILENCED -- kept on purpose\n" +
				"    first: number | undefined;\n" + movedSums,
			held: "sort-vars", says: movedCodeWould + "1 ", isMetLater: true},
		{name: "the same, a silenced rule that needs types", rules: `"sort-vars":"error","no-undef-init":"error",` +
			`"one-var":"off"`, silenced: "@typescript-eslint/no-unused-vars",
			source: "let second = 2, // cohere-disable-line SILENCED -- kept on purpose\n" +
				"    first: number | undefined = undefined;\nfirst = 1;\nexport const sum = first;\n",
			fixed: "let second = 2, // cohere-disable-line SILENCED -- kept on purpose\n" +
				"    first: number | undefined;\nfirst = 1;\nexport const sum = first;\n",
			held: "sort-vars", says: movedCodeWould + "1 ", isMetLater: true},
		{name: "the names a finding is about taken to another line, its comment behind", rules: separate +
			`,"structure/consistency-require-organized-imports":"off"`,
			silenced: "nexus/consistency-require-sorted-named-imports",
			source: "import { readFileSync, Stats, Mode } from 'node:fs'; // cohere-disable-line SILENCED -- " +
				"kept on purpose\n" +
				movedReads + "export type Reading = Mode;\n",
			held: "@typescript-eslint/consistent-type-imports", says: movedCodeMay + "1 "},
		{name: "a type taken up to its call", rules: `"@typescript-eslint/prefer-reduce-type-parameter":"error"`,
			silenced: "@typescript-eslint/no-explicit-any", source: movedReduce,
			held: "@typescript-eslint/prefer-reduce-type-parameter", says: movedCodeMay + "6 "},
	}
}

// movedCodeProject is a project with row's source, or text in its place, and the name of its file.
func movedCodeProject(test *testing.T, row movedCodeRow, text string) (root string, fileName string) {
	test.Helper()
	fileName = row.fileName
	if fileName == "" {
		fileName = "Probe.ts"
	}
	namespaces := `"nexus/import-require-node-namespace":"off",`
	if strings.Contains(row.rules, "nexus/import-require-node-namespace") {
		namespaces = ""
	}
	root = realPathIn(test, test.TempDir(), ".")
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","jsx":"preserve","lib":["ES2022"],"types":[]},` +
			`"include":["*.ts","*.tsx"],"exclude":["Cohere.ts"]}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":"./Only.jsonc","rules":{` +
			namespaces + row.rules + `,"` + row.silenced + `":"error"}}`),
		"Only.jsonc": `{"format":{"tabWidth":4,"singleQuote":true,"printWidth":120,"ignore":[]}}`,
		"Node.d.ts": "declare module 'node:fs' {\n    export interface Stats {\n        size: number;\n    }\n" +
			"    export function readFileSync(path: string): string;\n" +
			"    export function existsSync(path: string): boolean;\n    export type Mode = 'a' | 'b';\n}\n",
		"Paint.d.ts": "declare module 'paint' {\n    export interface paint {\n        name: string;\n    }\n" +
			"    export default paint;\n    export function tint(value: paint): string;\n}\n",
		"Page.d.ts": "declare namespace JSX {\n    interface Element {}\n    interface IntrinsicElements {\n" +
			"        [name: string]: object;\n    }\n}\n",
		"React.d.ts": "declare module 'react' {\n    export function useState<Value>(first: Value): " +
			"[Value, (next: Value) => void];\n    export function useCallback<Callback>(callback: Callback, " +
			"keys: unknown[]): Callback;\n    export function useEffect(effect: () => void, keys: unknown[]): " +
			"void;\n}\n",
		fileName: text,
	})
	return root, fileName
}

// text is row's source with the silenced rule's name in its comment.
func (row movedCodeRow) text() string {
	return strings.ReplaceAll(row.source, "SILENCED", row.silenced)
}

// want is what a run with fixes leaves of row.
func (row movedCodeRow) want() string {
	if row.fixed == "" {
		return row.text()
	}
	return strings.ReplaceAll(row.fixed, "SILENCED", row.silenced)
}

// linesWith is each line of output with every one of words.
func linesWith(output string, words ...string) []string {
	return slices.DeleteFunc(strings.Split(output, "\n"), func(line string) bool {
		return slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(line, word) })
	})
}

// TestAFixThatWouldMoveSilencedCodeIsHeld: the comment and its code stay in place in every way to run, the fix's own
// finding says why once, and a second run says and does the same.
func TestAFixThatWouldMoveSilencedCodeIsHeld(test *testing.T) {
	test.Parallel()
	for _, row := range heldMoveRows() {
		for name, runs := range map[string][][]string{
			"fix":               {{"--fix", "--no-cache"}, {"--fix", "--no-cache"}},
			"plain":             {{}, {}},
			"unformatted":       {{"--fix", "--no-format"}},
			"fix after a check": {{"--no-fix"}, {"--fix"}, {"--fix"}},
			"a check, repeated": {{"--no-fix"}, {"--no-fix"}},
		} {
			test.Run(row.name+"/"+name, func(test *testing.T) {
				test.Parallel()
				root, fileName := movedCodeProject(test, row, row.text())
				for _, arguments := range runs {
					output, exitCode := runCohereInProcess(test, root, arguments...)
					got := readForTest(test, filepath.Join(root, fileName))
					if row.isMetLater && slices.Contains(arguments, "--no-fix") {
						continue
					}
					said := linesWith(output, "["+row.held+"/", row.says)
					if got != row.want() || len(said) != 1 || exitCode != 1 {
						test.Fatalf("cohere %s: exit %d, %d lines say the fix is held, and it left\n%s\nwant\n%s\n%s",
							strings.Join(arguments, " "), exitCode, len(said), got, row.want(), output)
					}
				}
			})
		}
		test.Run(row.name+"/an editor's save", func(test *testing.T) {
			test.Parallel()
			root, fileName := movedCodeProject(test, row, settledText)
			saved, said, exitCode := runCohereWithStdin(test, inProcessRun{}, root, row.text(), "--fix",
				"--stdin-filepath", fileName)
			if saved != row.want() || exitCode != 0 {
				test.Errorf("exit %d, and the save is answered with\n%s\nwant\n%s\n%s", exitCode, saved, row.want(),
					said)
			}
		})
	}
}

// madeMoveRows is each fix that meets a comment in use and leaves it over its code, or leaves it nothing to silence.
func madeMoveRows() []movedCodeRow {
	const typed = "no-implicit-coercion"
	return []movedCodeRow{
		{name: "the covered line written anew", rules: `"prefer-template":"error"`, silenced: typed,
			source: "export function labelled(count: number): string {\n    // cohere-disable-next-line SILENCED -- " +
				"kept on purpose\n    return '' + count;\n}\n",
			fixed: "export function labelled(count: number): string {\n    return `${count}`;\n}\n",
			saved: "export function labelled(count: number): string {\n    // cohere-disable-next-line " + typed +
				" -- kept on purpose\n    return `${count}`;\n}\n"},
		{name: "two rules' fixes on the covered line", rules: `"prefer-template":"error","prefer-const":"error"`,
			silenced: typed,
			source: "declare const count: number;\n// cohere-disable-next-line SILENCED -- kept on purpose\n" +
				"let label = 'is ' + !!count;\nexport const shown = label;\n",
			fixed: "declare const count: number;\n// cohere-disable-next-line SILENCED -- kept on purpose\n" +
				"const label = `is ${!!count}`;\nexport const shown = label;\n"},
		{name: "two rules' fixes, one of which would move the code", rules: `"sort-vars":"error","one-var":"error"`,
			silenced: "@typescript-eslint/no-inferrable-types",
			source: "let second: number = 2, // cohere-disable-line SILENCED -- kept on purpose\n    first = 1;\n" +
				"first += second;\nsecond += first;\nexport const sum = first + second;\n",
			fixed: "let second: number = 2; // cohere-disable-line SILENCED -- kept on purpose\nlet first = 1;\n" +
				"first += second;\nsecond += first;\nexport const sum = first + second;\n", held: "sort-vars"},
		{name: "the comment moved with its line", rules: `"no-else-return":"error"`, silenced: "no-debugger",
			source: "export function read(count: number): number {\n    if(count > 1) {\n        return 1;\n" +
				"    } else {\n" +
				"        // cohere-disable-next-line SILENCED -- kept on purpose\n        debugger;\n" +
				"        return count;\n    }\n}\n",
			fixed: "export function read(count: number): number {\n    if(count > 1) {\n        return 1;\n    }\n" +
				"    // cohere-disable-next-line SILENCED -- kept on purpose\n    debugger;\n    return count;\n}\n"},
		{name: "a fix above and one below", rules: `"prefer-template":"error"`, silenced: "no-debugger",
			source: "declare const count: number;\nexport const above = 'a' + count;\n" +
				"// cohere-disable-next-line SILENCED -- kept on purpose\ndebugger;\n" +
				"export const below = 'b' + count;\n",
			fixed: "declare const count: number;\nexport const above = `a${count}`;\n" +
				"// cohere-disable-next-line SILENCED -- kept on purpose\ndebugger;\n" +
				"export const below = `b${count}`;\n"},
		{name: "a stale name taken out of the comment", rules: `"no-debugger":"error"`, silenced: typed,
			source: "declare const count: number;\n" +
				"// cohere-disable-next-line no-debugger, SILENCED -- kept on purpose\n" +
				"export const shown = !!count;\n",
			fixed: "declare const count: number;\n// cohere-disable-next-line SILENCED -- kept on purpose\n" +
				"export const shown = !!count;\n"},
		{name: "the code deleted", rules: `"no-unused-labels":"error"`, silenced: "no-labels",
			source: "declare const count: number;\nexport const list: number[] = [];\n" +
				"// cohere-disable-next-line SILENCED -- kept on purpose\n" +
				"unused: for(const one of [count]) {\n    list.push(one);\n}\n",
			fixed: "declare const count: number;\nexport const list: number[] = [];\n" +
				"for(const one of [count]) {\n    list.push(one);\n}\n"},
		{name: "a stale comment beside a fix that moves its line", rules: `"sort-vars":"error","one-var":"off"`,
			silenced: "@typescript-eslint/no-inferrable-types",
			source: "let second = 2, // cohere-disable-line SILENCED -- kept on purpose\n    first = 1;\n" +
				"first += second;\nsecond += first;\nexport const sum = first + second;\n",
			fixed: "let first = 1,\n    second = 2;\nfirst += second;\nsecond += first;\n" +
				"export const sum = first + second;\n"},
		{name: "a component written anew, a callback's keys silenced in it", fileName: "Wizard.tsx",
			rules: `"nexus/consistency-no-multiline-arrow-function":"error",` +
				`"structure/react-component-no-separate-named-export":"error"`,
			silenced: "react-hooks/exhaustive-deps",
			source: "import { useCallback, useState } from 'react';\n\nconst stepNames = ['one', 'two'] as const;\n" +
				"const Wizard = (props: { onDone: (names: string[]) => void }) => {\n" +
				"    const [step, setStep] = useState(0);\n    const next = useCallback(() => {\n" +
				"        if(step === stepNames.length - 1) {\n            props.onDone([...stepNames]);\n" +
				"            return;\n        }\n        setStep(step + 1);\n" +
				"        // cohere-disable-next-line SILENCED -- onDone is new on each render\n    }, [step]);\n" +
				"    return <button onClick={next}>{stepNames[step]}</button>;\n};\nexport { Wizard };\n",
			fixed: "import { useCallback, useState } from 'react';\n\nconst stepNames = ['one', 'two'] as const;\n" +
				"export const Wizard = function(props: { onDone: (names: string[]) => void }) {\n" +
				"    const [step, setStep] = useState(0);\n    const next = useCallback(function() {\n" +
				"        if(step === stepNames.length - 1) {\n            props.onDone([...stepNames]);\n" +
				"            return;\n        }\n        setStep(step + 1);\n" +
				"        // cohere-disable-next-line SILENCED -- onDone is new on each render\n    }, [step]);\n" +
				"    return <button onClick={next}>{stepNames[step]}</button>;\n};\n\n"},
		{name: "a callback on a line that formatting broke", fileName: "Search.tsx",
			rules:    `"nexus/consistency-no-multiline-arrow-function":"error","arrow-body-style":"off"`,
			silenced: "@typescript-eslint/no-floating-promises",
			source: "import { useEffect, useState } from 'react';\n\ntype Result = { id: string; title: string };\n" +
				"export function Search({ find }: { find: (text: string) => Promise<Result[]> }) {\n" +
				"    const [text, setText] = useState(''), [results, setResults] = useState<Array<Result>>([]);\n" +
				"    useEffect(() => {\n        // cohere-disable-next-line SILENCED -- the last answer wins\n" +
				"        find(text).then((found) => { return setResults(found); });\n    }, [find, text]);\n" +
				"    return <p>{text}{results.length}</p>;\n}\n",
			fixed: "import { useEffect, useState } from 'react';\n\ntype Result = { id: string; title: string };\n" +
				"export function Search({ find }: { find: (text: string) => Promise<Result[]> }) {\n" +
				"    const [text, setText] = useState('');\n" +
				"    const [results, setResults] = useState<Result[]>([]);\n    useEffect(\n        function() {\n" +
				"            // cohere-disable-next-line SILENCED -- the last answer wins\n" +
				"            find(text).then(function(found) {\n                setResults(found);\n            });\n" +
				"        },\n        [find, text],\n    );\n    return (\n        <p>\n            {text}\n" +
				"            {results.length}\n        </p>\n    );\n}\n"},
		{name: "a callback on a line that its fix makes too long, which is formatted again", fileName: "Search.tsx",
			rules: `"arrow-body-style":"off"`, silenced: "@typescript-eslint/no-floating-promises",
			source: "import { useEffect, useState } from 'react';\n\n" +
				"export function Search({ find }: { find: (text: string, fields: string[]) => Promise<string> }) {\n" +
				"    const [text, setText] = useState('');\n    useEffect(() => {\n" +
				"        // cohere-disable-next-line SILENCED -- the last answer wins\n        " + movedLongCall +
				"(found) => { setText(found); });\n    }, [find, text]);\n    return <p>{text}</p>;\n}\n",
			fixed: "import { useEffect, useState } from 'react';\n\n" +
				"export function Search({ find }: { find: (text: string, fields: string[]) => Promise<string> }) {\n" +
				"    const [text, setText] = useState('');\n    useEffect(\n        function() {\n" +
				"            // cohere-disable-next-line SILENCED -- the last answer wins\n" +
				"            " + movedLongCall + "\n                function(found) {\n" +
				"                    setText(found);\n                },\n" +
				"            );\n        },\n        [find, text],\n    );\n    return <p>{text}</p>;\n}\n"},
		{name: "an arrow's line written anew, the finding gone", rules: `"no-alert":"error"`,
			silenced: "arrow-body-style",
			source: "export const twice = (rows: number[]) =>\n    // cohere-disable-next-line SILENCED -- a note\n" +
				"    rows.map((row) => { return row * 2; });\n",
			fixed: "export const twice = (rows: number[]) =>\n    rows.map(function(row) {\n        return row * 2;\n" +
				"    });\n"},
		{name: "an arrow in a chain, over several lines", rules: `"no-alert":"error"`, silenced: "arrow-body-style",
			source: "const doubled = [1, 2]\n    // cohere-disable-next-line SILENCED -- kept long on purpose\n" +
				"    .map((x) => {\n        return x * 18;\n    })\n    .filter((x) => {\n        return x !== 17;\n" +
				"    });\nexport { doubled };\n",
			fixed: "const doubled = [1, 2]\n    .map(function(x) {\n        return x * 18;\n    })\n" +
				"    .filter(function(x) {\n        return x !== 17;\n    });\nexport { doubled };\n"},
		{name: "an else taken off above two lines that are the same", rules: `"no-else-return":"error"`,
			silenced: "no-bitwise",
			source: movedElse("    if(seed > 4) {\n        return seed;\n    } else {\n" +
				"        String(seed);\n    }\n"),
			fixed: movedElse("    if(seed > 4) {\n        return seed;\n    }\n    String(seed);\n\n")},
		{name: "two fields whose types go to their values", rules: `"no-alert":"error"`,
			silenced: "@typescript-eslint/no-explicit-any",
			source: "export class Cache {\n    // cohere-disable-next-line SILENCED -- why\n" +
				"    private readonly values: Map<string, any> = new Map();\n" +
				"    // cohere-disable-next-line SILENCED -- why\n" +
				"    private readonly older: Map<string, any> = new Map();\n    size() {\n" +
				"        return this.values.size + this.older.size;\n    }\n}\n",
			fixed: "export class Cache {\n    // cohere-disable-next-line SILENCED -- why\n" +
				"    private readonly values = new Map<string, any>();\n" +
				"    // cohere-disable-next-line SILENCED -- why\n" +
				"    private readonly older = new Map<string, any>();\n    size() {\n" +
				"        return this.values.size + this.older.size;\n    }\n}\n"},
		{name: "the first of two such fields", rules: `"no-alert":"error"`,
			silenced: "@typescript-eslint/no-explicit-any",
			source: "export class Cache {\n    // cohere-disable-next-line SILENCED -- why\n" +
				"    private readonly values: Map<string, any> = new Map();\n" +
				"    private readonly older: Map<string, any> = new Map();\n    size() {\n" +
				"        return this.values.size + this.older.size;\n    }\n}\n",
			fixed: "export class Cache {\n    // cohere-disable-next-line SILENCED -- why\n" +
				"    private readonly values = new Map<string, any>();\n" +
				"    private readonly older = new Map<string, any>();\n    size() {\n" +
				"        return this.values.size + this.older.size;\n    }\n}\n"},
		{name: "one such field alone", rules: `"no-alert":"error"`,
			silenced: "@typescript-eslint/no-explicit-any",
			source: "export class Cache {\n    // cohere-disable-next-line SILENCED -- why\n" +
				"    private readonly values: Map<string, any> = new Map();\n    size() {\n" +
				"        return this.values.size;\n    }\n}\n",
			fixed: "export class Cache {\n    // cohere-disable-next-line SILENCED -- why\n" +
				"    private readonly values = new Map<string, any>();\n    size() {\n" +
				"        return this.values.size;\n    }\n}\n"},
		{name: "two assertions that go to their calls", rules: `"no-alert":"error"`,
			silenced: "@typescript-eslint/no-explicit-any",
			source: "export function count(rows: string[]): object[] {\n" +
				"    // cohere-disable-next-line SILENCED -- why\n" +
				"    const one = rows.reduce((all, row) => ({ ...all, [row]: 1 }), {} as Record<string, any>);\n" +
				"    // cohere-disable-next-line SILENCED -- why\n" +
				"    const two = rows.reduce((all, row) => ({ ...all, [row]: 2 }), {} as Record<string, any>);\n" +
				"    return [one, two];\n}\n",
			fixed: "export function count(rows: string[]): object[] {\n" +
				"    // cohere-disable-next-line SILENCED -- why\n" +
				"    const one = rows.reduce<Record<string, any>>((all, row) => ({ ...all, [row]: 1 }), {});\n" +
				"    // cohere-disable-next-line SILENCED -- why\n" +
				"    const two = rows.reduce<Record<string, any>>((all, row) => ({ ...all, [row]: 2 }), {});\n" +
				"    return [one, two];\n}\n"},
		{name: "a type taken out that a fix elsewhere writes again where it stood", rules: `"no-alert":"error"`,
			silenced: "@typescript-eslint/no-explicit-any",
			source: "export class Service {\n    // cohere-disable-next-line SILENCED -- why\n" +
				"    constructor(repository: any, public readonly name: string = 'service') {\n" +
				"        String(repository);\n    }\n}\n" +
				"export const lengths = ['one'].map((name: string) => {\n    return name.length;\n});\n",
			fixed: "export class Service {\n    // cohere-disable-next-line SILENCED -- why\n" +
				"    constructor(repository: any, public readonly name = 'service') {\n" +
				"        String(repository);\n    }\n}\n" +
				"export const lengths = ['one'].map(function(name: string) {\n    return name.length;\n" +
				"});\n"},
		{name: "an else taken off below two lines that are the same", rules: `"no-else-return":"error"`,
			silenced: "no-bitwise",
			source:   movedElseBelow("        }\n        else {\n            String(seed);\n        }\n"),
			fixed:    movedElseBelow("        }\n\n        String(seed);\n")},
		{name: "a hook written anew, a callback's keys silenced in it", fileName: "Steps.tsx",
			rules: `"no-alert":"error"`, silenced: "react-hooks/exhaustive-deps",
			source: movedSteps("const useSteps = (props: { onDone: (step: number) => void }) => {",
				"    return { step, next };\n};\nexport { useSteps };\n"),
			fixed: movedSteps("const useSteps = function(props: { onDone: (step: number) => void }) {",
				"    return { step, next };\n};\nexport { useSteps };\n")},
		{name: "an export written on a function, a callback's keys silenced in it", fileName: "Steps.tsx",
			rules: `"no-alert":"error"`, silenced: "react-hooks/exhaustive-deps",
			source: movedSteps("function Steps(props: { onDone: (step: number) => void }) {",
				"    return <button onClick={next}>{step}</button>;\n}\nexport { Steps };\n"),
			fixed: movedSteps("export function Steps(props: { onDone: (step: number) => void }) {",
				"    return <button onClick={next}>{step}</button>;\n}\n\n")},
	}
}

// movedElse is a function that starts with opening and has the same silenced line twice behind it.
func movedElse(opening string) string {
	return "export function read(seed: number): number {\n" + opening + "    for(const one of [seed]) {\n" +
		"        // cohere-disable-next-line SILENCED -- whole\n        String(seed | 0);\n        String(one);\n" +
		"    }\n    // cohere-disable-next-line SILENCED -- whole\n    String(seed | 0);\n    return seed;\n}\n"
}

// movedElseBelow is a function with the same silenced line twice, the second over an if that ends with closing.
func movedElseBelow(closing string) string {
	const silenced = "    // cohere-disable-next-line SILENCED -- why\n    if(seed !== (90 | 0)) {\n"
	return "export function read(seed: number): number | undefined {\n" + silenced + "        String(seed);\n    }\n" +
		silenced + "        if(seed > 3) {\n            return seed;\n" + closing + "    }\n    return undefined;\n}\n"
}

// movedSteps is a function that starts with opening and ends with closing, with a callback whose keys are silenced.
func movedSteps(opening string, closing string) string {
	return "import { useCallback, useState } from 'react';\n\n" + opening + "\n" +
		"    const [step, setStep] = useState(0);\n    const next = useCallback(function() {\n" +
		"        props.onDone(step);\n        setStep(step + 1);\n" +
		"        // cohere-disable-next-line SILENCED -- why\n    }, [step]);\n" + closing
}

// TestAFixHeldInALaterTextIsSaid: a fix first held in what formatting printed is said by the run that held it, which
// then fails as the next one does. One held before its file was formatted, or fixed otherwise, is said where it stands
// in the file the run leaves.
func TestAFixHeldInALaterTextIsSaid(test *testing.T) {
	test.Parallel()
	const twice = "export const twice = (rows: number[]) =>\n    rows.map((row) => /* kept */ "
	const owns = "export function owns(value: object, key: string): boolean "
	const picks = "export function pick(isFirst: boolean): number {\n    if(isFirst) {\n        return 1;\n"
	const isOwned = "return Object.prototype.hasOwnProperty.call(value, key);"
	for _, row := range []struct{ name, source, want, says string }{
		{"a comment it would delete", twice + "{ return row * 2; });\n",
			twice + "{\n        return row * 2;\n    });\n",
			"Held.ts:2:14 - Use a regular function"},
		{"a type error it would leave", owns + "{ " + isOwned + " }\n", owns + "{\n    " + isOwned + "\n}\n",
			"Held.ts:2:12 - Use 'Object.hasOwn()'"},
		{"silenced code it would move", owns + "{ return key in value; }\n" + movedReduce,
			owns + "{\n    return key in value;\n}\n" + movedReduce, "Held.ts:9:9 - "},
		{"silenced code it would move, under an else another fix took off",
			picks + "    } else {\n        String(1);\n        return 2;\n    }\n}\n" + movedReduce,
			picks + "    }\n    String(1);\n    return 2;\n}\n" + movedReduce, "Held.ts:13:9 - "},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeGuardedProject(test, map[string]string{
				"Held.ts": settledText,
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{"prefer-object-has-own":"error",` +
					`"nexus/consistency-no-multiline-arrow-function":"error","arrow-body-style":"off",` +
					`"@typescript-eslint/prefer-reduce-type-parameter":"error",` +
					`"@typescript-eslint/no-explicit-any":"error"}}`),
			})
			runCohereInProcess(test, root, "--fix")
			writeTree(test, root, map[string]string{"Held.ts": row.source})
			for _, run := range []string{"first", "second"} {
				output, exitCode := runCohereInProcess(test, root, "--fix")
				said := linesWith(output, row.says, "not fixed: ")
				if _, reason, isMoved := strings.Cut(output, "move the code on line "); isMoved &&
					!strings.HasPrefix(reason, strings.Split(row.says, ":")[1]+" ") {
					test.Errorf("the %s --fix names line %s", run, reason[:1])
				}
				got := readForTest(test, filepath.Join(root, "Held.ts"))
				if got != row.want || len(said) != 1 || exitCode != 1 {
					test.Errorf("the %s --fix ended with %d, said it %d times and left\n%s\n%s", run, exitCode,
						len(said), got, output)
				}
			}
		})
	}
}

// TestAHeldMoveSaysWhyFromSavedFindings: a run with fixes that takes a file's findings from an earlier check holds the
// same fix and says the same. The project is formatted first, since a run that formats its tsconfig takes none.
func TestAHeldMoveSaysWhyFromSavedFindings(test *testing.T) {
	test.Parallel()
	for _, row := range heldMoveRows() {
		if row.isMetLater {
			continue
		}
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root, fileName := movedCodeProject(test, row, row.text())
			runInProcess(test, root, nil, "--format-only")
			runInProcess(test, root, nil, "--no-fix")
			output, exitCode := runInProcess(test, root, nil, "--fix", "--json")
			if replayed := summaryOfRun(test, output).Cache.FilesReplayed; replayed == 0 {
				test.Fatalf("no file's findings were taken from the check:\n%s", output)
			}
			held := heldFindingsIn(test, output)[fileName+" "+row.held]
			got := readForTest(test, filepath.Join(root, fileName))
			if reason := "not fixed: " + held.FixHeld.Reason; !strings.HasPrefix(reason, row.says) || exitCode != 1 ||
				got != row.want() {
				test.Errorf("exit %d, held for %q, and it left\n%s\n%s", exitCode, reason, got, output)
			}
		})
	}
}

// TestAFixThatLeavesSilencedCodeInPlaceIsMade: the fix lands, says nothing of being held, and a comment goes only
// where it has nothing left to silence. A second run changes nothing, and a check holds none either,
// but for the one a row names.
func TestAFixThatLeavesSilencedCodeInPlaceIsMade(test *testing.T) {
	test.Parallel()
	for _, row := range madeMoveRows() {
		for name, runs := range map[string][][]string{
			"fix":               {{"--fix", "--no-cache"}, {"--fix", "--no-cache"}},
			"fix after a check": {{"--no-fix"}, {"--fix"}, {"--fix"}},
		} {
			test.Run(row.name+"/"+name, func(test *testing.T) {
				test.Parallel()
				root, fileName := movedCodeProject(test, row, row.text())
				for _, arguments := range runs {
					output, _ := runCohereInProcess(test, root, arguments...)
					want, isHeld := row.want(), false
					if arguments[0] != "--fix" {
						want, isHeld = row.text(), row.held != ""
					}
					got := readForTest(test, filepath.Join(root, fileName))
					if held := linesWith(output, "move the code on line"); got != want || len(held) > 0 != isHeld {
						test.Fatalf("cohere %s left\n%s\nwant\n%s\n%s", strings.Join(arguments, " "), got, want, output)
					}
				}
			})
		}
		test.Run(row.name+"/an editor's save", func(test *testing.T) {
			test.Parallel()
			root, fileName := movedCodeProject(test, row, settledText)
			saved, said, exitCode := runCohereWithStdin(test, inProcessRun{}, root, row.text(), "--fix",
				"--stdin-filepath", fileName)
			if want := cmp.Or(row.saved, row.want()); saved != want || exitCode != 0 {
				test.Errorf("exit %d, and the save is answered with\n%s\nwant\n%s\n%s", exitCode, saved, want, said)
			}
		})
	}
}

// TestAHeldMoveOfAWarningIsSaidAndDoesNotFail: a finding that never failed a run doesn't once its fix is held, and it
// is still said.
func TestAHeldMoveOfAWarningIsSaidAndDoesNotFail(test *testing.T) {
	test.Parallel()
	row := heldMoveRows()[1]
	row.rules = strings.Replace(row.rules, `"sort-vars":"error"`, `"sort-vars":"warn"`, 1)
	for _, arguments := range [][]string{{"--fix"}, {}, {"--no-fix"}} {
		test.Run(strings.Join(append([]string{"cohere"}, arguments...), " "), func(test *testing.T) {
			test.Parallel()
			root, fileName := movedCodeProject(test, row, row.text())
			writeTree(test, root, map[string]string{"Page.d.ts": "export {};\n"})
			// The settings are formatted first, so a check has nothing else to find.
			runCohereInProcess(test, root, "--format-only")
			output, exitCode := runCohereInProcess(test, root, arguments...)
			if said := linesWith(output, "[sort-vars/", movedCodeWould); exitCode != 0 || len(said) != 1 ||
				readForTest(test, filepath.Join(root, fileName)) != row.want() {
				test.Errorf("exit %d, said %d times:\n%s", exitCode, len(said), output)
			}
		})
	}
}

// TestAHeldMoveIsCountedInJson: `--json` has the reason beside the finding and counts the repair held.
func TestAHeldMoveIsCountedInJson(test *testing.T) {
	test.Parallel()
	row := heldMoveRows()[0]
	for _, arguments := range [][]string{{"--fix", "--json"}, {"--no-fix", "--json"}} {
		root, fileName := movedCodeProject(test, row, row.text())
		output, _ := runInProcess(test, root, nil, arguments...)
		held := heldFindingsIn(test, output)[fileName+" "+row.held]
		if held.FixHeld.Reason != "the fix would move the code on line 8 to a line its disable comment doesn't cover, "+
			"so make it by hand and take the comment along" || summaryOfRun(test, output).RepairsHeld != 1 {
			test.Errorf("cohere %s: the finding's held fix is %+v\n%s", strings.Join(arguments, " "), held, output)
		}
	}
}

// TestAUsedCommentStaysOverItsCodeWhateverTheRule: three rules that each keep a disable comment themselves. The shared
// judgement keeps it with any of their own checks taken out, so a rule that forgets one can't lose it.
func TestAUsedCommentStaysOverItsCodeWhateverTheRule(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ name, rules, silenced, above, covered, below string }{
		{"a run of line comments folded into one block", `"nexus/consistency-no-long-line-comment":"error"`,
			"no-debugger", "// one\n// two\n// three\n// four\n// five\n", "debugger;\n", "export const one = 1;\n"},
		{"two imports of one module joined", `"structure/consistency-require-organized-imports":"error"`,
			"@typescript-eslint/no-unused-vars", "", "import { existsSync } from 'node:fs';\n",
			"// a note\nimport { readFileSync } from 'node:fs';\n\nexport const read = readFileSync('one');\n"},
		{"an interface made a function type", `"@typescript-eslint/prefer-function-type":"error"`,
			"@typescript-eslint/no-explicit-any", "", "interface Reader<Book = any> {\n",
			"    (book: Book): string; // reads one\n}\nexport const read: Reader = String;\n"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			pair := "// cohere-disable-next-line " + row.silenced + " -- kept on purpose\n" + row.covered
			root, fileName := movedCodeProject(test, movedCodeRow{rules: row.rules, silenced: row.silenced},
				row.above+pair+row.below)
			for _, run := range []string{"first", "second"} {
				output, _ := runCohereInProcess(test, root, "--fix", "--no-cache", "--no-format")
				if got := readForTest(test, filepath.Join(root, fileName)); !strings.Contains(got, pair) {
					test.Fatalf("the %s --fix parted the comment from its code:\n%s\n%s", run, got, output)
				}
			}
		})
	}
}

// TestAFixIsHeldForItsCommentWhereTheGuardHoldsAnother: a file with a fix that leaves a type error is fixed again
// without it. The variables another fix lets be sorted then still stay, though the silenced rule needs types.
func TestAFixIsHeldForItsCommentWhereTheGuardHoldsAnother(test *testing.T) {
	test.Parallel()
	const opening = "let second = 2, // cohere-disable-line @typescript-eslint/no-unused-vars -- kept on purpose\n" +
		"    first: number | undefined"
	const closing = ";\nfirst = 1;\nexport const sum = first;\n"
	root := writeGuardedProject(test, map[string]string{
		"Owns.ts": opening + " = undefined" + closing + guardedOwnsFormatted,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{"prefer-object-has-own":"error",` +
			`"sort-vars":"error","no-undef-init":"error","one-var":"off",` +
			`"@typescript-eslint/no-unused-vars":"error"}}`),
	})
	for _, run := range []string{"first", "second"} {
		output, _ := runCohereInProcess(test, root, "--fix", "--no-cache", "--no-format")
		if got := readForTest(test, filepath.Join(root, "Owns.ts")); got != opening+closing+guardedOwnsFormatted ||
			len(linesWith(output, "TS2550")) == 0 {
			test.Fatalf("the %s --fix left\n%s\n%s", run, got, output)
		}
	}
}
