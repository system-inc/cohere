package rules

import (
	"strconv"
	"strings"
)

// The files the React Compiler rules' rows share: the react module and JSX they import and are typed by.
const (
	fingerprintRowReact = "declare module 'react' {\n    export type ReactNode = unknown;\n" +
		"    export interface Context<T> {\n" +
		"        Provider: (properties: { value: T; children?: ReactNode }) => ReactNode;\n    }\n" +
		"    export function createContext<T>(value: T): Context<T>;\n" +
		"    export function useMemo<T>(compute: () => T, dependencies: readonly unknown[]): T;\n" +
		"    export function useEffect(effect: () => void, dependencies?: readonly unknown[]): void;\n}\n"
	fingerprintRowJsx = "declare namespace JSX {\n    interface Element {}\n" +
		"    interface IntrinsicElements {\n        [name: string]: Record<string, unknown>;\n    }\n}\n"
	fingerprintRowServesRow    = "export {};\n"
	fingerprintRowReexportsRow = "export * from '../app/Row';\n"
)

// fingerprintRowComponent is a rule that asks whether the React Compiler compiles a file, and a component it reports
// when the compiler does, where compiled says so, or when it doesn't.
type fingerprintRowComponent struct {
	rule      string
	component string
	source    string
	compiled  bool
}

// fingerprintRowComponents are the four rules, all keyed on next_configuration.CompilerVerdictFingerprint.
var fingerprintRowComponents = []fingerprintRowComponent{
	{
		rule:      "react-hooks/exhaustive-deps",
		component: "Panel",
		source: "import { useEffect } from 'react';\ndeclare function fetchItem(id: string): void;\n" +
			"export function Panel(properties: { id: string }) {\n    const load = () => {\n" +
			"        fetchItem(properties.id);\n    };\n    useEffect(() => {\n        load();\n    }, [load]);\n" +
			"    return <button onClick={load}>{properties.id}</button>;\n}\n",
	},
	{
		rule:      "react/jsx-no-constructed-context-values",
		component: "ThemeShell",
		source: "import { createContext, type ReactNode } from 'react';\n" +
			"const ThemeContext = createContext<{ theme: string } | null>(null);\n" +
			"export function ThemeShell(properties: { theme: string; children: ReactNode }) {\n" +
			"    const value = { theme: properties.theme };\n" +
			"    return <ThemeContext.Provider value={value}>{properties.children}</ThemeContext.Provider>;\n}\n",
	},
	{
		rule:      "structure/react-component-no-compiler-bailout",
		component: "Receipt",
		source: "export function Receipt(properties: { compute: () => number; done: () => void }) {\n" +
			"    let total = 0;\n    try {\n        total = properties.compute();\n    } finally {\n" +
			"        properties.done();\n    }\n    return <p>{total}</p>;\n}\n",
		compiled: true,
	},
	{
		rule:      "structure/react-hook-no-redundant-memoization",
		component: "Receipt",
		source: "import { useMemo } from 'react';\n" +
			"export function Receipt(properties: { price: number; count: number }) {\n" +
			"    const total = useMemo(() => properties.price * properties.count, " +
			"[properties.price, properties.count]);\n    return <p>{total}</p>;\n}\n",
		compiled: true,
	},
}

