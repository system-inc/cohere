package react

// Rows for #7c2y6ad unit 7: exhaustive-deps' construction finding and jsx-no-constructed-context-values go quiet
// exactly where the memo they ask for is one React Compiler makes anyway, and the redundant-memo rule would unwrap
// again. Every source a row expects quiet, or reports for its wrap verdict, was compiled through
// babel-plugin-react-compiler 1.0.0 wrapped as the finding asks and bare as written, and its comment says what upstream
// does. The rest report for a reason upstream needs no compiler to agree with: eslint-plugin-react-hooks and
// eslint-plugin-react report every construction, and the compiler never runs where it is off or bails.

import (
	"crypto/sha256"
	"maps"
	"sort"
	"strings"
	"testing"

	hir "github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// panelSource holds a callback an effect and a handler read. Wrapped in useCallback, upstream compiles the identical
// function.
const panelSource = `import { useEffect } from 'react';
declare function fetchItem(id: string): void;
export function Panel(properties: { id: string }) {
  const load = () => {
    fetchItem(properties.id);
  };
  useEffect(() => {
    load();
  }, [load]);
  return <button onClick={load}>{properties.id}</button>;
}
`

// resultsSource holds an object an effect reads. Wrapped in useMemo, upstream compiles the identical function.
const resultsSource = `import { useEffect } from 'react';
declare function search(query: { id: string }): void;
export function Results(properties: { id: string }) {
  const query = { id: properties.id };
  useEffect(() => {
    search(query);
  }, [query]);
  return <p>{properties.id}</p>;
}
`

// mutatedResultsSource holds an object pushed into after it is built. Wrapped in useMemo, upstream compiles a
// different function: the push leaves the memo's scope.
const mutatedResultsSource = `import { useEffect } from 'react';
declare function search(query: { ids: string[] }): void;
export function Results(properties: { ids: string[]; extra: string }) {
  const query = { ids: [...properties.ids] };
  query.ids.push(properties.extra);
  useEffect(() => {
    search(query);
  }, [query]);
  return <p>{properties.extra}</p>;
}
`

// listSource holds an array the JSX maps. Wrapped in useMemo, upstream compiles the identical function, and the port
// reads Undecided, the value being the receiver of `.map`.
const listSource = `import { useEffect } from 'react';
declare function track(rows: string[]): void;
export function List(properties: { items: string[] }) {
  const rows = [...properties.items];
  useEffect(() => {
    track(rows);
  }, [rows]);
  return <ul>{rows.map((row) => <li key={row}>{row}</li>)}</ul>;
}
`

// themeShellSource holds a context provider's value. Wrapped in useMemo, upstream compiles the identical function.
const themeShellSource = `import { createContext, type ReactNode } from 'react';
const ThemeContext = createContext<{ theme: string } | null>(null);
export function ThemeShell(properties: { theme: string; children: ReactNode }) {
  const value = { theme: properties.theme };
  return <ThemeContext.Provider value={value}>{properties.children}</ThemeContext.Provider>;
}
`

// constructionRow is one component and what a rule reports in it.
type constructionRow struct {
	name string
	// configuration is next.config.ts's text: compilerOn when empty, none at all for noConfiguration.
	configuration string
	source        string
	// files are the program's other files, beside the react module and next.config.
	files map[string]string
	want  []string
}

// serverPage is an App Router page rendering the row's Panel, a server component, so a module only it imports is one
// the compiler never sees.
const serverPage = "import { Panel } from './Row';\nexport default function Page() {\n  return <Panel id=\"a\" />;\n}\n"

// clientBasket is a client component rendering the row's Panel, which puts the row's module in a browser bundle.
const clientBasket = "'use client';\nimport { Panel } from '../app/Row';\n" +
	"export function Basket() {\n  return <Panel id=\"b\" />;\n}\n"

// serverShellPage and clientShellBasket are serverPage and clientBasket for the row's ThemeShell.
const (
	serverShellPage = "import { ThemeShell } from './Row';\nexport default function Page() {\n" +
		"  return <ThemeShell theme=\"dark\">page</ThemeShell>;\n}\n"
	clientShellBasket = "'use client';\nimport { ThemeShell } from '../app/Row';\n" +
		"export function Basket() {\n  return <ThemeShell theme=\"light\">basket</ThemeShell>;\n}\n"
)

// optingOut is source with the compiler's opt-out directive opening the function named, which upstream compiles
// and then declines, so it bails.
func optingOut(source string, function string) string {
	opening := "export function " + function
	start := strings.Index(source, opening)
	brace := start + strings.Index(source[start:], "{\n")
	return source[:brace+2] + "  'use no memo';\n" + source[brace+2:]
}

// undecidedConfiguration turns the compiler on with a panic threshold the port doesn't model, so hir.Compilation reads
// Undecided.
const undecidedConfiguration = "export default { reactCompiler: { panicThreshold: 'critical_errors' } };\n"

var exhaustiveDepsConstructionRows = []constructionRow{
	{name: "a callback the compiler memoizes the same, quiet", source: panelSource},
	{name: "an object the compiler memoizes the same, quiet", source: resultsSource},
	{
		name:          "the compiler off",
		configuration: noConfiguration,
		source:        panelSource,
		want:          []string{"exhaustiveDepsConstruction"},
	},
	{
		name:   "a module only a server component imports",
		source: panelSource,
		files:  map[string]string{"app/page.tsx": serverPage},
		want:   []string{"exhaustiveDepsConstruction"},
	},
	{
		name:   "a module a client component imports too, quiet",
		source: panelSource,
		files:  map[string]string{"app/page.tsx": serverPage, "components/Basket.tsx": clientBasket},
	},
	{
		name:   "a function the compiler bails on",
		source: optingOut(panelSource, "Panel"),
		want:   []string{"exhaustiveDepsConstruction"},
	},
	{
		name:          "a configuration hir.Compilation reads Undecided",
		configuration: undecidedConfiguration,
		source:        panelSource,
		want:          []string{"exhaustiveDepsConstruction"},
	},
	{
		// Upstream calls this wrap Identical; the port can't judge it, so the finding stands, a quiet missed rather
		// than a wrong one.
		name:   "a wrap the port reads Undecided",
		source: listSource,
		want:   []string{"exhaustiveDepsConstruction"},
	},
	{
		name:   "a wrap that changes what the compiler memoizes",
		source: mutatedResultsSource,
		want:   []string{"exhaustiveDepsConstruction"},
	},
	{
		// Upstream bails on the wrapped function, which writes to the memo's value (Immutability), and compiles it
		// bare.
		name: "a wrap the compiler would bail on",
		source: `import { useEffect } from 'react';
declare function use(options: { a: string; b?: string }): void;
export function Options(properties: { a: string; b: string }) {
  const options: { a: string; b?: string } = { a: properties.a };
  options.b = properties.b;
  useEffect(() => {
    use(options);
  }, [options]);
  return <p>{properties.a}</p>;
}
`,
		want: []string{"exhaustiveDepsConstruction"},
	},
	{
		// No memo's unwrap writes a function declaration, so there is no memo here the redundant-memo rule removes.
		name: "a function declaration",
		source: `import { useEffect } from 'react';
declare function fetchItem(id: string): void;
export function Panel(properties: { id: string }) {
  function load() {
    fetchItem(properties.id);
  }
  useEffect(() => {
    load();
  }, [load]);
  return <button onClick={load}>{properties.id}</button>;
}
`,
		want: []string{"exhaustiveDepsConstruction"},
	},
}

var jsxConstructionRows = []constructionRow{
	{name: "a provider's value the compiler memoizes the same, quiet", source: themeShellSource},
	{
		name:          "the compiler off",
		configuration: noConfiguration,
		source:        themeShellSource,
		want:          []string{"withIdentifierMsg"},
	},
	{
		name:   "a module only a server component imports",
		source: themeShellSource,
		files:  map[string]string{"app/page.tsx": serverShellPage},
		want:   []string{"withIdentifierMsg"},
	},
	{
		name:   "a module a client component imports too, quiet",
		source: themeShellSource,
		files:  map[string]string{"app/page.tsx": serverShellPage, "components/Basket.tsx": clientShellBasket},
	},
	{
		name:   "a function the compiler bails on",
		source: optingOut(themeShellSource, "ThemeShell"),
		want:   []string{"withIdentifierMsg"},
	},
	{
		name:          "a configuration hir.Compilation reads Undecided",
		configuration: undecidedConfiguration,
		source:        themeShellSource,
		want:          []string{"withIdentifierMsg"},
	},
	{
		// Upstream calls this wrap Identical; the port reads Undecided, the value being the receiver of `.map`.
		name: "a wrap the port reads Undecided",
		source: `import { createContext, type ReactNode } from 'react';
const ListContext = createContext<string[] | null>(null);
export function ListShell(properties: { items: string[]; children: ReactNode }) {
  const value = [...properties.items];
  return <ListContext.Provider value={value}>{value.map((item) => <i key={item}>{item}</i>)}{properties.children}</ListContext.Provider>;
}
`,
		want: []string{"withIdentifierMsg"},
	},
	{
		// Upstream: Different; the push leaves the memo's scope once wrapped.
		name: "a wrap that changes what the compiler memoizes",
		source: `import { createContext, type ReactNode } from 'react';
const ListContext = createContext<{ ids: string[] } | null>(null);
export function ListShell(properties: { ids: string[]; extra: string; children: ReactNode }) {
  const value = { ids: [...properties.ids] };
  value.ids.push(properties.extra);
  return <ListContext.Provider value={value}>{properties.children}</ListContext.Provider>;
}
`,
		want: []string{"withIdentifierMsg"},
	},
	{
		// A value written in the attribute has no `const` a memo's unwrap writes.
		name: "a value written inline",
		source: `import { createContext, type ReactNode } from 'react';
const ThemeContext = createContext<{ theme: string } | null>(null);
export function ThemeShell(properties: { theme: string; children: ReactNode }) {
  return <ThemeContext.Provider value={{ theme: properties.theme }}>{properties.children}</ThemeContext.Provider>;
}
`,
		want: []string{"defaultMsg"},
	},
}

// constructionFilesOf is a row's program.
func constructionFilesOf(row constructionRow) map[string]string {
	files := constructionFiles(row.configuration, row.source)
	maps.Copy(files, row.files)
	return files
}

// constructionFiles is a program of the react module, a next.config, and the component.
func constructionFiles(configuration string, source string) map[string]string {
	files := map[string]string{"react.d.ts": constructionReactDeclarations, compilationRowFile: source}
	switch configuration {
	case "":
		files["next.config.ts"] = compilerOn
	case noConfiguration:
	default:
		files["next.config.ts"] = configuration
	}
	return files
}

func TestExhaustiveDepsConstructionUnderTheCompiler(test *testing.T) {
	test.Parallel()
	for _, row := range exhaustiveDepsConstructionRows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ExhaustiveDeps, constructionFilesOf(row), compilationRowFile)
			rule_testing.ExpectFindings(test, result, row.want...)
		})
	}
}

