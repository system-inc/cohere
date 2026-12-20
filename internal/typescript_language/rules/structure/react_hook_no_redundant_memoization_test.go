package structure

// Rows for structure/react-hook-no-redundant-memoization: each shape the fixer takes, each it leaves as a note, each
// place it stays silent, the gaps it names, and the fix driven to a fixpoint through the formatter and the checker.
//
// Every row's subject was compiled through babel-plugin-react-compiler 1.0.0 with the options Next hands it (infer
// mode, panicThreshold none), and every fixed row once more as the fixer leaves it: each reported row compiles to the
// same code both ways, the import lines aside. The load-bearing row and the receiver of `.map` compile to other code
// unwrapped, each bailing row bails there for the reason it names, and a row whose upstream log reads otherwise says
// so.

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/format/javascript"
	"github.com/system-inc/cohere/internal/testing/format_testing"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// redundantMemoizationId is the rule's message id, as the rows name it.
const redundantMemoizationId = "redundantMemoization"

// redundantMemoizationReact declares the React the rows import.
const redundantMemoizationReact = `declare module 'react' {
    export function useState<T>(initial: T): [T, (next: T) => void];
    export function useMemo<T>(compute: () => T, dependencies: readonly unknown[]): T;
    export function useCallback<T extends Function>(callback: T, dependencies: readonly unknown[]): T;
    export function memo<T>(component: T): T;
    export function useEffect(effect: () => void, dependencies?: readonly unknown[]): void;
    export interface Context<T> {
        Provider: (properties: { value: T; children?: unknown }) => null;
    }
    export function createContext<T>(value: T): Context<T>;
    export type ReactNode = unknown;
    const React: {
        useState: typeof useState;
        useMemo: typeof useMemo;
        useCallback: typeof useCallback;
    };
    export default React;
}
`

// redundantMemoizationJsx types JSX loosely, so a fixture's text can be type-checked whole.
const redundantMemoizationJsx = `declare namespace JSX {
    interface Element {}
    interface IntrinsicElements {
        [name: string]: Record<string, unknown>;
    }
}
`

// redundantMemoizationFormPrelude declares the form hook the hook-argument rows hand their memo to, seven lines.
const redundantMemoizationFormPrelude = `import { useMemo } from 'react';
type Fields = { linkedFields?: { source: string }[]; first: number; children?: (form: unknown) => unknown };
declare function useForm(options: { fields?: unknown; onSubmit: () => Promise<void> }): {
    Form: (formProperties: { children?: unknown }) => null;
    values: number;
};
declare function send(values: number): Promise<void>;
`

// redundantMemoizationRow is one program and what the rule says of its subject.
type redundantMemoizationRow struct {
	name string
	// configuration is next.config.ts's text: compilerBailoutOn when empty, none for compilerBailoutNoConfiguration.
	configuration string
	source        string
	// fixed is the subject after the one finding's fix lands, empty for a row with no finding.
	fixed string
	// notes are the notes the rule records and how often, each by its key or, for an undecided site, the key's
	// opening.
	notes map[string]int
}

// redundantMemoizationNoFix is the note a redundant memo records when the fixer has no fix for its shape.
func redundantMemoizationNoFix(why string) string {
	return ReactHookNoRedundantMemoizationNoFixNotePrefix + why
}

// redundantMemoizationRows are the rule's rows.
var redundantMemoizationRows = []redundantMemoizationRow{
	// Each shape the fixer takes.
	{
		name: "a useCallback, its import kept for the hook beside it",
		source: `import { useCallback, useState } from 'react';
export function Receipt(properties: { onPick: (count: number) => void }) {
    const [count] = useState(0);
    const pick = useCallback(() => properties.onPick(count), [properties, count]);
    return <button onClick={pick}>{count}</button>;
}
`,
		fixed: `import { useState } from 'react';
export function Receipt(properties: { onPick: (count: number) => void }) {
    const [count] = useState(0);
    const pick = () => properties.onPick(count);
    return <button onClick={pick}>{count}</button>;
}
`,
	},
	{
		name: "a concise arrow, its import removed",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { price: number; quantity: number }) {
    const total = useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
    return <p>{total}</p>;
}
`,
		fixed: `export function Receipt(properties: { price: number; quantity: number }) {
    const total = properties.price * properties.quantity;
    return <p>{total}</p>;
}
`,
	},
	{
		name: "a single return",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { price: number; quantity: number }) {
    const total = useMemo(
        function () {
            return properties.price * properties.quantity;
        },
        [properties.price, properties.quantity],
    );
    return <p>{total}</p>;
}
`,
		fixed: `export function Receipt(properties: { price: number; quantity: number }) {
    const total = properties.price * properties.quantity;
    return <p>{total}</p>;
}
`,
	},
	{
		name: "parentheses where precedence needs them",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { label?: string; fallback: string }) {
    const label = useMemo(() => properties.label ?? properties.fallback, [properties.label, properties.fallback]).trim();
    return <p>{label}</p>;
}
`,
		fixed: `export function Receipt(properties: { label?: string; fallback: string }) {
    const label = (properties.label ?? properties.fallback).trim();
    return <p>{label}</p>;
}
`,
	},
	{
		name: "a type argument, moved to its const",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { base: number }) {
    const scale = useMemo<number>(() => properties.base * 2, [properties.base]);
    return <p>{scale}</p>;
}
`,
		fixed: `export function Receipt(properties: { base: number }) {
    const scale: number = properties.base * 2;
    return <p>{scale}</p>;
}
`,
	},
	{
		name: "a factory's return type, moved to its const",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { base: number }) {
    const scale = useMemo((): number => properties.base * 2, [properties.base]);
    return <p>{scale}</p>;
}
`,
		fixed: `export function Receipt(properties: { base: number }) {
    const scale: number = properties.base * 2;
    return <p>{scale}</p>;
}
`,
	},
	{
		name: "a memo read off React, which stays imported",
		source: `import React from 'react';
