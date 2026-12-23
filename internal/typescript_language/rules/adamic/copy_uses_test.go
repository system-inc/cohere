package adamic

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// cardCase is a component whose copy of its props is judged by its uses in the other files of a fixture.
const cardCase = `export interface CardProperties {
	title: string;
	onCopy?: () => void;
}
export function Card(properties: CardProperties): JSX.Element {
	return <div {...properties} />;
}
`

// runUses runs the rule over Case.tsx, holding source, beside a row's other files, and holds a walk over kept parts to
// one with no cache.
func runUses(test *testing.T, source string, others map[string]string) rule_testing.Result {
	test.Helper()
	files := withFiles(withFiles(reactDeclarations, others), map[string]string{"Case.tsx": source})
	expectKeptFindings(test, NoPrototypeMemberCopy.Name, files, jsxConfiguration(test))
	return rule_testing.RunTypedFilesWithSetup(test, NoPrototypeMemberCopy, files, "Case.tsx",
		func(directory string) {
			writeAdamicSupport(test)(directory)
			writeJsxConfiguration(test, directory)
		})
}

// usesRow is what one row adds to Case.tsx and the files it puts beside it.
type usesRow struct {
	added  string
	others map[string]string
}

// TestAComponentRenderedInOtherFilesHasPlainProperties: a function every other file only renders has plain props, by
// each name a file can know it by and through each const it is handed on to.
func TestAComponentRenderedInOtherFilesHasPlainProperties(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]usesRow{
		"by its own name": {others: map[string]string{
			"Page.tsx": "import { Card } from './Case.tsx';\nexport const page = <Card title=\"t\"></Card>;\n",
		}},
		"by a renamed import": {others: map[string]string{
			"Page.tsx": "import { Card as Shown } from './Case.tsx';\nexport const page = <Shown title=\"t\" />;\n",
		}},
		"by a renamed export of another file": {others: map[string]string{
			"Index.ts": "export { Card as Shown } from './Case.tsx';\n",
			"Page.tsx": "import { Shown } from './Index.ts';\nexport const page = <Shown title=\"t\" />;\n",
		}},
		"by a default import": {added: "export default Card;\n", others: map[string]string{
			"Page.tsx": "import Shown from './Case.tsx';\nexport const page = <Shown title=\"t\" />;\n",
		}},
		"by a namespace": {others: map[string]string{
			"Page.tsx": "import * as UI from './Case.tsx';\nexport const page = <UI.Card title=\"t\" />;\n",
		}},
		"through memo in another file, rendered in a third": {others: map[string]string{
			"Memo.ts": "import { memo } from 'react';\nimport { Card } from './Case.tsx';\n" +
				"export const Memo = memo(Card);\n",
			"Page.tsx": "import { Memo } from './Memo.ts';\nexport const page = <Memo title=\"t\" />;\n",
		}},
		"through memo as a default export": {others: map[string]string{
			"Memo.ts": "import { memo } from 'react';\nimport { Card } from './Case.tsx';\n" +
				"export default memo(Card);\n",
		}},
		"through a const of another file, rendered in a third": {others: map[string]string{
			"Shown.ts": "import { Card } from './Case.tsx';\nexport const Shown = Card;\n",
			"Page.tsx": "import { Shown } from './Shown.ts';\nexport const page = <Shown title=\"t\" />;\n",
		}},
		"through two consts and a wrapper in a wrapper": {others: map[string]string{
			"Memo.ts": "import { forwardRef, memo } from 'react';\nimport { Card } from './Case.tsx';\n" +
				"const Inner = Card as typeof Card;\nexport const Memo = memo(forwardRef(Inner));\n",
			"Page.tsx": "import { Memo } from './Memo.ts';\nexport const page = <Memo title=\"t\" />;\n",
		}},
		"named in a type beside its rendering": {others: map[string]string{
			"Page.tsx": "import { Card } from './Case.tsx';\nexport type Shown = Parameters<typeof Card>[0];\n" +
				"export const page = <Card title=\"t\" />;\n",
		}},
		"by a default export of a namespace's member": {others: map[string]string{
			"Index.ts": "import * as UI from './Case.tsx';\nexport default UI.Card;\n",
			"Page.tsx": "import Shown from './Index.ts';\nexport const page = <Shown title=\"t\" />;\n",
		}},
		"through memo as a default export under a cast": {others: map[string]string{
			"Memo.ts": "import { memo } from 'react';\nimport { Card } from './Case.tsx';\n" +
				"export default memo(Card) as typeof Card;\n",
		}},
		"through memo's result under a cast, as a const": {others: map[string]string{
			"Memo.ts": "import { memo } from 'react';\nimport { Card } from './Case.tsx';\n" +
				"export const Memo = memo(Card) as typeof Card;\n",
			"Page.tsx": "import { Memo } from './Memo.ts';\nexport const page = <Memo title=\"t\" />;\n",
		}},
		"through forwardRef's result under a cast, as a const": {others: map[string]string{
			"Forwarded.ts": "import { forwardRef } from 'react';\nimport { Card } from './Case.tsx';\n" +
				"export const Forwarded = forwardRef(Card) as typeof Card;\n",
			"Page.tsx": "import { Forwarded } from './Forwarded.ts';\nexport const page = <Forwarded title=\"t\" />;\n",
		}},
		"through a const read by a written key": {others: map[string]string{
			"Shown.ts": "import * as UI from './Case.tsx';\nexport const Shown = UI['Card'];\n",
			"Page.tsx": "import { Shown } from './Shown.ts';\nexport const page = <Shown title=\"t\" />;\n",
		}},
		"beside another member read by a key and by patterns": {
			added: "export const limit = 3;\nexport function other(): number {\n\treturn 1;\n}\n",
			others: map[string]string{
				"Page.tsx": "import { Card } from './Case.tsx';\nexport const page = <Card title=\"t\" />;\n",
				"Read.ts": "import * as UI from './Case.tsx';\nexport const { limit, other: Card } = UI;\n" +
					"let other = UI['other'];\n({ other } = UI);\nexport const called = [other(), Card()];\n",
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runUses(test, cardCase+row.added, row.others))
		})
	}
}

