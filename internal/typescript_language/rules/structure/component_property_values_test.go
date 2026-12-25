package structure

import (
	"maps"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A value the library writes into the property's own type is let through, however the component is declared and
// wherever in the library the string is written. One that the type allows and the library didn't write as a string is
// reported. Every row's Tag imports its theme and is given Own, which the theme doesn't have, and stands beside a
// value nobody wrote, which is reported.
func TestAValueTheLibraryWritesInThePropertyIsLetThrough(test *testing.T) {
	test.Parallel()
	const project = "/repository/app/"
	function := func(property string) string {
		return "export declare function Tag(properties: { " + property + " }): unknown;\n"
	}
	for name, row := range map[string]struct {
		tag       string
		files     map[string]string
		isAllowed bool
	}{
		"a string alone":         {function("variant?: 'Own'"), nil, true},
		"first in a union":       {function("variant?: 'Own' | Names"), nil, true},
		"last in a union":        {function("variant?: Names | 'Own'"), nil, true},
		"in parentheses":         {function("variant?: Names | ('Own' | 'More')"), nil, true},
		"in a template":          {function("variant?: Names | `Own`"), nil, true},
		"in an alias":            {"type Mine = 'Own';\n" + function("variant?: Names | Mine"), nil, true},
		"in an alias's alias":    {"type Mine = Ours;\ntype Ours = 'Own';\n" + function("variant?: Mine"), nil, true},
		"in an alias read twice": {"type Mine = 'More';\n" + function("variant?: Mine | Mine | 'Own'"), nil, true},
		"in another file's alias": {
			"import type { Kind as Mine } from './Kinds';\n" + function("variant?: Names | Mine"),
			map[string]string{
				tagFolder + "Kinds.ts": "export type { Tone as Kind } from './Tones';\n",
				tagFolder + "Tones.ts": "export type Tone = 'Own';\n",
			}, true,
		},
		"in an alias of a whole module": {
			"import type * as Kinds from './Kinds';\n" + function("variant?: Kinds.Kind"),
			map[string]string{tagFolder + "Kinds.ts": "export type Kind = 'Own';\n"}, true,
		},
		"in an alias outside the library's source": {
			"import type { Kind } from '../../../kinds/Kinds';\n" + function("variant?: Kind"),
			map[string]string{"/repository/libraries/structure/kinds/Kinds.ts": "export type Kind = 'Own';\n"}, true,
		},
		"in an interface": {
			"interface Properties { variant?: 'Own' }\nexport declare function Tag(properties: Properties): unknown;\n",
			nil, true,
		},
		"in an interface it extends": {
			"interface Base { variant?: 'Own' }\ninterface Properties extends Base { label?: string }\n" +
				"export declare function Tag(properties: Properties): unknown;\n", nil, true,
		},
		"in an intersection": {
			"export declare function Tag(properties: { label?: string } & { variant?: 'Own' }): unknown;\n", nil, true,
		},
		"in one part of a union of properties": {
			"export declare function Tag(properties: { label: string } | { variant?: 'Own' }): unknown;\n", nil, true,
		},
		"in the second overload": {
			function("variant?: Names") + function("variant?: 'Own'"), nil, true,
		},
		"in a bound of a type parameter": {
			"export declare function Tag<Given extends { variant?: 'Own' }>(properties: Given): unknown;\n", nil, true,
		},
		"on a variable": {
			"export const Tag = (properties: { variant?: 'Own' }): unknown => properties.variant;\n", nil, true,
		},
		"on a component in a wrapper": {
			"declare function wrap<Given>(inner: (properties: Given) => unknown): { (properties: Given): unknown };\n" +
				"export const Tag = wrap((properties: { variant?: 'Own' }) => properties.variant);\n", nil, true,
		},
		"on a class": {
			"export declare class Tag {\n    constructor(properties: { variant?: 'Own' });\n}\n", nil, true,
		},

		"in the component's type and a theme file's": {
			"import type { Kind } from './KindTheme';\n" + function("variant?: Kind | 'Own'"),
			map[string]string{tagFolder + "KindTheme.ts": "export type Kind = 'Own';\n"}, true,
		},
		"in both types of an intersection": {
			"export declare function Tag(properties: { variant?: 'Own' } & { variant?: Names | 'Own' }): unknown;\n",
			nil, true,
		},
		"in the property an interface says again": {
			"interface Base { variant?: string }\ninterface Properties extends Base { variant?: 'Own' }\n" +
				"export declare function Tag(properties: Properties): unknown;\n", nil, true,
		},
		"in the property kept beside one left out": {
			"interface Base { variant?: 'Own'; size?: 'Own' }\n" +
				"export declare function Tag(properties: Omit<Base, 'size'>): unknown;\n", nil, true,
		},
		"beside an object": {function("variant?: { from: 'Other' } | 'Own'"), nil, true},

		"an alias in the component's theme file": {
			"import type { Kind } from './TagTheme';\n" + function("variant?: Kind"),
			map[string]string{tagFolder + "TagTheme.ts": tagTheme + "export type Kind = 'Solid' | 'Own';\n"}, false,
		},
		"an alias in another component's theme file": {
			"import type { Kind } from '../lamps/LampTheme';\n" + function("variant?: Names | Kind"),
			map[string]string{lampThemePath: "export const LampVariants = ['Amber'] as const;\n" +
				"export type Kind = 'Amber' | 'Own';\n"}, false,
		},
		"an alias that passes on a theme file's": {
			"import type { Kind } from './TagTheme';\ntype Mine = Kind;\n" + function("variant?: Mine"),
			map[string]string{tagFolder + "TagTheme.ts": tagTheme + "export type Kind = 'Solid' | 'Own';\n"}, false,
		},
		"a property a theme file declares": {
			"import type { Properties } from './TagTheme';\n" +
				"export declare function Tag(properties: Properties): unknown;\n",
			map[string]string{tagFolder + "TagTheme.ts": tagTheme + "export interface Properties {\n" +
				"    variant?: 'Solid' | 'Own';\n}\n"}, false,
		},
		"a property left out": {
			"interface Base { variant?: 'Own' }\n" +
				"export declare function Tag(properties: Omit<Base, 'variant'> & { variant?: Names }): unknown;\n",
			nil, false,
		},
		"a parent's property the interface says again": {
			"interface Base { variant?: Names | 'Own' }\ninterface Properties extends Base { variant?: Names }\n" +
				"export declare function Tag(properties: Properties): unknown;\n", nil, false,
		},
		"in one type of an intersection": {
			"export declare function Tag(properties: { variant?: 'Own' } & { variant?: Names }): unknown;\n",
			nil, false,
		},
		"in an object it also takes":  {function("variant?: Names | { from: 'Own' }"), nil, false},
		"in a function it also takes": {function("variant?: Names | ((from: 'Own') => 'Own')"), nil, false},
		"in a list it also takes":     {function("variant?: Names | 'Own'[]"), nil, false},

		// The property takes any text in these, Own among it, so what's reported is that nobody wrote Own for it.
		"any text":                          {function("variant?: string"), nil, false},
		"any text, and in an object":        {function("variant?: string | { from: 'Own' }"), nil, false},
		"any text, and in a function":       {function("variant?: string | ((from: 'Own') => 'Own')"), nil, false},
		"any text, and in a list":           {function("variant?: string | 'Own'[]"), nil, false},
		"any text, and another string":      {function("variant?: string | 'Owned'"), nil, false},
		"any text, and in another property": {function("variant?: string; size?: 'Own'"), nil, false},
		"any text, and in a property left out": {
			"interface Base { variant?: 'Own' }\n" +
				"export declare function Tag(properties: Omit<Base, 'variant'> & { variant?: string }): unknown;\n",
			nil, false,
		},
		"any text, and in a parent's property the interface says again": {
			"interface Base { variant?: 'Own' | string }\ninterface Properties extends Base { variant?: string }\n" +
				"export declare function Tag(properties: Properties): unknown;\n", nil, false,
		},

		"another string":       {function("variant?: 'Owned'"), nil, false},
		"another property":     {function("variant?: Names; size?: 'Own'"), nil, false},
		"no properties at all": {"export declare function Tag(): unknown;\n", nil, false},
		"no such property":     {function("label?: string"), nil, false},
		"a key of an interface": {
			"interface Extras { Own: string }\n" + function("variant?: Names | keyof Extras"), nil, false,
		},
		"an entry of a list": {
			"declare const more: readonly ['Own'];\n" + function("variant?: (typeof more)[number]"), nil, false,
		},
		"an alias of a key": {
			"interface Extras { Own: string }\ntype Mine = keyof Extras;\n" + function("variant?: Mine"), nil, false,
		},
		// The library wrote these three as strings, a known miss: none stands in the property's own type.
		"a string picked out of a type": {
			"type Mine = 'Own' | 'More';\n" + function("variant?: Extract<Mine, 'Own'>"), nil, false,
		},
		"a string handed to an alias": {
			"type Or<Given> = Given | 'More';\n" + function("variant?: Or<'Own'>"), nil, false,
		},
		"another type's property": {
			"interface Base { variant?: 'Own' }\n" + function("variant?: Base['variant']"), nil, false,
		},
		"an alias that names itself": {"type Mine = Mine | 'More';\n" + function("variant?: Mine"), nil, false},
		"an interface under the name": {
			"interface Own { kind: 'Own' }\n" + function("variant?: Own"), nil, false,
		},
		"an alias the project declares": {
			"import type { Kind } from '../../../../../app/Kinds';\n" + function("variant?: Kind"),
			map[string]string{project + "Kinds.ts": "export type Kind = 'Own';\n"}, false,
		},
		"an alias that passes on the project's": {
			"import type { Kind } from './Kinds';\ntype Mine = Kind;\n" + function("variant?: Names | Mine"),
			map[string]string{
				project + "Kinds.ts":   "export type Kind = 'Own';\n",
				tagFolder + "Kinds.ts": "export type { Kind } from '../../../../../app/Kinds';\n",
			}, false,
		},
		"a property the project adds": {
			"export interface TagProperties { label?: string }\n" +
				"export declare function Tag(properties: TagProperties): unknown;\n",
			map[string]string{project + "Tag.ts": "import '../libraries/structure/source/components/tags/Tag';\n" +
				"declare module '../libraries/structure/source/components/tags/Tag' {\n" +
				"    interface TagProperties {\n        variant?: 'Own';\n    }\n}\n"}, false,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := tagLibrary(map[string]string{
				tagFolder + "Tag.tsx": "import type { TagVariants } from './TagTheme';\n" +
					"type Names = (typeof TagVariants)[number];\n" + row.tag,
				dayFolder + "Row.tsx": "import { Tag } from '../tags/Tag';\n" +
					"export const own = <Tag variant=\"Own\" />;\nexport const beside = <Tag variant=\"Beside\" />;\n",
			})
			maps.Copy(files, row.files)
			want := []string{"Own", "Beside"}
			if row.isAllowed {
				want = []string{"Beside"}
			}
			expectThemeJudgment(test, files, dayFolder+"Row.tsx", want, []string{})
		})
	}
}

