package rules

import "maps"

// The files the Instant rules' rows share: nexus's Instant module, the files it can export Instant through, and what
// the module exports when it declares both names itself.
const (
	fingerprintRowInstant        = "libraries/nexus/source/time/Instant.ts"
	fingerprintRowInstantExports = "libraries/nexus/source/time/InstantExports.ts"
	fingerprintRowInstantMembers = "libraries/nexus/source/time/InstantInterface.ts"
	fingerprintRowExportsInstant = "export { Instant } from './InstantValue';\n"
	fingerprintRowExportsBoth    = "export { Instant, type InstantType } from './InstantValue';\n"
	fingerprintRowDeclaresBoth   = "export interface InstantType { readonly instant: true }\n" +
		"export declare const Instant: { fromDate(date: Date): InstantType };\n"
)

// fingerprintRowShadowing is a module of the project's adding a member to the global interface name, which makes it the
// program's own and no longer the default library's alone.
func fingerprintRowShadowing(name string) string {
	return "export {};\ndeclare global { interface " + name + " { readonly shadow: string } }\n"
}

// instantFingerprintRow is the row of a rule that judges only a program whose Instant module exports what after
// exports and before doesn't, through a barrel.
func instantFingerprintRow(ruleName string, data string, source string, before string, after string) fingerprintRow {
	return fingerprintRow{
		rule: ruleName,
		data: data,
		files: map[string]string{
			fingerprintRowInstant:                         "export * from './InstantExports';\n",
			fingerprintRowInstantExports:                  before,
			"libraries/nexus/source/time/InstantValue.ts": fingerprintRowDeclaresBoth,
		},
		judged: "source/orders/Orders.ts",
		source: source,
		edit:   writing(fingerprintRowInstantExports, after),
	}
}

// instantModuleFingerprintRow is the row of a rule that judges only a program with the Instant module, which the edit
// writes.
func instantModuleFingerprintRow(ruleName string, source string) fingerprintRow {
	return fingerprintRow{
		rule:   ruleName,
		data:   "the file Instant's name maps to",
		judged: "source/orders/Orders.ts",
		source: source,
		edit:   writing(fingerprintRowInstant, fingerprintRowDeclaresBoth),
	}
}

// instantTypesFingerprintRow is the row of a rule judging by types the judged file's own type fingerprint holds, in a
// program with the Instant module.
func instantTypesFingerprintRow(
	ruleName string,
	data string,
	files map[string]string,
	source string,
	edited string,
	after string,
) fingerprintRow {
	held := map[string]string{fingerprintRowInstant: fingerprintRowDeclaresBoth}
	maps.Copy(held, files)
	return fingerprintRow{
		rule:       ruleName,
		data:       data,
		files:      held,
		judged:     "source/orders/Orders.ts",
		source:     source,
		edit:       writing(edited, after),
		movesTypes: true,
	}
}

// instantMembersFingerprintRow is the row of a rule that asks which members Instant has, with a finding either way:
// Instant is typed with an interface in another file, and the edit gives that interface member.
func instantMembersFingerprintRow(ruleName string, data string, source string, member string) fingerprintRow {
	return fingerprintRow{
		rule: ruleName,
		data: data,
		files: map[string]string{
			fingerprintRowInstant: "import type { InstantInterface } from './InstantInterface';\n" +
				"export interface InstantType { readonly instant: true }\n" +
				"export declare const Instant: InstantInterface;\n",
			fingerprintRowInstantMembers: "export interface InstantInterface { compare(): number }\n",
		},
		judged: "source/orders/Orders.ts",
		source: source,
		edit: writing(fingerprintRowInstantMembers,
			"export interface InstantInterface { compare(): number; "+member+" }\n"),
	}
}

// The files the Instant rules report.
const (
	fingerprintRowMakesDate    = "export const created = new Date();\n"
	fingerprintRowOrdersDates  = "export const later = (left: Date, right: Date): boolean => left > right;\n"
	fingerprintRowNumbersDate  = "export const read = (date: Date): number => date.getTime();\n"
	fingerprintRowBuildsDate   = "export const at = (milliseconds: number): Date => new Date(milliseconds);\n"
	fingerprintRowNearNumber   = "export declare const at: number;\n"
	fingerprintRowNearDate     = "export declare const at: Date;\n"
	fingerprintRowValueBarrel  = "a barrel between Instant.ts and Instant"
	fingerprintRowTypeBarrel   = "a barrel between Instant.ts and InstantType"
	fingerprintRowExportsType  = "export type { InstantType } from './InstantValue';\n"
	fingerprintRowDateShadowed = "a declaration that makes the global Date the program's own"
)