export function Receipt(properties: { price: number; quantity: number }) {
    const [count] = React.useState(1);
    const total = React.useMemo(() => properties.price * properties.quantity * count, [properties.price, properties.quantity, count]);
    return <p>{total}</p>;
}
`,
		fixed: `import React from 'react';
export function Receipt(properties: { price: number; quantity: number }) {
    const [count] = React.useState(1);
    const total = properties.price * properties.quantity * count;
    return <p>{total}</p>;
}
`,
	},

	// Redundant, with no fix, so no finding.
	{
		name: "a block body",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { base: number }) {
    const scale = useMemo(() => {
        const doubled = properties.base * 2;
        return doubled + 1;
    }, [properties.base]);
    return <p>{scale}</p>;
}
`,
		notes: map[string]int{
			redundantMemoizationNoFix("the factory has a block body, which this cut doesn't hoist"): 1,
		},
	},
	{
		name: "a type argument with no unannotated const to move to",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { base: number }) {
    const scale: number = useMemo<number>(() => properties.base * 2, [properties.base]);
    return <p>{scale}</p>;
}
`,
		notes: map[string]int{
			redundantMemoizationNoFix("the call's type has no unannotated `const` to move to, so the value would " +
				"lose it"): 1,
		},
	},
	{
		name: "a value whose type would narrow",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { dark: boolean }) {
    const mode = useMemo(() => 'light', []);
    return <p>{properties.dark ? 'dark' : mode}</p>;
}
`,
		notes: map[string]int{
			redundantMemoizationNoFix("the value's type would change from `string` to `\"light\"`"): 1,
		},
	},
	{
		// Upstream: Identical, but with useMemo gone the declaration would bring in ReactNode alone, read only as a
		// type, which @typescript-eslint/consistent-type-imports refuses.
		name: "an unwrap that would leave a named import read only as a type",
		source: `import { useMemo, ReactNode } from 'react';
export function Badge(properties: { variant: string }): ReactNode {
    const label = useMemo(() => properties.variant.toUpperCase(), [properties.variant]);
    return <p>{label}</p>;
}
`,
		notes: map[string]int{redundantMemoizationNoFix(reactHookNoRedundantMemoizationTypeOnlyImport): 1},
	},
	{
		// Upstream: Identical, but unwrapped, React is read only in `React.ReactNode`. Reduced from Structure's
		// buttons and dialog triggers in www, whose `import React` the type-import rule turned into `import type`.
		name: "an unwrap that would leave a namespace import read only as a type",
		source: `import * as React from 'react';
export function Badge(properties: { variant: string }): React.ReactNode {
    const label = React.useMemo(() => properties.variant.toUpperCase(), [properties.variant]);
    return <p>{label}</p>;
}
`,
		notes: map[string]int{redundantMemoizationNoFix(reactHookNoRedundantMemoizationTypeOnlyImport): 1},
	},

	// Silent where the compiler memoizes nothing.
	{
		name:          "the compiler off, with no next.config",
		configuration: compilerBailoutNoConfiguration,
		source: `import { useMemo } from 'react';
export function Receipt(properties: { price: number; quantity: number }) {
    const total = useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
    return <p>{total}</p>;
}
`,
	},
	{
		// Upstream logs no event for it and leaves it as written.
		name: "a function infer mode doesn't compile",
		source: `import { useMemo } from 'react';
export function receiptTotal(properties: { price: number; quantity: number }) {
    return useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
}
`,
	},
	{
		// Upstream bails: Handle var kinds in VariableDeclaration (Todo).
		name: "a function the compiler bails on for a Todo",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { price: number; quantity: number }) {
    var scale = 2;
    const total = useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
    return <p>{total * scale}</p>;
}
`,
	},
	{
		// Upstream bails: Hooks must be the same function on every render (Hooks), which react-hooks/rules-of-hooks
		// reports, so the validators didn't run clean.
		name: "a function a validator fails",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { price: number; quantity: number; form: { useValue: () => number } }) {
    const value = properties.form.useValue();
    const total = useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
    return <p>{total + value}</p>;
}
`,
	},
	{
		// Upstream: Different, the date read every render.
		name: "a load-bearing memo",
		source: `import { useMemo } from 'react';
declare const Clock: { nowAsDate(): Date };
export function Receipt() {
    const now = useMemo(() => Clock.nowAsDate(), []);
    return <time>{now.toISOString()}</time>;
}
`,
	},

	// Gaps, each named at the call.
	{
		// Upstream: Different. The port's unwrap is undecided, and so silent.
		name: "an undecided unwrap",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { items: { id: string }[] }) {
    const rows = useMemo(() => properties.items.slice(), [properties.items]);
    return <ul>{rows.map((row) => <li key={row.id}>{row.id}</li>)}</ul>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "3:18 whether the unwrap keeps the compiler's memoization is " +
				"undecided: the memo's value is the receiver of `.map`": 1,
		},
	},
	{
		// Upstream bails, as written and unwrapped: Hooks must be called at the top level in the body of a function
		// component or custom hook, and may not be called within function expressions (Hooks). Unwrapped, the
		// component the memo returns would be made again every render, so it would remount.
		name: "a hook called inside a component the function defines",
		source: `import { useMemo, useState } from 'react';
declare function useStore(store: number): number;
export function useNotice(options: { store: number }) {
    const [count] = useState(0);
    const renderNotice = useMemo(
        () =>
            function NoticeComponent(properties: { label: string }) {
                const value = useStore(options.store);
                return <p>{properties.label}{value}{count}</p>;
            },
        [options.store, count],
    );
    return renderNotice;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "5:26 `useStore` is called on line 8 inside a function this one " +
				"defines": 1,
		},
	},
	{
		// Upstream bails, as written and unwrapped: Hooks may not be referenced as normal values, they must be called
		// (Hooks). Reduced from a logs table in Structure, which hands its request hook to an infinite-scroll hook.
		name: "a hook read as a value",
		source: `import { useMemo } from 'react';
declare function useRows(): number[];
declare function useScroll(request: () => number[]): { count: number };
export function Rows(properties: { label: string }) {
    const label = useMemo(() => properties.label.trim(), [properties.label]);
    const scroll = useScroll(useRows);
    return <p title={label}>{scroll.count}</p>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "5:19 `useRows` is read as a value on line 6 rather than called": 1,
		},
	},
	{
		// Upstream bails, as written and unwrapped: Hooks may not be referenced as normal values (Hooks). Zustand's
		// shape, a store hook whose state render reads off it with getState.
		name: "a property read off a hook in render",
		source: `import { useMemo } from 'react';
declare const useStore: { (): { count: number }; getState(): { count: number } };
export function Counter(properties: { label: string }) {
    const label = useMemo(() => properties.label.trim(), [properties.label]);
    const start = useStore.getState().count;
    return <p title={label}>{start}</p>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "4:19 `useStore` is read as a value on line 5 rather than called": 1,
		},
	},
	{
		// Upstream: Identical. The same read in an event handler is no read of the hook upstream refuses, so the
		// memo is fixed.
		name: "a property read off a hook in a handler",
		source: `import { useMemo } from 'react';
declare const useStore: { (): { count: number }; getState(): { count: number } };
export function Counter(properties: { label: string }) {
    const label = useMemo(() => properties.label.trim(), [properties.label]);
    const reset = () => useStore.getState().count;
    return <p title={label}><button onClick={reset}>reset</button></p>;
}
`,
		fixed: `declare const useStore: { (): { count: number }; getState(): { count: number } };
export function Counter(properties: { label: string }) {
    const label = properties.label.trim();
    const reset = () => useStore.getState().count;
    return <p title={label}><button onClick={reset}>reset</button></p>;
}
`,
	},
	{
		// Upstream: Identical. A function declaration render calls is a function below the root, as an arrow is, so
		// the read inside it is none and the memo is fixed.
		name: "a property read off a hook in a function declaration render calls",
		source: `import { useMemo } from 'react';
declare const useStore: { (): { count: number }; getState(): { count: number } };
export function Counter(properties: { label: string }) {
    const label = useMemo(() => properties.label.trim(), [properties.label]);
    function helper() {
        return useStore.getState().count;
    }
    return <p title={label}>{helper()}</p>;
}
`,
		fixed: `declare const useStore: { (): { count: number }; getState(): { count: number } };
export function Counter(properties: { label: string }) {
    const label = properties.label.trim();
    function helper() {
        return useStore.getState().count;
    }
    return <p title={label}>{helper()}</p>;
}
`,
	},
	{
		// Upstream: Identical. The same read in a function expression render calls is none either.
		name: "a property read off a hook in a function expression render calls",
		source: `import { useMemo } from 'react';
declare const useStore: { (): { count: number }; getState(): { count: number } };
export function Counter(properties: { label: string }) {
    const label = useMemo(() => properties.label.trim(), [properties.label]);
    const helper = function () {
        return useStore.getState().count;
    };
    return <p title={label}>{helper()}</p>;
}
`,
		fixed: `declare const useStore: { (): { count: number }; getState(): { count: number } };
export function Counter(properties: { label: string }) {
    const label = properties.label.trim();
    const helper = function () {
        return useStore.getState().count;
    };
    return <p title={label}>{helper()}</p>;
}
`,
	},
	{
		// Upstream bails, as written and unwrapped: [PruneHoistedContexts] Rewrite hoisted function references
		// (Todo). Reduced from a color picker hook in Structure, whose setter from hex calls the setter from RGB
		// declared after it, and returns both.
		name: "a function read before its declaration",
		source: `import { useMemo, useState } from 'react';
export function usePicker(start: number) {
    const [value, setValue] = useState(start);
    const doubled = useMemo(() => value * 2, [value]);
    function setFromText(text: string) {
        setFromNumber(Number(text));
    }
    function setFromNumber(next: number) {
        setValue(next);
    }
    return { doubled, setFromText, setFromNumber };
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "4:21 `setFromNumber` is read on line 6 before its declaration on " +
				"line 8": 1,
		},
	},
	{
		// Upstream: Identical. The same functions in the order they read each other compile, so the memo is fixed.
		name: "functions declared before they are read",
		source: `import { useMemo, useState } from 'react';
export function usePicker(start: number) {
    const [value, setValue] = useState(start);
    const doubled = useMemo(() => value * 2, [value]);
    function setFromNumber(next: number) {
        setValue(next);
    }
    function setFromText(text: string) {
        setFromNumber(Number(text));
    }
    return { doubled, setFromText, setFromNumber };
}
`,
		fixed: `import { useState } from 'react';
export function usePicker(start: number) {
    const [value, setValue] = useState(start);
    const doubled = value * 2;
    function setFromNumber(next: number) {
        setValue(next);
    }
    function setFromText(text: string) {
        setFromNumber(Number(text));
    }
    return { doubled, setFromText, setFromNumber };
}
`,
	},
	{
		// Upstream: Different. Reduced from a form in www's Structure: `form` is read in its own hook's argument and
		// then handed to a call, so unwrapped, the linked fields' range grows with it and they aren't memoized.
		name: "a memo of a map's result handed to a hook that reads its own result",
		source: redundantMemoizationFormPrelude + `export function Fields(properties: Fields) {
    const fields = useMemo(() => properties.linkedFields?.map((field) => ({ name: field.source })), [properties.linkedFields]);
    const form = useForm({
        fields: fields,
        onSubmit: async function () {
            await send(form.values);
        },
    });
    return <form.Form>{properties.children?.(form)}</form.Form>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "9:20 whether the unwrap keeps the compiler's memoization is " +
				"undecided: the memo's value is handed to `useForm`, whose argument also reads the hook's own " +
				"result": 1,
		},
	},
	{
		// Upstream: Different, as for the map's result: the path doesn't turn on what the value is.
		name: "a memo of an array handed to a hook that reads its own result",
		source: redundantMemoizationFormPrelude + `export function Fields(properties: Fields) {
    const fields = useMemo(() => [properties.first], [properties.first]);
    const form = useForm({
        fields: fields,
        onSubmit: async function () {
            await send(form.values);
        },
    });
    return <form.Form>{properties.children?.(form)}</form.Form>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "9:20 whether the unwrap keeps the compiler's memoization is " +
				"undecided: the memo's value is handed to `useForm`": 1,
		},
	},
	{
		// Upstream: SameChecks. Reduced from a table in www's Structure: with the memo, the compiled function keeps
		// `properties.theme?.Grid;` as a statement of its own, and unwrapped it has none.
		name: "a dependency that is an optional chain",
		source: `import { useMemo } from 'react';
declare function mergeTheme(base: { size: number }, override?: { size: number }): { size: number };
declare const BaseTheme: { size: number };
export function Grid(properties: { theme?: { Grid?: { size: number } } }) {
    const gridTheme = useMemo(() => mergeTheme(BaseTheme, properties.theme?.Grid), [properties.theme?.Grid]);
    return <div title={String(gridTheme.size)} />;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "5:23 unwrapped, the scopes check the same dependencies with other " +
				"code, which the port can't yet tell from the same code: a dependency is an optional chain": 1,
		},
	},
	{
		// Upstream: Identical, but the unwrap would leave `const label = properties.label`, which
		// nexus/consistency-no-property-alias refuses, so it is no fix.
		name: "an unwrap that would leave a property alias",
		source: `import { useMemo } from 'react';
export function Label(properties: { label: string; count: number }) {
    const label = useMemo(() => properties.label, [properties.label]);
    return <p>{label}{properties.count}</p>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "3:19 unwrapped, it would leave `const label = properties.label`, " +
				"an alias nexus/consistency-no-property-alias refuses": 1,
		},
	},
	{
		// Upstream: Identical, but the memo's dependency array is what keeps `const timeInterval =
		// properties.timeInterval` from being an alias nexus/consistency-no-property-alias refuses. Reduced from a
		// chart axis in www's Structure.
		name: "an unwrap that would take the dependency array keeping an alias",
		source: `import { useCallback } from 'react';
export function Axis(properties: { timeInterval: number; label: string }) {
    const timeInterval = properties.timeInterval;
    const format = useCallback(function (value: number) {
        return value * timeInterval;
    }, [timeInterval]);
    return <p title={properties.label}>{format(2)}</p>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "4:20 unwrapped, its dependency array would no longer read " +
				"`timeInterval`": 1,
		},
	},
	{
		// Upstream: Identical, but the memo's dependency `secret.id` reads `const secret = properties.secret`, which
		// the alias rule lets stand only while a dependency array reads it. Reduced from a secrets row in ahra.
		name: "an unwrap that would take a dependency path keeping an alias",
		source: `import { useCallback } from 'react';
export function Row(properties: { secret: { id: string }; label: string }) {
    const secret = properties.secret;
    const reveal = useCallback(() => {
        console.log(secret.id);
    }, [secret.id]);
    return <button onClick={reveal}>{properties.label}</button>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "4:20 unwrapped, its dependency array would no longer read " +
				"`secret`": 1,
		},
	},
	{
		// Upstream: Identical, but unwrapped, `values` is an array made during render that an effect's dependency
		// array reads, which react-hooks/exhaustive-deps' construction finding reports unless its own wrap reads
		// Identical.
		name: "an unwrap that would leave a construction another hook depends on",
		source: `import { useEffect, useMemo } from 'react';
export function Ticker(properties: { first: number; onTick: (values: number[]) => void }) {
    const values = useMemo(() => [properties.first], [properties.first]);
    useEffect(() => {
        properties.onTick(values);
    }, [properties, values]);
    return <p>{values.length}</p>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "3:20 unwrapped, `values` would be made during render and is " +
				"read as a dependency of `useEffect`": 1,
		},
	},
	{
		// Upstream: Identical, but unwrapped, `value` is an object made during render that a provider's `value`
		// attribute reads, which react/jsx-no-constructed-context-values reports unless its own wrap reads Identical.
		name: "an unwrap that would leave a construction a provider's value reads",
		source: `import { createContext, useMemo } from 'react';
const ThemeContext = createContext<{ theme: string } | null>(null);
export function Shell(properties: { theme: string; children?: unknown }) {
    const value = useMemo(() => ({ theme: properties.theme }), [properties.theme]);
    return <ThemeContext.Provider value={value}>{properties.children}</ThemeContext.Provider>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "4:19 unwrapped, `value` would be made during render and is " +
				"read as a `value` attribute": 1,
		},
	},
	{
		// Upstream: Identical. A string a provider's value reads is the same value when it is equal, so it is fixed.
		name: "a primitive a provider's value reads",
		source: `import { createContext, useMemo } from 'react';
const ThemeContext = createContext<string>('');
export function Shell(properties: { theme: string; children?: unknown }) {
    const theme = useMemo(() => properties.theme.toUpperCase(), [properties.theme]);
    return <ThemeContext.Provider value={theme}>{properties.children}</ThemeContext.Provider>;
}
`,
		fixed: `import { createContext } from 'react';
const ThemeContext = createContext<string>('');
export function Shell(properties: { theme: string; children?: unknown }) {
    const theme = properties.theme.toUpperCase();
    return <ThemeContext.Provider value={theme}>{properties.children}</ThemeContext.Provider>;
}
`,
	},
	{
		// Upstream: Identical. A number another hook depends on is the same value when it is equal, so it is fixed.
		name: "a primitive another hook depends on",
		source: `import { useEffect, useMemo } from 'react';
export function Ticker(properties: { first: number; onTick: (total: number) => void }) {
    const total = useMemo(() => properties.first * 2, [properties.first]);
    useEffect(() => {
        properties.onTick(total);
    }, [properties, total]);
    return <p>{total}</p>;
}
`,
		fixed: `import { useEffect } from 'react';
export function Ticker(properties: { first: number; onTick: (total: number) => void }) {
    const total = properties.first * 2;
    useEffect(() => {
        properties.onTick(total);
    }, [properties, total]);
    return <p>{total}</p>;
}
`,
	},
	{
		// Upstream: Identical, so a property read under another name is no alias and is fixed.
		name: "a property read under another name",
		source: `import { useMemo } from 'react';
export function Label(properties: { label: string; count: number }) {
    const shown = useMemo(() => properties.label, [properties.label]);
    return <p>{shown}{properties.count}</p>;
}
`,
		fixed: `export function Label(properties: { label: string; count: number }) {
    const shown = properties.label;
    return <p>{shown}{properties.count}</p>;
}
`,
	},
	{
		// Upstream: Identical, but the unwrap would leave `Item` a component made during render, which three rules on
		// at error refuse. Reduced from a time range field in www's Structure.
		name: "an unwrap that would leave a component made during render",
		source: `import { useCallback } from 'react';
export function Picker(properties: { first: string }) {
    const Item = useCallback(function (itemProperties: { text: string }) {
        return <button>{itemProperties.text}</button>;
    }, []);
    return <div><Item text={properties.first} /></div>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "3:18 unwrapped, it would leave `Item` a component made during " +
				"render": 1,
		},
	},
	{
		// Upstream: Identical. The port reads SameChecks, since the memo's markers kept its unused value alive, and
		// SameChecks is a gap, never a finding.
		name: "a SameChecks unwrap",
		source: `import { useMemo, useState } from 'react';
export function Receipt(properties: { label: string }) {
    const [count] = useState(0);
    const unused = useMemo(() => properties.label.length, [properties.label]);
    return <p>{count}</p>;
}
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "4:20 unwrapped, the scopes check the same dependencies with other " +
				"code, which the port can't yet tell from the same code": 1,
		},
	},
	{
		// Upstream: Identical, compiling the callback handed to memo, which the port's infer gate doesn't reach.
		name: "an undecided compilation",
		source: `import { memo, useMemo } from 'react';
export const Receipt = memo(function Receipt(properties: { price: number; quantity: number }) {
    const total = useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
    return <p>{total}</p>;
});
`,
		notes: map[string]int{
			rule.CompilationUndecidedNotePrefix + "3:19 a callback handed to `memo` or `forwardRef`": 1,
		},
	},
}