// A component that imports another's theme for one property may give the next a type of its own, and an alias may take
// more than the component it renders.
func TestAComponentMayTakeMoreThanTheThemeItImports(test *testing.T) {
	test.Parallel()
	const popovers = "/repository/libraries/structure/source/components/popovers/"
	files := buttonLibrary(tagLibrary(map[string]string{
		"/repository/libraries/structure/source/components/buttons/AnimatedButton.tsx": "import type { " +
			"ButtonVariantsInterface } from './ButtonTheme';\ntype ButtonVariant = keyof ButtonVariantsInterface;\n" +
			"export declare function AnimatedButton(properties: { variant?: 'Pulse' | ButtonVariant }): unknown;\n",
		libraryFilePath: importButtons + "export const own = <AnimatedButton variant=\"Pulse\" />;\n" +
			"export const other = <Button variant=\"Pulse\" />;\n",

		popovers + "PopoverTheme.ts": "export const PopoverSides = ['Top'] as const;\n" +
			"export const PopoverPositions = ['Start'] as const;\n",
		popovers + "Tip.tsx": "import type { PopoverSides } from './PopoverTheme';\nexport declare function Tip(" +
			"properties: { side?: (typeof PopoverSides)[number]; position?: 'Cursor' }): unknown;\n",
		popovers + "UseTip.tsx": "import { Tip } from './Tip';\nexport const own = <Tip position=\"Cursor\" />;\n" +
			"export const other = <Tip side=\"Cursor\" />;\n",

		tagFolder + "TagTheme.ts": tagTheme + "export const TagSizes = ['Small'] as const;\n",
		dayFolder + "Tag.tsx": "import type { TagSizes } from '../tags/TagTheme';\nexport declare function Tag(" +
			"properties: { size?: (typeof TagSizes)[number]; variant?: 'Weekday' }): unknown;\n",
		dayFolder + "Row.tsx": "import { Tag } from './Tag';\nexport const own = <Tag variant=\"Weekday\" />;\n" +
			"export const other = <Tag size=\"Weekday\" />;\n",
	}))
	expectThemeJudgment(test, files, libraryFilePath, []string{"Pulse"}, []string{})
	expectThemeJudgment(test, files, popovers+"UseTip.tsx", []string{"Cursor"}, []string{})
	expectThemeJudgment(test, files, dayFolder+"Row.tsx", []string{"Weekday"}, []string{})
}

