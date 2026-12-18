package structure

// Rows for structure/react-component-no-compiler-bailout: one for each reason it reports, the covered and the
// undecided verdicts, and each place it stays silent.
//
// Every row's subject was run through babel-plugin-react-compiler 1.0.0 with the options Next hands it (infer
// mode, panicThreshold none) before its answer was pinned: each reported row bails there for the reason the row
// names, each covered row bails for its validator's category, the compiled row compiles, and each row silent for
// where it sits (the compiler off, a server component) bails there, so its silence is the gate's. A row whose
// upstream log reads otherwise says so.

import (
	"crypto/sha256"
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"

	// The default-on validators share their findings with hir.Compilation from the react rules' package, as every
	// binary linking the registry has them; without it every verdict here would be undecided for want of them.
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/react"
)

// The rule's message ids, as the rows name them.
const (
	compilerBailoutTodoId        = "compilerTodo"
	compilerBailoutOptOutId      = "compilerOptOut"
	compilerBailoutSuppressionId = "compilerSuppression"
)

// compilerBailoutSubject is the file each row judges unless it names another: a module no App Router entry
// reaches, which Next would compile wherever it bundled it.
const compilerBailoutSubject = "components/Receipt.tsx"

// compilerBailoutOn is next.config turning the compiler on as Structure's NextConfiguration does.
const compilerBailoutOn = "export default { reactCompiler: true };\n"

// compilerBailoutNoConfiguration is a row's configuration when the project has no next.config, as api has none.
const compilerBailoutNoConfiguration = "-"

// compilerBailoutReact declares the React the rows import.
const compilerBailoutReact = `declare module 'react' {
    export function useState<T>(initial: T): [T, (next: T) => void];
    export function memo<T>(component: T): T;
}
`

// compilerBailoutCoverNote is the note a covered validator's reason records, naming the rule that reports it.
func compilerBailoutCoverNote(cover string) string {
	return reactComponentNoCompilerBailoutCoveredNotePrefix + cover
}

// compilerBailoutRow is one program and what the rule says of its subject.
type compilerBailoutRow struct {
	name string
	// configuration is next.config.ts's text: compilerBailoutOn when empty, none for compilerBailoutNoConfiguration.
	configuration string
	// subject is the judged file's name, compilerBailoutSubject when empty.
	subject string
	source  string
	// files are the program's other files.
	files map[string]string
	// reported are the names each finding covers, in order, and ids the message of each.
	reported []string
	ids      []string
	// reason is text the first finding's message holds.
	reason string
	// notes are the notes the rule records and how often, each by its key or, for an undecided site, the key's
	// opening.
	notes map[string]int
}

// compilerBailoutReceiptTodo is a component holding a `try` with a `finally`, which upstream hasn't implemented.
const compilerBailoutReceiptTodo = `export function Receipt(properties: { compute: () => number; done: () => void }) {
    let total = 0;
    try {
        total = properties.compute();
    } catch (error) {
        total = -1;
    } finally {
        properties.done();
    }
    return <p>{total}</p>;
}
`

// compilerBailoutPage is an App Router page rendering the subject's component, a server component.
const compilerBailoutPage = "import { Receipt } from '../components/Receipt';\n" +
	"export default function Page() {\n    return <Receipt compute={() => 1} done={() => {}} />;\n}\n"

