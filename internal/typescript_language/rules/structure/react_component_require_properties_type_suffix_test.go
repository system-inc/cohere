package structure

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// Typed fixtures resolve their imports against real source declarations.
const typeSuffixFile = "source/components/Button.tsx"

func TestReactComponentRequirePropertiesTypeSuffixFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"a component whose type is declared elsewhere",
			"import type { ButtonProps } from './Types';\n" +
				"export function Button(properties: ButtonProps) {\n    return <button>{properties.label}</button>;\n}\n",
			[]string{"useComponentPropertyTypeSuffix"},
		},
		{
			"an arrow component",
			"import type { ButtonProps } from './Types';\n" +
				"export const Button = (properties: ButtonProps) => <button>{properties.label}</button>;\n",
			[]string{"useComponentPropertyTypeSuffix"},
		},
		// Two findings for one wrong name, at the use and at the declaration. A reader fixing this
		// touches both, and seeing only one would leave the rename half done.
		{
			"an interface declared after the component",
			"export function Button(properties: ButtonInterface) {\n" +
				"    return <button>{properties.label}</button>;\n}\n" +
				"interface ButtonInterface { label: string }\n",
			[]string{"useComponentPropertyTypeSuffix", "useInterfaceSuffix"},
		},
		{
			"a type alias declared after the component",
			"export function Button(properties: ButtonProps) {\n" +
				"    return <button>{properties.label}</button>;\n}\n" +
				"type ButtonProps = { label: string };\n",
			[]string{"useComponentPropertyTypeSuffix", "useTypeAliasSuffix"},
		},
		// A name holding Properties as a substring rather than a suffix is still wrong.
		{
			"a type with Properties in the middle",
			"import type { ButtonPropertiesBag } from './Types';\n" +
				"export function Button(properties: ButtonPropertiesBag) {\n" +
				"    return <button>{properties.label}</button>;\n}\n",
			[]string{"useComponentPropertyTypeSuffix"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runTypeSuffix(test,
				typeSuffixFile, testCase.sourceText), testCase.wantIds...)
		})
	}
}

func TestReactComponentRequirePropertiesTypeSuffixStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		// The shape the rule asks for.
		{
			"a correctly suffixed type",
			typeSuffixFile,
			"interface ButtonProperties { label: string }\n" +
				"export function Button(properties: ButtonProperties) {\n" +
				"    return <button>{properties.label}</button>;\n}\n",
		},
		// The component-name gate. A lowercase function's parameter type is nobody's business.
		{
			"a lowercase function taking a badly named type",
			typeSuffixFile,
			"import type { ButtonProps } from './Types';\n" +
				"export function build(properties: ButtonProps) {\n    return <button />;\n}\n",
		},
		// An inline type has no name to judge, and a destructured parameter has no type reference.
		{
			"an inline object type",
			typeSuffixFile,
			"export function Button(properties: { label: string }) {\n" +
				"    return <button>{properties.label}</button>;\n}\n",
		},
		{
			"a destructured parameter",
			typeSuffixFile,
			"export function Button({ label }: { label: string }) {\n    return <button>{label}</button>;\n}\n",
		},
		// A destructured parameter with a badly named type reference. This is the shape the tree
		// actually has, in MenuItem.tsx, and the rule reported it until the identifier check was
		// added: a genuine violation of the convention that the gate does not report, which would
		// have become a second only-cohere divergence arrived at by accident rather than a ruling.
		//
		// Destructuring is `react-component-no-destructuring`'s business, and a destructured
		// parameter's type is often composed (`TypeA & { ... }`) rather than the single name this
		// rule renames.
		{
			"a destructured parameter with a badly named type",
			typeSuffixFile,
			"import type { MenuItemInterface } from './Types';\n" +
				"export function MenuItem({ label, ...buttonProperties }: MenuItemInterface) {\n" +
				"    return <button {...buttonProperties}>{label}</button>;\n}\n",
		},
		{
			"a component with no parameters",
			typeSuffixFile,
			"export function Button() {\n    return <button />;\n}\n",
		},
		// An interface not used as a component's property type is not this rule's business, even
		// when it is badly named.
		{
			"an unrelated interface",
			typeSuffixFile,
			"interface ButtonProps { label: string }\n" +
				"export function Button(properties: { label: string }) {\n" +
				"    return <button>{properties.label}</button>;\n}\n",
		},
		// Outside a React file the rule declines before looking.
		{
			"a component-shaped function in a ts file",
			"source/api/Thing.ts",
			"import React from 'react';\nimport type { ButtonProps } from './Types';\n" +
				"export function Button(properties: ButtonProps) {\n" +
				"    React.useEffect(() => {}, []);\n    return properties;\n}\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runTypeSuffix(test,
				testCase.fileName, testCase.sourceText))
		})
	}
}

