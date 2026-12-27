package structure

import (
	"maps"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The fixture the rows below judge a tag in: a Tag held to its theme, and a Day with a variant of its own and no theme.
const (
	tagFolder    = "/repository/libraries/structure/source/components/tags/"
	dayFolder    = "/repository/libraries/structure/source/components/days/"
	tagTheme     = "export const TagVariants = ['Solid', 'Soft'] as const;\n"
	tagComponent = "import type { TagVariants } from './TagTheme';\n" +
		"export function Tag(properties: { variant: (typeof TagVariants)[number] }) {\n    return properties.variant;\n}\n"
	dayComponent = "export function Day(properties: { variant: 'Monday' }) {\n    return properties.variant;\n}\n"

	// noTieReason is what every file is skipped for where the library's components are tied to no theme.
	noTieReason = "no component in the library imports the theme file its names are in"
)

// tagLibrary is files beside the Tag, its theme and the Day.
func tagLibrary(files map[string]string) map[string]string {
	library := map[string]string{
		tagFolder + "TagTheme.ts": tagTheme, tagFolder + "Tag.tsx": tagComponent, dayFolder + "Day.tsx": dayComponent,
	}
	maps.Copy(library, files)
	return library
}

// A tag is judged for the component it leads to, whatever it's called where it's used. Every row's tag has a value the
// theme doesn't, Brand on a Tag and Monday on a Day, and stands beside a tag of the theme's that reports.
func TestATagIsJudgedForWhatItLeadsTo(test *testing.T) {
	test.Parallel()
	const importTag = "import { Tag } from '../tags/Tag';\n"
	const importDay = "import type { Day } from './Day';\n"
	for name, row := range map[string]struct {
		imports  string
		body     string
		isJudged bool
	}{
		"imported by its name": {importTag, `<Tag variant="Brand" />`, true},
		"with children":        {importTag, `<Tag variant="Brand">on</Tag>`, true},
		"imported under another": {
			"import { Tag as Base } from '../tags/Tag';\n", `<Base variant="Brand" />`, true,
		},
		"through a module's name": {
			"import * as Tags from '../tags/Tag';\n", `<Tags.Tag variant="Brand" />`, true,
		},
		"renamed by a barrel": {
			"import { LibraryTag } from './Kit';\n", `<LibraryTag variant="Brand" />`, true,
		},
		"through every star":       {"import { Tag } from './Star';\n", `<Tag variant="Brand" />`, true},
		"in a module a barrel has": {"import { Tags } from './Kit';\n", `<Tags.Tag variant="Brand" />`, true},
		"in a module in a module":  {"import * as Kit from './Kit';\n", `<Kit.Tags.Tag variant="Brand" />`, true},
		"a barrel's default":       {"import Any from './Default';\n", `<Any variant="Brand" />`, true},

		"the file's own": {
			"declare function Tag(properties: { variant: 'Monday' }): unknown;\n", `<Tag variant="Monday" />`, false,
		},
		"an installed package's":   {"import { Tag } from 'day-kit';\n", `<Tag variant="Monday" />`, false},
		"another under its name":   {"import { Day as Tag } from './Day';\n", `<Tag variant="Monday" />`, false},
		"another a barrel renames": {"import { Tag } from './Kit';\n", `<Tag variant="Monday" />`, false},
		"another in a module":      {"import * as Kit from './Kit';\n", `<Kit.Tag variant="Monday" />`, false},
		"the library's second":     {"import { Tag } from '../luggage/Tag';\n", `<Tag variant="Monday" />`, false},
		"the project's": {
			"import { Tag } from '../../../../../app/Tag';\n", `<Tag variant="Monday" />`, false,
		},
		"nothing at all":            {"", `<Tag variant="Monday" />`, false},
		"a module that isn't there": {"import { Tag } from './Gone';\n", `<Tag variant="Monday" />`, false},
		"a name a module hasn't":    {"import * as Kit from './Kit';\n", `<Kit.Gone variant="Monday" />`, false},
		"handed in as a property": {
			importDay, `({ Tag }: { Tag: typeof Day }) => <Tag variant="Monday" />`, false,
		},
		"handed in under a dot": {
			importDay, `(slot: { Tag: typeof Day }) => <slot.Tag variant="Monday" />`, false,
		},
		"the theme's module, handed in under a dot": {
			"import type * as Tags from '../tags/Tag';\n",
			`(slot: typeof Tags) => <slot.Tag variant="Brand" />`, false,
		},
		"taken out of an object": {
			importDay + "declare function useParts(): { Tag: typeof Day };\n",
			`() => { const { Tag } = useParts(); return <Tag variant="Monday" />; }`, false,
		},
		"held in an object at the top": {
			importTag + "const parts = { Tag };\n", `<parts.Tag variant="Brand" />`, false,
		},
		"an inner scope's over the import": {
			importTag + "import { Day } from './Day';\nexport const outer = Tag;\n",
			`() => { const Tag = Day; return <Tag variant="Monday" />; }`, false,
		},
		"the import under a second name": {
			importTag + "const Small = Tag;\n", `<Small variant="Brand" />`, false,
		},
		"a namespace's member": {
			"namespace Tags {\n    export declare function Tag(properties: { variant: 'Monday' }): unknown;\n}\n",
			`<Tags.Tag variant="Monday" />`, false,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			anotherTag := strings.ReplaceAll(dayComponent, "Day(", "Tag(")
			files := tagLibrary(map[string]string{
				dayFolder + "Kit.ts": "export { Day as Tag } from './Day';\n" +
					"export { Tag as LibraryTag } from '../tags/Tag';\nexport * as Tags from '../tags/Tag';\n",
				dayFolder + "Star.ts":    "export * from '../tags/Tag';\n",
				dayFolder + "Default.ts": "export { Tag as default } from '../tags/Tag';\n",
				"/repository/libraries/structure/source/components/luggage/Tag.tsx": anotherTag,
				"/repository/app/Tag.tsx":                       anotherTag,
				"/repository/node_modules/day-kit/package.json": `{ "name": "day-kit", "types": "index.d.ts" }`,
				"/repository/node_modules/day-kit/index.d.ts": "export declare function Tag(" +
					"properties: { variant: 'Monday' }): unknown;\n",
				dayFolder + "Row.tsx": row.imports + "export const judged = " + row.body + ";\n" +
					"import { Tag as Neighbour } from '../tags/Tag';\n" +
					"export const beside = <Neighbour variant=\"Beside\" />;\n",
			})
			want := []string{"Beside"}
			if row.isJudged {
				want = []string{"Brand", "Beside"}
			}
			expectThemeJudgment(test, files, dayFolder+"Row.tsx", want, []string{})
		})
	}
}