// TestAComponentUsedOtherwiseInAnotherFileIsReported: one use in any file that doesn't render the function, by any name
// and through any const it is handed on to, leaves its props unproven, as does no rendering use at all.
func TestAComponentUsedOtherwiseInAnotherFileIsReported(test *testing.T) {
	test.Parallel()
	rendering := "import { Card } from './Case.tsx';\nexport const page = <Card title=\"t\" />;\n"
	namespace := "import * as UI from './Case.tsx';\n"
	calling := "export const called = Card({ title: 't' });\n"
	callingDefault := "import Shown from './Case.tsx';\nexport const called = Shown({ title: 't' });\n"
	for name, row := range map[string]usesRow{
		"called by a default import of a cast": {
			added:  "export default Card as typeof Card;\n",
			others: map[string]string{"Page.tsx": rendering, "Call.ts": callingDefault},
		},
		"called by a default import of a checked value": {
			added:  "export default Card satisfies typeof Card;\n",
			others: map[string]string{"Page.tsx": rendering, "Call.ts": callingDefault},
		},
		"called by a written key": {others: map[string]string{
			"Page.tsx": rendering, "Call.ts": namespace + "export const called = UI['Card']({ title: 't' });\n",
		}},
		"called through a const read by a written key": {others: map[string]string{
			"Page.tsx":  rendering,
			"Shown.ts":  namespace + "export const Shown = UI['Card'];\n",
			"Called.ts": "import { Shown } from './Shown.ts';\nexport const called = Shown({ title: 't' });\n",
		}},
		"taken out of a namespace by a pattern": {others: map[string]string{
			"Page.tsx": rendering, "Call.ts": namespace + "const { Card } = UI;\n" + calling,
		}},
		"taken by a pattern under another name": {others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts":  namespace + "const { 'Card': Shown } = UI;\nexport const called = Shown({ title: 't' });\n",
		}},
		"taken out of a namespace another file hands on": {others: map[string]string{
			"Page.tsx": rendering,
			"Index.ts": "export * as UI from './Case.tsx';\n",
			"Call.ts":  "import { UI } from './Index.ts';\nconst { Card } = UI;\n" + calling,
		}},
		"taken by a pattern through another file's export": {others: map[string]string{
			"Page.tsx": rendering,
			"Index.ts": "export { Card } from './Case.tsx';\n",
			"Call.ts":  "import * as Index from './Index.ts';\nconst { Card } = Index;\n" + calling,
		}},
		"taken by the pattern of a dynamic import's callback": {others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts":  "export const called = import('./Case.tsx').then(({ Card }) => Card({ title: 't' }));\n",
		}},
		"taken by a pattern from a const that holds the namespace": {others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts":  namespace + "const Kit = UI;\nconst { Card } = Kit;\n" + calling,
		}},
		"taken by a pattern from a parameter the namespace types": {others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts": namespace + "export function first({ Card }: Partial<typeof UI>): unknown {\n" +
				"\treturn Card?.({ title: 't' });\n}\n",
		}},
		"taken by a pattern under an export's new name": {others: map[string]string{
			"Page.tsx": rendering,
			"Index.ts": "export { Card as Shown } from './Case.tsx';\n",
			"Call.ts": "import * as Index from './Index.ts';\nconst { Shown } = Index;\n" +
				"export const called = Shown({ title: 't' });\n",
		}},
		"taken by a pattern as a dynamic import's default": {added: "export default Card;\n", others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts": "const { default: Shown } = await import('./Case.tsx');\n" +
				"export const called = Shown({ title: 't' });\n",
		}},
		"taken by a pattern from an exported namespace block": {others: map[string]string{
			"Page.tsx": rendering,
			"Kit.ts":   "import { Card } from './Case.tsx';\nexport namespace Kit {\n\texport const Shown = Card;\n}\n",
			"Call.ts": "import { Kit } from './Kit.ts';\nconst { Shown } = Kit;\n" +
				"export const called = Shown({ title: 't' });\n",
		}},
		"taken by a pattern from a file's own namespace block": {others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts": "import { Card } from './Case.tsx';\nnamespace Kit {\n\texport const Shown = Card;\n}\n" +
				"const { Shown } = Kit;\nexport const called = Shown({ title: 't' });\n",
		}},
		"taken by a pattern from an object literal": {others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts": "import { Card } from './Case.tsx';\nconst parts = { Card };\nconst { Card: Shown } = parts;\n" +
				"export const called = Shown({ title: 't' });\n",
		}},
		"taken by a destructuring assignment": {others: map[string]string{
			"Page.tsx": rendering, "Call.ts": namespace + "let Card: typeof UI.Card;\n({ Card } = UI);\n" + calling,
		}},
		"taken by a destructuring assignment under another name": {others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts": namespace + "let Shown: typeof UI.Card;\n({ Card: Shown } = UI);\n" +
				"export const called = Shown({ title: 't' });\n",
		}},
		"called in a third file": {others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts":  "import { Card } from './Case.tsx';\nexport const called = Card({ title: 't' });\n",
		}},
		"called by a renamed import": {others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts":  "import { Card as Shown } from './Case.tsx';\nexport const called = Shown({ title: 't' });\n",
		}},
		"called by a default import": {added: "export default Card;\n", others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts":  "import Shown from './Case.tsx';\nexport const called = Shown({ title: 't' });\n",
		}},
		"called by a namespace": {others: map[string]string{
			"Page.tsx": rendering,
			"Call.ts":  "import * as UI from './Case.tsx';\nexport const called = UI.Card({ title: 't' });\n",
		}},
		"called through the const it is handed on to": {others: map[string]string{
			"Page.tsx":  rendering,
			"Shown.ts":  "import { Card } from './Case.tsx';\nexport const Shown = Card;\n",
			"Called.ts": "import { Shown } from './Shown.ts';\nexport const called = Shown({ title: 't' });\n",
		}},
		"called through the const memo's result is": {others: map[string]string{
			"Memo.ts": "import { memo } from 'react';\nimport { Card } from './Case.tsx';\n" +
				"export const Memo = memo(Card);\n",
			"Page.tsx":  "import { Memo } from './Memo.ts';\nexport const page = <Memo title=\"t\" />;\n",
			"Called.ts": "import { Memo } from './Memo.ts';\nexport const called = Memo({ title: 't' });\n",
		}},
		"passed as a value": {others: map[string]string{
			"Page.tsx": rendering,
			"Pass.ts":  "import { Card } from './Case.tsx';\nexport const listed = [Card];\n",
		}},
		"passed as a value by a shorthand property": {others: map[string]string{
			"Page.tsx": rendering,
			"Pass.ts":  "import { Card } from './Case.tsx';\nexport const listed = { Card };\n",
		}},
		"given to memo to compare props with": {others: map[string]string{
			"Page.tsx": rendering,
			"Memo.ts": "import { memo } from 'react';\nimport { Card } from './Case.tsx';\n" +
				"declare function Other(properties: object): JSX.Element;\nexport const Memo = memo(Other, Card);\n",
		}},
		"made a let's value": {others: map[string]string{
			"Page.tsx": rendering,
			"Let.ts":   "import { Card } from './Case.tsx';\nexport let shown = Card;\n",
		}},
		"passed to a function that is no wrapper": {others: map[string]string{
			"Page.tsx": rendering,
			"Pass.ts": "import { Card } from './Case.tsx';\ndeclare function memo<Value>(value: Value): Value;\n" +
				"export const passed = memo(Card);\n",
		}},
		"only imported and handed on, never rendered": {others: map[string]string{
			"Shown.ts": "import { Card } from './Case.tsx';\nexport const Shown = Card;\nexport default Shown;\n",
		}},
		"two consts that are each other's value": {others: map[string]string{
			"Page.tsx": rendering,
			"One.ts": "import { memo } from 'react';\nimport { Card } from './Case.tsx';\n" +
				"import { Two } from './Two.ts';\nexport const One: typeof Card = memo(Card, Two);\n",
			"Two.ts": "import type { Card } from './Case.tsx';\nimport { One } from './One.ts';\n" +
				"export const Two: typeof Card = One;\n",
		}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := cardCase + row.added
			result := runUses(test, source, row.others)
			rule_testing.ExpectFindings(test, result, "prototypeMethod")
			expectSpans(test, source, result, "{...properties}")
		})
	}
}