// Declaration order used to decide whether the declaration itself was reported, and that was wrong.
//
// The previous version of this test pinned the order dependence deliberately, reasoning that the
// use site is reported either way and that fixing it costs a second walk of the file for a second
// finding about the same rename. Both halves of that were true. The conclusion was still wrong,
// and the reason is the fix rather than the finding.
//
// On the declaration-first ordering the rule emitted one finding carrying one fix, and that fix
// renamed the *usage*. So `CardProps` became `CardProperties` at the call site while the
// declaration kept its old name, and the result parses and does not compile:
//
//	dangling.ts(2,34): error TS2304: Cannot find name 'CardProperties'
//
// A fix pass's parse guard structurally cannot refuse that, because the output is syntactically
// valid. And declaration-first is the conventional ordering, so it was the common case.
//
// The trade was priced as "a second finding about the same rename" when what it actually bought was
// "the fix does not break the file". Recorded at length because the reasoning was careful and still
// reached the wrong answer: it weighed the cost of the walk against the value of the finding, and
// the finding was not the thing at stake.
//
// The fix derives the corrected name rather than appending to the wrong one.
//
// Each type is declared in the file and not exported, since only there is the rename whole and so only
// there is a fix to read the name from.
func TestReactComponentRequirePropertiesTypeSuffixFixDerivesTheName(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, from, to string
	}{
		{"a Props suffix is replaced", "ButtonProps", "ButtonProperties"},
		// The case that separates a derived rename from a blind one: appending gives
		// ButtonInterfaceProperties.
		{"an Interface suffix is replaced", "ButtonInterface", "ButtonProperties"},
		{"a name with no known suffix gets one appended", "ButtonBag", "ButtonBagProperties"},
		// The two suffixes stack, and both go: stripping one wrote SummaryRowPropsProperties (#m0b6r0g).
		{"Props then Interface are both stripped", "SummaryRowPropsInterface", "SummaryRowProperties"},
		// Nothing but suffixes leaves no stem, and the name is Properties, as Props alone becomes.
		// Keeping one suffix to have a stem would write the doubled PropsProperties.
		{"a name that is only suffixes", "PropsInterface", "Properties"},
		{"Props alone", "Props", "Properties"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			source := "interface " + testCase.from + " { label: string }\n" +
				"export function Button(properties: " + testCase.from + ") {\n    return properties.label;\n}\n"
			result := runTypeSuffix(test, typeSuffixFile, source)
			rule_testing.ExpectFindings(test, result, "useInterfaceSuffix", "useComponentPropertyTypeSuffix")
			rule_testing.ExpectFixedSource(test, result,
				"interface "+testCase.to+" { label: string }\n"+
					"export function Button(properties: "+testCase.to+") {\n    return properties.label;\n}\n")
		})
	}
}

// Both orderings, asserted separately, because either alone passes a broken rule.
//
// This is the fixture the original pair could not supply. The rule filled its map of
// component property types from the component listener and read it from the declaration listener,
// one walk in source order, so an interface declared above its component was visited first, saw an
// empty map, and was skipped.
//
// The failure was silent and it produced uncompilable source. The usage still got its fix, so
// `CardProps` became `CardProperties` at the call site while the declaration kept its old name, and
// the result parses. A fix pass's parse guard structurally cannot refuse that.
//
// Declaration-first is the conventional ordering, so this was the common case rather than an edge,
// and the existing fixtures passed because on that ordering the rule emits one finding rather than
// two. `ExpectFindings` asserts a count and cannot tell a missing second finding from correct
// behavior.
func TestReactComponentRequirePropertiesTypeSuffixIsOrderIndependent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		fixed      string
	}{
		{
			name: "the declaration comes first",
			sourceText: "interface CardProps { a: string }\n" +
				"export function Card(properties: CardProps) { return null; }\n",
			fixed: "interface CardProperties { a: string }\n" +
				"export function Card(properties: CardProperties) { return null; }\n",
		},
		{
			name: "the component comes first",
			sourceText: "export function Card(properties: CardProps) { return null; }\n" +
				"interface CardProps { a: string }\n",
			fixed: "export function Card(properties: CardProperties) { return null; }\n" +
				"interface CardProperties { a: string }\n",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runTypeSuffix(test,
				typeSuffixFile, testCase.sourceText)

			// Both halves have to be renamed or the file stops compiling, so the count is the
			// assertion rather than a detail of it.
			if len(result.Diagnostics) != 2 {
				test.Fatalf("wanted two findings, one for the usage and one for the declaration, got %d",
					len(result.Diagnostics))
			}

			// And the fix has to rename both halves. The first finding carries the whole rename and
			// the second carries none, since a second copy of the same fix would only overlap it.
			if len(result.Diagnostics[0].Fixes) != 1 || len(result.Diagnostics[1].Fixes) != 0 {
				test.Fatalf("wanted the rename on the first finding only, got %d and %d fixes",
					len(result.Diagnostics[0].Fixes), len(result.Diagnostics[1].Fixes))
			}
			rule_testing.ExpectFixedSource(test, result, testCase.fixed)
		})
	}
}

// A rename onto a name the file already declares is refused, and the finding stays.
//
// Found on Kirk's real tree rather than in a corpus. `MenuItem.tsx` declares both spellings, which
// is what a codebase mid-migration looks like by definition, and the fix rewrote
//
//	export type MenuItemInterface = MenuItemProperties & { ... }
//
// into a type alias whose name is its own right-hand side:
//
//	TS2300: Duplicate identifier 'MenuItemProperties'
//	TS2456: Type alias 'MenuItemProperties' circularly references itself
//
// Both parse. Same class as the ordering defect this rule shipped an hour earlier: valid syntax,
// broken program, and a fix pass's refusal guard has nothing to catch.
//
// The rule renames toward a fixed convention, so a collision is not an exotic case. Any file
// holding both spellings has one, and holding both spellings is exactly what migrating looks like.
//
// The finding is kept and only the fix is withheld. The name still violates the convention, and
// which of the two declarations survives is a decision only the author can make.
func TestReactComponentRequirePropertiesTypeSuffixRefusesATakenName(test *testing.T) {
	test.Parallel()

	source := "export interface MenuItemProperties { a: string }\n" +
		"export type MenuItemInterface = MenuItemProperties;\n" +
		"export function MenuItem(properties: MenuItemInterface) { return null; }\n"

	result := runTypeSuffix(test, typeSuffixFile, source)
	if len(result.Diagnostics) == 0 {
		test.Fatal("wanted the convention violation still reported, got no findings")
	}
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 0 {
			test.Fatalf("finding %d proposes %d fixes onto a name the file already declares, wanted none",
				index, len(diagnostic.Fixes))
		}
	}
}

