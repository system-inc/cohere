package tailwind

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

const physicalDirectionFile = "source/components/Thing.tsx"

// physicalDirectionStylesheetPath is where a fixture with Tailwind keeps its stylesheet: the first of
// tailwind_entry_point's entryPointCandidates, and the entry point Structure's settings name.
const physicalDirectionStylesheetPath = "app/_theme/styles/theme.css"

// physicalDirectionTailwind is how much of Tailwind a fixture project holds.
type physicalDirectionTailwind string

const (
	// physicalDirectionWithTailwind is a stylesheet and an installed tailwindcss, a project whose design
	// system is Tailwind.
	physicalDirectionWithTailwind physicalDirectionTailwind = "WithTailwind"
	// physicalDirectionBrokenStylesheet is an installed tailwindcss and a stylesheet that is found and fails to
	// build: its import carries a modifier the loader refuses, as TestDesignSystemRefusesRatherThanHalfBuilding
	// shows. Tailwind is still the project's design system.
	physicalDirectionBrokenStylesheet physicalDirectionTailwind = "BrokenStylesheet"
	// physicalDirectionPackageOnly is an installed tailwindcss and no stylesheet of the project's own, a
	// library inside a repository whose node_modules holds Tailwind for another part of it.
	physicalDirectionPackageOnly physicalDirectionTailwind = "PackageOnly"
	// physicalDirectionWithoutTailwind is neither.
	physicalDirectionWithoutTailwind physicalDirectionTailwind = "WithoutTailwind"
)

// structureTailwindSettings is settings["better-tailwindcss"] as Structure's set writes them, written
// fresh: the stylesheet, and the attributes, callees and variables that carry classes.
const structureTailwindSettings = `{
	"entryPoint": "./app/_theme/styles/theme.css",
	"attributes": ["class", "className", ["class", [{"match": "strings"}]], ["className", [{"match": "strings"}]]],
	"callees": [["mergeClassNames", [{"match": "strings"}]], ["createVariantClassNames", [{"match": "strings"}]]],
	"variables": [[".*[Cc]lassName$", [{"match": "strings"}]], [".*[Cc]lassNames$", [{"match": "strings"}]]]
}`

// structureOptions is the rule's options as its registration decodes Structure's settings, through the
// decoder every better-tailwindcss rule uses, so a row proves the settings reach this rule. Anchored at no
// directory, so the entry point resolves against the fixture's own root.
func structureOptions(test *testing.T) rule.Given[NoPhysicalDirectionOptions] {
	test.Helper()
	decoded, decodeError := decodeTailwindOptionsAt[NoPhysicalDirectionOptions]()(nil, rule.OptionsBase{
		Settings: map[string]json.RawMessage{"better-tailwindcss": json.RawMessage(structureTailwindSettings)},
	})
	if decodeError != nil {
		test.Fatalf("decoding Structure's settings for the rule: %v", decodeError)
	}
	return rule.Configured(decoded)
}

// runPhysicalDirection runs the rule over a program holding fileName and as much of Tailwind as
// tailwind says. The rule reads the design system through the program, so a harness without one would
// leave it quiet on every row and prove nothing.
func runPhysicalDirection(
	test *testing.T,
	fileName string,
	source string,
	options rule.Given[NoPhysicalDirectionOptions],
	tailwind physicalDirectionTailwind,
) rule_testing.Result {
	test.Helper()
	return runPhysicalDirectionFiles(test, map[string]string{fileName: source}, fileName, options, tailwind)
}

// runPhysicalDirectionFiles is runPhysicalDirection over a project the caller writes, for a row that needs a
// file beside the one judged.
func runPhysicalDirectionFiles(
	test *testing.T,
	files map[string]string,
	fileName string,
	options rule.Given[NoPhysicalDirectionOptions],
	tailwind physicalDirectionTailwind,
) rule_testing.Result {
	test.Helper()
	project := maps.Clone(files)
	switch tailwind {
	case physicalDirectionWithTailwind:
		project[physicalDirectionStylesheetPath] = "@import \"tailwindcss\";\n"
	case physicalDirectionBrokenStylesheet:
		project[physicalDirectionStylesheetPath] = "@import \"tailwindcss\" theme(reference);\n"
	default:
		// A project without a stylesheet still has its package. It also keeps every project at one file or
		// more beside the judged one, so the docs, which show the shortest case of the fewest files, show a
		// quiet string and not a quiet `className` in a project whose missing Tailwind the reader cannot see.
		project["package.json"] = `{"name": "library", "private": true}`
	}
	packageRoot := vendored.TailwindPackageRootForTest(test)
	return rule_testing.RunTypedFilesWithSetupGiven(test, NoPhysicalDirection, project, fileName, options,
		func(root string) {
			if tailwind == physicalDirectionWithoutTailwind {
				return
			}
			modules := filepath.Join(root, "node_modules")
			if createDirectoryError := os.MkdirAll(modules, 0o755); createDirectoryError != nil {
				test.Fatalf("creating the fixture node_modules: %v", createDirectoryError)
			}
			if symlinkError := os.Symlink(packageRoot, filepath.Join(modules, "tailwindcss")); symlinkError != nil {
				test.Fatalf("linking the vendored tailwindcss into the fixture: %v", symlinkError)
			}
		})
}