func TestJsxNoConstructedContextValuesUnderTheCompiler(test *testing.T) {
	test.Parallel()
	for _, row := range jsxConstructionRows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, JsxNoConstructedContextValues, constructionFilesOf(row),
				compilationRowFile)
			rule_testing.ExpectFindings(test, result, row.want...)
		})
	}
}

// TestConstructionsPassOnTheRedundantMemoFixersOutput takes a memo the redundant-memo rule unwraps, its verdict
// Identical, and the declaration its fixer writes (design section 5: `useCallback(fn, deps)` as `fn`, `useMemo(() =>
// value, deps)` as `(value)`, the import specifier left unused removed), and runs both rules on the next pass: each
// passes, so neither asks for the memo back.
func TestConstructionsPassOnTheRedundantMemoFixersOutput(test *testing.T) {
	test.Parallel()
	for _, pair := range []wrapPair{wrapPairs[0], wrapPairs[1], wrapPairs[2]} {
		test.Run(pair.name, func(test *testing.T) {
			test.Parallel()
			if verdict := unwrapOfFile(test, pair.wrapped, pair.binding); verdict.State != hir.UnwrapIdentical {
				test.Fatalf("the memo unwraps %s (%s), so the redundant-memo rule wouldn't write this output",
					verdict.State, verdict.Reason)
			}
			for _, source := range []string{pair.wrapped, pair.bare} {
				rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ExhaustiveDeps,
					constructionFiles("", source), compilationRowFile))
				rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, JsxNoConstructedContextValues,
					constructionFiles("", source), compilationRowFile))
			}
		})
	}
}