// In the component's own file its name is the theme's at the top, and an inner scope's is whatever that scope says. An
// interface beside it under its name changes nothing.
func TestATagInItsComponentsOwnFileGoesByItsScope(test *testing.T) {
	test.Parallel()
	files := tagLibrary(map[string]string{
		tagFolder + "Tag.tsx": "export interface Tag {\n    kind: 'Tag';\n}\n" + tagComponent +
			"export const own = <Tag variant=\"Brand\" />;\n" +
			"export function other(Day: unknown) {\n    const Tag = Day;\n    return <Tag variant=\"Monday\" />;\n}\n" +
			"export function another() {\n    function Tag() {}\n    return <Tag variant=\"Tuesday\" />;\n}\n",
		dayFolder + "Row.tsx": "import { Tag } from '../tags/Tag';\nexport const a = <Tag variant=\"Neon\" />;\n",
	})
	expectThemeJudgment(test, files, tagFolder+"Tag.tsx", []string{"Brand"}, []string{})
	expectThemeJudgment(test, files, dayFolder+"Row.tsx", []string{"Neon"}, []string{})
}

// What the finding names is the tag as it's written, since that's what the reader looks for.
func TestAThemeFindingNamesTheTagAsWritten(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, tagLibrary(map[string]string{
		dayFolder + "Row.tsx": "import * as Tags from '../tags/Tag';\n" +
			"export const a = <Tags.Tag variant=\"Brand\" />;\n",
	}), dayFolder+"Row.tsx")
	rule_testing.ExpectFindings(test, result, "forbiddenThemeValue")
	if said := result.Diagnostics[0].Message.Description; !strings.HasPrefix(said, "<Tags.Tag variant=\"Brand\">") {
		test.Errorf("the finding says %q", said)
	}
}

