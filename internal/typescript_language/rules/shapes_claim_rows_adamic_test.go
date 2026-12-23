package rules

// pageTsconfig is a project whose library holds what a page's browser declares.
const pageTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022", "DOM"],
		"moduleDetection": "force",
		"types": []
	},
	"include": ["**/*.ts"]
}`

// adamicShapesClaimRows are the adamic plugin's rows.
var adamicShapesClaimRows = []shapesClaimRow{
	// A value is an instance of a class by what its own class extends, wherever that is declared.
	{
		rule: "adamic/nominal-class",
		files: map[string]string{
			"Shelter.ts": "export const shop = 'corner';\n// Where animals stay.\n" +
				"export class Shelter {\n\tadmit(name: string): string {\n\t\treturn name;\n\t}\n}\n",
			"Kennel.ts": "import { Shelter } from './Shelter';\n// A shelter for dogs.\n" +
				"export class Kennel extends Shelter {}\n",
			"Caller.ts": "import { Kennel } from './Kennel';\nimport { Shelter } from './Shelter';\n" +
				"export const shelter: Shelter = new Kennel();\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Kennel.ts": "export class Kennel {\n\tadmit(name: string): string {\n\t\treturn name;\n\t}\n}\n",
		},
	},
	// A function typed to return nothing is read for whether its body does, in the file that declares it.
	{
		rule: "adamic/no-void-widening",
		files: map[string]string{
			"Frame.ts": "const hidden: () => void = () => 'x';\n// Runs on each frame.\n" +
				"export function onFrame(): void {\n\tvoid hidden;\n}\n",
			"Caller.ts": "import { onFrame } from './Frame';\n" +
				"function listen(handler: () => number | void): void {\n\tvoid handler;\n}\nlisten(onFrame);\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Frame.ts": "const hidden: () => void = () => 'x';\n" +
				"export function onFrame(): void {\n\treturn hidden();\n}\n",
		},
	},
	// A const is exact by its initializer, read in the file that declares it.
	{
		rule: "adamic/no-optional-widening",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// The first order.\nexport const First = { total: 2 };\n",
			"Caller.ts": "import { First } from './Order';\n" +
				"export const wide: { readonly total: number; readonly note?: string } = First;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nconst source: { total: number } = { total: 2 };\n" +
				"export const First = { ...source };\n",
		},
	},
	// A copy of a call's result loses nothing when the function returns a literal, which is read in its body.
	{
		rule: "adamic/no-prototype-member-copy",
		files: map[string]string{
			"Built.ts": "export const shop = 'corner';\n// What a clock shows.\n" +
				"export interface Clock {\n\tnext(): number;\n}\n" +
				"export function built(clock: Clock): Clock {\n\treturn { next: () => clock.next() };\n}\n",
			"Caller.ts": "import { built, type Clock } from './Built';\ndeclare const clock: Clock;\n" +
				"export const copied = { ...built(clock) };\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Built.ts": "export const shop = 'corner';\nexport interface Clock {\n\tnext(): number;\n}\n" +
				"export function built(clock: Clock): Clock {\n\treturn clock;\n}\n",
		},
	},
	// A slot is an indexed access by the type its alias stands for, which the file that declares it gives.
	{
		rule: "adamic/no-indexed-access-write",
		files: map[string]string{
			"Held.ts": "export const shop = 'corner';\n// What a box holds.\n" +
				"export type HeldType<Box extends { readonly value: number }> = Box['value'];\n",
			"Caller.ts": "import type { HeldType } from './Held';\n" +
				"export function held<Box extends { readonly value: number }>(): HeldType<Box> {\n\treturn 2;\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Held.ts": "export const shop = 'corner';\n" +
				"export type HeldType<Box extends { readonly value: number }> = number;\n",
		},
	},
	// A claim forwarded to another function is proven on that function's body, in the file that declares it.
	{
		rule: "adamic/no-type-predicate",
		files: map[string]string{
			"Text.ts": "export const shop = 'corner';\n// Whether a value is text.\n" +
				"export function isText(value: unknown): value is string {\n\treturn typeof value === 'string';\n}\n",
			"Caller.ts": "import { isText } from './Text';\n" +
				"export const keep = (values: readonly unknown[]) => values.filter((value) => isText(value));\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Text.ts": "export const shop = 'corner';\n" +
				"export function isText(value: unknown): value is string {\n" +
				"\treturn typeof value === 'string' || value === null;\n}\n",
		},
	},
	// A write must fit every member of the union it may reach, which is read where the union is declared.
	{
		rule: "adamic/union-write",
		files: map[string]string{
			"Cell.ts": "export const shop = 'corner';\n// A cell of a sheet.\n" +
				"export type Cell = { value: string } | { value: number };\n",
			"Caller.ts": "import type { Cell } from './Cell';\n" +
				"export function clear(cell: Cell): void {\n\tcell.value = 'none';\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Cell.ts": "export const shop = 'corner';\n" +
				"export type Cell = { value: string } | { value: string | number };\n",
		},
	},
	// Two enums' members are confused when their values are equal, which are read where the enums are declared.
	{
		rule: "adamic/no-cross-enum-narrowing",
		files: map[string]string{
			"Kinds.ts": "export const shop = 'corner';\n// Who eats, and what.\n" +
				"export enum Pet {\n\tCat = 1,\n\tDog = 2,\n}\nexport enum Food {\n\tFish = 1,\n\tBone = 2,\n}\n",
			"Caller.ts": "import { Food, Pet } from './Kinds';\n" +
				"type Row = { kind: Pet.Cat; name: string } | { kind: Food.Fish; weight: number };\n" +
				"export function isFish(row: Row): boolean {\n\treturn row.kind === Food.Fish;\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Kinds.ts": "export const shop = 'corner';\nexport enum Pet {\n\tCat = 1,\n\tDog = 2,\n}\n" +
				"export enum Food {\n\tFish = 3,\n\tBone = 4,\n}\n",
		},
	},
	// A key is a mark's when the symbol it names has no value, which is read where the symbol is declared.
	{
		rule: "adamic/no-mark-construction",
		files: map[string]string{
			"Format.ts": "export const shop = 'corner';\n// What only a check puts on.\n" +
				"export declare const mark: unique symbol;\n" +
				"export type DayType = { readonly day: number } & { readonly [mark]: undefined };\n",
			"Caller.ts": "import type { DayType } from './Format';\n" +
				"export const copied = (real: DayType): DayType => ({ ...real });\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Format.ts": "export const shop = 'corner';\nexport const mark: unique symbol = Symbol('mark');\n" +
				"export type DayType = { readonly day: number } & { readonly [mark]: undefined };\n",
		},
	},
	// A class is a value class by the parameter its `equals` takes.
	{
		rule: "adamic/no-value-class-key",
		files: map[string]string{
			"Moment.ts": "export const shop = 'corner';\n// A moment, equal to another of the same time.\n" +
				"export class Moment {\n\treadonly at = 1;\n\tequals(other: Moment): boolean {\n" +
				"\t\treturn this.at === other.at;\n\t}\n}\n",
			"Caller.ts": "import { Moment } from './Moment';\nexport const seen = new Map<Moment, number>();\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Moment.ts": "export const shop = 'corner';\nexport class Moment {\n\treadonly at = 1;\n" +
				"\tequals(other: string): boolean {\n\t\treturn other === 'now';\n\t}\n}\n",
		},
	},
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
	// A key is hidden when the target's type doesn't declare it, which the file that declares the type says.
	{
		rule: "adamic/no-hidden-key-write",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// What a customer placed.\n" +
				"export interface Order {\n\ttotal: number;\n}\nexport declare const order: Order;\n",
			"Caller.ts": "import { order } from './Order';\nObject.assign(order, { note: 'late' });\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport interface Order {\n\ttotal: number;\n" +
				"\tnote?: string;\n}\nexport declare const order: Order;\n",
		},
	},
	// A clone loses a class's private fields, which are read in the class's own file.
	{
		rule: "adamic/no-private-state-clone",
		files: map[string]string{
			"tsconfig.json": pageTsconfig,
			"Stamp.ts": "export const shop = 'corner';\n// When an order came in.\n" +
				"export class Stamp {\n\treadonly #at = 1;\n\tread(): number {\n\t\treturn this.#at;\n\t}\n}\n" +
				"export declare const stamp: Stamp;\n",
			"Caller.ts": "import { stamp } from './Stamp';\nexport const copied = structuredClone(stamp);\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Stamp.ts": "export const shop = 'corner';\nexport class Stamp {\n\treadonly at = 1;\n" +
				"\tread(): number {\n\t\treturn this.at;\n\t}\n}\nexport declare const stamp: Stamp;\n",
		},
	},
}
