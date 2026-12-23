package rules

import "strings"

// The files the rows of adamic/no-prototype-member-copy share: a plain interface, a copy of it whose source any caller
// may give, a class whose `x` is a field or an accessor, and a site carrying one of its values to the interface.
const (
	fingerprintRowCopyData   = "export interface Data { x: number }\n"
	fingerprintRowCopySource = "import type { Data } from './Data';\n" +
		"export function copied(data: Data): object {\n    return { ...data };\n}\n"
	fingerprintRowCopyField    = "export class Made { readonly x = 7; }\n"
	fingerprintRowCopyAccessor = "export class Made { get x(): number { return 7; } }\n"
	fingerprintRowCopySite     = "import { Made } from './Made';\nimport type { Data } from './Data';\n" +
		"export const data: Data = new Made();\n"
)

// fingerprintRowCopyPackages are two packages: carrier, whose class holds `cause` as member writes it, and outer,
// which hands the program an ErrorOptions and depends on what dependencies names.
func fingerprintRowCopyPackages(member string, dependencies string) map[string]string {
	return map[string]string{
		"node_modules/carrier/package.json": `{ "name": "carrier", "version": "1.0.0", "types": "index.d.ts" }`,
		"node_modules/carrier/index.d.ts":   "export declare class Carrier { " + member + " }\n",
		"node_modules/outer/package.json":   fingerprintRowOuterManifest(dependencies),
		"node_modules/outer/index.d.ts":     "export declare function defaults(): ErrorOptions;\n",
		"source/Other.ts": "import type { Carrier } from 'carrier';\n" +
			"export type Carried = Carrier;\n",
	}
}

// fingerprintRowOuterManifest is outer's package.json with dependencies as its JSON.
func fingerprintRowOuterManifest(dependencies string) string {
	return `{ "name": "outer", "version": "1.0.0", "types": "index.d.ts", "dependencies": ` + dependencies + ` }`
}

// adamicCopyFingerprintRows are the rows of adamic/no-prototype-member-copy, whose verdict on a copy reads every class
// holding an accessor, every site carrying a value, every reference to a function, and the packages installed.
var adamicCopyFingerprintRows = []fingerprintRow{
	{
		rule: "adamic/no-prototype-member-copy",
		data: "an accessor of a class in another file",
		files: map[string]string{
			"source/Data.ts": fingerprintRowCopyData,
			"source/Made.ts": fingerprintRowCopyField,
			"source/Site.ts": fingerprintRowCopySite,
		},
		judged: "source/Copy.ts",
		source: fingerprintRowCopySource,
		edit:   writing("source/Made.ts", fingerprintRowCopyAccessor),
	},
	{
		rule: "adamic/no-prototype-member-copy",
		data: "a site in another file carrying a class's value to the type copied",
		files: map[string]string{
			"source/Data.ts": fingerprintRowCopyData,
			"source/Made.ts": fingerprintRowCopyAccessor,
			"source/Site.ts": strings.Replace(fingerprintRowCopySite, "new Made()", "{ x: new Made().x }", 1),
		},
		judged: "source/Copy.ts",
		source: fingerprintRowCopySource,
		edit:   writing("source/Site.ts", fingerprintRowCopySite),
	},
	{
		// Both.ts loads both classes' files before Site.ts loads either, so the edit leaves the order of files alone.
		rule: "adamic/no-prototype-member-copy",
		data: "where the import of a site in another file resolves",
		files: map[string]string{
			"source/Both.ts":     "import './Field';\nimport './Accessor';\n",
			"source/Data.ts":     fingerprintRowCopyData,
			"source/Field.ts":    fingerprintRowCopyField,
			"source/Accessor.ts": fingerprintRowCopyAccessor,
			"source/Site.ts":     strings.Replace(fingerprintRowCopySite, "./Made", "#made", 1),
			"package.json":       `{ "name": "fixture", "imports": { "#made": "./source/Field.ts" } }`,
		},
		judged: "source/Copy.ts",
		source: fingerprintRowCopySource,
		edit: writing("package.json",
			`{ "name": "fixture", "imports": { "#made": "./source/Accessor.ts" } }`),
	},
	{
		rule: "adamic/no-prototype-member-copy",
		data: "a call in another file to a component every other reference renders",
		files: map[string]string{
			"source/Page.tsx": "import { Card } from './Card';\nexport const page = <Card title=\"t\" />;\n",
		},
		judged: "source/Card.tsx",
		source: "export interface CardProperties { title: string; onCopy?: () => void }\n" +
			"export function Card(properties: CardProperties) {\n    return <div {...properties} />;\n}\n",
		edit: writing("source/Page.tsx", "import { Card } from './Card';\n"+
			"export const page = <Card title=\"t\" />;\nexport const called = Card({ title: 't' });\n"),
	},
	{
		rule:   "adamic/no-prototype-member-copy",
		data:   "the dependencies an installed package's package.json names",
		files:  fingerprintRowCopyPackages("get cause(): string;", "{}"),
		judged: "source/Copy.ts",
		source: "import { defaults } from 'outer';\nexport const copy = { ...defaults() };\n",
		edit: writing("node_modules/outer/package.json",
			fingerprintRowOuterManifest(`{ "carrier": "1.0.0" }`)),
	},
	{
		// Every file's type fingerprint holds each installed declaration, so this edit always moves it.
		rule:   "adamic/no-prototype-member-copy",
		data:   "an accessor an installed package's declaration gives its class",
		files:  fingerprintRowCopyPackages("readonly cause: string;", `{ "carrier": "1.0.0" }`),
		judged: "source/Copy.ts",
		source: "import { defaults } from 'outer';\nexport const copy = { ...defaults() };\n",
		edit: writing("node_modules/carrier/index.d.ts",
			"export declare class Carrier { get cause(): string; }\n"),
		movesTypes: true,
	},
}
