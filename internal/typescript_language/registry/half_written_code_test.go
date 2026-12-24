package registry

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// halfWrittenSource is a file as it looks for a moment while somebody types: TypeScript refuses it and parses it all
// the same, so an editor hands it to every rule.
type halfWrittenSource struct {
	// line is the half-written part alone, which a failure names.
	line string

	// text is the whole file holding it.
	text string

	// isJsx is whether the file has to be a .tsx one. Any other is run as both.
	isJsx bool
}

// halfWrittenJsxOpening is what the half-written elements stand on: the components and hooks that rules know by
// where they are imported from.
const halfWrittenJsxOpening = "import * as React from 'react';\n" +
	"import Image from 'next/image';\n" +
	"import Link from 'next/link';\n" +
	"import Script from 'next/script';\n\n" +
	"const Context = React.createContext<unknown>(null);\n" +
	"declare function Foo(properties: FooProperties): React.ReactNode;\n" +
	"declare const items: string[];\n\n"

// halfWrittenStatementOpening is what a half-written line inside a function stands on, up to the function's brace.
const halfWrittenStatementOpening = "import * as React from 'react';\n" +
	"import { useCallback, useEffect, useMemo, useRef, useState } from 'react';\n\n" +
	"declare function work(...values: unknown[]): void;\n" +
	"declare class Foo { constructor(callback: () => void); }\n\n" +
	"export async function usePanel(items: string[], text: string, promise: Promise<string>) {\n"

// halfWrittenDeclarations gives the half-written files the types a rule asks about: a browser's elements, a component
// whose attribute wants a function that returns nothing, and the modules the files import.
const halfWrittenDeclarations = `interface FooProperties {
    [name: string]: unknown;
    cb?: () => void;
    style?: { color?: string };
    children?: unknown;
}
declare namespace JSX {
    interface Element {}
    interface ElementChildrenAttribute { children: {} }
    interface IntrinsicAttributes { key?: string | number }
    interface BrowserAttributes {
        [name: string]: unknown;
        href?: string;
        id?: string;
        style?: { color?: string };
        onClick?: (event: { target: unknown }) => void;
        onChange?: (event: { target: unknown }) => void;
    }
    interface IntrinsicElements { [name: string]: BrowserAttributes }
}
declare module 'react' {
    export type ReactNode = unknown;
    export function createContext<T>(value: T): { Provider(properties: { value: T; children?: ReactNode }): ReactNode };
    export function createElement(type: unknown, properties?: object | null, ...children: ReactNode[]): ReactNode;
    export function forwardRef<T>(render: T): T;
    export function memo<T>(component: T): T;
    export function useCallback<T>(callback: T, dependencies: unknown[]): T;
    export function useEffect(effect: () => void | (() => void), dependencies?: unknown[]): void;
    export function useMemo<T>(create: () => T, dependencies: unknown[]): T;
    export function useRef<T>(value: T): { current: T };
    export function useState<T>(value: T): [T, (value: T) => void];
}
declare module 'next/image' { export default function Image(properties: FooProperties): unknown; }
declare module 'next/link' { export default function Link(properties: FooProperties): unknown; }
declare module 'next/script' { export default function Script(properties: FooProperties): unknown; }
`

// emptyBraces are the two ways to write braces that hold no expression. A rule may look for the comment, so both run.
var emptyBraces = []string{"{}", "{/* later */}"}

// bracedElements are the elements some rule reads by name, and a component.
var bracedElements = []string{
	"a", "button", "div", "form", "iframe", "img", "input", "script",
	"Context.Provider", "Foo", "Image", "Link", "Script",
}

// bracedAttributes are the attributes some rule reads the value of.
var bracedAttributes = []string{
	"alt", "aria-hidden", "aria-label", "cb", "checked", "children", "className", "dangerouslySetInnerHTML", "href",
	"icon", "id", "key", "onChange", "onClick", "ref", "rel", "role", "sandbox", "src", "strategy", "style", "tabIndex",
	"target", "title", "type", "value",
}

