package rules

import (
	"maps"
	"strings"
)

// The files the capability rules' rows share: Node's globals, declared as `@types/node` does, and nexus's Instant
// module, which exports what the rules read through a barrel.
const (
	fingerprintRowNodeGlobals = "declare const process: { cwd(): string; exit(code?: number): never;\n" +
		"  env: Record<string, string | undefined> };\ndeclare const console: { log(text: string): void };\n"

	fingerprintRowInstant        = "libraries/nexus/source/time/Instant.ts"
	fingerprintRowInstantExports = "libraries/nexus/source/time/InstantExports.ts"
	fingerprintRowExportsInstant = "export { Instant } from './InstantValue';\n"
	fingerprintRowExportsBoth    = "export { Instant, type InstantType } from './InstantValue';\n"
)

// capabilityFingerprintRow is the row of a rule that sends a reach to a capability a nexus module exports, and names
// the member that stands in for it only where the capability has it: the capability's type is declared in a file the
// module imports, and the edit gives that type its last member, the one the source's reach is sent to.
func capabilityFingerprintRow(
	ruleName string,
	module string,
	capability string,
	source string,
	members ...string,
) fingerprintRow {
	path := "libraries/nexus/source/" + module
	typeFile := path + "Interface.ts"
	declaring := func(declared []string) string {
		return "export interface " + capability + "Interface { " + strings.Join(declared, "(): void; ") + "(): void }\n"
	}
	return fingerprintRow{
		rule: ruleName,
		data: "the interface " + capability + " is typed with, in another file",
		files: map[string]string{
			"types/globals.d.ts": fingerprintRowNodeGlobals,
			path + ".ts": "import type { " + capability + "Interface } from './" + capability + "Interface';\n" +
				"export declare const " + capability + ": " + capability + "Interface;\n",
			typeFile: declaring(members[:len(members)-1]),
		},
		judged: "source/orders/Orders.ts",
		source: source,
		edit:   writing(typeFile, declaring(members)),
	}
}

// instantFingerprintRow is the row of a rule that judges only a program whose Instant module exports what after
// exports and before doesn't, through a barrel.
func instantFingerprintRow(ruleName string, source string, before string, after string) fingerprintRow {
	return fingerprintRow{
		rule: ruleName,
		data: "a barrel between Instant.ts and what it exports",
		files: map[string]string{
			fingerprintRowInstant:        "export * from './InstantExports';\n",
			fingerprintRowInstantExports: before,
			"libraries/nexus/source/time/InstantValue.ts": "export interface InstantType { readonly instant: true }\n" +
				"export declare const Instant: { fromDate(date: Date): InstantType };\n",
		},
		judged: "source/orders/Orders.ts",
		source: source,
		edit:   writing(fingerprintRowInstantExports, after),
	}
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
var nexusCapabilityFingerprintRows = []fingerprintRow{
	capabilityFingerprintRow("nexus/correctness-require-clock", "time/Clock", "Clock",
		"export const started = Date.now();\n", "elapsedInMilliseconds", "nowAsDate", "schedule",
		"scheduleRepeating", "nowInMilliseconds"),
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
	capabilityFingerprintRow("nexus/correctness-require-environment-variable", "environment/EnvironmentVariables",
		"EnvironmentVariables", "export const home = process.env.HOME;\n", "all", "set", "get"),
	capabilityFingerprintRow("nexus/correctness-require-process-end", "system/Process", "Process",
		"export const stop = (): never => process.exit(1);\n", "end", "exitWithError"),
	capabilityFingerprintRow("nexus/correctness-require-random", "security/Random", "Random",
		"export const drawn = Math.random();\n", "uuid", "fraction"),
	capabilityFingerprintRow("nexus/correctness-require-standard-streams", "log/Log", "Log",
		"console.log('started');\nexport {};\n", "error", "warning", "debug", "information"),
	capabilityFingerprintRow("nexus/correctness-require-working-directory", "system/Process", "Process",
		"export const directory = process.cwd();\n", "changeWorkingDirectory", "workingDirectory"),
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
	instantFingerprintRow("nexus/correctness-no-date", "export const created = new Date();\n",
		fingerprintRowExportsInstant, fingerprintRowExportsBoth),
	instantFingerprintRow("nexus/correctness-no-instant-operator",
		"export const later = (left: Date, right: Date): boolean => left > right;\n",
		fingerprintRowExportsInstant, fingerprintRowExportsBoth),
	instantFingerprintRow("nexus/correctness-no-unitless-instant-number",
		"export const read = (date: Date): number => date.getTime();\n",
		fingerprintRowExportsInstant, fingerprintRowExportsBoth),
	instantFingerprintRow("nexus/correctness-require-instant",
		"export const at = (milliseconds: number): Date => new Date(milliseconds);\n",
		"export {};\n", fingerprintRowExportsBoth),
	{
		// Every use of JSON.parse is reported in a program with the module, and the message names the calls it has.
		rule: "nexus/correctness-no-raw-json",
		data: "the interface Json is typed with, in another file",
		files: map[string]string{
			"libraries/nexus/source/serialization/Json.ts": "import type { JsonInterface } from './JsonInterface';\n" +
				"export declare const Json: JsonInterface;\n",
			"libraries/nexus/source/serialization/JsonInterface.ts": "export interface JsonInterface {}\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export const order: unknown = JSON.parse('{}');\n",
		edit: writing("libraries/nexus/source/serialization/JsonInterface.ts",
			"export interface JsonInterface { serialize(): void; deserialize(): void; deserializeOrThrow(): void }\n"),
	},
	{
		rule: "nexus/correctness-require-narrow-catch",
		// The bug check counts only where one of the rule's two modules declares it, so BugReport.ts holds it under a
		// name the rule doesn't read, and the barrel gives it the one it does.
		data: "a barrel between Bug.ts and the bug check",
		files: map[string]string{
			"libraries/nexus/source/errors/Bug.ts":        "export * from './BugExports';\n",
			"libraries/nexus/source/errors/BugExports.ts": "export {};\n",
			"libraries/nexus/source/errors/BugReport.ts": "declare function rethrowIfBug(error: unknown): void;\n" +
				"export { rethrowIfBug as rethrowBug };\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export function read(load: () => string): string {\n" +
			"    try {\n        return load();\n    } catch {\n        return '';\n    }\n}\n",
		edit: writing("libraries/nexus/source/errors/BugExports.ts",
			"export { rethrowBug as rethrowIfBug } from './BugReport';\n"),
	},
}