// redundantMemoizationFilesOf is the row's program.
func redundantMemoizationFilesOf(configuration string, source string) map[string]string {
	files := map[string]string{
		"react.d.ts":           redundantMemoizationReact,
		"jsx.d.ts":             redundantMemoizationJsx,
		compilerBailoutSubject: source,
	}
	switch configuration {
	case "":
		files["next.config.ts"] = compilerBailoutOn
	case compilerBailoutNoConfiguration:
	default:
		files["next.config.ts"] = configuration
	}
	return files
}

func TestReactHookNoRedundantMemoizationRows(test *testing.T) {
	test.Parallel()
	for _, row := range redundantMemoizationRows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ReactHookNoRedundantMemoization,
				redundantMemoizationFilesOf(row.configuration, row.source), compilerBailoutSubject)
			if row.fixed == "" {
				rule_testing.ExpectClean(test, result)
			} else {
				rule_testing.ExpectFindings(test, result, redundantMemoizationId)
				reportedRange := result.Diagnostics[0].Range
				reported := result.SourceFile.Text()[reportedRange.Pos():reportedRange.End()]
				if !strings.HasSuffix(reported, "useMemo") && !strings.HasSuffix(reported, "useCallback") {
					test.Errorf("the finding covers %q, want the memo hook", reported)
				}
				rule_testing.ExpectFixedSource(test, result, row.fixed)
			}
			compilerBailoutExpectNotes(test, result.Notes, row.notes)
		})
	}
}