// A component is held to a theme when it has the theme's name and its file imports the theme, and to another's by an
// alias when its file leads there. Every row is judged beside a Tag that reports.
func TestAComponentIsTiedToItsThemeByItsNameAndItsImport(test *testing.T) {
	test.Parallel()
	const lamps = "/repository/libraries/structure/source/components/lamps/"
	const tips = "/repository/libraries/structure/source/components/tips/"
	popovers := map[string]string{
		lamps + "PopoverTheme.ts": "export const PopoverVariants = ['Plain'] as const;\n",
		lamps + "Popover.tsx":     componentImporting("Popover", "./PopoverTheme"),
	}
	lamp := func(text string) map[string]string {
		return map[string]string{
			lamps + "looks/LampTheme.ts": "export const LampVariants = ['Amber'] as const;\n",
			lamps + "Lamp.tsx":           text,
		}
	}
	const useLampHere = "import { Lamp } from '../lamps/Lamp';\nexport const a = <Lamp variant=\"Brand\" />;\n"
	const useTip = "import { Tip } from '../tips/Tip';\nexport const a = <Tip variant=\"Brand\" />;\n"
	const importLooks = "import './looks/LampTheme';\n"
	const anyLamp = "export declare function Lamp(properties: object): unknown;\n"
	tip := func(specifier string) map[string]string {
		return map[string]string{tips + "Tip.tsx": componentImporting("Tip", specifier)}
	}
	for name, row := range map[string]struct {
		files    map[string]string
		source   string
		isJudged bool
	}{
		"a theme in a folder below": {lamp(componentImporting("Lamp", "./looks/LampTheme")), useLampHere, true},
		"a class":                   {lamp(importLooks + "export class Lamp {}\n"), useLampHere, true},
		"a variable": {
			lamp(importLooks + "export const Lamp = (_: object) => null;\n"), useLampHere, true,
		},
		"exported under its name": {
			lamp(importLooks + "function Lamp() {}\nexport { Lamp };\n"), useLampHere, true,
		},
		"exported under its name, declared under another": {
			lamp(importLooks + "function Bulb() {}\nexport { Bulb as Lamp };\n"), useLampHere, false,
		},
		"its name and no import": {lamp(anyLamp), useLampHere, false},
		"a re-export of the theme and no import": {
			lamp("export type * from './looks/LampTheme';\n" + anyLamp), useLampHere, false,
		},
		"its theme through a barrel": {
			lamp("import type { LampVariants } from './looks/Looks';\n" + anyLamp), useLampHere, false,
		},
		"an import and another name": {
			lamp(importLooks + anyLamp + "export declare function CopyLamp(properties: object): unknown;\n"),
			"import { CopyLamp } from '../lamps/Lamp';\nexport const a = <CopyLamp variant=\"Brand\" />;\n", false,
		},
		"taken out of an object": {
			lamp(importLooks + "declare const parts: { Lamp: () => null };\nexport const { Lamp } = parts;\n"),
			useLampHere, false,
		},
		"an alias that imports the theme":     {tip("../lamps/PopoverTheme"), useTip, true},
		"an alias that imports the component": {tip("../lamps/Popover"), useTip, true},
		"an alias that imports neither":       {tip("../tags/Tag"), useTip, false},
		"an alias that imports a component that isn't tied": {
			map[string]string{
				lamps + "Popover.tsx": "export declare function Popover(properties: object): unknown;\n",
				tips + "Tip.tsx":      componentImporting("Tip", "../lamps/Popover"),
			}, useTip, false,
		},
		"an alias with a theme of its own it doesn't import": {
			map[string]string{
				tips + "TipTheme.ts": "export const TipVariants = ['Bright'] as const;\n",
				tips + "Tip.tsx":     componentImporting("Tip", "../lamps/PopoverTheme"),
			}, useTip, false,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := tagLibrary(popovers)
			maps.Copy(files, map[string]string{lamps + "looks/Looks.ts": "export * from './LampTheme';\n"})
			maps.Copy(files, row.files)
			files[dayFolder+"Row.tsx"] = row.source +
				"import { Tag } from '../tags/Tag';\nexport const beside = <Tag variant=\"Beside\" />;\n"
			want := []string{"Beside"}
			if row.isJudged {
				want = []string{"Brand", "Beside"}
			}
			expectThemeJudgment(test, files, dayFolder+"Row.tsx", want, []string{})
		})
	}
}