// bracedBeside are elements a rule reads on from only when another attribute, or the place they stand, asks it to. %s
// is where the empty braces go.
var bracedBeside = []string{
	`<a target="_blank" href=%s />`,
	`<a target="_blank" href="https://example.com" rel=%s />`,
	`<a target=%s href="https://example.com" rel="noreferrer" />`,
	`<a target={items.length ? '_blank' : '_self'} href="https://example.com" rel=%s />`,
	`<a {...items} target="_blank" href=%s />`,
	`<iframe src="https://example.com" sandbox=%s />`,
	`<iframe src=%s sandbox="allow-scripts allow-same-origin" />`,
	`<input type="checkbox" checked=%s />`,
	`<input type="image" alt=%s />`,
	`<input value=%s onChange={() => undefined} />`,
	`<div role="button" onClick=%s />`,
	`<div dangerouslySetInnerHTML=%s>text</div>`,
	`<Script id="analytics" strategy="beforeInteractive" dangerouslySetInnerHTML=%s />`,
	`<Script src="https://www.googletagmanager.com/gtag/js" strategy=%s />`,
	`<link rel="stylesheet" href=%s />`,
	`<link rel=%s href="https://fonts.googleapis.com/css2?family=Inter" />`,
	`<label htmlFor=%s>Name</label>`,
	`<svg xlink:href=%s />`,
	`<ul>{items.map((item, index) => <li key=%s>{item}</li>)}</ul>`,
	`<ul>{items.map((item) => <li id={item} key=%s {...items} />)}</ul>`,
	`<Foo render={() => <Foo cb=%s />} />`,
}

// bracedChildren are elements whose child is the empty braces, which go where %s is.
var bracedChildren = []string{
	`<a href="https://example.com">%s</a>`, `<button type="button">%s</button>`, `<div>%s</div>`, `<>%s</>`,
	`<Foo>%s</Foo>`, `<Script id="analytics">%s</Script>`, `<script>%s</script>`, `<title>%s</title>`,
	`<style>%s</style>`,
	`<Context.Provider value={items}>%s</Context.Provider>`, `<div>text %s text</div>`, `<div>%[1]s%[1]s</div>`,
	`<div children="text">%s</div>`, `<ul>{items.map((item) => <>%s</>)}</ul>`, `<h1>%s</h1>`, `<label>%s</label>`,
}

// spreadsOfNothing are the spreads whose expression isn't written yet.
var spreadsOfNothing = []string{
	`<a {...} />`, `<button {...} />`, `<Foo {...} />`, `<div {...}>text</div>`, `<Foo>{...}</Foo>`, `<div>{...}</div>`,
	`<>{...}</>`, `<a target="_blank" {...} href="https://example.com" />`,
}

// calledWithLess are the functions rules know by name, called with an argument missing: %s is what the parentheses
// hold.
var calledWithLess = []string{
	"work(%s)", "new Foo(%s)", "import(%s)", "require(%s)", "fetch(%s)", "eval(%s)", "setTimeout(%s)", "parseInt(%s)",
	"String(%s)", "Boolean(%s)", "Number(%s)", "Symbol(%s)", "RegExp(%s)", "new RegExp(%s)", "new Date(%s)",
	"new Array(%s)", "new Error(%s)", "new Promise(%s)", "Promise.all(%s)", "Promise.reject(%s)", "Promise.resolve(%s)",
	"JSON.parse(%s)", "JSON.stringify(%s)", "Object.assign(%s)", "Object.keys(%s)", "Object.defineProperty(%s)",
	"Array.from(%s)", "Array.isArray(%s)", "Math.max(%s)", "Math.pow(%s)", "console.log(%s)", "items.map(%s)",
	"items.filter(%s)", "items.find(%s)", "items.reduce(%s)", "items.forEach(%s)", "items.sort(%s)",
	"items.indexOf(%s)",
	"items.push(%s)", "items.join(%s)", "items.slice(%s)", "work.call(%s)", "work.apply(%s)", "work.bind(%s)",
	"promise.then(%s)", "promise.catch(%s)", "promise.finally(%s)", "text.replace(%s)", "text.match(%s)",
	"text.startsWith(%s)", "text.split(%s)", "window.addEventListener(%s)", "document.querySelector(%s)",
	"useState(%s)", "useRef(%s)", "useMemo(%s)", "useCallback(%s)", "useEffect(%s)", "React.createElement(%s)",
	"React.forwardRef(%s)", "React.memo(%s)", "React.useEffect(%s)", "describe(%s)", "it(%s)", "test(%s)", "expect(%s)",
	"expect(items).toBe(%s)", "vi.fn(%s)", "vi.mock(%s)",
}

// missingArguments are what a call's parentheses hold with an argument missing: all of them, the first, and the middle.
var missingArguments = []string{"", ", items", "items, , items"}

