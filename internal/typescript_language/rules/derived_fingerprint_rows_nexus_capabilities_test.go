package rules

import (
	"maps"
	"slices"
	"strings"
)

// fingerprintRowNodeGlobals are Node's globals, declared as `@types/node` declares them.
const fingerprintRowNodeGlobals = "declare const process: { cwd(): string; exit(code?: number): never;\n" +
	"  env: Record<string, string | undefined> };\ndeclare const console: { log(text: string): void };\n"

// The files the raw JSON and narrow catch rows share: nexus's modules, the bug check one of them declares, and a file
// each rule reports.
const (
	fingerprintRowJson              = "libraries/nexus/source/serialization/Json.ts"
	fingerprintRowParsesJson        = "export const order: unknown = JSON.parse('{}');\n"
	fingerprintRowNativeJson        = "libraries/nexus/source/serialization/NativeJson.ts"
	fingerprintRowExportsNativeJson = "export declare const NativeJson: { parse(text: string): unknown };\n"
	fingerprintRowBug               = "libraries/nexus/source/errors/Bug.ts"
	fingerprintRowChecksBugs        = "export function rethrowIfBug(error: unknown): void {\n    void error;\n}\n"
	fingerprintRowCatchesAll        = "export function read(load: () => string): string {\n" +
		"    try {\n        return load();\n    } catch {\n        return '';\n    }\n}\n"
)

// fingerprintRowCapability is a rule that judges only a program whose nexus module exports a capability, and a reach
// into the platform it reports there, naming the member that stands in for the reach only where the capability has it.
// That member is the last of members.
type fingerprintRowCapability struct {
	rule    string
	module  string
	name    string
	members []string
	reach   string
	// globals declares the global globalReach reads, which the configuration's library doesn't.
	globals     string
	globalReach string
}

// fingerprintRowCapabilities are the rules whose module exports a capability, each with rows for one kind of data
// after another (fingerprintRowCapability.rows).
var fingerprintRowCapabilities = []fingerprintRowCapability{
	{
		rule: "nexus/correctness-require-clock", module: "time/Clock", name: "Clock",
		members: []string{
			"elapsedInMilliseconds", "nowAsDate", "schedule", "scheduleRepeating", "nowInMilliseconds",
		},
		reach:       "Date.now()",
		globals:     "declare const performance: { now(): number };\n",
		globalReach: "performance.now()",
	},
	{
		rule: "nexus/correctness-require-environment-variable", module: "environment/EnvironmentVariables",
		name: "EnvironmentVariables", members: []string{"all", "set", "get"},
		reach: "process.env.HOME", globals: fingerprintRowNodeGlobals, globalReach: "process.env.HOME",
	},
	{
		rule: "nexus/correctness-require-process-end", module: "system/Process", name: "Process",
		members: []string{"end", "exitWithError"},
		reach:   "process.exit(1)", globals: fingerprintRowNodeGlobals, globalReach: "process.exit(1)",
	},
	{
		rule: "nexus/correctness-require-random", module: "security/Random", name: "Random",
		members: []string{"uuid", "fraction"},
		reach:   "Math.random()",
		globals: "declare const crypto: { randomUUID(): string };\n", globalReach: "crypto.randomUUID()",
	},
	{
		rule: "nexus/correctness-require-standard-streams", module: "log/Log", name: "Log",
		members: []string{"error", "warning", "debug", "information"},
		reach:   "console.log('started')", globals: fingerprintRowNodeGlobals, globalReach: "console.log('started')",
	},
	{
		rule: "nexus/correctness-require-working-directory", module: "system/Process", name: "Process",
		members: []string{"changeWorkingDirectory", "workingDirectory"},
		reach:   "process.cwd()", globals: fingerprintRowNodeGlobals, globalReach: "process.cwd()",
	},
}

// fingerprintRowReaching is a judged file that reaches the platform by expression.
func fingerprintRowReaching(expression string) string {
	return "export const reach = () => " + expression + ";\n"
}

