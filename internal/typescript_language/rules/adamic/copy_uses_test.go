package adamic

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

// runUses runs the rule over Case.tsx, cardCase and what a row adds to it, beside the row's other files.
func runUses(test *testing.T, added string, others map[string]string) (string, rule_testing.Result) {
	test.Helper()
	source := cardCase + added
	files := withFiles(withFiles(reactDeclarations, others), map[string]string{"Case.tsx": source})
	return source, rule_testing.RunTypedFilesWithSetup(test, NoPrototypeMemberCopy, files, "Case.tsx",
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

// TestAComponentRenderedInOtherFilesHasPlainProps: a function every other file only renders has plain props, by each
// name a file can know it by and through each const it is handed on to.
func TestAComponentRenderedInOtherFilesHasPlainProps(test *testing.T) {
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
			"Memo.ts":  "import { memo } from 'react';\nimport { Card } from './Case.tsx';\nexport const Memo = memo(Card);\n",
			"Page.tsx": "import { Memo } from './Memo.ts';\nexport const page = <Memo title=\"t\" />;\n",
		}},
		"through memo as a default export": {others: map[string]string{
			"Memo.ts": "import { memo } from 'react';\nimport { Card } from './Case.tsx';\nexport default memo(Card);\n",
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
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			_, result := runUses(test, row.added, row.others)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestAComponentUsedOtherwiseInAnotherFileIsReported: one use in any file that doesn't render the function, by any name
// and through any const it is handed on to, leaves its props unproven, as does no rendering use at all.
func TestAComponentUsedOtherwiseInAnotherFileIsReported(test *testing.T) {
	test.Parallel()
	rendering := "import { Card } from './Case.tsx';\nexport const page = <Card title=\"t\" />;\n"
	for name, row := range map[string]usesRow{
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
			"Memo.ts":   "import { memo } from 'react';\nimport { Card } from './Case.tsx';\nexport const Memo = memo(Card);\n",
			"Page.tsx":  "import { Memo } from './Memo.ts';\nexport const page = <Memo title=\"t\" />;\n",
			"Called.ts": "import { Memo } from './Memo.ts';\nexport const called = Memo({ title: 't' });\n",
		}},
		"passed as a value": {others: map[string]string{
			"Page.tsx": rendering,
			"Pass.ts":  "import { Card } from './Case.tsx';\nexport const listed = [Card];\n",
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
			"One.ts": "import { memo } from 'react';\nimport { Card } from './Case.tsx';\nimport { Two } from './Two.ts';\n" +
				"export const One: typeof Card = memo(Card, Two);\n",
			"Two.ts": "import type { Card } from './Case.tsx';\nimport { One } from './One.ts';\n" +
				"export const Two: typeof Card = One;\n",
		}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source, result := runUses(test, row.added, row.others)
			rule_testing.ExpectFindings(test, result, "prototypeMethod")
			expectSpans(test, source, result, "{...properties}")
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
		"written in another script": {
			other: "handlers.first = { run: () => 2 };\n", spans: []string{"...handlers.first"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFilesWithSetup(test, NoPrototypeMemberCopy,
				map[string]string{"Case.ts": source, "Other.ts": fixture.other}, "Case.ts",
				func(directory string) {
					writeAdamicSupport(test)(directory)
					scripts := strings.Replace(adamicConfiguration, `"noEmit": true,`,
						`"noEmit": true, "moduleDetection": "legacy",`, 1)
					if scripts == adamicConfiguration {
						test.Fatal("adamicConfiguration no longer reads as this setup expects")
					}
					path := filepath.Join(directory, "tsconfig.json")
					if writeError := os.WriteFile(path, []byte(scripts), 0o644); writeError != nil {
						test.Fatal(writeError)
					}
				})
			rule_testing.ExpectFindings(test, result, repeated("prototypeMethod", len(fixture.spans))...)
			expectSpans(test, source, result, fixture.spans...)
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
	card := "export function Card(properties: { title: string }): JSX.Element {\n\treturn <div {...properties} />;\n}\n" +
		"export const limit = 3;\n"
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
			if allowed, rendering := forward.usesOf("Card"); (allowed && rendering) != row.want {
				test.Errorf("rendered only: %v and %v, want %v", allowed, rendering, row.want)
			}
			if allowed, rendering := backward.usesOf("Card"); (allowed && rendering) != row.want {
				test.Errorf("rendered only with the files added last to first: %v and %v, want %v",
					allowed, rendering, row.want)
			}
		})
	}
}