// Where the library declares components under its themes' names and none imports its theme, no file can be judged, and
// every file says so. A program that holds a theme and none of the components has nothing wrong with it. And where one
// component comes loose beside others that hold, its theme file carries a note.
func TestALibraryWhoseComponentsAreTiedToNoThemeSaysSo(test *testing.T) {
	test.Parallel()
	const looseTag = "names no component takes: Tag"
	loose := "export declare function Tag(properties: { variant?: string }): unknown;\n"
	project := "/repository/app/Page.tsx"
	files := func(more map[string]string) map[string]string {
		base := tagLibrary(map[string]string{
			dayFolder + "Row.tsx": "import { Tag } from '../tags/Tag';\nexport const a = <Tag variant=\"Brand\" />;\n",
			project:               "import type { TagVariants } from '../libraries/structure/source/components/tags/TagTheme';\n",
		})
		maps.Copy(base, more)
		return base
	}
	everyFile := func(test *testing.T, files map[string]string, judged []string, reported []string, skips []string) {
		test.Helper()
		for _, path := range judged {
			expectThemeJudgment(test, files, path, []string{}, skips)
		}
		expectThemeJudgment(test, files, dayFolder+"Row.tsx", reported, skips)
	}
	every := []string{tagFolder + "TagTheme.ts", tagFolder + "Tag.tsx", dayFolder + "Day.tsx", project}

	test.Run("tied", func(test *testing.T) {
		test.Parallel()
		everyFile(test, files(nil), every, []string{"Brand"}, []string{})
	})
	test.Run("declared and not tied", func(test *testing.T) {
		test.Parallel()
		untied := files(map[string]string{tagFolder + "Tag.tsx": loose})
		everyFile(test, untied, every, []string{}, []string{noTieReason})
	})
	test.Run("a type imported and no component", func(test *testing.T) {
		test.Parallel()
		alone := files(nil)
		delete(alone, tagFolder+"Tag.tsx")
		everyFile(test, alone, []string{dayFolder + "Day.tsx", project}, []string{}, []string{})
		expectThemeJudgment(test, alone, tagFolder+"TagTheme.ts", []string{}, []string{looseTag})
	})
	test.Run("the only component under another name", func(test *testing.T) {
		test.Parallel()
		inner := files(map[string]string{tagFolder + "Tag.tsx": "import './TagTheme';\nfunction InnerTag(properties: " +
			"{ variant?: string }) {}\nexport { InnerTag as Tag };\n"})
		others := []string{tagFolder + "Tag.tsx", dayFolder + "Day.tsx", project}
		everyFile(test, inner, others, []string{}, []string{})
		expectThemeJudgment(test, inner, tagFolder+"TagTheme.ts", []string{}, []string{looseTag})
	})
	test.Run("one loose beside one that holds", func(test *testing.T) {
		test.Parallel()
		mixed := withLamps(files(map[string]string{
			tagFolder + "Tag.tsx": loose, lampThemePath: "export const LampVariants = ['Amber'] as const;\n",
			lampLibraryPath: useLamp,
		}))
		expectThemeJudgment(test, mixed, tagFolder+"TagTheme.ts", []string{}, []string{looseTag})
		expectThemeJudgment(test, mixed, lampThemePath, []string{}, []string{})
		expectThemeJudgment(test, mixed, dayFolder+"Row.tsx", []string{}, []string{})
		expectThemeJudgment(test, mixed, lampLibraryPath, []string{"Neon"}, []string{})
	})
	test.Run("an alias alone takes a theme's names", func(test *testing.T) {
		test.Parallel()
		popover := "/repository/libraries/structure/source/components/popovers/PopoverTheme.ts"
		tipped := map[string]string{
			popover:                  "export const PopoverVariants = ['Plain'] as const;\n",
			dayFolder + "Tip.tsx":    componentImporting("Tip", "../popovers/PopoverTheme"),
			dayFolder + "UseTip.tsx": "import { Tip } from './Tip';\nexport const a = <Tip variant=\"Brand\" />;\n",
		}
		expectThemeJudgment(test, tipped, popover, []string{}, []string{})
		expectThemeJudgment(test, tipped, dayFolder+"UseTip.tsx", []string{"Brand"}, []string{})
	})
}

// A name two files declare together is no one component's: which of them a value was written for can't be told.
func TestATagTwoFilesDeclareIsLeftAlone(test *testing.T) {
	test.Parallel()
	use := "import { Tag } from '../tags/Tag';\nimport './TagExtras';\nexport const a = <Tag variant=\"Brand\" />;\n"
	files := tagLibrary(map[string]string{dayFolder + "Row.tsx": use, dayFolder + "TagExtras.ts": "export {};\n"})
	expectThemeJudgment(test, files, dayFolder+"Row.tsx", []string{"Brand"}, []string{})
	files[dayFolder+"TagExtras.ts"] = "export {};\ndeclare module '../tags/Tag' {\n    interface Tag {\n" +
		"        kind: 'Tag';\n    }\n}\n"
	expectThemeJudgment(test, files, dayFolder+"Row.tsx", []string{}, []string{})
}