// TestReactHookNoRedundantMemoizationFingerprint: the fingerprint holds next.config and which modules only the
// server holds, the two things a file's verdict reads beyond the file, so an edit to either moves it, an edit that
// changes neither holds it, and the rule keys where the project sits only through it (#5esed6j).
func TestReactHookNoRedundantMemoizationFingerprint(test *testing.T) {
	test.Parallel()
	if ReactHookNoRedundantMemoization.ProgramReads&rule.ReadsFileLocation != 0 {
		test.Errorf("%s declares %s, with ReadsFileLocation", ReactHookNoRedundantMemoization.Name,
			ReactHookNoRedundantMemoization.ProgramReads)
	}
	fingerprintOf := func(files map[string]string) [32]byte {
		var fingerprint [32]byte
		probe := ReactHookNoRedundantMemoization
		probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			fingerprint = ReactHookNoRedundantMemoization.ProgramFingerprint(ruleContext.Program, options)
			return nil
		}
		rule_testing.RunTypedFiles(test, probe, files, compilerBailoutSubject)
		if fingerprint == ([32]byte{}) {
			test.Fatal("the probe never ran, so no fingerprint was read")
		}
		return fingerprint
	}
	base := redundantMemoizationFilesOf("", redundantMemoizationRows[1].source)
	base["app/page.tsx"] = compilerBailoutPage
	with := func(name string, text string) map[string]string {
		files := maps.Clone(base)
		files[name] = text
		return files
	}
	plain := fingerprintOf(base)
	if fingerprintOf(with("next.config.ts", "export default { reactCompiler: false };\n")) == plain {
		test.Error("an edit to next.config left the fingerprint unchanged, so a file's verdict would replay")
	}
	if fingerprintOf(with("components/Basket.tsx", "'use client';\nimport { Receipt } from './Receipt';\n"+
		"export function Basket() {\n    return <Receipt price={1} quantity={2} />;\n}\n")) == plain {
		test.Error("a client file importing the subject left the fingerprint unchanged")
	}
	if fingerprintOf(with(compilerBailoutSubject, redundantMemoizationRows[1].source+"// edited\n")) != plain {
		test.Error("an edit to the judged file moved the fingerprint, so the cache walks files it could replay")
	}
}