// compilerBailoutRows are the rule's rows.
var compilerBailoutRows = []compilerBailoutRow{
	// The Todo families measured on the house's trees, each reported with upstream's reason.
	{
		name:     "a try with a finally",
		source:   compilerBailoutReceiptTodo,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Handle TryStatement with a finalizer ('finally') clause (line 3)",
	},
	{
		name: "a try without a catch",
		source: `export function Receipt(properties: { compute: () => number; done: () => void }) {
    let total = 0;
    try {
        total = properties.compute();
    } finally {
        properties.done();
    }
    return <p>{total}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Handle TryStatement without a catch clause",
	},
	{
		name: "a throw inside a try",
		source: `export function Receipt(properties: { compute: () => number }) {
    let total = 0;
    try {
        total = properties.compute();
        if (total < 0) {
            throw new Error('negative');
        }
    } catch (error) {
        total = -1;
    }
    return <p>{total}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Support ThrowStatement inside of try/catch",
	},
	{
		name: "a value block inside a try",
		source: `export function Receipt(properties: { fallback: boolean; compute: () => number }) {
    let total = 0;
    try {
        total = properties.fallback ? properties.compute() : 1;
    } catch (error) {
        total = -1;
    }
    return <p>{total}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Support value blocks (conditional, logical, optional chaining, etc) within a try/catch statement",
	},
	{
		name: "a computed object key",
		source: `export function Receipt(properties: { wide: boolean; total: number }) {
    const widths = { [properties.wide ? 'wide' : 'narrow']: properties.total };
    return <p>{JSON.stringify(widths)}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Expected Identifier, got ConditionalExpression key in ObjectExpression",
	},
	{
		name: "a logical assignment",
		source: `export function Receipt(properties: { label: string }) {
    let label = properties.label;
    label ||= 'none';
    return <p>{label}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Handle ||= operators in AssignmentExpression",
	},
	{
		name: "a tagged template with an interpolation",
		source: "export function Receipt(properties: { label: string }) {\n" +
			"    const label = String.raw`total: ${properties.label}`;\n" +
			"    return <p>{label}</p>;\n}\n",
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Handle tagged template with interpolations",
	},
	{
		name: "a getter in an object literal",
		source: `export function Receipt(properties: { label: string }) {
    const view = {
        get label() {
            return properties.label;
        },
    };
    return <p>{view.label}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Handle get functions in ObjectExpression",
	},
	{
		name: "an import expression",
		source: `export function Receipt(properties: { label: string }) {
    const load = () => import('./Lines');
    return <button onClick={load}>{properties.label}</button>;
}
`,
		files:    map[string]string{"components/Lines.ts": "export const lines = 1;\n"},
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Handle Import expressions",
	},
	{
		name: "an update of a captured variable",
		source: `export function Receipt(properties: { label: string }) {
    let clicks = 0;
    const count = () => {
        clicks++;
    };
    return <button onClick={count}>{properties.label}</button>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Handle UpdateExpression to variables captured within lambdas (line 4)",
	},
	{
		name: "a var declaration",
		source: `export function Receipt(properties: { base: number }) {
    var scale = 2;
    return <p>{properties.base * scale}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Handle var kinds in VariableDeclaration",
	},
	{
		name: "a hook, at its name",
		source: `import { useState } from 'react';
export function useScaled(base: number) {
    var scale = 2;
    const [value] = useState(base * scale);
    return value;
}
`,
		reported: []string{"useScaled"},
		ids:      []string{compilerBailoutTodoId},
		reason:   "Handle var kinds in VariableDeclaration",
	},
	{
		name: "an arrow component, at its variable",
		source: `export const Receipt = (properties: { base: number }) => {
    var scale = 2;
    return <p>{properties.base * scale}</p>;
};
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
	},
	{
		name: "a Todo in a nested function, reported once at its component",
		source: `export function Receipt(properties: { base: number }) {
    const scaled = () => {
        var scale = 2;
        return properties.base * scale;
    };
    return <p onClick={scaled}>{properties.base}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
	},

	// The opt-out directives.
	{
		name: "a function's opt-out directive",
		source: `export function Receipt(properties: { total: number }) {
    'use no memo';
    return <p>{properties.total}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutOptOutId},
		reason:   "Skipped due to 'use no memo' directive (line 2)",
	},
	{
		// Upstream logs CompileSuccess for each, then discards the whole module's output under a module-scope
		// opt-out (compileProgram's hasModuleScopeOptOut), so neither is compiled.
		name: "a module's opt-out directive, at each component",
		source: `'use no forget';
export function Receipt(properties: { total: number }) {
    return <p>{properties.total}</p>;
}
export function Footer(properties: { year: number }) {
    return <footer>{properties.year}</footer>;
}
`,
		reported: []string{"Receipt", "Footer"},
		ids:      []string{compilerBailoutOptOutId, compilerBailoutOptOutId},
		reason:   "Skipped due to 'use no forget' directive (line 1)",
	},

	// A suppression of a rule the compiler relies on.
	{
		name: "a suppression",
		source: `export function Receipt(properties: { items: string[] }) {
    // eslint-disable-next-line react-hooks/exhaustive-deps
    const count = properties.items.length;
    return <p>{count}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutSuppressionId},
		reason:   "one or more React ESLint rules were disabled (line 2)",
	},

	// A validator's reason is its own rule's finding.
	{
		name: "a validator's bailout, covered by its rule",
		source: `export function Receipt(properties: { form: { useValue: () => number } }) {
    const value = properties.form.useValue();
    return <p>{value}</p>;
}
`,
		notes: map[string]int{compilerBailoutCoverNote("react-hooks/rules-of-hooks"): 1},
	},
	{
		name: "two validator bailouts in a file, each covered",
		source: `export function Receipt(properties: { form: { useValue: () => number } }) {
    const value = properties.form.useValue();
    return <p>{value}</p>;
}
export function Footer(properties: { form: { useValue: () => number } }) {
    const value = properties.form.useValue();
    return <footer>{value}</footer>;
}
`,
		notes: map[string]int{compilerBailoutCoverNote("react-hooks/rules-of-hooks"): 2},
	},
	{
		// Upstream compiles before it honors the directive, so it logs the Hooks error; the verdict keeps the
		// directive first and the Hooks reason beside it, and only the directive is this rule's.
		name: "an opt-out beside a validator's bailout",
		source: `export function Receipt(properties: { form: { useValue: () => number } }) {
    'use no memo';
    const value = properties.form.useValue();
    return <p>{value}</p>;
}
`,
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutOptOutId},
		reason:   "Skipped due to 'use no memo' directive (line 2)",
		notes:    map[string]int{compilerBailoutCoverNote("react-hooks/rules-of-hooks"): 1},
	},

	// An undecided verdict is a gap.
	{
		// Upstream raises an Invariant here, which no rule could promise as a reason.
		name: "an undecided verdict",
		source: `export function Receipt(properties: { onOpen?: () => void; label: string }) {
    try {
        properties.onOpen?.();
    } catch (error) {}
    return <p>{properties.label}</p>;
}
`,
		notes: map[string]int{rule.CompilationUndecidedNotePrefix + "1:17 Unexpected terminal in optional": 1},
	},
	{
		// Upstream bails on the var; the infer gate doesn't reach a memo callback, so the verdict is undecided.
		name: "a memo callback",
		source: `import { memo } from 'react';
export const Receipt = memo((properties: { total: number }) => {
    var scale = 2;
    return <p>{properties.total * scale}</p>;
});
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "2:29 a callback handed to `memo` or `forwardRef`": 1,
		},
	},

	// Where the compiler never compiles the function.
	{
		name:          "the compiler off, with no next.config",
		configuration: compilerBailoutNoConfiguration,
		source:        compilerBailoutReceiptTodo,
	},
	{
		name:          "the compiler turned off",
		configuration: "export default { reactCompiler: false };\n",
		source:        compilerBailoutReceiptTodo,
	},
	{
		name:   "a file importing server-only",
		source: "import 'server-only';\n" + compilerBailoutReceiptTodo,
		files:  map[string]string{"server-only.d.ts": "declare module 'server-only' {}\n"},
	},
	{
		name:   "a module only a server component imports",
		source: compilerBailoutReceiptTodo,
		files:  map[string]string{"app/page.tsx": compilerBailoutPage},
	},
	{
		name:   "a module a server component and a client component import",
		source: compilerBailoutReceiptTodo,
		files: map[string]string{
			"app/page.tsx": compilerBailoutPage,
			"components/Basket.tsx": "'use client';\nimport { Receipt } from './Receipt';\n" +
				"export function Basket() {\n    return <Receipt compute={() => 1} done={() => {}} />;\n}\n",
		},
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
	},
	{
		name:   "a module a client component reaches only by a dynamic import",
		source: compilerBailoutReceiptTodo,
		files: map[string]string{
			"app/page.tsx": compilerBailoutPage,
			"components/Basket.tsx": "'use client';\nimport dynamic from 'next/dynamic';\n" +
				"const LazyReceipt = dynamic(() => import('./Receipt'));\n" +
				"export function Basket() {\n    return <LazyReceipt />;\n}\n",
			"next-dynamic.d.ts": "declare module 'next/dynamic' {\n" +
				"    export default function dynamic(load: () => Promise<unknown>): () => null;\n}\n",
		},
		reported: []string{"Receipt"},
		ids:      []string{compilerBailoutTodoId},
	},
	{
		name:    "a server component page",
		subject: "app/page.tsx",
		source: `export default function Page(properties: { compute: () => number; done: () => void }) {
    let total = 0;
    try {
        total = properties.compute();
    } catch (error) {
        total = -1;
    } finally {
        properties.done();
    }
    return <p>{total}</p>;
}
`,
	},
	{
		name: "a compiled component",
		source: `import { useState } from 'react';
export function Receipt(properties: { items: string[] }) {
    const [count] = useState(0);
    return <ul>{count + properties.items.length}</ul>;
}
`,
	},
	{
		name: "a function infer mode doesn't compile",
		source: `export function scaled(base: number) {
    var scale = 2;
    return base * scale;
}
`,
	},
}

// compilerBailoutFilesOf is the row's program.
func compilerBailoutFilesOf(row compilerBailoutRow) map[string]string {
	files := map[string]string{"react.d.ts": compilerBailoutReact}
	maps.Copy(files, row.files)
	files[compilerBailoutSubjectOf(row)] = row.source
	switch row.configuration {
	case "":
		files["next.config.ts"] = compilerBailoutOn
	case compilerBailoutNoConfiguration:
	default:
		files["next.config.ts"] = row.configuration
	}
	return files
}

// compilerBailoutSubjectOf is the file the row judges.
func compilerBailoutSubjectOf(row compilerBailoutRow) string {
	if row.subject != "" {
		return row.subject
	}
	return compilerBailoutSubject
}

func TestReactComponentNoCompilerBailoutRows(test *testing.T) {
	test.Parallel()
	for _, row := range compilerBailoutRows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ReactComponentNoCompilerBailout, compilerBailoutFilesOf(row),
				compilerBailoutSubjectOf(row))
			if len(row.ids) == 0 {
				rule_testing.ExpectClean(test, result)
			} else {
				rule_testing.ExpectFindings(test, result, row.ids...)
			}
			for index, diagnostic := range result.Diagnostics {
				reported := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
				if reported != row.reported[index] {
					test.Errorf("finding %d covers %q, want %q", index, reported, row.reported[index])
				}
				if !strings.Contains(diagnostic.Message.Description, "`"+row.reported[index]+"`") {
					test.Errorf("the message %q doesn't name %s", diagnostic.Message.Description,
						row.reported[index])
				}
			}
			if row.reason != "" && !strings.Contains(result.Diagnostics[0].Message.Description, row.reason) {
				test.Errorf("the message %q doesn't hold %q", result.Diagnostics[0].Message.Description, row.reason)
			}
			compilerBailoutExpectNotes(test, result.Notes, row.notes)
		})
	}
}

// compilerBailoutExpectNotes fails unless notes are exactly the wanted ones, each as often as wanted: a key wanted
// whole, or an undecided site's key by its opening, which then runs on to the rest of the verdict's reason.
func compilerBailoutExpectNotes(test *testing.T, notes map[string]int, want map[string]int) {
	test.Helper()
	if len(notes) != len(want) {
		test.Fatalf("notes %v, want %d: %v", notes, len(want), want)
	}
	for wanted, wantedCount := range want {
		found := false
		for key, count := range notes {
			if key == wanted || (strings.HasPrefix(wanted, rule.CompilationUndecidedNotePrefix) &&
				strings.HasPrefix(key, wanted)) {
				found = true
				if count != wantedCount {
					test.Errorf("note %q recorded %d times, want %d", key, count, wantedCount)
				}
			}
		}
		if !found {
			test.Errorf("notes %v hold no %q", notes, wanted)
		}
	}
}

// compilerBailoutFingerprintOf is the rule's program fingerprint over a row's program, read through the Program the
// walk hands the rule, viewed under its own reads.
func compilerBailoutFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ReactComponentNoCompilerBailout
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = ReactComponentNoCompilerBailout.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, compilerBailoutSubject)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// TestReactComponentNoCompilerBailoutFingerprint: the fingerprint holds next.config and which modules only the server
// holds, the two things a file's verdict reads beyond the file, so an edit to either moves it, and an edit that
// changes neither holds it.
func TestReactComponentNoCompilerBailoutFingerprint(test *testing.T) {
	test.Parallel()
	base := compilerBailoutFilesOf(compilerBailoutRow{
		source: compilerBailoutReceiptTodo,
		files: map[string]string{
			"app/page.tsx":          compilerBailoutPage,
			"components/Basket.tsx": "'use client';\nexport function Basket() {\n    return <p>basket</p>;\n}\n",
		},
	})
	with := func(name string, text string) map[string]string {
		files := maps.Clone(base)
		files[name] = text
		return files
	}
	plain := compilerBailoutFingerprintOf(test, base)

	moved := map[string]map[string]string{
		"an edit to next.config": with("next.config.ts", "export default { reactCompiler: false };\n"),
		"a client file importing the server's module": with("components/Basket.tsx",
			"'use client';\nimport { Receipt } from './Receipt';\n"+
				"export function Basket() {\n    return <Receipt compute={() => 1} done={() => {}} />;\n}\n"),
	}
	for name, files := range moved {
		if compilerBailoutFingerprintOf(test, files) == plain {
			test.Errorf("%s left the fingerprint unchanged, so a file's verdict would replay", name)
		}
	}
	held := map[string]map[string]string{
		"an edit to the page's body": with("app/page.tsx", compilerBailoutPage+"export const revalidate = 60;\n"),
		"an edit to the judged file": with(compilerBailoutSubject, compilerBailoutReceiptTodo+"// edited\n"),
	}
	for name, files := range held {
		if compilerBailoutFingerprintOf(test, files) != plain {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}

// The verdict reads where the project sits only when the reactCompiler plugin's `sources` name part of its path, so
// the rule declares no ReadsFileLocation, which would key every file on the root and walk a copied project again,
// and its fingerprint holds the path the answers turn on when they turn on one (#5esed6j). The reuse rows in the
// program package show a copy replaying and walking again.
func TestReactComponentNoCompilerBailoutKeysItsLocationOnlyInItsFingerprint(test *testing.T) {
	test.Parallel()

	if ReactComponentNoCompilerBailout.ProgramReads&rule.ReadsFileLocation != 0 {
		test.Errorf("%s declares %s, with ReadsFileLocation", ReactComponentNoCompilerBailout.Name,
			ReactComponentNoCompilerBailout.ProgramReads)
	}
}