// The rule judges a string as a class list only where Tailwind is the project's design system and the
// string sits where the settings say classes go (#e4tpqvk). Each gate has a row that fires with it open
// and a row that is quiet with it shut, so neither can go missing unseen.
func TestNoPhysicalDirectionJudgesOnlyClassesUnderTailwind(test *testing.T) {
	test.Parallel()
	pageFile := "app/settings/page.tsx"
	cases := []struct {
		name       string
		fileName   string
		sourceText string
		structure  bool
		tailwind   physicalDirectionTailwind
		count      int
	}{
		{
			"a Structure page's className",
			pageFile,
			"export function Page() {\n    return <div className=\"ml-4\" />;\n}\n",
			true, physicalDirectionWithTailwind, 1,
		},
		{
			"a callee Structure's settings name",
			pageFile,
			"declare function mergeClassNames(...classNames: string[]): string;\n" +
				"export const merged = mergeClassNames('flex ml-4');\n",
			true, physicalDirectionWithTailwind, 1,
		},
		{
			"a variable Structure's settings name",
			pageFile,
			"export const buttonClassName = 'flex ml-4';\n",
			true, physicalDirectionWithTailwind, 1,
		},
		{
			"a callee upstream's defaults name, with no settings",
			pageFile,
			"declare function cn(...classNames: string[]): string;\nexport const merged = cn('flex ml-4');\n",
			false, physicalDirectionWithTailwind, 1,
		},
		{
			"a className in a project whose stylesheet fails to build",
			pageFile,
			"export function Page() {\n    return <div className=\"ml-4\" />;\n}\n",
			true, physicalDirectionBrokenStylesheet, 1,
		},
		{
			"a className in a project whose package holds no stylesheet",
			pageFile,
			"export function Page() {\n    return <div className=\"ml-4\" />;\n}\n",
			false, physicalDirectionPackageOnly, 0,
		},
		{
			"a className in a project with no Tailwind",
			pageFile,
			"export function Page() {\n    return <div className=\"ml-4\" />;\n}\n",
			false, physicalDirectionWithoutTailwind, 0,
		},
		{
			"Structure's settings where tailwindcss does not resolve",
			pageFile,
			"export function Page() {\n    return <div className=\"ml-4\" />;\n}\n",
			true, physicalDirectionWithoutTailwind, 0,
		},
		{
			"a library test's npm package name",
			"source/commands/Install.Test.ts",
			"declare function install(name: string): void;\ninstall('left-pad');\n",
			false, physicalDirectionWithTailwind, 0,
		},
		{
			"a library test's package name under Structure's settings",
			"source/commands/Install.Test.ts",
			"declare function install(name: string): void;\ninstall('left-pad');\n",
			true, physicalDirectionWithTailwind, 0,
		},
		{
			"a library test's title about reading direction",
			"source/report/Shape.Test.ts",
			"declare function it(title: string, body: () => void): void;\n" +
				"it('a right-to-left override is a format character', () => {});\n",
			true, physicalDirectionWithTailwind, 0,
		},
		// A sentence passes the shape test, since `dose` has a class's shape, and `right-sized` matches the
		// `right-` family, so only the class-position gate keeps a translation's prose quiet.
		{
			"prose in a translation value",
			"app/_localization/translations/stack/en.ts",
			"export default { answer: 'Every dose is right-sized for what your body can absorb overnight.' };\n",
			true, physicalDirectionWithTailwind, 0,
		},
		{
			"a callee Structure's settings do not name",
			pageFile,
			"declare function cn(...classNames: string[]): string;\nexport const merged = cn('flex ml-4');\n",
			true, physicalDirectionWithTailwind, 0,
		},
		{
			"a theme array the settings do not name",
			pageFile,
			"export const dialogTheme = ['flex items-center', 'fixed left-[50%]'];\n",
			true, physicalDirectionWithTailwind, 0,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			options := rule.Given[NoPhysicalDirectionOptions]{}
			if testCase.structure {
				options = structureOptions(test)
			}
			result := runPhysicalDirection(test, testCase.fileName, testCase.sourceText, options, testCase.tailwind)
			if testCase.count == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			expected := make([]string, testCase.count)
			for index := range expected {
				expected[index] = "useLogicalClass"
			}
			rule_testing.ExpectFindings(test, result, expected...)
		})
	}
}