// TestAComponentAConditionPicksIsUsedAsTheConditionIs: a component that is either result of a condition, or either side
// of `??` or `||`, is rendered when every use of the condition's value renders it, in whatever file. One use of another
// kind leaves its props unproven, as does being the condition's own test or a side of `&&`.
func TestAComponentAConditionPicksIsUsedAsTheConditionIs(test *testing.T) {
	test.Parallel()
	rendered := "export const page = <Element title=\"t\" />;\n"
	called := "export const called = Element({ title: 't' });\n"
	otherFile := func(statement string) map[string]string {
		return map[string]string{"Other.tsx": "import { Element } from './Pick.tsx';\n" + statement}
	}
	for name, fixture := range map[string]struct {
		picked   string
		others   map[string]string
		reported bool
	}{
		"the first result":           {picked: "const Element = flag ? Card : 'div';\n" + rendered},
		"the second result":          {picked: "const Element = flag ? 'div' : Card;\n" + rendered},
		"a condition in a condition": {picked: "const Element = flag ? 'a' : (flag ? Card : 'b');\n" + rendered},
		"the left of ??":             {picked: "const Element = Card ?? given;\n" + rendered},
		"the right of ??":            {picked: "const Element = given ?? Card;\n" + rendered},
		"the left of ||":             {picked: "const Element = Card || given;\n" + rendered},
		"the right of ||":            {picked: "const Element = given || Card;\n" + rendered},
		"exported, rendered elsewhere": {
			picked: "export const Element = flag ? Card : 'div';\n", others: otherFile(rendered),
		},
		"handed on to another const": {
			picked: "const Picked = flag ? Card : 'div';\nconst Element = Picked;\n" + rendered,
		},
		"the result called": {picked: "const Element = flag ? Card : given;\n" + rendered + called, reported: true},
		"a condition in a condition called": {
			picked:   "const Element = flag ? given : (flag ? Card : given);\n" + rendered + called,
			reported: true,
		},
		"?? called": {picked: "const Element = given ?? Card;\n" + rendered + called, reported: true},
		"|| called": {picked: "const Element = given || Card;\n" + rendered + called, reported: true},
		"exported, called elsewhere": {
			picked:   "export const Element = flag ? Card : given;\n" + rendered,
			others:   otherFile(called),
			reported: true,
		},
		"handed on to another const that is called": {
			picked:   "const Picked = flag ? Card : given;\nconst Element = Picked;\n" + rendered + called,
			reported: true,
		},
		"passed on to a function": {
			picked:   "const Element = flag ? Card : given;\n" + rendered + "export const passed = String(Element);\n",
			reported: true,
		},
		"called with no const": {
			picked:   "export const page = <Card title=\"t\" />;\n(flag ? Card : given)({ title: 't' });\n",
			reported: true,
		},
		"a function's result": {
			picked: "export const page = <Card title=\"t\" />;\nexport function pick(): unknown {\n" +
				"\treturn flag ? Card : 'div';\n}\n",
			reported: true,
		},
		"a let's value": {picked: "let Element = flag ? Card : given;\n" + rendered, reported: true},
		"the condition's own test": {
			picked: "const Element = Card ? given : 'div';\nexport const page = [<Element title=\"t\" />, " +
				"<Card title=\"t\" />];\n",
			reported: true,
		},
		"a side of &&": {
			picked: "const Element = (flag as true) && Card;\n" + rendered +
				"export const other = <Card title=\"t\" />;\n",
			reported: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			picking := "import { Card } from './Case.tsx';\ndeclare const flag: boolean;\n" +
				"declare function given(properties: { title: string }): JSX.Element;\n" + fixture.picked
			result := runUses(test, cardCase, withFiles(map[string]string{"Pick.tsx": picking}, fixture.others))
			if !fixture.reported {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "prototypeMethod")
			expectSpans(test, cardCase, result, "{...properties}")
		})
	}
}

