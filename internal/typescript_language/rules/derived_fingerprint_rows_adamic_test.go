package rules

import "maps"

// fingerprintRowReflects reflects on a value typed with the two properties a Holder has once its supertype declares
// `label`.
const fingerprintRowReflects = "export function names(value: { readonly facts: { a: number }; " +
	"readonly label: string }): string[] {\n    return Object.keys(value);\n}\n"

// The marker files a holder's import can reach: a second ExactType whose parameter has a constraint, which is no
// marker, and a file importing both, the first the program reads, so an edit that moves which one another file reaches
// leaves the program's order of files alone.
const (
	fingerprintRowOtherMarkers = "export type ExactType<T extends object> = T;\n"
	fingerprintRowBothMarkers  = "import './Markers';\nimport './OtherMarkers';\n"
)

// fingerprintRowHolderOfClass is a holder extending a class of its own file with members.
func fingerprintRowHolderOfClass(members string) string {
	return "import type { ExactType } from './Markers';\nclass BaseRecord { " + members + " }\n" +
		"export interface Holder extends BaseRecord { readonly facts: ExactType<{ a: number }> }\n"
}

// fingerprintRowHolderMarkedFrom is a holder with both properties whose ExactType comes from specifier.
func fingerprintRowHolderMarkedFrom(specifier string) string {
	return "import type { ExactType } from '" + specifier + "';\n" +
		"export interface Holder { readonly facts: ExactType<{ a: number }>; readonly label: string }\n"
}

// holderFingerprintRow is a row of adamic/single-spread, which judges by the names of every property a holder of an
// exact one has, its supertype's among them: base is the files beside Markers.ts and Holder.ts, or in their place, and
// edited the file whose edit makes Holder an exact holder with `label`.
func holderFingerprintRow(data string, base map[string]string, edited string, after string) fingerprintRow {
	files := map[string]string{
		"source/Markers.ts": "export type ExactType<T> = T;\n",
		"source/Holder.ts": "import type { ExactType } from './Markers';\nimport type { BaseType } from './Base';\n" +
			"export interface Holder extends BaseType { readonly facts: ExactType<{ a: number }> }\n",
	}
	maps.Copy(files, base)
	return fingerprintRow{
		rule:   "adamic/single-spread",
		data:   data,
		files:  files,
		judged: "source/orders/Orders.ts",
		source: fingerprintRowReflects,
		edit:   writing(edited, after),
	}
}