func TestNoPhysicalDirectionFires(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name       string
		sourceText string
		count      int
	}{
		// One per family, because each is a separate table entry and a rule missing one would pass
		// every fixture written for the others.
		{"margin left", "export const className = 'flex ml-4';\n", 1},
		{"margin right", "export const className = 'flex mr-4';\n", 1},
		{"padding left", "export const className = 'flex pl-4';\n", 1},
		{"padding right", "export const className = 'flex pr-4';\n", 1},
		{"text left", "export const className = 'flex text-left';\n", 1},
		{"text right", "export const className = 'flex text-right';\n", 1},
		{"position left", "export const className = 'flex left-0';\n", 1},
		{"position right", "export const className = 'flex right-0';\n", 1},
		{"border left bare", "export const className = 'flex border-l';\n", 1},
		{"border left with value", "export const className = 'flex border-l-2';\n", 1},
		{"border right bare", "export const className = 'flex border-r';\n", 1},
		{"border right with value", "export const className = 'flex border-r-2';\n", 1},
		{"rounded left bare", "export const className = 'flex rounded-l';\n", 1},
		{"rounded left with value", "export const className = 'flex rounded-l-md';\n", 1},
		{"rounded right bare", "export const className = 'flex rounded-r';\n", 1},
		{"rounded right with value", "export const className = 'flex rounded-r-md';\n", 1},
		{"scroll margin left", "export const className = 'flex scroll-ml-4';\n", 1},
		{"scroll margin right", "export const className = 'flex scroll-mr-4';\n", 1},
		{"scroll padding left", "export const className = 'flex scroll-pl-4';\n", 1},
		{"scroll padding right", "export const className = 'flex scroll-pr-4';\n", 1},
		// Variant prefixes strip before the base is tested.
		{"a responsive prefix", "export const className = 'flex md:ml-4';\n", 1},
		{"stacked prefixes", "export const className = 'flex md:hover:ml-4';\n", 1},
		// A negative value on a family the original allows one on.
		{"a negative margin", "export const className = 'flex -ml-4';\n", 1},
		// Several violations in one string report separately, matching the original's per-violation
		// report loop.
		{"two violations in one string", "export const className = 'ml-4 mr-4';\n", 2},
		// Reached through each surface upstream's defaults read: a JSX attribute, a call argument, and a
		// variable named for classes, its array's entries included.
		{"a jsx attribute", "export const element = <div className=\"flex ml-4\" />;\n", 1},
		{"a call argument", "export const merged = cn('flex ml-4');\n", 1},
		{"an array entry", "export const className = [\n    'flex items-center',\n    'fixed left-[50%]',\n];\n", 1},
		// Template literals: the static head and the piece after an interpolation. A rule reading
		// only the head would pass the first and miss the second.
		{"a template with no holes", "export const className = `flex ml-4`;\n", 1},
		{"a template head", "export const className = `flex ml-4 ${other}`;\n", 1},
		{"a template tail after a hole", "export const className = `flex ${other} ml-4`;\n", 1},
		// The exact strings the tree carries, so the fixtures and the answer key agree.
		{"the dialog theme string", "export const className = 'fixed top-[50%] left-[50%] z-50 outline-none';\n", 1},
		{
			"the scroll area string",
			"export const className = 'before:absolute before:top-1/2 before:left-1/2 before:size-full';\n",
			1,
		},
		// Near look-alikes of centering, each one translate or anchor away from the silent pairs in
		// TestNoPhysicalDirectionStaysSilent, so each condition of the pairing is pinned on its own.
		{"a translate under different variants", "export const className = 'before:left-1/2 -translate-1/2';\n", 1},
		{"a variant translate beside a bare anchor", "export const className = 'left-1/2 md:-translate-x-1/2';\n", 1},
		{"variants in another order", "export const className = 'md:hover:left-1/2 hover:md:-translate-x-1/2';\n", 1},
		{"a translate on the y axis only", "export const className = 'left-1/2 -translate-y-1/2';\n", 1},
		{"a left anchor pushed forward", "export const className = 'left-1/2 translate-x-1/2';\n", 1},
		{"a right anchor pulled back", "export const className = 'right-1/2 -translate-x-1/2';\n", 1},
		{"an anchor not at half", "export const className = 'left-1/3 -translate-x-1/2';\n", 1},
		{"a negative anchor", "export const className = '-left-1/2 -translate-x-1/2';\n", 1},
		{"a translate not by half", "export const className = 'left-1/2 -translate-x-1/3';\n", 1},
		{"a double negative translate", "export const className = 'left-1/2 -translate-x-[-50%]';\n", 1},
		{"a translate in another string", "export const merged = cn('left-1/2', '-translate-x-1/2');\n", 1},
		{
			"a centered anchor beside a physical margin",
			"export const className = 'left-1/2 -translate-x-1/2 ml-4';\n",
			1,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runPhysicalDirection(test, physicalDirectionFile, testCase.sourceText,
				rule.Given[NoPhysicalDirectionOptions]{}, physicalDirectionWithTailwind)
			expected := make([]string, testCase.count)
			for index := range expected {
				expected[index] = "useLogicalClass"
			}
			rule_testing.ExpectFindings(test, result, expected...)
		})
	}
}

