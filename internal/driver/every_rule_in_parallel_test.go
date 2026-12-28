//go:build cohere_rules

package driver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// mixedTreeFiles is a tree of several kinds of file, each shaped to give a different set of rules something to say:
// plain and type-aware TypeScript, React components, a Next route, Tailwind class lists, a script, a module with a
// type error and a declaration file. Many copies of the plain kinds, so each of the walk's workers has a group of its
// own and the others' files to steal.
func mixedTreeFiles() map[string]string {
	files := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","jsx":"react-jsx","allowJs":true,"checkJs":false,` +
			`"paths":{"@base/*":["./libraries/base/*"],"@nexus/*":["./libraries/nexus/*"]}},` +
			`"include":["source","app","pages"]}`,
		"package.json": `{"name":"mixed","private":true,"type":"module"}`,
		"source/shared.ts": "export async function load(): Promise<number> {\n    return 1;\n}\n" +
			"export type Either = string | 'literal';\n",
		"source/Wrong.ts":     "import { load } from './shared';\nexport const wrong: number = load();\n",
		"source/Script.js":    "var legacy = 1;\ndebugger;\nexport { legacy };\n",
		"source/Module.mts":   "export const moduleValue: any = JSON.parse('1');\n",
		"source/Ambient.d.ts": "declare const ambient: any;\nexport default ambient;\n",
		"source/Card.tsx": "import { useState } from 'react';\n" +
			"export function Card({ title }: { title: string }) {\n" +
			"    const [open, setOpen] = useState(false);\n" +
			"    return <div className=\"p-4 flex m-2 text-sm\" onClick={() => setOpen(!open)}>{title}</div>;\n}\n",
		"app/page.tsx": "export default function Page() {\n    return <main className=\"mx-auto p-8\">home</main>;\n}\n",
		"app/api/route.ts": "export async function GET() {\n    return new Response('ok');\n}\n" +
			"export const dynamic = 'force-dynamic';\n",
		// A stylesheet the default entry point search finds, which builds the Tailwind design system.
		"app/globals.css": "@import \"tailwindcss\";\n",
		// A pages route and a plain anchor to it, for @next/next/no-html-link-for-pages and its route model.
		"pages/about.tsx": "export default function About() {\n    return <p>about</p>;\n}\n",
		"app/Links.tsx":   "export function Links() {\n    return <a href=\"/about\">about</a>;\n}\n",
		// A route handler in a folder that is not kebab-case, for nexus/consistency-require-kebab-case-folder-name
		// and the route folders it keeps per program.
		"app/api/userAccounts/route.ts": "export async function GET() {\n    return new Response('ok');\n}\n",
		// A brand minted outside its own module, for adamic/no-unchecked-cast and the phantom key index it keeps per
		// program, with a file whose ExactType marker holds the exact contract open for adamic/single-spread.
		"source/EmailAddress.ts": "export type EmailAddressType = string & { readonly __emailAddress: undefined };\n",
		"source/Forged.ts": "import type { EmailAddressType } from './EmailAddress';\n" +
			"export const forged = 'someone' as unknown as EmailAddressType;\n",
		"source/Exact.ts": "export type ExactType<T> = T;\n",
		// A method in a parameter's type literal, for typescript-eslint's method-signature-style, which asks which of
		// the default library's globals carry a member of that name (rule.DefaultLibraryGlobalsCarrying).
		"source/Pattern.ts": "export function cleaned(\n" +
			"    pattern: { [Symbol.replace](text: string, replacement: string): string },\n): string {\n" +
			"    return 'text'.replace(pattern, '');\n}\n",
		// An access table and the names of Nexus's and Base's it is read by, for
		// base/consistency-no-hand-compared-caller and the tables it keeps for the walk's program. Several services
		// compare by hand below.
		"libraries/nexus/source/Access.ts": "export const Caller = { profileId: { caller: 'ProfileId' } } as const;\n" +
			"export declare function accessFromEntity(entity: object, said: object): object;\n" +
			"export const Access = { fromEntity: accessFromEntity };\n",
		"libraries/base/source/AccountContext.ts": "export interface AccountContextInterface " +
			"{ readonly profileId: string }\n",
		"source/Loan.ts": "declare function entity<Fields>(identifier: string, fields: Fields): { fields: Fields };\n" +
			"export const LoanEntitySchema = entity('Loan', { holderProfileId: 'text' });\n" +
			"export type LoanType = (typeof LoanEntitySchema)['fields'];\n",
		"source/LoanAccess.ts": "import { Access, Caller } from '@nexus/source/Access';\n" +
			"import { LoanEntitySchema } from './Loan';\n" +
			"export const LoanAccess = Access.fromEntity(LoanEntitySchema, " +
			"{ relationships: { Holder: { holderProfileId: Caller.profileId } } });\n",
		// A component defined while another renders, for react/no-unstable-nested-components and the matchers it
		// keeps for its prop name pattern.
		"app/Nested.tsx": "export function Parent() {\n    function Child() {\n        return <div />;\n    }\n" +
			"    return <Child />;\n}\n",
	}
	// Class lists that break Tailwind rules: unsorted, repeated, conflicting, not canonical, and a size pair that
	// size-4 states in one class.
	for index, classes := range []string{
		"p-4 flex m-2 p-4",
		"p-[16px] flex",
		"w-4 h-4 flex",
		"p-2 p-4 flex",
		"flex  block mt-[0.5rem]",
		"text-sm hover:underline flex underline",
		"h-4 w-4 rounded-[4px]",
		"grid flex",
	} {
		files[fmt.Sprintf("app/Styled%02d.tsx", index)] = "export function Styled" + fmt.Sprint(index) +
			"() {\n    return <div className=\"" + classes + "\">styled</div>;\n}\n"
	}
	for index := range 8 {
		files[fmt.Sprintf("source/LoanService%02d.ts", index)] = "import type { AccountContextInterface } from " +
			"'@base/source/AccountContext';\nimport type { LoanType } from './Loan';\n" +
			"export const isMine = (loan: LoanType, account: AccountContextInterface) =>\n" +
			"    loan.holderProfileId === account.profileId;\n"
	}
	for index := range 24 {
		files[fmt.Sprintf("source/Task%02d.ts", index)] = "import { load } from './shared';\n" +
			"export async function run" + fmt.Sprint(index) + "(): Promise<void> {\n" +
			"    load();\n" +
			"    const value: any = JSON.parse('1');\n" +
			"    const kept: number = value;\n" +
			"    if (load()) {\n" +
			"        void kept;\n" +
			"    }\n" +
			"}\n"
	}
	return files
}