// TestAFunctionWrittenInPlaceIsUsedAsItsConstIs: a component a const holds, or a React wrapper is given, is used as its
// own file writes it, then as other files use the const, and by its own name where it has one.
func TestAFunctionWrittenInPlaceIsUsedAsItsConstIs(test *testing.T) {
	test.Parallel()
	const imported = "import { memo } from 'react';\nexport interface CardProperties {\n\ttitle: string;\n" +
		"\tonCopy?: () => void;\n}\n"
	arrow := "export const Card = (properties: CardProperties): JSX.Element => <div {...properties} />;\n"
	wrapped := "memo(function Inner(properties: CardProperties): JSX.Element {\n\treturn <div {...properties} />;\n})"
	inMemo := "export const Card = " + wrapped + ";\n"
	inList := "export const listed = [" + wrapped + "];\n"
	inCondition := "declare const flag: boolean;\nconst Card = flag ? (properties: CardProperties): JSX.Element => " +
		"<div {...properties} /> : 'div';\nexport const page = <Card title=\"t\" />;\n"
	calledInCondition := strings.Replace(inCondition, "'div';", "String;", 1) +
		"export const called = Card({ title: 't' });\n"
	callingItself := "export const Card = memo(function Inner(properties: CardProperties): JSX.Element {\n" +
		"\treturn properties.title === '' ? Inner({ title: 't' }) : <div {...properties} />;\n});\n"
	rendered := map[string]string{
		"Page.tsx": "import { Card } from './Case.tsx';\nexport const page = <Card title=\"t\" />;\n",
	}
	called := withFiles(rendered, map[string]string{
		"Call.ts": "import { Card } from './Case.tsx';\nexport const called = Card({ title: 't' });\n",
	})
	for name, fixture := range map[string]struct {
		source   string
		others   map[string]string
		reported bool
	}{
		"an arrow rendered in another file":         {source: arrow, others: rendered},
		"a wrapped one rendered in another file":    {source: inMemo, others: rendered},
		"a wrapped one that is the default export":  {source: "export default " + wrapped + ";\n"},
		"a wrapped one passed as a value":           {source: inList, reported: true},
		"an arrow no file renders":                  {source: arrow, reported: true},
		"an arrow also called in another file":      {source: arrow, others: called, reported: true},
		"a wrapped one also called in another file": {source: inMemo, others: called, reported: true},
		"a wrapped one calling itself by name":      {source: callingItself, others: rendered, reported: true},
		"an arrow a condition picks":                {source: inCondition},
		"an arrow a condition picks, also called":   {source: calledInCondition, reported: true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := imported + fixture.source
			result := runUses(test, source, fixture.others)
			if !fixture.reported {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "prototypeMethod")
			expectSpans(test, source, result, "{...properties}")
		})
	}
}