// adamicFingerprintRows are the rows of Adamic's derived rules.
var adamicFingerprintRows = []fingerprintRow{
	{
		rule:   "adamic/no-unchecked-cast",
		data:   "a second module that writes a brand's key",
		files:  map[string]string{"source/Other.ts": "export type OtherType = { readonly name: string };\n"},
		judged: "source/EmailAddress.ts",
		source: "export type EmailAddressType = string & { readonly __emailAddress: undefined };\n" +
			"export const emailAddressFrom = (text: string) => text as unknown as EmailAddressType;\n",
		edit: writing("source/Other.ts", "export type OtherType = { readonly __emailAddress: undefined };\n"),
	},
	{
		rule: "adamic/no-unchecked-cast",
		data: "the keys a mapped brand admits, in a file its module imports",
		files: map[string]string{
			"source/Keys.ts": "export type KeyType = 'Slug';\n",
			"source/Validated.ts": "import type { KeyType } from './Keys';\n" +
				"export type ValidatedType<Base, Key extends KeyType> = Base & { readonly [K in Key]: undefined };\n",
		},
		judged: "source/EmailAddress.ts",
		source: "export type EmailAddressType = string & { readonly EmailAddress: undefined };\n" +
			"export const emailAddressFrom = (text: string) => text as unknown as EmailAddressType;\n",
		edit: writing("source/Keys.ts", "export type KeyType = 'Slug' | 'EmailAddress';\n"),
	},
	holderFingerprintRow("a holder's supertype, in another file",
		map[string]string{"source/Base.ts": "export interface BaseType { readonly id: string }\n"},
		"source/Base.ts", "export interface BaseType { readonly id: string; readonly label: string }\n"),
	holderFingerprintRow("a class in the holder's own file that it extends",
		map[string]string{"source/Holder.ts": fingerprintRowHolderOfClass("readonly id: string = '';")},
		"source/Holder.ts", fingerprintRowHolderOfClass("readonly id: string = ''; readonly label: string = '';")),
	holderFingerprintRow("a barrel that never names the marker it re-exports",
		map[string]string{
			"source/All.ts":          fingerprintRowBothMarkers,
			"source/OtherMarkers.ts": fingerprintRowOtherMarkers,
			"source/Barrel.ts":       "export * from './OtherMarkers';\n",
			"source/Holder.ts":       fingerprintRowHolderMarkedFrom("./Barrel"),
		},
		"source/Barrel.ts", "export * from './Markers';\n"),
	// Both marker files say ExactType, so both are hashed whichever one `#markers` names.
	holderFingerprintRow("where a holder's import resolves",
		map[string]string{
			"source/All.ts":          fingerprintRowBothMarkers,
			"source/OtherMarkers.ts": fingerprintRowOtherMarkers,
			"source/Holder.ts":       fingerprintRowHolderMarkedFrom("#markers"),
			"package.json":           `{ "name": "fixture", "imports": { "#markers": "./source/OtherMarkers.ts" } }`,
		},
		"package.json", `{ "name": "fixture", "imports": { "#markers": "./source/Markers.ts" } }`),
	{
		rule: "adamic/single-spread",
		data: "the key type of a marked record",
		files: map[string]string{
			"source/Markers.ts": "export type ExactType<T> = T;\n",
			"source/Status.ts":  "export type StatusType = `state-${string}`;\n",
			"source/Holder.ts": "import type { ExactType } from './Markers';\n" +
				"import type { StatusType } from './Status';\nexport interface Holder {\n" +
				"    readonly byStatus: Readonly<Record<StatusType, ExactType<{ a: number }>>>;\n" +
				"    readonly label: string;\n}\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export function names(value: { readonly byStatus: object; readonly label: string }): string[] {\n" +
			"    return Object.keys(value);\n}\n",
		edit: writing("source/Status.ts", "export type StatusType = 'Open' | 'Closed';\n"),
	},
	{
		// Other.ts reaches Validated.ts and owns a key itself, so it, Second.ts and Validated.ts are hashed whichever
		// file `#validated` names.
		rule: "adamic/no-unchecked-cast",
		data: "where a brand key owner's import resolves",
		files: map[string]string{
			"source/Validated.ts": "export type ValidatedType<Base, Key extends 'EmailAddress' | 'Junk'> = Base & {\n" +
				"    readonly [K in Key]: undefined;\n};\n",
			"source/Other.ts": "import type { ValidatedType as MarkedType } from './Validated';\n" +
				"export type JunkType = MarkedType<string, 'Junk'>;\n" +
				"export type ValidatedType<Base, Key> = Base & { readonly validation?: Key };\n",
			"source/Second.ts": "import type { ValidatedType } from '#validated';\n" +
				"export type MineType = ValidatedType<string, 'EmailAddress'>;\n",
			"package.json": `{ "name": "fixture", "imports": { "#validated": "./source/Other.ts" } }`,
		},
		judged: "source/EmailAddress.ts",
		source: "import type { ValidatedType } from './Validated';\n" +
			"export type EmailAddressType = ValidatedType<string, 'EmailAddress'>;\n" +
			"export const emailAddressFrom = (text: string) => text as unknown as EmailAddressType;\n",
		edit: writing("package.json",
			`{ "name": "fixture", "imports": { "#validated": "./source/Validated.ts" } }`),
	},
	holderFingerprintRow("the body a holder's supertype is inferred from",
		map[string]string{
			"source/Base.ts": "import type { make } from './Make';\nexport type BaseType = ReturnType<typeof make>;\n",
			"source/Make.ts": "export function make() {\n    return { id: '1' };\n}\n",
		},
		"source/Make.ts", "export function make() {\n    return { id: '1', label: 'one' };\n}\n"),
}