// TestConstructionsSettleInTwoPasses runs exhaustive-deps with its repairs applied, and jsx-no-constructed-context-
// values, twice over one file, each pass over the last one's output. Under the compiler the quiet callback proposes
// nothing, so the file is its own output, and the provider value whose wrap changes the memoization reports both
// times; with the compiler off, exhaustive-deps wraps the callback on the first pass and proposes nothing on the
// second.
func TestConstructionsSettleInTwoPasses(test *testing.T) {
	test.Parallel()
	mixed := `import { createContext, useEffect, type ReactNode } from 'react';
const ListContext = createContext<{ ids: string[] } | null>(null);
declare function fetchItem(id: string): void;
export function Mixed(properties: { id: string; ids: string[]; extra: string; children: ReactNode }) {
  const load = () => {
    fetchItem(properties.id);
  };
  useEffect(() => {
    load();
  }, [load]);
  const value = { ids: [...properties.ids] };
  value.ids.push(properties.extra);
  return <ListContext.Provider value={value}><button onClick={load}>{properties.id}</button>{properties.children}</ListContext.Provider>;
}
`
	repairing := ExhaustiveDepsOptions{EnableDangerousAutofixThisMayCauseInfiniteLoops: true}
	for _, configuration := range []string{"", noConfiguration} {
		first := rule_testing.RunTypedFilesWithOptions(test, ExhaustiveDeps, constructionFiles(configuration, mixed),
			compilationRowFile, repairing)
		firstContext := rule_testing.RunTypedFiles(test, JsxNoConstructedContextValues,
			constructionFiles(configuration, mixed), compilationRowFile)
		output := withFixesApplied(test, first)
		second := rule_testing.RunTypedFilesWithOptions(test, ExhaustiveDeps, constructionFiles(configuration, output),
			compilationRowFile, repairing)
		secondContext := rule_testing.RunTypedFiles(test, JsxNoConstructedContextValues,
			constructionFiles(configuration, output), compilationRowFile)
		if fixes := fixCount(second); fixes != 0 {
			test.Errorf("%q: the second pass proposes %d fixes, so the file never settles", configuration, fixes)
		}
		rule_testing.ExpectFindings(test, firstContext, "withIdentifierMsg")
		rule_testing.ExpectFindings(test, secondContext, "withIdentifierMsg")
		if configuration == "" {
			if output != mixed {
				test.Errorf("under the compiler the first pass rewrote the file:\n%s", output)
			}
			rule_testing.ExpectClean(test, first)
			rule_testing.ExpectClean(test, second)
			rule_testing.ExpectSameFindings(test, firstContext, secondContext)
			continue
		}
		if !strings.Contains(output, "const load = useCallback(() => {") {
			test.Errorf("with the compiler off the first pass didn't wrap the callback:\n%s", output)
		}
	}
}