// No question about `<slot.Tag>` moves a type in the callback for whoever asks next, the rule's own or one for the
// whole tag. The checker answers a dotted name by the type of what stands before the dot, and settling that before the
// call around the callback is resolved can change it: in a file nobody checked, `slot.live` is `unknown` to a rule that
// asks for each name as the walk meets it, and `any` once the whole tag was asked for. A file is checked before its
// rules.
func TestNoQuestionAboutADottedTagMovesAType(test *testing.T) {
	test.Parallel()
	source := "declare namespace JSX { interface Element { kind: 'e' } }\n" +
		"declare function part(properties: { variant: 'Monday' }): JSX.Element;\n" +
		"declare function Box(properties: { render: () => unknown }): JSX.Element;\n" +
		"declare function pipe<const A extends Record<string, unknown>, B>(\n" +
		"    first: A, then: (held: NoInfer<A>) => B,\n): B;\n" +
		"export const box = <Box render={() => {\n" +
		"    return pipe(Promise.resolve({ Tag: part, live: true }), (slot) => {\n" +
		"        const element = <slot.Tag variant=\"Brand\" />;\n        return { live: slot.live };\n    });\n}} />;\n"
	typesAfter := func(run string, first func(ruleContext rule.Context, element *ast.Node)) string {
		return typesHeardAfter(test, tagLibrary(map[string]string{
			dayFolder + "Row.tsx": source + "// " + run + "\n",
		}), first)
	}
	unasked := typesAfter("nothing asked first", func(rule.Context, *ast.Node) {
		// Nothing, which is what the other runs are held to.
	})
	if !strings.Contains(unasked, "live: ") {
		test.Fatalf("the names in the callback were never asked about:\n%s", unasked)
	}
	judged := typesAfter("the rule first", func(ruleContext rule.Context, element *ast.Node) {
		judgeSelfClosing(test, ruleContext, element)
	})
	if judged != unasked {
		test.Errorf("after the rule judged the tag the types are\n%s\nand without it\n%s", judged, unasked)
	}
	askedWhole := typesAfter("the whole tag first", func(ruleContext rule.Context, element *ast.Node) {
		ruleContext.TypeChecker.GetSymbolAtLocation(element.AsJsxSelfClosingElement().TagName)
	})
	if askedWhole != unasked {
		test.Errorf("after the whole tag was asked for the types are\n%s\nand without it\n%s", askedWhole, unasked)
	}
}

// typesHeardAfter is the type of each name in the days' Row.tsx, asked in the order they stand, first being called at
// each self-closing element on the way. Each call wants a text of its own there, since the harness keeps a fixture's
// program, and a checker that was asked once answers the next run from what it settled.
func typesHeardAfter(
	test *testing.T,
	files map[string]string,
	first func(ruleContext rule.Context, element *ast.Node),
) string {
	test.Helper()
	var said []string
	probe := BoundaryNoProjectThemeValue
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		said = nil
		var names []*ast.Node
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			if node.Kind == ast.KindIdentifier {
				names = append(names, node)
			}
			if node.Kind == ast.KindJsxSelfClosingElement {
				first(ruleContext, node)
			}
			return node.ForEachChild(visit)
		}
		ruleContext.SourceFile.AsNode().ForEachChild(visit)
		for _, name := range names {
			asked := ruleContext.TypeChecker.GetTypeAtLocation(name)
			said = append(said, name.Text()+": "+ruleContext.TypeChecker.TypeToString(asked))
		}
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, dayFolder+"Row.tsx")
	return strings.Join(said, "\n")
}

// judgeSelfClosing has the rule judge one self-closing element, and fails where it listens to none.
func judgeSelfClosing(test *testing.T, ruleContext rule.Context, element *ast.Node) {
	test.Helper()
	listeners := BoundaryNoProjectThemeValue.Run(ruleContext, rule.Given[rule.NoOptions]{})
	if listeners[ast.KindJsxSelfClosingElement] == nil {
		test.Fatal("the rule listens to no element here, so it judged nothing")
	}
	listeners[ast.KindJsxSelfClosingElement](element)
}