// TestAShorthandPropertyUsesTheValueItNames: `{ merged }` passes the function or the record on, where it may be called
// with anything or written, and `({ rest } = other)` writes the binding, while a shorthand that only reads a rest
// leaves it as it is. In Node each reported copy loses `next`.
func TestAShorthandPropertyUsesTheValueItNames(test *testing.T) {
	test.Parallel()
	merged := "function merged(options: MomentLikeInterface): object {\n\treturn { ...options };\n}\n" +
		"merged({ next: () => 1 });\n"
	record := "const handlers = { first: { next: () => 1 } };\nexport const copy = { ...handlers.first };\n"
	kept := func(statement string) string {
		return "export function kept({ size, ...rest }: Kept): object {\n\t" + statement + "\n" +
			"\treturn { size, copy: { ...rest } };\n}\n"
	}
	for name, fixture := range map[string]struct {
		source string
		spans  []string
	}{
		"a function passed on": {
			source: merged + "export const held = { merged };\nheld.merged(seen);\n", spans: []string{"...options"},
		},
		"a record passed on": {
			source: record + "export const held: { handlers: { first: MomentLikeInterface } } = { handlers };\n" +
				"held.handlers.first = seen;\n",
			spans: []string{"...handlers.first"},
		},
		"a parameter's rest written": {source: kept("({ rest } = { rest: seen });"), spans: []string{"...rest"}},
		"a parameter's rest written with a default": {
			source: kept("({ rest = seen } = { rest: seen });"), spans: []string{"...rest"},
		},
		"a parameter's rest read": {source: kept("void { rest };")},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := prototypeCopyCase + "export interface Kept extends MomentLikeInterface {\n\tsize: number;\n}\n" +
				fixture.source
			// The pattern that binds the rest copies what a caller passes, which nothing here proves plain.
			spans := fixture.spans
			if strings.Contains(fixture.source, "kept") {
				spans = append([]string{"...rest"}, spans...)
			}
			result := runAdamic(test, NoPrototypeMemberCopy, source)
			rule_testing.ExpectFindings(test, result, repeated("prototypeMethod", len(spans))...)
			expectSpans(test, source, result, spans...)
		})
	}
}