// writeMixedTree writes the mixed tree to a directory of the test's own, with tailwindcss installed, and returns it.
func writeMixedTree(test *testing.T) string {
	test.Helper()
	directory := test.TempDir()
	for name, contents := range mixedTreeFiles() {
		path := filepath.Join(directory, filepath.FromSlash(name))
		if createError := os.MkdirAll(filepath.Dir(path), 0o755); createError != nil {
			test.Fatal(createError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}

	installTailwind(test, directory)
	return directory
}

// walkMixedTree walks every project file of the mixed tree with every registered rule, on a program built with the
// given checker count, and returns each finding as one sorted line, so two walks compare as the text a reader sees.
func walkMixedTree(test *testing.T, directory string, checkers int, singleThreaded bool) ([]string, program.Result) {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json",
		CurrentDirectory:      directory,
		Checkers:              checkers,
		SingleThreaded:        singleThreaded,
	})
	if buildError != nil {
		test.Fatalf("building the mixed tree: %v", buildError)
	}
	if got := graph.Workers(); singleThreaded && got != 1 || !singleThreaded && got < min(checkers, 2) {
		test.Fatalf("asked for %d checkers (single threaded %v) and the walk has %d workers", checkers,
			singleThreaded, got)
	}
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rulesAtTree(test, directory))
	if walkError != nil {
		test.Fatalf("walking the mixed tree: %v", walkError)
	}
	lines := make([]string, 0, len(result.Diagnostics))
	for _, diagnostic := range result.Diagnostics {
		fileName, line, column := diagnostic.Location()
		lines = append(lines, fmt.Sprintf("%s:%d:%d %s: %s", strings.TrimPrefix(fileName, directory), line, column,
			diagnostic.RuleName, diagnostic.Message.Description))
	}
	slices.Sort(lines)
	return lines, result
}