// The ordinary case still carries its fix, which is what keeps the guard from being a silencer.
//
// Without this, disabling every fix in the rule passes the test above, and a rule that proposes
// nothing is indistinguishable from one that correctly refuses one collision.
func TestReactComponentRequirePropertiesTypeSuffixStillFixesWhenTheNameIsFree(test *testing.T) {
	test.Parallel()

	// Not exported, since an exported type's rename reaches files this one cannot see and is not
	// offered at all.
	source := "interface MenuItemInterface { a: string }\n" +
		"export function MenuItem(properties: MenuItemInterface) { return null; }\n"

	result := runTypeSuffix(test, typeSuffixFile, source)
	if len(result.Diagnostics) != 2 {
		test.Fatalf("wanted two findings, got %d", len(result.Diagnostics))
	}
	rule_testing.ExpectFixedSource(test, result, "interface MenuItemProperties { a: string }\n"+
		"export function MenuItem(properties: MenuItemProperties) { return null; }\n")
}

// nextRouteTypes stands in for the declaration file Next generates and next-env.d.ts pulls in:
// `PageProps` and `LayoutProps` are globals carrying the framework's names.
const nextRouteTypes = "declare global {\n" +
	"    interface PageProps<Route extends string> { params: Promise<{ route: Route }> }\n" +
	"    interface LayoutProps<Route extends string> { params: Promise<{ route: Route }>; children: unknown }\n" +
	"}\nexport {};\n"

// dependencyFiles is a program holding every kind of dependency the rule leaves alone: Next's globals in
// a declaration file, a stand-in React whose types are a declaration file under node_modules, and a
// package that ships plain TypeScript under node_modules, which is a dependency's although it is not a
// declaration file.
var dependencyFiles = map[string]string{
	".next/types/routes.d.ts":         nextRouteTypes,
	"next-env.d.ts":                   "/// <reference path=\"./.next/types/routes.d.ts\" />\n",
	"node_modules/react/package.json": `{"name": "react", "types": "index.d.ts"}`,
	"node_modules/react/index.d.ts":   "export type ComponentProps<Tag extends string> = { tag: Tag };\n",
	"node_modules/kit/package.json":   `{"name": "kit", "types": "index.ts"}`,
	"node_modules/kit/index.ts":       "export interface KitProps { label: string }\n",
}

// runWithDependencies runs the rule on subject, written at fileName beside dependencyFiles.
func runWithDependencies(test *testing.T, fileName string, subject string) rule_testing.Result {
	test.Helper()
	files := map[string]string{fileName: subject}
	for name, contents := range dependencyFiles {
		files[name] = contents
	}
	return rule_testing.RunTypedFiles(test, ReactComponentRequirePropertiesTypeSuffix, files, fileName)
}

// A type a dependency declares keeps the dependency's name (#kk5kk04). Ownership is decided by where the
// type is declared, so Next's globals, React's types and a package's own TypeScript all pass, each
// through the path that can tell it apart: a declaration file, a node_modules path, and an import
// followed to what it names.
func TestReactComponentRequirePropertiesTypeSuffixLeavesADependencysTypeAlone(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		{
			"Next's global PageProps",
			"app/x/page.tsx",
			"export default function Page(properties: PageProps<'/x'>) {\n    return <main>{String(properties)}</main>;\n}\n",
		},
		{
			"Next's global LayoutProps",
			"app/x/layout.tsx",
			"export default function Layout(properties: LayoutProps<'/x'>) {\n    return <main>{String(properties.children)}</main>;\n}\n",
		},
		{
			"React's ComponentProps, imported by name",
			typeSuffixFile,
			"import type { ComponentProps } from 'react';\n" +
				"export function Button(properties: ComponentProps<'button'>) {\n    return <button>{properties.tag}</button>;\n}\n",
		},
		{
			"React's ComponentProps, through the namespace",
			typeSuffixFile,
			"import * as React from 'react';\n" +
				"export function Button(properties: React.ComponentProps<'button'>) {\n    return <button>{properties.tag}</button>;\n}\n",
		},
		{
			"a package's type shipped as plain TypeScript under node_modules",
			typeSuffixFile,
			"import type { KitProps } from 'kit';\n" +
				"export const Button = (properties: KitProps) => <button>{properties.label}</button>;\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runWithDependencies(test, testCase.fileName, testCase.sourceText))
		})
	}
}