// motionDeclarations stand in for Motion's packages: `motion/react` hands on framer-motion's `motion`, whose `create`
// is typed as a function declared under another name, beside one that is no wrapper.
var motionDeclarations = map[string]string{
	"node_modules/motion/package.json": `{ "name": "motion", "type": "module", "exports": ` +
		`{ "./react": "./react.d.ts" } }`,
	"node_modules/motion/react.d.ts":          "export { motion } from 'framer-motion';\n",
	"node_modules/framer-motion/package.json": `{ "name": "framer-motion", "type": "module", "types": "index.d.ts" }`,
	"node_modules/framer-motion/index.d.ts": "declare function createMotionComponent<Properties>(component: " +
		"(properties: Properties) => JSX.Element): (properties: Properties) => JSX.Element;\n" +
		"declare function callComponent<Properties>(component: (properties: Properties) => JSX.Element): " +
		"(properties: Properties) => JSX.Element;\n" +
		"declare const motion: typeof createMotionComponent & {\n\tcreate: typeof createMotionComponent;\n" +
		"\tcall: typeof callComponent;\n};\nexport { motion };\n",
}

// TestMotionCreateIsAReactWrapper: a component handed to `motion.create` is rendered by what it gives back, and one
// handed to another function of the package is passed as a value.
func TestMotionCreateIsAReactWrapper(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		called   string
		reported bool
	}{
		"motion.create":                        {called: "create"},
		"another function of Motion's package": {called: "call", reported: true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runUses(test, cardCase, withFiles(motionDeclarations, map[string]string{
				"Moving.ts": "import { motion } from 'motion/react';\nimport { Card } from './Case.tsx';\n" +
					"export const Moving = motion." + fixture.called + "(Card);\n",
				"Page.tsx": "import { Moving } from './Moving.ts';\nexport const page = <Moving title=\"t\" />;\n",
			}))
			if !fixture.reported {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "prototypeMethod")
		})
	}
}

// TestAGlobalScriptsNameIsReadInEveryFile: a function and a const of a file with no import or export are any file's to
// use, so another script's call with an unproven value, or its write to the record, is counted, as is one of a module.
func TestAGlobalScriptsNameIsReadInEveryFile(test *testing.T) {
	test.Parallel()
	source := "interface Moving {\n\tnext(): number;\n}\n" +
		"function merged(options: Moving): object {\n\treturn { ...options };\n}\nmerged({ next: () => 1 });\n" +
		"const handlers = { first: { run: () => 1 } };\nconst field = { ...handlers.first };\n"
	for name, fixture := range map[string]struct {
		other string
		spans []string
	}{
		"used alike in another script": {other: "merged({ next: () => 2 });\nhandlers.first.run();\n"},
		"called in another script with a value seen through an interface": {
			other: "declare const seen: Moving;\nmerged(seen);\n", spans: []string{"...options"},
		},
		"called in a module with a value seen through an interface": {
			other: "declare const seen: Moving;\nexport const called = merged(seen);\n", spans: []string{"...options"},
		},
		"its name taken by a parameter in another script": {
			other: "function other(merged: (options: Moving) => object, seen: Moving): void {\n\tmerged(seen);\n}\n",
		},
		"written in another script": {
			other: "handlers.first = { run: () => 2 };\n", spans: []string{"...handlers.first"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFilesWithSetup(test, NoPrototypeMemberCopy,
				map[string]string{"Case.ts": source, "Other.ts": fixture.other}, "Case.ts",
				func(directory string) { writeScriptsConfiguration(test, directory) })
			rule_testing.ExpectFindings(test, result, repeated("prototypeMethod", len(fixture.spans))...)
			expectSpans(test, source, result, fixture.spans...)
		})
	}
}