// withFixesApplied is result's source with every fix applied, back to front.
func withFixesApplied(test *testing.T, result rule_testing.Result) string {
	test.Helper()
	var fixes []rule.Fix
	for _, diagnostic := range result.Diagnostics {
		fixes = append(fixes, diagnostic.Fixes...)
	}
	sort.Slice(fixes, func(first, second int) bool {
		return fixes[first].Range.Pos() > fixes[second].Range.Pos()
	})
	source := result.SourceFile.Text()
	for _, fix := range fixes {
		source = source[:fix.Range.Pos()] + fix.Text + source[fix.Range.End():]
	}
	return source
}

// fixCount is how many fixes result proposes.
func fixCount(result rule_testing.Result) int {
	count := 0
	for _, diagnostic := range result.Diagnostics {
		count += len(diagnostic.Fixes)
	}
	return count
}

// TestConstructionFingerprints: both rules keep the compiler verdict's program fingerprint, so an edit to next.config
// or to which modules only the server holds moves it, and an edit to the judged file holds it.
func TestConstructionFingerprints(test *testing.T) {
	test.Parallel()
	base := constructionFilesOf(constructionRow{
		source: panelSource,
		files:  map[string]string{"app/page.tsx": serverPage},
	})
	with := func(name string, text string) map[string]string {
		files := maps.Clone(base)
		files[name] = text
		return files
	}
	fingerprints := map[string]func(files map[string]string) [sha256.Size]byte{
		ExhaustiveDeps.Name: func(files map[string]string) [sha256.Size]byte {
			var fingerprint [sha256.Size]byte
			probe := ExhaustiveDeps
			probe.Run = func(ruleContext rule.Context, options rule.Given[ExhaustiveDepsOptions]) rule.Listeners {
				fingerprint = ExhaustiveDeps.ProgramFingerprint(ruleContext.Program, options)
				return nil
			}
			rule_testing.RunTypedFiles(test, probe, files, compilationRowFile)
			return fingerprint
		},
		JsxNoConstructedContextValues.Name: func(files map[string]string) [sha256.Size]byte {
			var fingerprint [sha256.Size]byte
			probe := JsxNoConstructedContextValues
			probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				fingerprint = JsxNoConstructedContextValues.ProgramFingerprint(ruleContext.Program, options)
				return nil
			}
			rule_testing.RunTypedFiles(test, probe, files, compilationRowFile)
			return fingerprint
		},
	}
	for name, fingerprintOf := range fingerprints {
		plain := fingerprintOf(base)
		if plain == ([sha256.Size]byte{}) {
			test.Fatalf("%s: the probe never ran, so no fingerprint was read", name)
		}
		if fingerprintOf(with("next.config.ts", "export default { reactCompiler: false };\n")) == plain {
			test.Errorf("%s: an edit to next.config left the fingerprint unchanged", name)
		}
		if fingerprintOf(with("components/Basket.tsx", clientBasket)) == plain {
			test.Errorf("%s: a client file importing the server's module left the fingerprint unchanged", name)
		}
		if fingerprintOf(with(compilationRowFile, panelSource+"// edited\n")) != plain {
			test.Errorf("%s: an edit to the judged file moved the fingerprint", name)
		}
	}
}

// TestConstructionsQuietOnIdenticalAlone pins the one verdict that quiets a construction: Identical, the one the
// redundant-memo rule unwraps on. A wrap reading SameChecks is a memo that rule leaves in place.
func TestConstructionsQuietOnIdenticalAlone(test *testing.T) {
	test.Parallel()
	for state, quiet := range map[hir.UnwrapState]bool{
		hir.UnwrapIdentical:  true,
		hir.UnwrapSameChecks: false,
		hir.UnwrapDifferent:  false,
		hir.UnwrapUndecided:  false,
	} {
		if got := constructionQuietUnder(hir.UnwrapVerdict{State: state}); got != quiet {
			test.Errorf("a wrap reading %s quiets the finding: %v, want %v", state, got, quiet)
		}
	}
}