// halfWrittenLines are lines inside a function with a part not written yet.
var halfWrittenLines = []string{
	"const x = ;", "let x: = 1;", "const = 1;", "const { } = ;", "const { a: } = items;", "const [ ] = ;", "x = ;",
	"items.", "items.;", "items?.", "items[];", "return items.", "const made = { close: };",
	"const made = { close: , open: 1 };", "const made = { [ ]: 1 };", "const made = { ... };", "const made = [...];",
	"const made = () =>", "const made = () => ;", "const made = async () => ;", "items.map((item) => );",
	"useEffect(() => );", "return ;", "throw ;", "await ;", "typeof ;", "delete ;", "void ;", "!;", "new ;",
	"items + ;", "items === ;", "items && ;", "items ?? ;", "items ? : ;", "items ? 1 : ;", "const made = `${}`;",
	"if () {}", "while () {}", "for (const item of ) {}", "for (const of items) {}", "for (;;",
	"switch () {}", "switch (items) { case : break; }", "try { }", "try { } catch () { }", "items as ;",
	"items satisfies ;", "const made = function (", "work(...);",
}

// halfWrittenDeclaredLines are lines that stand at the top of a file.
var halfWrittenDeclaredLines = []string{
	"import from", "import from 'react';", "import { } from ;", "import { useState } from", "import React from ;",
	"import * as from 'react';", "import {", "import ;", "import type from", "export", "export {", "export default ;",
	"export * from ;", "export const = 1;", "export const made = ;", "export const made = () =>", "export function (",
	"export function made(: string) {}", "export function made(value = ) {}", "export function made({ a: }) {}",
	"export class {", "export class Made extends {}", "export class Made { = 1; }", "export class Made { value = ; }",
	"export class Made { constructor( }", "export class Made { get () {} }", "export class Made { @ }",
	"@ export class Made {}", "export interface {", "export interface Made { value: }",
	"export interface Made extends {}", "export type Made = ;",
	"export type Made = | ;", "export type = string;", "export type Made = { [key: ]: string };", "export enum { }",
	"export enum Made { First = , Second }", "declare module {}", "namespace {}", "async", "<",
}

// halfWrittenElements are elements with a part of the tag not written yet.
var halfWrittenElements = []string{
	"<Foo", "<Foo cb=", "<Foo cb= />", "<Foo.", "<Foo. />", "< />", "<>", "<Foo></>", "<div>{items.}</div>",
	"<div>{items.map()}</div>", "<div>{items && }</div>", "<div>{items ? : }</div>", "<div style={{ color: }} />",
	"<div onClick={() => } />", "<div className={`${}`} />",
}

// halfWrittenSources is every half-written file the rules are run over, one half-written part to a file, so a rule that
// crashes on one is still asked about all the others.
func halfWrittenSources() []halfWrittenSource {
	var sources []halfWrittenSource
	element := func(line string) {
		sources = append(sources, halfWrittenSource{
			line:  line,
			text:  halfWrittenJsxOpening + "export default function Panel() {\n    return " + line + ";\n}\n",
			isJsx: true,
		})
	}
	for _, braces := range emptyBraces {
		for _, name := range bracedElements {
			for _, attribute := range bracedAttributes {
				element("<" + name + " " + attribute + "=" + braces + " />")
			}
		}
		for _, shape := range append(append([]string{}, bracedBeside...), bracedChildren...) {
			element(fmt.Sprintf(shape, braces))
		}
	}
	for _, line := range append(append([]string{}, spreadsOfNothing...), halfWrittenElements...) {
		element(line)
	}

	statement := func(line string) {
		sources = append(sources, halfWrittenSource{
			line: line,
			text: halfWrittenStatementOpening + "    " + line + "\n}\n",
		})
	}
	for _, call := range calledWithLess {
		for _, arguments := range missingArguments {
			statement(fmt.Sprintf(call, arguments) + ";")
		}
	}
	for _, line := range halfWrittenLines {
		statement(line)
	}
	for _, line := range halfWrittenDeclaredLines {
		sources = append(sources, halfWrittenSource{line: line, text: line + "\n"})
	}
	return sources
}

// fileNames are the paths the file is run at. Some rules ask only a page, some only a component, and some only a file
// with no JSX.
func (source halfWrittenSource) fileNames(index int) []string {
	names := []string{fmt.Sprintf("app/half%d/page.tsx", index), fmt.Sprintf("source/components/Half%d.tsx", index)}
	if !source.isJsx {
		names = append(names, fmt.Sprintf("source/api/Half%d.ts", index))
	}
	return names
}

// crashOf runs judge and says what it panicked with and the line of ours it was on, empty when it finished.
func crashOf(judge func()) (crash string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			crash = fmt.Sprintf("%v, at %s", recovered, crashedLine(string(debug.Stack())))
		}
	}()
	judge()
	return ""
}

// crashedLine is the innermost line of a rule, or of what rules share, in the stack of a panic.
func crashedLine(stack string) string {
	for _, line := range strings.Split(stack, "\n") {
		_, place, isOurs := strings.Cut(line, "/internal/typescript_language/")
		if !isOurs || !strings.HasPrefix(line, "\t") || strings.Contains(place, "_test.go:") ||
			strings.HasPrefix(place, "rule_testing/") {
			continue
		}
		place, _, _ = strings.Cut(place, " ")
		return place
	}
	return "a line outside the rules"
}