// writeScriptsConfiguration writes Adamic's support and its options into directory, with a file that has no import or
// export left a global script, which the package's `"type": "module"` would make a module.
func writeScriptsConfiguration(test *testing.T, directory string) {
	test.Helper()
	writeAdamicSupport(test)(directory)
	configuration := strings.Replace(adamicConfiguration, `"noEmit": true,`,
		`"noEmit": true, "moduleDetection": "legacy",`, 1)
	if configuration == adamicConfiguration {
		test.Fatal("adamicConfiguration no longer reads as this setup expects")
	}
	path := filepath.Join(directory, "tsconfig.json")
	if writeError := os.WriteFile(path, []byte(configuration), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// TestOnlyATopLevelNameOfAScriptIsGlobal: what a script declares at its top is every file's to name, and what it
// declares inside a function or a block, or what a module declares anywhere, is its own.
func TestOnlyATopLevelNameOfAScriptIsGlobal(test *testing.T) {
	test.Parallel()
	declarations := "function outer({ ...rest }: { size?: number }): object {\n\tconst inside = rest;\n" +
		"\treturn inside;\n}\nconst top = outer({});\n{\n\tconst blocked = top;\n}\n"
	for name, row := range map[string]struct {
		source string
		global []string
	}{
		"a script": {source: declarations, global: []string{"outer", "top"}},
		"a module": {source: declarations + "export {};\n"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			named := map[string]bool{}
			record := func(node *ast.Node) {
				if node.Name().Kind == ast.KindIdentifier {
					named[node.Name().Text()] = globalName(node)
				}
			}
			probe := NoPrototypeMemberCopy
			probe.Run = func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{
					ast.KindFunctionDeclaration: record,
					ast.KindVariableDeclaration: record,
					ast.KindBindingElement:      record,
				}
			}
			rule_testing.RunTypedFilesWithSetup(test, probe, map[string]string{"Case.ts": row.source}, "Case.ts",
				func(directory string) { writeScriptsConfiguration(test, directory) })
			for _, declared := range []string{"outer", "rest", "inside", "top", "blocked"} {
				global, met := named[declared]
				if !met {
					test.Errorf("%s was never met", declared)
				}
				if want := slices.Contains(row.global, declared); global != want {
					test.Errorf("%s is global: %v, want %v", declared, global, want)
				}
			}
		})
	}
}

// usesDeclarations is a file that uses Card in each way, among consts that hold no function, one declaration a line.
var usesDeclarations = []string{
	"import { memo } from 'react';",
	"import { Card, Card as Shown, limit } from './Card.tsx';",
	"import * as UI from './Card.tsx';",
	"declare const properties: { title: string };",
	"export type CardProperties = Parameters<typeof Card>[0];",
	"const title = properties.title;",
	"const largest = limit;",
	"export const Memo = memo(Card);",
	"export const Handed = Shown;",
	"export const parsed = parseInt(title);",
	"const uppercased = () => title.toUpperCase();",
	"export const page = <Memo title={uppercased()}>{largest}</Memo>;",
	"export const named = <UI.Card title={title} />;",
	"export const called = UI.Card({ title });",
	"export default Handed;",
}