// Letting a value through leaves the types of the callback around it to whoever asks for them, as judging a dotted tag
// does. The checker gives the type an attribute is held to by resolving the whole element, `label={slot.live}`
// included, and the last case holds this shape to losing a type that way.
func TestLettingAValueThroughSettlesNoType(test *testing.T) {
	test.Parallel()
	source := "import { Tag } from '../tags/Tag';\n" +
		"declare namespace JSX { interface Element { kind: 'e' } }\n" +
		"declare function Box(properties: { render: () => unknown }): JSX.Element;\n" +
		"declare function pipe<const A extends Record<string, unknown>, B>(\n" +
		"    first: A, then: (held: NoInfer<A>) => B,\n): B;\n" +
		"export const box = <Box render={() => {\n" +
		"    return pipe(Promise.resolve({ live: true }), (slot) => {\n" +
		"        const element = <Tag variant=\"Own\" label={slot.live} />;\n        return { live: slot.live };\n" +
		"    });\n}} />;\n"
	typesAfter := func(run string, first func(ruleContext rule.Context, element *ast.Node)) string {
		return typesHeardAfter(test, tagLibrary(map[string]string{
			tagFolder + "Tag.tsx": "import type { TagVariants } from './TagTheme';\nexport declare function Tag(" +
				"properties: { variant?: 'Own' | keyof typeof TagVariants; label?: unknown }): { kind: 'e' };\n",
			dayFolder + "Row.tsx": source + "// " + run + "\n",
		}), first)
	}
	unasked := typesAfter("nothing asked first", func(rule.Context, *ast.Node) {
		// Nothing, which is what the other runs are held to.
	})
	if !strings.Contains(unasked, "live: unknown") {
		test.Fatalf("nothing in the callback is unknown, so there is nothing to lose:\n%s", unasked)
	}
	judged := typesAfter("the rule first", func(ruleContext rule.Context, element *ast.Node) {
		judgeSelfClosing(test, ruleContext, element)
	})
	if judged != unasked {
		test.Errorf("after the rule judged the element the types are\n%s\nand without it\n%s", judged, unasked)
	}
	askedWhole := typesAfter("the attribute first", func(ruleContext rule.Context, element *ast.Node) {
		for _, attribute := range attributeNodes(element.AsJsxSelfClosingElement().Attributes) {
			if initializer := attribute.AsJsxAttribute().Initializer; initializer.Kind == ast.KindStringLiteral {
				checker.CheckerGetContextualType(ruleContext.TypeChecker, initializer, checker.ContextFlagsNone)
			}
		}
	})
	if askedWhole == unasked {
		test.Error("asking what the attribute is held to changes no type here, so this shape proves nothing")
	}
}