// rulesAtTree is every registered rule as the walk runs it over the mixed tree. A rule whose options name a place on
// disk (rule.OptionArityAt) is bound with a bare severity at the tree's root, as a project's settings bind it, since
// unconfigured it returns before reading a file and the state it keeps (nexus's route folders) would sit idle. A rule
// that requires options a bare severity can't give (RequiresOptions) stays unconfigured, as a project's settings leave
// it until they write them.
func rulesAtTree(test *testing.T, directory string) []rule.Entry {
	test.Helper()
	entries := registry.All()
	for index, entry := range entries {
		if entry.Arity != rule.OptionArityAt || entry.Bind == nil || entry.RequiresOptions {
			continue
		}
		bound, bindError := entry.Bind(nil, rule.OptionsBase{ConfigurationDirectory: directory, ProjectRoot: directory})
		if bindError != nil {
			test.Fatalf("binding %s at the mixed tree's root: %v", entry.Name, bindError)
		}
		entries[index].Unconfigured = bound
	}
	return entries
}

// Every registered rule lints a tree of several file kinds on many workers at once, and finds what it finds on one.
// A rule holding state shared between the files it walks, a package variable or a cache with no lock, is a data race
// here, red under -race, and a rule that lets one file's state reach another's gives a different set of findings on
// many workers than on one. It is the test a change to rules alone runs the driver's -race for, in place of the whole
// package (race_gated.go, #ed15d0h).
func TestEveryRegisteredRuleLintsAMixedTreeInParallel(test *testing.T) {
	test.Parallel()
	directory := writeMixedTree(test)

	serial, _ := walkMixedTree(test, directory, 1, true)
	if len(serial) == 0 {
		test.Fatal("the serial walk found nothing, so a parallel walk that found nothing too proves nothing")
	}
	test.Logf("one worker: %d findings", len(serial))
	requireStatefulRulesReported(test, serial)
	requireRulesReported(test, serial,
		// The Tailwind design system and the canonicalizer it feeds, kept in package variables.
		"better-tailwindcss/enforce-canonical-classes",
		// The route models, one for each program.
		"@next/next/no-html-link-for-pages",
		// The folders that hold a route handler, decided once for each program.
		"nexus/consistency-require-kebab-case-folder-name",
		// The phantom key index and the matchers for a prop name pattern, each kept for the walk's program.
		"adamic/no-unchecked-cast",
		"react/no-unstable-nested-components",
		// The access tables, read once for each program.
		"base/consistency-no-hand-compared-caller",
	)
	for _, checkers := range []int{4, 8, 16} {
		parallel, result := walkMixedTree(test, directory, checkers, false)
		if want := len(registry.All()); result.Coverage.RulesRun != want {
			test.Errorf("%d checkers: %d rules ran, and the registry holds %d", checkers, result.Coverage.RulesRun,
				want)
		}
		test.Logf("%d checkers: %d rules ran, %d findings", checkers, result.Coverage.RulesRun, len(parallel))
		if !slices.Equal(serial, parallel) {
			test.Errorf("%d checkers found %d findings and one found %d; only on one side:\n%s", checkers,
				len(parallel), len(serial), onlyOneSide(serial, parallel))
		}
	}
}

// onlyOneSide is the lines held by exactly one of the serial and the parallel walk, each marked with the side holding
// it, so a difference between two walks reads as the findings that moved and not as two long lists.
func onlyOneSide(serial []string, parallel []string) string {
	moved := []string{}
	for _, line := range serial {
		if !slices.Contains(parallel, line) {
			moved = append(moved, "serial   "+line)
		}
	}
	for _, line := range parallel {
		if !slices.Contains(serial, line) {
			moved = append(moved, "parallel "+line)
		}
	}
	return strings.Join(moved, "\n")
}