// nexusInstantFingerprintRows are the rows of nexus's derived rules that send a Date to Instant, where the program's
// nexus has it.
var nexusInstantFingerprintRows = []fingerprintRow{
	instantFingerprintRow("nexus/correctness-no-date", fingerprintRowTypeBarrel, fingerprintRowMakesDate,
		fingerprintRowExportsInstant, fingerprintRowExportsBoth),
	instantFingerprintRow("nexus/correctness-no-instant-operator", fingerprintRowTypeBarrel,
		fingerprintRowOrdersDates, fingerprintRowExportsInstant, fingerprintRowExportsBoth),
	instantFingerprintRow("nexus/correctness-no-unitless-instant-number", fingerprintRowTypeBarrel,
		fingerprintRowNumbersDate, fingerprintRowExportsInstant, fingerprintRowExportsBoth),
	instantFingerprintRow("nexus/correctness-no-date", fingerprintRowValueBarrel, fingerprintRowMakesDate,
		fingerprintRowExportsType, fingerprintRowExportsBoth),
	instantFingerprintRow("nexus/correctness-no-instant-operator", fingerprintRowValueBarrel,
		fingerprintRowOrdersDates, fingerprintRowExportsType, fingerprintRowExportsBoth),
	instantFingerprintRow("nexus/correctness-no-unitless-instant-number", fingerprintRowValueBarrel,
		fingerprintRowNumbersDate, fingerprintRowExportsType, fingerprintRowExportsBoth),
	instantFingerprintRow("nexus/correctness-require-instant", fingerprintRowValueBarrel, fingerprintRowBuildsDate,
		"export {};\n", fingerprintRowExportsBoth),
	instantModuleFingerprintRow("nexus/correctness-no-date", fingerprintRowMakesDate),
	instantModuleFingerprintRow("nexus/correctness-no-instant-operator", fingerprintRowOrdersDates),
	instantModuleFingerprintRow("nexus/correctness-no-unitless-instant-number", fingerprintRowNumbersDate),
	instantModuleFingerprintRow("nexus/correctness-require-instant", fingerprintRowBuildsDate),
	// The finding is there on both sides of the edit, with no fix until Instant can read the text.
	instantMembersFingerprintRow("nexus/correctness-require-instant",
		"whether Instant reads the text a Date is made from, which decides the fix",
		"export const at = new Date('2026-01-16T09:00:00Z');\n",
		"fromRfc3339DateTime(text: string): InstantInterface"),
	// The finding is there on both sides of the edit under one message, each with a fix, and only what the fix writes
	// differs.
	{
		rule: "nexus/correctness-require-instant",
		data: "whether an instant gives its own milliseconds, which decides the call the fix writes",
		files: map[string]string{
			fingerprintRowInstant: "import type { HeldInterface } from './InstantInterface';\n" +
				"export declare const Instant: { fromRfc3339DateTime(text: string): HeldInterface;\n" +
				"  toMillisecondsSinceUnixEpoch(instant: HeldInterface): number };\n",
			fingerprintRowInstantMembers: "export interface HeldInterface { readonly held: true }\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export const at = Date.parse('2026-01-16T09:00:00Z');\n",
		edit: writing(fingerprintRowInstantMembers, "export interface HeldInterface { readonly held: true;\n"+
			"  toMillisecondsSinceUnixEpoch(): number }\n"),
	},
	// The finding is there on both sides of the edit, and its message names the call Instant has.
	instantMembersFingerprintRow("nexus/correctness-no-instant-operator",
		"whether Instant has equals, which the message names",
		"export const same = (left: Date, right: Date): boolean => left === right;\n",
		"equals(): boolean"),
	// The import resolves to the file on both sides of the edit, and only what the file exports differs.
	{
		rule: "nexus/correctness-no-date",
		data: "whether the platform's Date's home makes a library's Date, which the message names",
		files: map[string]string{
			fingerprintRowInstant:                       fingerprintRowDeclaresBoth,
			"libraries/nexus/source/time/NativeDate.ts": "export {};\n",
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowMakesDate,
		edit: writing("libraries/nexus/source/time/NativeDate.ts",
			"export declare function libraryDateFromInstant(instant: bigint): object;\n"),
	},
	instantTypesFingerprintRow("nexus/correctness-no-date", fingerprintRowDateShadowed,
		map[string]string{"source/Globals.ts": fingerprintRowShadowing("Date")},
		"export function stamp(at: Date): void {\n    void at;\n}\n", "source/Globals.ts", "export {};\n"),
	instantTypesFingerprintRow("nexus/correctness-require-instant", fingerprintRowDateShadowed,
		map[string]string{"source/Globals.ts": fingerprintRowShadowing("Date")},
		fingerprintRowBuildsDate, "source/Globals.ts", "export {};\n"),
	instantTypesFingerprintRow("nexus/correctness-no-unitless-instant-number",
		"a declaration that makes the global Number the program's own",
		map[string]string{"source/Globals.ts": fingerprintRowShadowing("Number")},
		"export const read = (date: Date): number => Number(date);\n", "source/Globals.ts", "export {};\n"),
	instantTypesFingerprintRow("nexus/correctness-no-date", "an imported value's type",
		map[string]string{"source/Near.ts": fingerprintRowNearNumber},
		"import { at } from '../Near';\nexport const held = [at];\n", "source/Near.ts", fingerprintRowNearDate),
	instantTypesFingerprintRow("nexus/correctness-no-instant-operator", "an imported value's type",
		map[string]string{"source/Near.ts": fingerprintRowNearNumber},
		"import { at } from '../Near';\nexport const later = () => at < at;\n", "source/Near.ts",
		fingerprintRowNearDate),
	instantTypesFingerprintRow("nexus/correctness-no-unitless-instant-number", "an imported value's type",
		map[string]string{"source/Near.ts": fingerprintRowNearNumber},
		"import { at } from '../Near';\nexport const read = () => at.valueOf();\n", "source/Near.ts",
		fingerprintRowNearDate),
	instantTypesFingerprintRow("nexus/correctness-no-date", "a library's parameter",
		map[string]string{
			fingerprintRowInstant: "export interface InstantType { readonly instant: true }\n" +
				"export declare const Instant: { toDate(at: unknown): Date };\n",
			"node_modules/kit/package.json": `{ "name": "kit", "version": "1.0.0", "types": "index.d.ts" }`,
			"node_modules/kit/index.d.ts":   "export declare function save(at: Date): void;\n",
		},
		"import { save } from 'kit';\nimport { Instant } from '@nexus/source/time/Instant';\n"+
			"export const saved = () => save(Instant.toDate(1));\n",
		"node_modules/kit/index.d.ts", "export declare function save<Value>(at: Value): void;\n"),
	{
		rule: "nexus/correctness-no-date",
		data: "whether nexus defines the clock the file adapts",
		files: func() map[string]string {
			files := fingerprintRowPorts("defineCapability", "ClockAdapterInterface", "Clock")
			files[fingerprintRowInstant] = fingerprintRowDeclaresBoth
			return files
		}(),
		judged:     "libraries/nexus/source/ports/Native.ts",
		source:     fingerprintRowAdapter("ClockAdapterInterface", "Date.now()"),
		edit:       writing("libraries/nexus/source/ports/Capability.ts", fingerprintRowDefiner("describeCapability")),
		movesTypes: true,
	},
	{
		rule: "nexus/correctness-no-date",
		data: "an imported value's type, reached through a file outside the project",
		files: map[string]string{
			fingerprintRowInstant: fingerprintRowDeclaresBoth,
			"outside/Middle.ts":   "export * from '../source/Near';\n",
			"source/Near.ts":      "export declare const at: string;\n",
		},
		judged:     "source/Held.ts",
		source:     "import { at } from '../outside/Middle';\nexport const held = [at];\n",
		edit:       writing("source/Near.ts", "export declare const at: Date;\n"),
		movesTypes: true,
	},
	{
		rule: "nexus/correctness-no-date",
		data: "a global declared with two spaces between the words",
		files: map[string]string{
			fingerprintRowInstant: fingerprintRowDeclaresBoth,
			"source/Globals.ts":   "export {};\ndeclare  global { var holder: { at: string } }\n",
		},
		judged:     "source/Far.ts",
		source:     "export const read = () => holder.at;\n",
		edit:       writing("source/Globals.ts", "export {};\ndeclare  global { var holder: { at: Date } }\n"),
		movesTypes: true,
	},
	{
		// No text changes but the manifest's, and Both.ts holds both of kit's files in the program throughout.
		rule: "nexus/correctness-no-date",
		data: "where an installed declaration's own import resolves",
		files: map[string]string{
			fingerprintRowInstant:            fingerprintRowDeclaresBoth,
			"node_modules/kit/package.json":  `{ "name": "kit", "version": "1.0.0", "types": "text.d.ts" }`,
			"node_modules/kit/text.d.ts":     "export declare const at: string;\n",
			"node_modules/kit/date.d.ts":     "export declare const at: Date;\n",
			"node_modules/host/package.json": `{ "name": "host", "version": "1.0.0", "types": "index.d.ts" }`,
			"node_modules/host/index.d.ts":   "export { at } from 'kit';\n",
			"source/Both.ts": "import type { at as text } from '../node_modules/kit/text';\n" +
				"import type { at as date } from '../node_modules/kit/date';\n" +
				"export type Both = [typeof text, typeof date];\n",
		},
		judged: "source/Held.ts",
		source: "import { at } from 'host';\nexport const held = [at];\n",
		edit: writing("node_modules/kit/package.json",
			`{ "name": "kit", "version": "1.0.0", "types": "date.d.ts" }`),
		movesTypes: true,
	},
}