// fingerprintRowPorts are the files that make a port nexus's: the function that defines a capability, under the name
// given, and the port defining its capability with it, whose adapters are what fills interfaceName.
func fingerprintRowPorts(definer string, interfaceName string, capability string) map[string]string {
	return map[string]string{
		"libraries/nexus/source/ports/Capability.ts": fingerprintRowDefiner(definer),
		"libraries/nexus/source/ports/Port.ts": "import { defineCapability } from './Capability';\n" +
			"export interface " + interfaceName + " { read(): unknown }\n" +
			"const ports = defineCapability<" + interfaceName + ">('" + capability + "');\n" +
			"export const Ports = { ports };\n",
	}
}

// fingerprintRowDefiner is Capability.ts exporting its one function as name.
func fingerprintRowDefiner(name string) string {
	return "export function " + name + "<Adapter>(capability: string): Adapter | undefined {\n" +
		"    void capability;\n    return undefined;\n}\n"
}

// fingerprintRowAdapter is a class filling interfaceName whose method answers expression.
func fingerprintRowAdapter(interfaceName string, expression string) string {
	return "import type { " + interfaceName + " } from './Port';\n" +
		"export class NativeAdapter implements " + interfaceName + " {\n" +
		"    read(): unknown {\n        return " + expression + ";\n    }\n}\n"
}

// rows are capability's rows: its module through a type another file declares, through a barrel, and coming to exist,
// then the two kinds of data the judged file's own types hold, the global it reads and whether it is an adapter.
func (capability fingerprintRowCapability) rows() []fingerprintRow {
	path := "libraries/nexus/source/" + capability.module
	module := path + ".ts"
	typeFile := path + "Interface.ts"
	exports := path + "Exports.ts"
	typed := func(members []string) string {
		return "export interface " + capability.name + "Interface { " + strings.Join(members, "(): void; ") +
			"(): void }\n"
	}
	whole := "export declare const " + capability.name + ": { " + strings.Join(capability.members, "(): void; ") +
		"(): void };\n"
	judged := "source/orders/Orders.ts"
	source := fingerprintRowReaching(capability.reach)
	adapting := map[string]string{module: whole, "types/globals.d.ts": capability.globals}
	maps.Copy(adapting, fingerprintRowPorts("defineCapability", "PortAdapterInterface", "Port"))
	return []fingerprintRow{
		{
			rule: capability.rule,
			data: "the interface " + capability.name + " is typed with, in another file",
			files: map[string]string{
				"types/globals.d.ts": capability.globals,
				module: "import type { " + capability.name + "Interface } from './" + capability.name +
					"Interface';\nexport declare const " + capability.name + ": " + capability.name + "Interface;\n",
				typeFile: typed(capability.members[:len(capability.members)-1]),
			},
			judged: judged,
			source: source,
			edit:   writing(typeFile, typed(capability.members)),
		},
		{
			rule: capability.rule,
			data: "a barrel between the module and " + capability.name,
			files: map[string]string{
				"types/globals.d.ts": capability.globals,
				module:               "export * from './" + capability.name + "Exports';\n",
				exports:              "export {};\n",
			},
			judged: judged,
			source: source,
			edit:   writing(exports, whole),
		},
		{
			rule:   capability.rule,
			data:   "the file the module's name maps to",
			files:  map[string]string{"types/globals.d.ts": capability.globals},
			judged: judged,
			source: source,
			edit:   writing(module, whole),
		},
		{
			rule:       capability.rule,
			data:       "the global the file reads",
			files:      map[string]string{module: whole},
			judged:     judged,
			source:     fingerprintRowReaching(capability.globalReach),
			edit:       writing("types/globals.d.ts", capability.globals),
			movesTypes: true,
		},
		{
			rule:   capability.rule,
			data:   "whether nexus defines the capability the file adapts",
			files:  adapting,
			judged: "libraries/nexus/source/ports/Native.ts",
			source: fingerprintRowAdapter("PortAdapterInterface", capability.reach),
			edit: writing("libraries/nexus/source/ports/Capability.ts",
				fingerprintRowDefiner("describeCapability")),
			movesTypes: true,
		},
	}
}