// The fix used to rename Next's global at the parameter, and the program stopped type checking.
//
// `PageProps<'/x'>` became `PageProperties<'/x'>`, which parses and names nothing, so the fix pass's
// parse guard had nothing to refuse. The rule now reports nothing there, so there is no fix to apply,
// while a component of ours in the same file keeps both its findings and both its fixes: skipping the
// dependency's type is not a silencer for the file.
func TestReactComponentRequirePropertiesTypeSuffixNeverRenamesADependencysType(test *testing.T) {
	test.Parallel()

	result := runWithDependencies(test, "app/x/page.tsx",
		"function Card(properties: CardProps) {\n    return <p>{properties.label}</p>;\n}\n"+
			"export default function Page(properties: PageProps<'/x'>) {\n"+
			"    return <Card label={String(properties)} />;\n}\n"+
			"interface CardProps { label: string }\n")
	rule_testing.ExpectFixedSource(test, result,
		"function Card(properties: CardProperties) {\n    return <p>{properties.label}</p>;\n}\n"+
			"export default function Page(properties: PageProps<'/x'>) {\n"+
			"    return <Card label={String(properties)} />;\n}\n"+
			"interface CardProperties { label: string }\n")
	if len(result.Diagnostics) != 2 {
		test.Fatalf("wanted the two findings for CardProps and none for PageProps, got %d", len(result.Diagnostics))
	}
}

// A dependency's name is not collected for the declaration findings, so a declaration of ours that
// happens to share it, in a scope of its own, is not renamed on its account. Collecting it reported the
// helper's interface and renamed it to `KitProperties`, a rename nothing asked for.
func TestReactComponentRequirePropertiesTypeSuffixDoesNotCollectADependencysName(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runWithDependencies(test, typeSuffixFile,
		"import type { KitProps } from 'kit';\n"+
			"export function Button(properties: KitProps) {\n    return <button>{properties.label}</button>;\n}\n"+
			"export function describe() {\n    interface KitProps { label: string }\n"+
			"    const sample: KitProps = { label: 'a' };\n    return sample.label;\n}\n"))
}

// Our own interface without the suffix still fails, at the use and at the declaration, and is renamed, in a
// program that also holds the dependencies: the predicate keeps what our source declares. The interface is
// file-local, since only there is the rename whole.
func TestReactComponentRequirePropertiesTypeSuffixStillFixesOurOwnTypeBesideDependencies(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectFixedSource(test,
		runWithDependencies(test, typeSuffixFile,
			"export function Button(properties: ButtonProps) {\n    return <button>{properties.label}</button>;\n}\n"+
				"interface ButtonProps { label: string }\n"),
		"export function Button(properties: ButtonProperties) {\n    return <button>{properties.label}</button>;\n}\n"+
			"interface ButtonProperties { label: string }\n")
}

// Without a checker no declaration can be established, so no rename is offered.
func TestReactComponentRequirePropertiesTypeSuffixWithoutACheckerIsSilent(test *testing.T) {
	test.Parallel()
	rule_testing.ExpectClean(
		test,
		rule_testing.Run(test, ReactComponentRequirePropertiesTypeSuffix, "/repository/app/x/page.tsx",
			"export default function Page(properties: PageProps<'/x'>) { return null; }"),
	)
}

// Missing generated types are compiler errors, not names this rule may invent.
func TestReactComponentRequirePropertiesTypeSuffixRequiresADeclaration(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source, dependency, fixed string
		findings                        int
	}{
		{name: "unresolved global", source: "export function Page(properties: PageProps) { return null; }"},
		{
			name:   "unresolved import",
			source: "import type { PageProps } from './missing'; export function Page(properties: PageProps) { return null; }",
		},
		{
			name:   "unresolved qualified name",
			source: "export function Page(properties: Missing.PageProps) { return null; }",
		},
		{
			name:   "unresolved name must not collect a different declaration",
			source: "export function Page(properties: PageProps) { return null; } function helper() { interface PageProps { label: string } }",
		},
		{
			name:     "our declaration",
			source:   "interface PageProps { label: string } export function Page(properties: PageProps) { return null; }",
			fixed:    "interface PageProperties { label: string } export function Page(properties: PageProperties) { return null; }",
			findings: 2,
		},
		{
			name:       "dependency declaration",
			source:     "export function Page(properties: PageProps) { return null; }",
			dependency: "interface PageProps { label: string }",
		},
	}
	for _, tc := range cases {
		test.Run(tc.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"app/page.tsx": tc.source}
			if tc.dependency != "" {
				files["routes.d.ts"] = tc.dependency
			}
			result := rule_testing.RunTypedFiles(test, ReactComponentRequirePropertiesTypeSuffix, files, "app/page.tsx")
			if len(result.Diagnostics) != tc.findings {
				test.Fatalf("got %d findings, want %d: %v", len(result.Diagnostics), tc.findings, result.MessageIds())
			}
			if tc.fixed != "" {
				rule_testing.ExpectFixedSource(test, result, tc.fixed+"\n")
			} else {
				for _, diagnostic := range result.Diagnostics {
					if len(diagnostic.Fixes) != 0 {
						test.Fatal("unexpected fix")
					}
				}
			}
		})
	}
}

// Imports used by the positive fixtures must resolve, not merely look like imports.
func runTypeSuffix(test *testing.T, fileName, source string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, ReactComponentRequirePropertiesTypeSuffix, map[string]string{
		fileName:                     source,
		"source/components/Types.ts": "export interface ButtonProps { label: string } export interface ButtonInterface { label: string } export interface ButtonPropertiesBag { label: string } export interface ButtonBag { label: string }",
	}, fileName)
}

