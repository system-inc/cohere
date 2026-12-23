package rules

// adamicShapesClaimRows are the adamic plugin's rows.
var adamicShapesClaimRows = []shapesClaimRow{
	// A read-only member seen as a writable one is reported by where the member is declared, unless that is the default
	// library.
	{
		rule: "adamic/invariant-mutable",
		files: map[string]string{
			"Kennel.ts": "export const shop = 'corner';\n// Who lives here.\n" +
				"export interface Kennel {\n\treadonly pet: { name: string };\n}\n" +
				"export declare const kennel: Kennel;\n",
			"Caller.ts": "import { kennel } from './Kennel';\n" +
				"export const open: { pet: { name: string } } = kennel;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Kennel.ts": "export const shop = 'corner';\nexport interface Kennel {\n\tpet: { name: string };\n}\n" +
				"export declare const kennel: Kennel;\n",
		},
	},
	// A brand's key is sealed by every file of the program that writes it, the judged one's imports or not. The mint is
	// refused either way, for the file it sits in or for the key two files write.
	{
		rule: "adamic/no-unchecked-cast",
		files: map[string]string{
			"Other.ts": "export const shop = 'corner';\n// Who works here.\n" +
				"export type OtherType = { readonly name: string };\n",
			"EmailAddress.ts": "export const place = 'here';\n// An address that was checked.\n" +
				"export type EmailAddressType = string & { readonly __emailAddress: undefined };\n",
			"Caller.ts": "import type { EmailAddressType } from './EmailAddress';\n" +
				"export const emailAddressFrom = (text: string) => text as unknown as EmailAddressType;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Other.ts": "export const shop = 'corner';\n" +
				"export type OtherType = { readonly __emailAddress: undefined };\n",
		},
	},
	// The set of types a property held exact is reachable from is read of every file that may declare one, and a
	// supertype in a third file decides its names.
	{
		rule: "adamic/single-spread",
		files: map[string]string{
			"Base.ts": "export const shop = 'corner';\n// What every holder has.\n" +
				"export interface BaseType {\n\treadonly id: string;\n}\n",
			"Markers.ts": "export const place = 'here';\n// The marker.\nexport type ExactType<T> = T;\n",
			"Holder.ts": "import type { ExactType } from './Markers';\nimport type { BaseType } from './Base';\n" +
				"// What holds the facts.\nexport interface Holder extends BaseType {\n" +
				"\treadonly facts: ExactType<{ a: number }>;\n}\n",
			"Caller.ts": "export function names(value: { readonly facts: { a: number }; readonly label: string }): " +
				"string[] {\n\treturn Object.keys(value);\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Base.ts": "export const shop = 'corner';\nexport interface BaseType {\n\treadonly id: string;\n" +
				"\treadonly label: string;\n}\n",
		},
	},
	// A global may be replaced by a class that extends it, which is read where the class is declared.
	{
		rule: "adamic/no-instanceof-redefinition",
		files: map[string]string{
			"Ledger.ts": "export const shop = 'corner';\n// A map that keeps the books.\n" +
				"export class Ledger<Key, Entry> extends Map<Key, Entry> {}\n",
			"Caller.ts": "import { Ledger } from './Ledger';\nglobalThis.Map = Ledger;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Ledger.ts": "export const shop = 'corner';\nexport class Ledger<Key, Entry> {\n\tkey?: Key;\n" +
				"\tentry?: Entry;\n}\n",
		},
	},
}
