package nexus

import (
	"testing"
)

// A trap of a `Proxy` carries out the write it's asked for, and is quiet however it's written. The rows that report
// stand beside it: what isn't the language's trap, and what a trap wasn't handed.
func TestATrapOfAProxyMayWrite(test *testing.T) {
	test.Parallel()

	const table = "export function watched(table: Record<string, number>): Record<string, number> { "
	const setter = "set(target, key, value) { target[String(key)] = value; return true; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"traps in the call that pass the write on", []string{
			"export function watched(entry: EntryInterface): EntryInterface {",
			"    return new Proxy(entry, {",
			"        set(target, key, value) { return Reflect.set(target, key, value); },",
			"        deleteProperty(target, key) { return Reflect.deleteProperty(target, key); },",
			"        defineProperty(target, key, descriptor) {",
			"            return Reflect.defineProperty(target, key, descriptor);",
			"        },",
			"    });",
			"}",
		}, nil},
		{"traps in the call that write by themselves", []string{
			table + "return new Proxy(table, { " + setter,
			"    , deleteProperty(target, key) { delete target[String(key)]; return true; } }); }",
		}, nil},
		{"a trap in a typed `const`", []string{
			"export const handler: ProxyHandler<Record<string, number>> = { " + setter + " };",
		}, nil},
		{"a trap in a typed `const` that passes the write on", []string{
			"export const handler: ProxyHandler<EntryInterface> = {",
			"    set(target, key, value) { return Reflect.set(target, key, value); },",
			"};",
		}, nil},
		{"an arrow", []string{
			table,
			"    return new Proxy(table, {",
			"        set: (target, key, value) => { target[String(key)] = value; return true; },",
			"    });",
			"}",
		}, nil},
		{"an arrow that passes the write on", []string{
			"export const handler: ProxyHandler<EntryInterface> = {",
			"    set: (target, key, value) => Reflect.set(target, key, value),",
			"};",
		}, nil},
		{"a function expression in parentheses", []string{
			table,
			"    return new Proxy(table, {",
			"        set: (function(target, key, value) { target[String(key)] = value; return true; }),",
			"    });",
			"}",
		}, nil},
		{"a trap whose name is in quotes", []string{
			"export const handler: ProxyHandler<Record<string, number>> = { 'set'" + setter[len("set"):] + " };",
		}, nil},
		{"a handler that may be left out", []string{
			"export const handler: ProxyHandler<Record<string, number>> | undefined = { " + setter + " };",
		}, nil},
		{"a handler of an interface that extends the language's", []string{
			"interface HandlerInterface extends ProxyHandler<Record<string, number>> { label: string }",
			"export const handler: HandlerInterface = { label: 'a', " + setter + " };",
		}, nil},
		{"a handler that is a class", []string{
			"export class Handler implements ProxyHandler<Record<string, number>> {",
			"    set(target: Record<string, number>, key: string | symbol, value: number): boolean {",
			"        target[String(key)] = value;",
			"        return true;",
			"    }",
			"}",
		}, nil},
		{"a trap that has a helper do it", []string{
			"function put(table: Record<string, number>, key: string, value: number): void { table[key] = value; }",
			table,
			"    return new Proxy(table, {",
			"        set(target, key, value) { put(target, String(key), value); return true; },",
			"    });",
			"}",
		}, nil},
		{"a trap that takes its target apart", []string{
			"function clear(items: EntryInterface[]): void { items.push({ status: '', position: 0 }); }",
			"export const handler: ProxyHandler<CartInterface> = {",
			"    set({ items }, key, value) { items.push(value); clear(items); return true; },",
			"    deleteProperty(target) { const { items } = target; items.pop(); clear(items); return true; },",
			"};",
		}, nil},

		{"a handler of the project's own, by the same name", []string{
			"interface ProxyHandler<Target> { set(target: Target, key: string, value: number): boolean }",
			"export const handler: ProxyHandler<Record<string, number>> = {",
			"    set(target, key, value) { target[key] = value; return true; },",
			"};",
		}, []string{"target[key]"}},
		{"a handler of the project's own that takes its target apart", []string{
			"interface ProxyHandler<Target> { set(target: Target): boolean }",
			"export const handler: ProxyHandler<CartInterface> = {",
			"    set({ items }) { items.pop(); return true; },",
			"};",
		}, []string{"items.pop"}},
		{"a class that implements a handler of the project's own", []string{
			"interface ProxyHandler<Target> { set(target: Target, key: string, value: number): boolean }",
			"export class Handler implements ProxyHandler<Record<string, number>> {",
			"    set(target: Record<string, number>, key: string, value: number): boolean {",
			"        target[key] = value;",
			"        return true;",
			"    }",
			"}",
		}, []string{"target[key]"}},
		{"an object nobody types", []string{
			"export const handler = {",
			"    set(target: Record<string, number>, key: string, value: number): boolean {",
			"        target[key] = value;",
			"        return true;",
			"    },",
			"};",
		}, []string{"target[key]"}},
		{"another of the language's interfaces", []string{
			"export const steps: Iterator<number, number, EntryInterface> = {",
			"    next(entry: EntryInterface) { entry.position = 0; return { value: 1, done: false }; },",
			"};",
		}, []string{"entry.position"}},
		{"a write beside a trap", []string{
			"export function watched(entry: EntryInterface): EntryInterface {",
			"    entry.position = 0;",
			"    return new Proxy(entry, { set(target, key, value) { return Reflect.set(target, key, value); } });",
			"}",
		}, []string{"entry.position"}},
		{"a trap that writes to what the function around it was handed", []string{
			"export function watched(entry: EntryInterface, hub: HubInterface): EntryInterface {",
			"    return new Proxy(entry, {",
			"        set(target, key, value) { hub.debounceTimer = 1; return Reflect.set(target, key, value); },",
			"    });",
			"}",
		}, []string{"hub.debounceTimer"}},
		{"a member of a handler that is no trap", []string{
			"interface HandlerInterface extends ProxyHandler<EntryInterface> { reset(entry: EntryInterface): number }",
			"export const handler: HandlerInterface = { reset(entry) { entry.position = 0; return 1; } };",
		}, []string{"entry.position"}},
		{"a member of a handler whose name is worked out", []string{
			"const key = Symbol('reset');",
			"interface HandlerInterface extends ProxyHandler<EntryInterface> { [key](entry: EntryInterface): number }",
			"export const handler: HandlerInterface = { [key](entry) { entry.position = 0; return 1; } };",
		}, []string{"entry.position"}},
	})
}