func TestNoPhysicalDirectionStaysSilent(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		// The logical classes the rule is asking for. These are the replacement text itself, so a
		// rule that matched its own output would loop forever under the fixer.
		{"logical margin", physicalDirectionFile, "export const className = 'flex ms-4 me-4';\n"},
		{"logical padding", physicalDirectionFile, "export const className = 'flex ps-4 pe-4';\n"},
		{"logical text alignment", physicalDirectionFile, "export const className = 'flex text-start text-end';\n"},
		{"logical border and rounded", physicalDirectionFile, "export const className = 'border-s-2 rounded-e-md';\n"},
		{"logical position", physicalDirectionFile, "export const className = 'flex start-0 end-0';\n"},
		// The direction-aware escape hatch, which is the one case where a physical class is right.
		{"an rtl prefix", physicalDirectionFile, "export const className = 'flex rtl:ml-4';\n"},
		{"an ltr prefix", physicalDirectionFile, "export const className = 'flex ltr:mr-4';\n"},
		{"a direction prefix among others", physicalDirectionFile, "export const className = 'flex md:rtl:ml-4';\n"},
		// Classes that begin with the same letters but are not the family. `mladder` shares three
		// characters with `ml-`, and a prefix test without the dash would match it.
		{
			"a class merely starting with the letters",
			physicalDirectionFile,
			"export const className = 'flex mlauto';\n",
		},
		{"a bare prefix with no value", physicalDirectionFile, "export const className = 'flex ml-';\n"},
		// Unrelated classes that contain the words.
		{
			"a class containing left elsewhere",
			physicalDirectionFile,
			"export const className = 'flex overflow-hidden';\n",
		},
		{
			"the word left in prose",
			physicalDirectionFile,
			"export const className = 'You have items left in your cart';\n",
		},
		{"a sentence", physicalDirectionFile, "export const className = 'Align the text to the left side';\n"},
		// Strings that are not classes at all, which is what the shape test exists for. A class
		// position can still hold one, so these sit in one, where only the shape test keeps them quiet.
		// These three are what the shape test alone stands on. Each contains a token that is itself a
		// physical-direction class by name, so the mapping table matches it, and each is rejected
		// because no token in the string passes the class-shape test. Without them, deleting the
		// shape test kills no fixture, and the one guard between this rule and the prose a class
		// variable can hold is unpinned. Mutation found exactly that.
		{
			"a documentation path naming a class",
			physicalDirectionFile,
			"export const className = 'See docs/text-left.md';\n",
		},
		{"a class name inside braces", physicalDirectionFile, "export const className = '{{ml-4}}';\n"},
		{"a class name with trailing punctuation", physicalDirectionFile, "export const className = 'ml-4;';\n"},
		{"a url", physicalDirectionFile, "export const className = 'https://example.com/left/right';\n"},
		{"a file path", physicalDirectionFile, "export const className = '/repository/source/Thing.ts';\n"},
		{"an identifier-like string", physicalDirectionFile, "export const className = 'someIdentifierName';\n"},
		{"an empty string", physicalDirectionFile, "export const className = '';\n"},
		// A negative on an exact-match family. The original's pattern for these has no negative
		// group, so `-text-left` is not a violation to the gate even though it looks like one.
		{"a negative on an exact family", physicalDirectionFile, "export const className = 'flex -text-left';\n"},
		// A 50% anchor pulled back by half the element's width is centering, the same in both
		// directions. Each spelling the pairing reads, then the two strings Structure carries.
		{
			"a centered left anchor",
			physicalDirectionFile,
			"export const className = 'absolute left-1/2 -translate-x-1/2';\n",
		},
		{"a translate on both axes", physicalDirectionFile, "export const className = 'left-1/2 -translate-1/2';\n"},
		{
			"the translate written first",
			physicalDirectionFile,
			"export const className = '-translate-x-1/2 left-1/2';\n",
		},
		{"arbitrary percentages", physicalDirectionFile, "export const className = 'left-[50%] -translate-x-[50%]';\n"},
		{
			"a negative arbitrary translate",
			physicalDirectionFile,
			"export const className = 'left-[50%] translate-x-[-50%]';\n",
		},
		{
			"a negative arbitrary translate on both axes",
			physicalDirectionFile,
			"export const className = 'left-1/2 translate-[-50%]';\n",
		},
		{
			"a right anchor pushed forward",
			physicalDirectionFile,
			"export const className = 'right-1/2 translate-x-1/2';\n",
		},
		{
			"an arbitrary right anchor pushed forward",
			physicalDirectionFile,
			"export const className = 'right-[50%] translate-[50%]';\n",
		},
		{
			"stacked variants on both",
			physicalDirectionFile,
			"export const className = 'md:hover:left-1/2 md:hover:-translate-x-1/2';\n",
		},
		{
			"the scroll area thumb's touch target",
			physicalDirectionFile,
			"export const className = 'before:absolute before:top-1/2 before:left-1/2 before:size-full " +
				"before:min-h-11 before:min-w-11 before:-translate-1/2';\n",
		},
		{
			"the dialog theme string with its translate written in",
			physicalDirectionFile,
			"export const className = 'fixed top-[50%] left-[50%] z-50 -translate-1/2 outline-none';\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runPhysicalDirection(test, testCase.fileName, testCase.sourceText,
				rule.Given[NoPhysicalDirectionOptions]{}, physicalDirectionWithTailwind))
		})
	}
}