// fingerprintRowsOfCapabilities are every capability's rows.
func fingerprintRowsOfCapabilities() []fingerprintRow {
	var rows []fingerprintRow
	for _, capability := range fingerprintRowCapabilities {
		rows = append(rows, capability.rows()...)
	}
	return rows
}

// withCapability is files with the globals and a module of nexus's whose export has every one of members.
func withCapability(module string, capability string, members []string, files map[string]string) map[string]string {
	held := map[string]string{
		"types/globals.d.ts": fingerprintRowNodeGlobals,
		"libraries/nexus/source/" + module + ".ts": "export declare const " + capability + ": { " +
			strings.Join(members, "(): void; ") + "(): void };\n",
	}
	maps.Copy(held, files)
	return held
}

// nexusCapabilityFingerprintRows are the rows of nexus's derived rules that send a reach into the platform through one
// of nexus's modules, where the program's nexus has it.
var nexusCapabilityFingerprintRows = slices.Concat(fingerprintRowsOfCapabilities(), []fingerprintRow{
	{
		// The rule names `Clock.instant()` only where what it answers has the member that gives the milliseconds.
		rule: "nexus/correctness-require-clock",
		data: "the type Clock's reading answers, in another file",
		files: map[string]string{
			"libraries/nexus/source/time/Clock.ts": "import type { Instant } from './Instant';\n" +
				"export declare const Clock: { instant(): Instant };\n",
			fingerprintRowInstant: "export interface Instant { readonly nanoseconds: bigint }\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export const started = Date.now();\n",
		edit: writing(fingerprintRowInstant, "export interface Instant { readonly nanoseconds: bigint;\n"+
			"  toMillisecondsSinceUnixEpoch(): number }\n"),
	},
	{
		// The judged file's own Clock leaves the finding with no rewrite, so the file is cached.
		rule: "nexus/correctness-require-clock",
		data: "whether the StopWatch module exports it",
		files: map[string]string{
			"types/globals.d.ts": "declare const performance: { now(): number };\n",
			"libraries/nexus/source/time/Clock.ts": "export declare const Clock: " +
				"{ monotonicDuration(): { toMilliseconds(): number } };\n",
			"libraries/nexus/source/time/StopWatch.ts": "export {};\n",
		},
		judged: "source/orders/Orders.ts",
		source: "const Clock = 1;\nexport const begun = [performance.now(), Clock];\n",
		edit:   writing("libraries/nexus/source/time/StopWatch.ts", "export class StopWatch {}\n"),
	},
	{
		rule: "nexus/correctness-require-random",
		data: "the file Random is re-exported from",
		files: map[string]string{
			"libraries/nexus/source/security/Random.ts":       "export { Random } from './RandomSource';\n",
			"libraries/nexus/source/security/RandomSource.ts": "export declare const Random: { uuid(): void };\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export const drawn = Math.random();\n",
		edit: writing("libraries/nexus/source/security/RandomSource.ts",
			"export declare const Random: { fraction(): void; uuid(): void };\n"),
	},
	{
		rule: "nexus/correctness-require-random",
		data: "a type the module reaches through a file the tsconfig doesn't name",
		files: map[string]string{
			"libraries/nexus/source/security/Random.ts": "import type { RandomInterface } from " +
				"'../../../../outside/Middle';\nexport declare const Random: RandomInterface;\n",
			"outside/Middle.ts": "export type { RandomInterface } from " +
				"'../libraries/nexus/source/security/RandomInterface';\n",
			"libraries/nexus/source/security/RandomInterface.ts": "export interface RandomInterface { uuid(): void }\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export const drawn = Math.random();\n",
		edit: writing("libraries/nexus/source/security/RandomInterface.ts",
			"export interface RandomInterface { fraction(): void; uuid(): void }\n"),
	},
	{
		rule: "nexus/correctness-require-environment-variable",
		data: "whether any file imports next",
		files: withCapability("environment/EnvironmentVariables", "EnvironmentVariables",
			[]string{"get", "all", "set"}, map[string]string{"source/Link.ts": "import 'next/link';\nexport {};\n"}),
		judged: "source/orders/Orders.ts",
		source: "export const address = process.env.NEXT_PUBLIC_ADDRESS;\n",
		edit:   writing("source/Link.ts", "export {};\n"),
	},
	{
		rule: "nexus/correctness-require-environment-variable",
		data: "a file between next.config and the judged one",
		files: withCapability("environment/EnvironmentVariables", "EnvironmentVariables",
			[]string{"get", "all", "set"}, map[string]string{
				"next.config.ts":   "import './source/Loaded';\nexport default {};\n",
				"source/Loaded.ts": "import './Settings';\nexport {};\n",
			}),
		judged: "source/Settings.ts",
		source: "export const home = process.env.HOME;\n",
		edit:   writing("source/Loaded.ts", "export {};\n"),
	},
	{
		rule: "nexus/correctness-require-working-directory",
		data: "a file between next.config and the judged one",
		files: withCapability("system/Process", "Process",
			[]string{"workingDirectory", "changeWorkingDirectory"}, map[string]string{
				"next.config.ts":   "import './source/Loaded';\nexport default {};\n",
				"source/Loaded.ts": "import './Settings';\nexport {};\n",
			}),
		judged: "source/Settings.ts",
		source: "export const directory = process.cwd();\n",
		edit:   writing("source/Loaded.ts", "export {};\n"),
	},
	{
		// Every use of JSON.parse is reported in a program with the module, and the message names the calls it has.
		rule: "nexus/correctness-no-raw-json",
		data: "the interface Json is typed with, in another file",
		files: map[string]string{
			fingerprintRowJson: "import type { JsonInterface } from './JsonInterface';\n" +
				"export declare const Json: JsonInterface;\n",
			"libraries/nexus/source/serialization/JsonInterface.ts": "export interface JsonInterface {}\n",
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowParsesJson,
		edit: writing("libraries/nexus/source/serialization/JsonInterface.ts",
			"export interface JsonInterface { serialize(): void; deserialize(): void; deserializeOrThrow(): void }\n"),
	},
	{
		rule: "nexus/correctness-no-raw-json",
		data: "a barrel between Json.ts and Json",
		files: map[string]string{
			fingerprintRowJson: "export * from './JsonExports';\n",
			"libraries/nexus/source/serialization/JsonExports.ts": "export {};\n",
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowParsesJson,
		edit: writing("libraries/nexus/source/serialization/JsonExports.ts",
			"export declare const Json: { serialize(): void; deserialize(): void; deserializeOrThrow(): void };\n"),
	},
	{
		rule:   "nexus/correctness-no-raw-json",
		data:   "the file Json's name maps to",
		judged: "source/orders/Orders.ts",
		source: fingerprintRowParsesJson,
		edit:   writing(fingerprintRowJson, "export declare const Json: object;\n"),
	},
	{
		// A file with no alias import is told about raw JSON's home only where there is one.
		rule:   "nexus/correctness-no-raw-json",
		data:   "raw JSON's home, once it's there",
		files:  map[string]string{fingerprintRowJson: "export declare const Json: object;\n"},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowParsesJson,
		edit:   writing(fingerprintRowNativeJson, fingerprintRowExportsNativeJson),
	},
	{
		rule: "nexus/correctness-no-raw-json",
		data: "raw JSON's home, once it's gone",
		files: map[string]string{
			fingerprintRowJson:       "export declare const Json: object;\n",
			fingerprintRowNativeJson: fingerprintRowExportsNativeJson,
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowParsesJson,
		edit:   removing(fingerprintRowNativeJson),
	},
	{
		// The home is right in a file Json loads, and an import of types alone loads nothing.
		rule: "nexus/correctness-no-raw-json",
		data: "whether Json loads the judged file",
		files: map[string]string{
			fingerprintRowJson: "import type { order } from './Canonical';\nexport declare const Json: object;\n" +
				"export type Order = typeof order;\n",
			fingerprintRowNativeJson: fingerprintRowExportsNativeJson,
		},
		judged: "libraries/nexus/source/serialization/Canonical.ts",
		source: fingerprintRowParsesJson,
		edit: writing(fingerprintRowJson, "import { order } from './Canonical';\nexport declare const Json: object;\n"+
			"export type Order = typeof order;\n"),
	},
	{
		rule: "nexus/correctness-no-raw-json",
		data: "whether a file Json loads loads the judged one",
		files: map[string]string{
			fingerprintRowJson: "import './Between';\nexport declare const Json: object;\n",
			"libraries/nexus/source/serialization/Between.ts": "export const between = 1;\n",
			fingerprintRowNativeJson:                          fingerprintRowExportsNativeJson,
		},
		judged: "libraries/nexus/source/serialization/Canonical.ts",
		source: fingerprintRowParsesJson,
		edit: writing("libraries/nexus/source/serialization/Between.ts",
			"import './Canonical';\nexport const between = 1;\n"),
	},
	{
		// The judged file imports the home by a path beside an alias, which is right only while Json loads it.
		rule: "nexus/correctness-no-raw-json",
		data: "whether a file Json loads starts to load the judged one, which imports the home",
		files: map[string]string{
			fingerprintRowJson: "import './Between';\nexport declare const Json: object;\n",
			"libraries/nexus/source/serialization/Between.ts": "export const between = 1;\n",
			fingerprintRowNativeJson:                          fingerprintRowExportsNativeJson,
			"libraries/nexus/source/time/Clock.ts":            "export const Clock = 1;\n",
		},
		judged: "libraries/nexus/source/serialization/Canonical.ts",
		source: "import '@nexus/source/time/Clock';\nimport './NativeJson';\n",
		edit: writing("libraries/nexus/source/serialization/Between.ts",
			"import './Canonical';\nexport const between = 1;\n"),
	},
	{
		// The judged file imports the home by a path beside an alias, which is right only while Json loads it.
		rule: "nexus/correctness-no-raw-json",
		data: "whether a file Json loads stops loading the judged one, which imports the home",
		files: map[string]string{
			fingerprintRowJson: "import './Between';\nexport declare const Json: object;\n",
			"libraries/nexus/source/serialization/Between.ts": "import './Canonical';\nexport const between = 1;\n",
			fingerprintRowNativeJson:                          fingerprintRowExportsNativeJson,
			"libraries/nexus/source/time/Clock.ts":            "export const Clock = 1;\n",
		},
		judged: "libraries/nexus/source/serialization/Canonical.ts",
		source: "import '@nexus/source/time/Clock';\nimport './NativeJson';\n",
		edit:   writing("libraries/nexus/source/serialization/Between.ts", "export const between = 1;\n"),
	},
	{
		// An import of the home resolves only once it's there, and then the file could have imported Json.
		rule:   "nexus/correctness-no-raw-json",
		data:   "raw JSON's home, imported by the judged file",
		files:  map[string]string{fingerprintRowJson: "export declare const Json: object;\n"},
		judged: "source/orders/Orders.ts",
		source: "import { NativeJson } from '@nexus/source/serialization/NativeJson';\n" +
			"export const native = NativeJson;\n",
		edit:       writing(fingerprintRowNativeJson, fingerprintRowExportsNativeJson),
		movesTypes: true,
	},
	{
		rule: "nexus/correctness-no-raw-json",
		data: "a declaration that makes the global JSON the program's own",
		files: map[string]string{
			fingerprintRowJson:  "export declare const Json: object;\n",
			"source/Globals.ts": "export {};\ndeclare global { interface JSON { readonly shadow: string } }\n",
		},
		judged:     "source/orders/Orders.ts",
		source:     fingerprintRowParsesJson,
		edit:       writing("source/Globals.ts", "export {};\n"),
		movesTypes: true,
	},
	{
		rule:   "nexus/correctness-require-narrow-catch",
		data:   "the file the bug check's name maps to",
		judged: "source/orders/Orders.ts",
		source: fingerprintRowCatchesAll,
		edit:   writing(fingerprintRowBug, fingerprintRowChecksBugs),
	},
	{
		rule: "nexus/correctness-require-narrow-catch",
		data: "a global interface the catch narrows by",
		files: map[string]string{
			fingerprintRowBug:   fingerprintRowChecksBugs,
			"source/Globals.ts": "export {};\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export function read(load: () => string): string {\n    try {\n        return load();\n" +
			"    } catch(error) {\n        if('code' in error) return '';\n        throw error;\n    }\n}\n",
		edit: writing("source/Globals.ts",
			"export {};\ndeclare global { interface Error { code: string } }\n"),
		movesTypes: true,
	},
	{
		rule: "nexus/correctness-require-narrow-catch",
		data: "what an imported test function answers",
		files: map[string]string{
			fingerprintRowBug:  fingerprintRowChecksBugs,
			"source/Errors.ts": "export declare function isMissing(error: unknown): boolean;\n",
		},
		judged: "source/orders/Orders.ts",
		source: "import { isMissing } from '../Errors';\nexport function read(load: () => string): string {\n" +
			"    try {\n        return load();\n    } catch(error) {\n        if(isMissing(error)) return '';\n" +
			"        throw error;\n    }\n}\n",
		edit:       writing("source/Errors.ts", "export declare function isMissing(error: unknown): string;\n"),
		movesTypes: true,
	},
	{
		rule: "nexus/correctness-require-narrow-catch",
		// The bug check counts only where one of the rule's two modules declares it, so BugReport.ts holds it under a
		// name the rule doesn't read, and the barrel gives it the one it does.
		data: "a barrel between Bug.ts and the bug check",
		files: map[string]string{
			fingerprintRowBug: "export * from './BugExports';\n",
			"libraries/nexus/source/errors/BugExports.ts": "export {};\n",
			"libraries/nexus/source/errors/BugReport.ts": "declare function rethrowIfBug(error: unknown): void;\n" +
				"export { rethrowIfBug as rethrowBug };\n",
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowCatchesAll,
		edit: writing("libraries/nexus/source/errors/BugExports.ts",
			"export { rethrowBug as rethrowIfBug } from './BugReport';\n"),
	},
	{
		// A test of an adapter is left alone, as the adapter is.
		rule: "nexus/correctness-require-clock",
		data: "whether the file the judged test imports is an adapter",
		files: func() map[string]string {
			files := fingerprintRowPorts("defineCapability", "PortAdapterInterface", "Port")
			files["libraries/nexus/source/time/Clock.ts"] = "export declare const Clock: { " +
				"nowInMilliseconds(): void; elapsedInMilliseconds(): void; nowAsDate(): void; schedule(): void; scheduleRepeating(): void };\n"
			files["libraries/nexus/source/ports/Native.ts"] = fingerprintRowAdapter("PortAdapterInterface", "1")
			return files
		}(),
		judged: "libraries/nexus/source/ports/Native.Test.ts",
		source: "import { NativeAdapter } from './Native';\nexport const near = [NativeAdapter, Date.now()];\n",
		edit: writing("libraries/nexus/source/ports/Native.ts",
			"export class NativeAdapter {\n    read(): unknown {\n        return 1;\n    }\n}\n"),
		movesTypes: true,
	},
})