// wholeRenameSource is a file-local interface named in every place a type can be: a component's
// parameter, a second component's parameter, an `Omit<>`, an `extends` clause and a local's annotation.
// It holds no JSX, since the fixture program has no `jsx` option and the fixed file is type-checked.
const wholeRenameSource = "interface ButtonInterface { label: string; tone: string }\n" +
	"interface IconButtonShape extends ButtonInterface { icon: string }\n" +
	"type ButtonLabelShape = Omit<ButtonInterface, 'tone'>;\n" +
	"export function Button(properties: ButtonInterface) {\n" +
	"    const copy: ButtonInterface = { ...properties };\n" +
	"    return copy.label;\n}\n" +
	"export function OutlinedButton(properties: ButtonInterface) {\n    return properties.tone;\n}\n" +
	"export function describe(label: ButtonLabelShape, icon: IconButtonShape) {\n" +
	"    return label.label + icon.icon;\n}\n"

// The rename reaches every reference in the file, as one fix, and the program it writes type-checks.
//
// Renaming only the parameter and the declaration wrote a program that parses and does not compile, and
// on one project that was 190 type errors from one `--fix` (#m0b6r0g). So the fixture runs the fix pass
// itself to its fixpoint, as a run does, asserts the text byte for byte, and then asks the checker about
// the program it wrote. The rename lands in one pass with nothing refused: three findings name the type
// and only the first carries the rename, so there is no second copy for the fix pass to turn away.
func TestReactComponentRequirePropertiesTypeSuffixRenamesEveryReference(test *testing.T) {
	test.Parallel()

	result := runTypeSuffix(test, typeSuffixFile, wholeRenameSource)
	rule_testing.ExpectFindings(test, result,
		"useInterfaceSuffix", "useComponentPropertyTypeSuffix", "useComponentPropertyTypeSuffix")

	fixed := fixedTypeSuffixThroughTheFixPass(test,
		map[string]string{typeSuffixFile: wholeRenameSource}, typeSuffixFile)
	want := strings.ReplaceAll(rule_testing.FixtureText(wholeRenameSource), "ButtonInterface", "ButtonProperties")
	if fixed.Text != want {
		test.Fatalf("the fix pass wrote:\n%s\nwant:\n%s", fixed.Text, want)
	}
	if len(fixed.Applied) != 1 || len(fixed.Rejected) != 0 {
		test.Fatalf("wanted one fix landed and none refused, got %d landed and %d refused: %v",
			len(fixed.Applied), len(fixed.Rejected), fixed.Rejected)
	}

	if typeErrors := typeSuffixTypeErrors(test, fixed.Text); len(typeErrors) != 0 {
		test.Fatalf("the fixed program does not type-check: %v", typeErrors)
	}

	// The probe has to be able to see the defect it is guarding against, or its silence above proves
	// nothing. The half rename the rule used to write, the parameter and the declaration only, is what
	// it must catch.
	halfRenamed := strings.Replace(rule_testing.FixtureText(wholeRenameSource),
		"interface ButtonInterface", "interface ButtonProperties", 1)
	halfRenamed = strings.Replace(halfRenamed,
		"Button(properties: ButtonInterface)", "Button(properties: ButtonProperties)", 1)
	if len(typeSuffixTypeErrors(test, halfRenamed)) == 0 {
		test.Fatal("the probe found no type error in a half-renamed program, so it cannot tell a whole rename")
	}
}

// Where the rename cannot be proven whole inside the file, the findings stay and carry no fix.
//
// Each row is a way a reference to the type can sit where this file's walk cannot reach it, or where the
// new name already means something: another file declares the type and keeps its name, another file may
// import it by its old name, or the new name collides. Renaming in this file alone writes a program that
// does not compile, which is worse than no fix.
func TestReactComponentRequirePropertiesTypeSuffixOffersNoFixWhenTheRenameCannotBeWhole(test *testing.T) {
	test.Parallel()

	component := "export function Button(properties: ButtonInterface) {\n    return properties.label;\n}\n"
	cases := []struct {
		name    string
		files   map[string]string
		wantIds []string
	}{
		{
			name: "exported by its declaration",
			files: map[string]string{
				typeSuffixFile: "export interface ButtonInterface { label: string }\n" + component,
			},
			wantIds: []string{"useInterfaceSuffix", "useComponentPropertyTypeSuffix"},
		},
		{
			name: "exported by an export clause",
			files: map[string]string{
				typeSuffixFile: "interface ButtonInterface { label: string }\n" + component +
					"export type { ButtonInterface };\n",
			},
			wantIds: []string{"useInterfaceSuffix", "useComponentPropertyTypeSuffix"},
		},
		{
			name: "exported as the default",
			files: map[string]string{
				typeSuffixFile: "interface ButtonInterface { label: string }\n" + component +
					"export default ButtonInterface;\n",
			},
			wantIds: []string{"useInterfaceSuffix", "useComponentPropertyTypeSuffix"},
		},
		// The declaring file exports it by a clause rather than a modifier, so only the in-file check
		// refuses this one: the clause is in the other file, where this file's export check does not look.
		{
			name: "imported from the file that declares it",
			files: map[string]string{
				typeSuffixFile:                "import type { ButtonInterface } from './Shapes';\n" + component,
				"source/components/Shapes.ts": "interface ButtonInterface { label: string }\nexport type { ButtonInterface };\n",
			},
			wantIds: []string{"useComponentPropertyTypeSuffix"},
		},
		// The new name is not a type the file declares, which the declared-name check catches, but an
		// import, and an interface renamed onto it conflicts with it (TS2440).
		{
			name: "the new name is already imported",
			files: map[string]string{
				typeSuffixFile: "import type { ButtonProperties } from './Shapes';\n" +
					"interface ButtonInterface { label: string }\n" + component +
					"export const sample: ButtonProperties = { tone: 'a' };\n",
				"source/components/Shapes.ts": "export interface ButtonProperties { tone: string }\n",
			},
			wantIds: []string{"useInterfaceSuffix", "useComponentPropertyTypeSuffix"},
		},
		// The type's name where a value is looked for. The checker places it nowhere, so the walk cannot
		// tell it from a reference, and the rename would leave it spelled the old way.
		{
			name: "the type named where a value is looked for",
			files: map[string]string{
				typeSuffixFile: "interface ButtonInterface { label: string }\n" + component +
					"// @ts-expect-error\nexport type ButtonCopy = typeof ButtonInterface;\n",
			},
			wantIds: []string{"useInterfaceSuffix", "useComponentPropertyTypeSuffix"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ReactComponentRequirePropertiesTypeSuffix,
				testCase.files, typeSuffixFile)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			expectNoTypeSuffixFix(test, result)
		})
	}
}