// The rule's findings are keyed on the design system's read set, as the better-tailwindcss rules' are: a
// stylesheet appearing where none was, or going, moves a verdict on a file nobody touched, so a findings
// cache keyed on the file's bytes alone would replay the old one. The settings it reads are in every entry's
// settings fingerprint already.
func TestNoPhysicalDirectionIsCachedOnTheDesignSystem(test *testing.T) {
	test.Parallel()
	pure, typeAware, design, derived, uncacheable := program.CacheClasses(
		[]rule.Entry{rule_testing.EntryOf(test, NoPhysicalDirection)},
	)
	if len(design) != 1 || len(pure)+len(typeAware)+len(derived)+len(uncacheable) != 0 {
		test.Fatalf("the rule is cached as %d pure, %d type-aware, %d design-system, %d derived and %d "+
			"uncacheable, want design-system alone", len(pure), len(typeAware), len(design), len(derived),
			len(uncacheable))
	}
}

// The file gate: only .ts and .tsx, and an Adamic `.a` as the `.ts` it is. The JavaScript file sits in a
// program that holds it, beside a `.ts` file with the same text that reports, so its quiet is the gate's.
func TestNoPhysicalDirectionLeavesJavaScriptAlone(test *testing.T) {
	test.Parallel()
	source := "export const className = 'flex ml-4';\n"
	files := func() map[string]string {
		return map[string]string{
			"tsconfig.json": `{"compilerOptions": {"allowJs": true, "lib": ["ES2022"], "types": []}, ` +
				`"include": ["**/*.ts", "**/*.js"]}`,
			"source/Thing.js":            source,
			"source/components/Thing.ts": source,
		}
	}
	rule_testing.ExpectFindings(test, runPhysicalDirectionFiles(test, files(), "source/components/Thing.ts",
		rule.Given[NoPhysicalDirectionOptions]{}, physicalDirectionWithTailwind), "useLogicalClass")
	rule_testing.ExpectClean(test, runPhysicalDirectionFiles(test, files(), "source/Thing.js",
		rule.Given[NoPhysicalDirectionOptions]{}, physicalDirectionWithTailwind))
}