// TestAFileListsItsUsesAlikeUnderAnyComment: a file's list holds each way it uses a function or a const a function
// reaches, once, under the declaration's name, holds nothing of its other consts, and keeps its bytes when a comment is
// written above every declaration.
func TestAFileListsItsUsesAlikeUnderAnyComment(test *testing.T) {
	test.Parallel()
	card := "export function Card(properties: { title: string }): JSX.Element {\n" +
		"\treturn <div {...properties} />;\n}\nexport const limit = 3;\n"
	listOf := func(between string) copyPart {
		test.Helper()
		graph := indexGraph(test, withFiles(reactDeclarations, map[string]string{
			"Card.tsx": between + card,
			"Uses.tsx": between + strings.Join(usesDeclarations, "\n"+between) + "\n",
		}), indexBuild{checkers: 1})
		var part copyPart
		walkProbe(test, graph, func(ruleContext rule.Context) {
			reading := &flowReading{typeChecker: ruleContext.TypeChecker, program: ruleContext.Program}
			for _, sourceFile := range graph.ProjectFiles() {
				if strings.HasSuffix(sourceFile.FileName().AsString(), "/Uses.tsx") {
					part.uses = reading.usesIn(sourceFile)
				}
			}
		})
		part.settle()
		return part
	}
	plain := listOf("")
	want := []copyUse{
		{of: "Card.tsx#263:Card", way: copyUseRendered},
		{of: "Card.tsx#263:Card", way: copyUseHandedOn, into: "Uses.tsx#261:Handed"},
		{of: "Card.tsx#263:Card", way: copyUseHandedOn, into: "Uses.tsx#261:Memo"},
		{of: "Card.tsx#263:Card", way: copyUseOther},
		{of: "Uses.tsx#261:Memo", way: copyUseRendered},
		{of: "Uses.tsx#261:uppercased", way: copyUseOther},
	}
	if !slices.Equal(plain.uses, want) {
		test.Errorf("the file lists\n%+v\nwant\n%+v", plain.uses, want)
	}
	commented := listOf("// A comment.\n")
	if !bytes.Equal(commented.encode(), plain.encode()) {
		test.Errorf("a comment above every declaration moved the list to\n%+v\nfrom\n%+v", commented.uses, plain.uses)
	}
}

// TestJoinedUsesFollowNoOrder: the answer about a function is the same whichever file's list is added first, a use of
// another kind counts from any of them, and consts handed on to each other in a ring end as not rendered, a function
// that reaches the ring with them.
func TestJoinedUsesFollowNoOrder(test *testing.T) {
	test.Parallel()
	rendered := []copyUse{{of: "Card", way: copyUseRendered}, {of: "Card", way: copyUseHandedOn, into: "Memo"}}
	for name, row := range map[string]struct {
		files [][]copyUse
		want  bool
	}{
		"rendered, and handed on to a const nothing uses": {files: [][]copyUse{rendered}, want: true},
		"handed on to a const another file renders": {want: true, files: [][]copyUse{
			{{of: "Card", way: copyUseHandedOn, into: "Memo"}}, {{of: "Memo", way: copyUseRendered}},
		}},
		"handed on to one const by two others": {want: true, files: [][]copyUse{
			{{of: "Card", way: copyUseHandedOn, into: "One"}, {of: "Card", way: copyUseHandedOn, into: "Two"}},
			{{of: "One", way: copyUseHandedOn, into: "Both"}, {of: "Two", way: copyUseHandedOn, into: "Both"}},
			{{of: "Both", way: copyUseRendered}},
		}},
		"handed on to a const nothing renders": {files: [][]copyUse{
			{{of: "Card", way: copyUseHandedOn, into: "Memo"}},
		}},
		"handed on to a const another file calls": {files: [][]copyUse{
			rendered, {{of: "Memo", way: copyUseRendered}}, {{of: "Memo", way: copyUseOther}},
		}},
		"handed on to a const in a ring": {files: [][]copyUse{
			rendered, {{of: "Memo", way: copyUseHandedOn, into: "Two"}},
			{{of: "Two", way: copyUseHandedOn, into: "Memo"}, {of: "Two", way: copyUseRendered}},
		}},
		"used by no file": {},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			forward, backward := copyUses{}, copyUses{}
			for _, file := range row.files {
				forward.add(file)
			}
			for _, file := range slices.Backward(row.files) {
				backward.add(file)
			}
			renderedOnly := func(uses copyUses) bool {
				allowed, rendering := uses.usesOf("Card")
				return allowed && rendering
			}
			if got := renderedOnly(forward); got != row.want {
				test.Errorf("rendered only: %v, want %v", got, row.want)
			}
			if got := renderedOnly(backward); got != row.want {
				test.Errorf("rendered only with the files added last to first: %v, want %v", got, row.want)
			}
		})
	}
}