// A label and a member name that only share the type's spelling are no reference to it, so they keep the
// rename its fix and are left as they are. The checker places neither, which is why they are told apart
// from the type's name in a value's place above.
func TestReactComponentRequirePropertiesTypeSuffixRenamesPastALabelAndAMemberName(test *testing.T) {
	test.Parallel()

	result := runTypeSuffix(test, typeSuffixFile, "interface ButtonInterface { label: string }\n"+
		"export function Button(properties: ButtonInterface) {\n"+
		"    ButtonInterface: for (;;) { break ButtonInterface; }\n"+
		"    return (properties as unknown as Record<string, string>).ButtonInterface;\n}\n")
	rule_testing.ExpectFindings(test, result, "useInterfaceSuffix", "useComponentPropertyTypeSuffix")
	rule_testing.ExpectFixedSource(test, result, "interface ButtonProperties { label: string }\n"+
		"export function Button(properties: ButtonProperties) {\n"+
		"    ButtonInterface: for (;;) { break ButtonInterface; }\n"+
		"    return (properties as unknown as Record<string, string>).ButtonInterface;\n}\n")
}

// A file that is a script declares its top-level types for the whole program, so another file may name
// one by its old name, and the rename is not offered.
func TestReactComponentRequirePropertiesTypeSuffixOffersNoFixForAScriptsGlobalType(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTypedScript(test, ReactComponentRequirePropertiesTypeSuffix, typeSuffixFile,
		"interface ButtonInterface { label: string }\n"+
			"function Button(properties: ButtonInterface) {\n    return properties.label;\n}\n")
	rule_testing.ExpectFindings(test, result, "useInterfaceSuffix", "useComponentPropertyTypeSuffix")
	expectNoTypeSuffixFix(test, result)
}

// expectNoTypeSuffixFix fails the test when any finding carries a fix.
func expectNoTypeSuffixFix(test *testing.T, result rule_testing.Result) {
	test.Helper()
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 0 {
			test.Fatalf("finding %d (%s) carries %d fixes, wanted none", index, diagnostic.Message.Id,
				len(diagnostic.Fixes))
		}
	}
}

// fixedTypeSuffixThroughTheFixPass runs the rule over subject, beside the other files, and drives its fixes
// through the fix pass to its fixpoint, asking the rule again after each pass, as a run does.
func fixedTypeSuffixThroughTheFixPass(test *testing.T, files map[string]string, subject string) edit.FileResult {
	test.Helper()
	result, fixTextError := edit.FixText(subject, rule_testing.FixtureText(files[subject]),
		func(_ string, text string) ([]edit.Proposal, error) {
			pass := map[string]string{}
			for name, contents := range files {
				pass[name] = contents
			}
			pass[subject] = text
			ran := rule_testing.RunTypedFiles(test, ReactComponentRequirePropertiesTypeSuffix, pass, subject)
			if ran.SourceFile.Text() != text {
				// The fix pass applies offsets to the text it handed over, so they must be measured on it.
				test.Fatalf("the harness linted text other than the fix pass's")
			}
			return edit.ProposalsFrom(ran.Diagnostics), nil
		}, edit.DefaultMaximumPasses)
	if fixTextError != nil {
		test.Fatalf("the fix pass failed: %v", fixTextError)
	}
	if !result.Converged {
		test.Fatalf("the fix pass did not converge in %d passes", result.Passes)
	}
	return result
}