// redundantMemoizationTsConfiguration is the settle rows' project: strict, with JSX kept as written, so the checker
// judges every pass's text whole.
const redundantMemoizationTsConfiguration = `{
    "compilerOptions": {
        "strict": true,
        "noUnusedLocals": true,
        "target": "ES2022",
        "lib": ["ES2022"],
        "jsx": "preserve",
        "moduleDetection": "force",
        "types": []
    },
    "include": ["**/*.ts", "**/*.tsx"]
}`

// redundantMemoizationPass is one run of the rule over a settle row's program: its findings, the subject's type
// errors, and the subject's text once every fix the fix pass would apply has landed and the formatter has run.
type redundantMemoizationPass struct {
	findings   int
	typeErrors []string
	next       string
}

// redundantMemoizationTypeErrors is the subject's type errors under redundantMemoizationTsConfiguration.
func redundantMemoizationTypeErrors(test *testing.T, files map[string]string) []string {
	test.Helper()
	directory := test.TempDir()
	written := maps.Clone(files)
	written["tsconfig.json"] = redundantMemoizationTsConfiguration
	for name, text := range written {
		path := filepath.Join(directory, name)
		if directoryError := os.MkdirAll(filepath.Dir(path), 0o755); directoryError != nil {
			test.Fatal(directoryError)
		}
		if writeError := os.WriteFile(path, []byte(text), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	subjectFile := graph.Program.GetSourceFile(tspath.RootedFilePath(filepath.Join(directory, compilerBailoutSubject)))
	if subjectFile == nil {
		test.Fatal("the subject is not in the program")
	}
	var typeErrors []string
	for _, diagnostic := range graph.Program.GetSemanticDiagnostics(context.Background(), subjectFile) {
		typeErrors = append(typeErrors, diagnostic.String())
	}
	return typeErrors
}

// redundantMemoizationRunPass type-checks the program with subject's text, walks the rule over it, and applies what
// the fix pass would: the rule's fixes, overlaps resolved, then the standard format.
func redundantMemoizationRunPass(test *testing.T, files map[string]string,
	subject string) redundantMemoizationPass {
	test.Helper()
	withSubject := maps.Clone(files)
	withSubject[compilerBailoutSubject] = subject
	typeErrors := redundantMemoizationTypeErrors(test, withSubject)
	result := rule_testing.RunTypedFiles(test, ReactHookNoRedundantMemoization, withSubject, compilerBailoutSubject)
	applied, _ := edit.Apply(subject, edit.ProposalsFrom(result.Diagnostics))
	if parses, reason := edit.Parses(compilerBailoutSubject, applied); !parses {
		test.Fatalf("the fixed text doesn't parse (%s):\n%s", reason, applied)
	}
	// The standard format's options, without reading the carried sets, which this package doesn't link.
	formatted, formatError := javascript.Format(compilerBailoutSubject, applied,
		format_testing.StandardForPrinterTests(), nil)
	if formatError != nil {
		test.Fatalf("the formatter refuses the fixed text: %v\n%s", formatError, applied)
	}
	return redundantMemoizationPass{findings: len(result.Diagnostics), typeErrors: typeErrors, next: formatted}
}

// redundantMemoizationSettleRow is a program the fixer is driven to a fixpoint over, and the subject after each pass.
type redundantMemoizationSettleRow struct {
	name   string
	source string
	// findings is how many findings each pass reports, the last pass's zero included.
	findings []int
	// passes is the subject after each pass that changes it, in order.
	passes []string
}

// redundantMemoizationSettleRows are driven through the fix and the format until a pass changes nothing.
var redundantMemoizationSettleRows = []redundantMemoizationSettleRow{
	{
		// Two-pass idempotence: the fix lands, and the next pass finds nothing and changes nothing.
		name: "one memo settles in two passes",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { price: number; quantity: number }) {
    const total = useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
    return <p>{total}</p>;
}
`,
		findings: []int{1, 0},
		passes: []string{`export function Receipt(properties: { price: number; quantity: number }) {
    const total = properties.price * properties.quantity;
    return <p>{total}</p>;
}
`},
	},
	{
		// The combining row. Upstream: each memo unwraps Identical, and so does the useCallback once the useMemo
		// is gone. Both are reported, one lands per pass, and the second, judged again against the first's
		// unwrap, still has its scope.
		name: "two memos in one component, one per pass",
		source: `import { useCallback, useMemo } from 'react';
export function Receipt(properties: { price: number; quantity: number; onPick: (total: number) => void }) {
    const total = useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
    const pick = useCallback(() => properties.onPick(total), [properties, total]);
    return <button onClick={pick}>{total}</button>;
}
`,
		findings: []int{2, 1, 0},
		passes: []string{
			`import { useCallback } from 'react';
export function Receipt(properties: { price: number; quantity: number; onPick: (total: number) => void }) {
    const total = properties.price * properties.quantity;
    const pick = useCallback(() => properties.onPick(total), [properties, total]);
    return <button onClick={pick}>{total}</button>;
}
`,
			`export function Receipt(properties: { price: number; quantity: number; onPick: (total: number) => void }) {
    const total = properties.price * properties.quantity;
    const pick = () => properties.onPick(total);
    return <button onClick={pick}>{total}</button>;
}
`,
		},
	},
	{
		// The combining row again, read off React so neither fix edits an import: only the retained function keeps
		// the two from landing together. Upstream: each unwraps Identical, in either order.
		name: "two memos read off React in one component, one per pass",
		source: `import React from 'react';
export function Receipt(properties: { price: number; onPick: (total: number) => void }) {
    const [count] = React.useState(1);
    const total = React.useMemo(() => properties.price * count, [properties.price, count]);
    const pick = React.useCallback(() => properties.onPick(total), [properties, total]);
    return <button onClick={pick}>{total}</button>;
}
`,
		findings: []int{2, 1, 0},
		passes: []string{
			`import React from 'react';
export function Receipt(properties: { price: number; onPick: (total: number) => void }) {
    const [count] = React.useState(1);
    const total = properties.price * count;
    const pick = React.useCallback(() => properties.onPick(total), [properties, total]);
    return <button onClick={pick}>{total}</button>;
}
`,
			`import React from 'react';
export function Receipt(properties: { price: number; onPick: (total: number) => void }) {
    const [count] = React.useState(1);
    const total = properties.price * count;
    const pick = () => properties.onPick(total);
    return <button onClick={pick}>{total}</button>;
}
`,
		},
	},
	{
		// Each component's memo is the import's last reading but for the other's, so the two fixes share the import
		// and land one per pass, and the second removes it.
		name: "two components reading one import",
		source: `import { useMemo } from 'react';
export function Receipt(properties: { price: number; quantity: number }) {
    const total = useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
    return <p>{total}</p>;
}
export function Footer(properties: { year: number }) {
    const label = useMemo(() => 'Year ' + properties.year, [properties.year]);
    return <footer>{label}</footer>;
}
`,
		findings: []int{2, 1, 0},
		passes: []string{
			`import { useMemo } from 'react';
export function Receipt(properties: { price: number; quantity: number }) {
    const total = properties.price * properties.quantity;
    return <p>{total}</p>;
}
export function Footer(properties: { year: number }) {
    const label = useMemo(() => 'Year ' + properties.year, [properties.year]);
    return <footer>{label}</footer>;
}
`,
			`export function Receipt(properties: { price: number; quantity: number }) {
    const total = properties.price * properties.quantity;
    return <p>{total}</p>;
}
export function Footer(properties: { year: number }) {
    const label = 'Year ' + properties.year;
    return <footer>{label}</footer>;
}
`,
		},
	},
	{
		// A load-bearing memo keeps the import read, so the redundant one's fix leaves it.
		name: "a redundant memo beside a load-bearing one",
		source: `import { useMemo } from 'react';
declare const Clock: { nowAsDate(): Date };
export function Receipt(properties: { price: number; quantity: number }) {
    const now = useMemo(() => Clock.nowAsDate(), []);
    const total = useMemo(() => properties.price * properties.quantity, [properties.price, properties.quantity]);
    return <p title={now.toISOString()}>{total}</p>;
}
`,
		findings: []int{1, 0},
		passes: []string{`import { useMemo } from 'react';
declare const Clock: { nowAsDate(): Date };
export function Receipt(properties: { price: number; quantity: number }) {
    const now = useMemo(() => Clock.nowAsDate(), []);
    const total = properties.price * properties.quantity;
    return <p title={now.toISOString()}>{total}</p>;
}
`},
	},
}

// TestReactHookNoRedundantMemoizationSettles drives each row's fix through the fix pass's overlap resolution and the
// standard format until a pass changes nothing, and holds every pass's text to the checker under noUnusedLocals: the
// fixer's output type-checks, survives the formatter, unwraps one memo per function per pass, and settles.
func TestReactHookNoRedundantMemoizationSettles(test *testing.T) {
	test.Parallel()
	for _, row := range redundantMemoizationSettleRows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := redundantMemoizationFilesOf("", row.source)
			subject := row.source
			for index, wantFindings := range row.findings {
				pass := redundantMemoizationRunPass(test, files, subject)
				if len(pass.typeErrors) > 0 {
					test.Fatalf("pass %d starts from text that doesn't type-check: %v\n%s", index+1, pass.typeErrors,
						subject)
				}
				if pass.findings != wantFindings {
					test.Fatalf("pass %d reports %d findings, want %d:\n%s", index+1, pass.findings, wantFindings,
						subject)
				}
				if index == len(row.findings)-1 {
					if pass.next != subject {
						test.Fatalf("the last pass changed the text, so the fix hasn't settled:\n%s", pass.next)
					}
					return
				}
				if pass.next != row.passes[index] {
					test.Fatalf("pass %d leaves:\n%s\nwant:\n%s", index+1, pass.next, row.passes[index])
				}
				subject = pass.next
			}
		})
	}
}