// No registered rule may crash on code somebody is halfway through typing.
//
// An attribute whose braces are empty holds a JsxExpression with no expression in it, and a rule that hands that on
// without asking whether it's there crashes on it. Each rule's crash is recovered here, and fails the test, so one run
// names every rule that crashes and the first lines it does so on.
//
// Every rule runs with its default options, here and with types below, so a crash on a path that only an option opens
// is not seen by either.
func TestNoRegisteredRuleCrashesOnHalfWrittenCode(test *testing.T) {
	test.Parallel()
	sources := halfWrittenSources()
	for _, subject := range All() {
		test.Run(subject.Name, func(test *testing.T) {
			test.Parallel()
			crashes := map[string][]string{}
			for index, source := range sources {
				for _, fileName := range source.fileNames(index) {
					crash := crashOf(func() {
						rule_testing.RunBound(test, subject.Unconfigured, "/repository/"+fileName, source.text)
					})
					if crash != "" {
						crashes[crash] = append(crashes[crash], source.line)
					}
				}
			}
			for crash, lines := range crashes {
				test.Errorf("%s crashed on %d half-written files: %s\nthe first is: %s",
					subject.Name, len(lines), crash, lines[0])
			}
		})
	}
}

// No registered rule may crash on half-written code when it has types.
//
// A rule that asks the checker does nothing in the test above, where there is none. Here every half-written file is in
// one program, and one walk runs every rule over it, naming each rule that crashed on a file and going on without it.
func TestNoRegisteredRuleCrashesOnHalfWrittenCodeWithTypes(test *testing.T) {
	test.Parallel()
	const declarationsName = "source/half_written.d.ts"
	sources := halfWrittenSources()
	files := map[string]string{"tsconfig.json": typedCorpusConfiguration, declarationsName: halfWrittenDeclarations}
	writtenIn := map[string]halfWrittenSource{}
	for index, source := range sources {
		for _, fileName := range source.fileNames(index) {
			files[fileName] = source.text
			writtenIn[fileName] = source
		}
	}
	// The real path, since the walk names a file by it, and a Mac's temporary folder is reached through a link.
	directory, realPathError := filepath.EvalSymlinks(test.TempDir())
	if realPathError != nil {
		test.Fatal(realPathError)
	}
	for name, contents := range files {
		path := filepath.Join(directory, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}

	rules := All()
	graph, buildError := program.Build(
		program.Options{ConfigurationFileName: filepath.Join(directory, "tsconfig.json"), CurrentDirectory: directory},
	)
	if buildError != nil {
		test.Fatalf("building the half-written program: %v", buildError)
	}
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatalf("walking the half-written program: %v", walkError)
	}
	if walked, want := result.Coverage.FilesWalked, len(writtenIn); walked < want {
		test.Fatalf("the walk visited %d files, and %d are half written", walked, want)
	}
	for _, crash := range result.Coverage.FilesCrashed {
		test.Errorf("%s crashed outside any rule: %v", crash.FileName, crash.Cause)
	}

	crashesOf := map[string][]program.RuleCrash{}
	for _, crash := range result.Coverage.RulesCrashed {
		crashesOf[crash.RuleName] = append(crashesOf[crash.RuleName], crash)
	}
	for _, subject := range rules {
		test.Run(subject.Name, func(test *testing.T) {
			test.Parallel()
			if result.Coverage.RulesOffered[subject.Name] == 0 {
				test.Fatalf("%s was handed no half-written file, so this says nothing of it", subject.Name)
			}
			crashes := crashesOf[subject.Name]
			if len(crashes) == 0 {
				return
			}
			fileName, nameError := filepath.Rel(directory, crashes[0].FileName)
			if nameError != nil {
				test.Fatal(nameError)
			}
			fileName = filepath.ToSlash(fileName)
			// The walk keeps what a rule panicked with and not where, so the first file is run again alone to say it.
			alone := crashOf(func() {
				rule_testing.RunTypedVerbatimFilesBound(test, subject.Unconfigured, map[string]string{
					"tsconfig.json":  typedCorpusConfiguration,
					declarationsName: halfWrittenDeclarations,
					fileName:         files[fileName],
				}, fileName)
			})
			test.Errorf("%s crashed on %d half-written files with types: %v\nthe first is: %s\nalone: %s", subject.Name,
				len(crashes), crashes[0].Cause, writtenIn[fileName].line, alone)
		})
	}
}