// typeSuffixTypeErrors is every diagnostic the checker reports on source, written at typeSuffixFile, as
// `TS<code> <message>`.
func typeSuffixTypeErrors(test *testing.T, source string) []string {
	test.Helper()
	probe := rule.Rule[rule.NoOptions]{
		Name:             "test/type-check",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					// The checker this rule already holds, never Program.GetSemanticDiagnostics, which waits
					// on the lock the harness holds while a rule runs.
					for _, diagnostic := range ruleContext.TypeChecker.GetDiagnostics(
						context.Background(),
						ruleContext.SourceFile,
					) {
						ruleContext.ReportNode(node, rule.Message{
							Id:          "typeError",
							Description: fmt.Sprintf("TS%d %s", diagnostic.Code(), diagnostic.MessageText()),
						})
					}
				},
			}
		},
	}
	typeErrors := []string{}
	for _, diagnostic := range rule_testing.RunTyped(test, probe, typeSuffixFile, source).Diagnostics {
		typeErrors = append(typeErrors, diagnostic.Message.Description)
	}
	return typeErrors
}

// schemaOutputSubject is the email component each schema output case judges.
const schemaOutputSubject = "source/emails/WelcomeEmail.tsx"

// Where the schema output fixture keeps nexus's SchemaInterface module, the email's schema, the module of types a
// component in another file imports, and a SchemaOutputType of the product's own.
const (
	schemaOutputInterfaceFile = "libraries/nexus/source/schema/SchemaInterface.ts"
	schemaOutputSchemaFile    = "source/emails/WelcomeEmailSchema.ts"
	schemaOutputTypesFile     = "source/emails/WelcomeEmailTypes.tsx"
	schemaOutputLookAlikeFile = "source/emails/Output.ts"
)

// schemaOutputTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const schemaOutputTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"jsx": "preserve",
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// schemaOutputInterface stands in for nexus's SchemaInterface module: what a schema is, and the type it produces.
const schemaOutputInterface = `
export interface SchemaInterface<Output> {
    readonly decode: (value: unknown) => Output;
}
export type SchemaOutputType<Schema> = Schema extends SchemaInterface<infer Output> ? Output : never;
`

// schemaOutputImports brings in nexus's output type and the email's schema.
const schemaOutputImports = "import type { SchemaOutputType } from '@nexus/source/schema/SchemaInterface';\n" +
	"import type { WelcomeEmailSchema } from './WelcomeEmailSchema';\n"

// schemaOutputAlias is the email's value type, named as nexus/consistency-require-schema-name wants it.
const schemaOutputAlias = "export type WelcomeEmailType = SchemaOutputType<typeof WelcomeEmailSchema>;\n"

// schemaOutputComponent is the email, taking the value type as its properties.
const schemaOutputComponent = "export function WelcomeEmail(properties: WelcomeEmailType) {\n" +
	"    return properties.name;\n}\n"

// schemaOutputFiles is the fixture's program with subject as the email component, and each of edits' files in place
// of the fixture's own.
func schemaOutputFiles(subject string, edits map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":           schemaOutputTsconfig,
		schemaOutputInterfaceFile: schemaOutputInterface,
		schemaOutputSchemaFile: "import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';\n" +
			"export declare const WelcomeEmailSchema: SchemaInterface<{ name: string }>;\n",
		schemaOutputTypesFile:     schemaOutputImports + schemaOutputAlias,
		schemaOutputLookAlikeFile: "export type SchemaOutputType<Of> = Of;\n",
		schemaOutputSubject:       subject,
	}
	for name, contents := range edits {
		files[name] = contents
	}
	return files
}