// rows are component's rows: the configuration through a file next.config spreads, a second configuration Next would
// read first, which modules only the server holds, and where the project sits. Each edit goes from no finding to one,
// so it turns the compiler on for a rule reporting what it compiles and off for one reporting what it doesn't.
func (component fingerprintRowComponent) rows() []fingerprintRow {
	row := func(data string, files map[string]string, edit fingerprintRow) fingerprintRow {
		edit.rule, edit.data = component.rule, data
		edit.files = map[string]string{"types/react.d.ts": fingerprintRowReact, "types/jsx.d.ts": fingerprintRowJsx}
		for name, text := range files {
			edit.files[name] = text
		}
		edit.judged, edit.source = "app/Row.tsx", component.source
		edit.heldByText = []string{"next.config.ts", "configuration/"}
		return edit
	}
	compiling := func(compiled bool) string {
		return "export const shared = { reactCompiler: " + strconv.FormatBool(compiled) + " };\n"
	}
	served, reexported := fingerprintRowServesRow, fingerprintRowReexportsRow
	if !component.compiled {
		served, reexported = reexported, served
	}
	// The project sits under a folder named other until the edit names it inner, and the compiler's sources name one.
	source := map[bool]string{true: "inner/project/", false: "other/project/"}[component.compiled]
	return []fingerprintRow{
		row("a file two imports away that next.config spreads", map[string]string{
			"next.config.ts":          "import { shared } from './configuration/Shared';\nexport default { ...shared };\n",
			"configuration/Shared.ts": "export { shared } from './Deep';\n",
			"configuration/Deep.ts":   compiling(!component.compiled),
		}, fingerprintRow{edit: writing("configuration/Deep.ts", compiling(component.compiled))}),
		row("a next.config Next reads first, in no program", map[string]string{
			"next.config.ts": "export default { reactCompiler: " + strconv.FormatBool(!component.compiled) + " };\n",
		}, fingerprintRow{edit: writing("next.config.js", "module.exports = { reactCompiler: false };\n")}),
		// The program loads every .ts file before any .tsx, so a barrel in a .tsx file comes after the judged file
		// whether or not it imports it, and the edit moves no file's place in the load order.
		row("whether a client component's barrel reaches the judged file", map[string]string{
			"next.config.ts": "export default { reactCompiler: true };\n",
			"app/page.tsx": strings.ReplaceAll("import { Component } from './Row';\nexport default function Page() {\n"+
				"    return <Component />;\n}\n", "Component", component.component),
			"components/Basket.tsx": "'use client';\nimport * as Basket from './Barrel';\n" +
				"export function Shop() {\n    return <p>{Object.keys(Basket).length}</p>;\n}\n",
			"components/Barrel.tsx": served,
		}, fingerprintRow{edit: writing("components/Barrel.tsx", reexported)}),
		row("where the project sits, which the compiler's sources name", map[string]string{
			"next.config.ts": "export default { reactCompiler: { sources: ['" + source + "'] } };\n",
		}, fingerprintRow{folder: "other/project", edit: renamingAbove("inner")}),
	}
}

// reactCompilerFingerprintRows are the rows of the rules that ask what the React Compiler does to a file.
var reactCompilerFingerprintRows = func() []fingerprintRow {
	var rows []fingerprintRow
	for _, component := range fingerprintRowComponents {
		rows = append(rows, component.rows()...)
	}
	return append(rows, fingerprintRow{
		// A string made during render is the same string to an effect, and an object is a new one each time.
		rule: "structure/react-hook-no-redundant-memoization",
		data: "the type an imported function answers, two files away",
		files: map[string]string{
			"types/react.d.ts":    fingerprintRowReact,
			"types/jsx.d.ts":      fingerprintRowJsx,
			"next.config.ts":      "export default { reactCompiler: true };\n",
			"source/Labels.ts":    "export { labelOf } from './LabelText';\n",
			"source/LabelText.ts": "export declare function labelOf(id: string): { text: string };\n",
		},
		heldByText: []string{"next.config.ts"},
		judged:     "app/Row.tsx",
		source: "import { useEffect, useMemo } from 'react';\nimport { labelOf } from '../source/Labels';\n" +
			"declare function send(value: unknown): void;\nexport function Row(properties: { id: string }) {\n" +
			"    const label = useMemo(() => labelOf(properties.id), [properties.id]);\n    useEffect(() => {\n" +
			"        send(label);\n    }, [label]);\n    return <p>{properties.id}</p>;\n}\n",
		edit:       writing("source/LabelText.ts", "export declare function labelOf(id: string): string;\n"),
		movesTypes: true,
	})
}()