// A schema's value type is nexus/consistency-require-schema-name's to name, `...Type`, so a component taking one as
// its properties is left alone, at the parameter and at the declaration, whether the alias is in its file or another
// (#yqz2era). It is told by the alias's target, nexus's own SchemaOutputType by symbol, never by the `Type` its name
// ends in: an interface, a plain alias, an alias wrapping the output and an alias of a look-alike, each named
// `...Type`, are still this rule's, and so is every alias where the program's nexus doesn't export SchemaOutputType.
func TestReactComponentRequirePropertiesTypeSuffixLeavesASchemaOutputToTheSchemaRule(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name    string
		subject string
		edits   map[string]string
		wantIds []string
	}{
		{name: "a component in the alias's file taking a schema output named Type",
			subject: schemaOutputImports + schemaOutputAlias + schemaOutputComponent},
		{name: "a component in another file taking a schema output named Type",
			subject: "import type { WelcomeEmailType } from './WelcomeEmailTypes';\n" + schemaOutputComponent},
		{name: "a const component taking a schema output named Type",
			subject: schemaOutputImports + schemaOutputAlias +
				"export const WelcomeEmail = (properties: WelcomeEmailType) => properties.name;\n"},
		{name: "a schema output through a namespace import of nexus, named Type",
			subject: "import type * as Schemas from '@nexus/source/schema/SchemaInterface';\n" +
				"import type { WelcomeEmailSchema } from './WelcomeEmailSchema';\n" +
				"export type WelcomeEmailType = Schemas.SchemaOutputType<typeof WelcomeEmailSchema>;\n" +
				schemaOutputComponent},
		{name: "a schema output named Properties",
			subject: schemaOutputImports + strings.ReplaceAll(schemaOutputAlias+schemaOutputComponent,
				"WelcomeEmailType", "WelcomeEmailProperties")},
		{name: "a plain interface named Type",
			subject: schemaOutputImports + "interface WelcomeEmailType {\n    name: string;\n}\n" +
				schemaOutputComponent,
			wantIds: []string{"useInterfaceSuffix", "useComponentPropertyTypeSuffix"}},
		{name: "a type alias named Type that is no schema output",
			subject: schemaOutputImports + "type WelcomeEmailType = { name: string };\n" + schemaOutputComponent,
			wantIds: []string{"useTypeAliasSuffix", "useComponentPropertyTypeSuffix"}},
		{name: "an alias wrapping a schema output, named Type",
			subject: schemaOutputImports +
				"type WelcomeEmailType = Readonly<SchemaOutputType<typeof WelcomeEmailSchema>>;\n" +
				schemaOutputComponent,
			wantIds: []string{"useTypeAliasSuffix", "useComponentPropertyTypeSuffix"}},
		{name: "an alias of a SchemaOutputType declared outside nexus, named Type",
			subject: "import type { SchemaOutputType } from './Output';\n" +
				"type WelcomeEmailType = SchemaOutputType<{ name: string }>;\n" + schemaOutputComponent,
			wantIds: []string{"useTypeAliasSuffix", "useComponentPropertyTypeSuffix"}},
		{name: "a schema output where nexus exports SchemaOutputType under another name",
			subject: strings.Replace(schemaOutputImports, "{ SchemaOutputType }",
				"{ SchemaValueType as SchemaOutputType }", 1) + schemaOutputAlias + schemaOutputComponent,
			edits: map[string]string{
				schemaOutputInterfaceFile: strings.Replace(schemaOutputInterface,
					"export type SchemaOutputType<Schema>",
					"export type { SchemaOutputType as SchemaValueType };\ntype SchemaOutputType<Schema>", 1),
				// The module of types imports the name this nexus no longer exports, so it is left out.
				schemaOutputTypesFile: "export {};\n",
			},
			wantIds: []string{"useTypeAliasSuffix", "useComponentPropertyTypeSuffix"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := schemaOutputFiles(testCase.subject, testCase.edits)
			expectSchemaOutputProgramTypeChecks(test, files)
			result := rule_testing.RunTypedFiles(test, ReactComponentRequirePropertiesTypeSuffix, files,
				schemaOutputSubject)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// expectSchemaOutputProgramTypeChecks fails a case whose program has a type error in a file of its own, since a
// properties type the checker can't resolve is no type the program owns, which the rule leaves alone, so a quiet
// case would pass for the wrong reason.
func expectSchemaOutputProgramTypeChecks(test *testing.T, files map[string]string) {
	test.Helper()
	probe := rule.Rule[rule.NoOptions]{
		Name:             "test/program-type-check",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					for _, sourceFile := range ruleContext.Program.SourceFiles() {
						if !isSchemaOutputFixtureFile(files, sourceFile.FileName().AsString()) {
							continue
						}
						// The checker the probe already holds, never Program.GetSemanticDiagnostics, which waits on
						// the lock the harness holds while a rule runs.
						for _, diagnostic := range ruleContext.TypeChecker.GetDiagnostics(context.Background(),
							sourceFile) {
							ruleContext.ReportNode(node, rule.Message{
								Id: "typeError",
								Description: fmt.Sprintf("%s: TS%d %s", sourceFile.FileName().AsString(),
									diagnostic.Code(), diagnostic.MessageText()),
							})
						}
					}
				},
			}
		},
	}
	for _, diagnostic := range rule_testing.RunTypedFiles(test, probe, files, schemaOutputSubject).Diagnostics {
		test.Errorf("the fixture has a type error: %s", diagnostic.Message.Description)
	}
}

// isSchemaOutputFixtureFile says whether a program's file is one of the fixture's own, rather than the default
// library.
func isSchemaOutputFixtureFile(files map[string]string, fileName string) bool {
	for name := range files {
		if strings.HasSuffix(fileName, "/"+name) {
			return true
		}
	}
	return false
}

// schemaOutputFingerprintOf is the rule's program fingerprint over a fixture, read through a probe that runs the
// rule's own ProgramFingerprint with the view the walk hands it.
func schemaOutputFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ReactComponentRequirePropertiesTypeSuffix
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = ReactComponentRequirePropertiesTypeSuffix.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, schemaOutputSubject)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// What nexus's SchemaInterface module exports turns a component the rule passed into one it reports, with the
// component's file unchanged, so the module's file is the cache's input: the fingerprint moves with it, and holds
// across an edit that can't change what the rule reads of the program.
func TestReactComponentRequirePropertiesTypeSuffixFingerprintsNexusSchemaInterface(test *testing.T) {
	test.Parallel()
	subject := "import type { WelcomeEmailType } from './WelcomeEmailTypes';\n" + schemaOutputComponent
	plain := schemaOutputFingerprintOf(test, schemaOutputFiles(subject, nil))
	edited := func(name string, contents string) map[string]string {
		return schemaOutputFiles(subject, map[string]string{name: contents})
	}
	if schemaOutputFingerprintOf(test, edited(schemaOutputInterfaceFile,
		schemaOutputInterface+"export const kept = 1;\n")) == plain {
		test.Error("an edit to nexus's SchemaInterface module left the fingerprint unchanged, " +
			"so a file's verdict would replay")
	}
	for name, files := range map[string]map[string]string{
		"an edit to the subject": edited(schemaOutputSubject, subject+"export const kept = 1;\n"),
		"an edit to the alias's module": edited(schemaOutputTypesFile,
			schemaOutputImports+schemaOutputAlias+"export const kept = 1;\n"),
		"a module the rule never reads": edited("source/world/World.ts", "export const world = 1;\n"),
	} {
		if schemaOutputFingerprintOf(test, files) != plain {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}
