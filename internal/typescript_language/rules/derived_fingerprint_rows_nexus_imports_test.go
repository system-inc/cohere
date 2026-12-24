package rules

import "strings"

// The files the import rules' rows share.
const (
	fingerprintRowNexusFile = "libraries/nexus/source/file-system/File.ts"
	fingerprintRowNodeRead  = "import * as NodeFileSystem from 'node:fs';\nexport const Load = NodeFileSystem;\n"

	fingerprintRowBareBuffer = "import * as NodeBuffer from 'buffer';\nexport const Bytes = NodeBuffer.Buffer;\n"

	fingerprintRowCasedNumbers = "export const numberAbsent = '-';\n"

	fingerprintRowEncodings  = "libraries/nexus/source/encoding/ByteEncoding/index.ts"
	fingerprintRowEncodes    = "export function base64ToBytes(text: string): Uint8Array {\n    return new Uint8Array(text.length);\n}\n"
	fingerprintRowNodeBuffer = "node_modules/@types/node/index.d.ts"
	fingerprintRowDecodes    = "export const decode = (text: string) => Buffer.from(text, 'base64');\n"
)

// fingerprintRowBufferTypes stands in for `@types/node`'s Buffer, with the global itself declared when declared says
// so.
func fingerprintRowBufferTypes(declared bool) string {
	types := "interface BufferConstructor { from(text: string, encoding?: string): Uint8Array }\n"
	if declared {
		types += "declare var Buffer: BufferConstructor;\n"
	}
	return types
}

// fingerprintRowNodeProject is files in a project with those types installed.
func fingerprintRowNodeProject(files map[string]string) map[string]string {
	installed := map[string]string{
		"tsconfig.json": strings.Replace(fingerprintRowConfiguration, `"types": []`,
			`"types": ["node"]`, 1),
		"node_modules/@types/node/package.json": `{ "name": "@types/node", "version": "1.0.0", "types": "index.d.ts" }`,
		fingerprintRowNodeBuffer:                fingerprintRowBufferTypes(true),
	}
	for name, text := range files {
		installed[name] = text
	}
	return installed
}

// fingerprintRowOwnSourceAlone is a project that maps nexus and Structure and lists its own source alone, so a file of
// theirs written beside it is on disk and in no program.
var fingerprintRowOwnSourceAlone = strings.Replace(fingerprintRowConfiguration, `"include": ["**/*.ts", "**/*.tsx"]`,
	`"include": ["source/**/*.ts", "source/**/*.tsx"]`, 1)

// nexusImportFingerprintRows are the rows of nexus's derived rules that judge what a file imports, or what imports it.
var nexusImportFingerprintRows = []fingerprintRow{
	{
		rule:   "nexus/consistency-no-hand-rolled-delay",
		data:   "whether the project can import what the finding names",
		files:  map[string]string{"tsconfig.json": fingerprintRowOwnSourceAlone, "source/Other.ts": "export {};\n"},
		judged: "source/Case.ts",
		source: "await new Promise((resolve) => setTimeout(resolve, 500));\nexport {};\n",
		edit:   writing("libraries/nexus/source/coordination/Delay.ts", "export {};\n"),
	},
	{
		rule:   "nexus/correctness-no-nullish-stripping-assertion",
		data:   "whether the project can import what the finding names",
		files:  map[string]string{"tsconfig.json": fingerprintRowOwnSourceAlone, "source/Other.ts": "export {};\n"},
		judged: "source/Case.ts",
		source: "declare const held: string | undefined;\nexport const state = held as 'Ready';\n",
		edit:   writing("libraries/nexus/source/errors/Assert.ts", "export {};\n"),
	},
	{
		rule:   "@typescript-eslint/no-non-null-assertion",
		data:   "whether the project can import what the finding names",
		files:  map[string]string{"tsconfig.json": fingerprintRowOwnSourceAlone, "source/Other.ts": "export {};\n"},
		judged: "source/Case.ts",
		source: "declare const held: string | undefined;\nexport const state = held!;\n",
		edit:   writing("libraries/nexus/source/errors/Assert.ts", "export {};\n"),
	},
	{
		rule: "nexus/consistency-no-iso-string-date-cut",
		data: "whether the project can import what the finding names",
		files: map[string]string{
			"tsconfig.json":                          fingerprintRowOwnSourceAlone,
			"source/Other.ts":                        "export {};\n",
			"libraries/nexus/source/time/Instant.ts": "export {};\n",
		},
		judged: "source/Case.ts",
		source: "export const day = new Date().toISOString().slice(0, 10);\n",
		edit:   writing("libraries/nexus/source/time/TimeZone.ts", "export {};\n"),
	},
	{
		rule:   "nexus/import-no-forbidden-source",
		data:   "whether the project can import what the finding names",
		files:  map[string]string{"tsconfig.json": fingerprintRowOwnSourceAlone, "source/Other.ts": "export {};\n"},
		judged: "source/Case.tsx",
		source: "import Link from 'next/link';\nexport { Link };\n",
		edit:   writing("libraries/structure/source/components/navigation/Link.tsx", "export {};\n"),
	},
	{
		rule:   "nexus/import-no-forbidden-source",
		data:   "whether the project can import what the finding of a require in TypeScript names",
		files:  map[string]string{"tsconfig.json": fingerprintRowOwnSourceAlone, "source/Other.ts": "export {};\n"},
		judged: "source/Case.ts",
		source: "declare const require: (name: string) => unknown;\nexport const Link = require('next/link');\n",
		edit:   writing("libraries/structure/source/components/navigation/Link.tsx", "export {};\n"),
	},
	{
		rule:   "nexus/import-no-node-builtin",
		data:   "whether the project can import what the finding names",
		files:  map[string]string{fingerprintRowNexusFile: "export const File = 1;\n"},
		judged: "source/Case.ts",
		source: "import * as NodePath from 'node:path';\nvoid NodePath;\n",
		edit:   writing("libraries/nexus/source/file-system/Path.ts", "export {};\n"),
	},
	{
		rule:   "nexus/import-no-forbidden-source",
		data:   "whether the replacement of an import resolves",
		judged: "source/orders/Orders.ts",
		source: "import { motion } from 'framer-motion';\nexport const Box = motion;\n",
		edit:   writing("node_modules/motion/react.d.ts", "export declare const motion: unknown;\n"),
	},
	{
		rule:   "nexus/import-no-forbidden-source",
		data:   "what the replacement of an import exports",
		files:  map[string]string{"node_modules/motion/react.d.ts": "export declare const m: unknown;\n"},
		judged: "source/orders/Orders.ts",
		source: "import { motion } from 'framer-motion';\nexport const Box = motion;\n",
		edit:   writing("node_modules/motion/react.d.ts", "export declare const motion: unknown;\n"),
	},
	{
		rule: "nexus/import-no-node-builtin",
		data: "a file between next.config and the judged one",
		files: map[string]string{
			fingerprintRowNexusFile: "export const File = 1;\n",
			"next.config.ts":        "import './source/Loaded';\nexport default {};\n",
			"source/Loaded.ts":      "import './Settings';\nexport {};\n",
		},
		judged: "source/Settings.ts",
		source: fingerprintRowNodeRead,
		edit:   writing("source/Loaded.ts", "export {};\n"),
	},
	{
		rule: "nexus/import-no-node-builtin",
		data: "next.config going",
		files: map[string]string{
			fingerprintRowNexusFile: "export const File = 1;\n",
			"next.config.ts":        "import './source/Settings';\nexport default {};\n",
		},
		judged: "source/Settings.ts",
		source: fingerprintRowNodeRead,
		edit:   removing("next.config.ts"),
	},
	{
		rule:   "nexus/import-no-node-builtin",
		data:   "the file nexus's File maps to",
		judged: "source/Settings.ts",
		source: fingerprintRowNodeRead,
		edit:   writing(fingerprintRowNexusFile, "export const File = 1;\n"),
	},
	{
		rule:   "nexus/import-require-node-namespace",
		data:   "a package of the name a built-in is imported by",
		judged: "source/orders/Orders.ts",
		source: fingerprintRowBareBuffer,
		edit:   writing("node_modules/buffer/index.d.ts", "export declare const Buffer: unknown;\n"),
	},
	{
		rule: "nexus/import-require-node-namespace",
		data: "types that declare the bare name and not the prefixed one",
		files: map[string]string{
			"source/node.d.ts": "declare module 'buffer' {\n    export const Buffer: unknown;\n}\n",
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowBareBuffer,
		edit: writing("source/node.d.ts", "declare module 'buffer' {\n    export const Buffer: unknown;\n}\n"+
			"declare module 'node:buffer' {\n    export * from 'buffer';\n}\n"),
	},
	{
		rule: "nexus/correctness-no-load-time-import-meta-path",
		data: "a file outside next.config's closure that imports the judged one",
		files: map[string]string{
			"next.config.ts":   "import { Here } from './source/Here';\nexport default { Here };\n",
			"source/Reader.ts": "import type { Here } from './Here';\nexport type HereType = typeof Here;\n",
		},
		judged: "source/Here.ts",
		source: "export const Here = import.meta.dirname;\n",
		edit:   writing("source/Reader.ts", "import { Here } from './Here';\nexport const Read = Here;\n"),
	},
	{
		rule: "nexus/correctness-no-load-time-import-meta-path",
		data: "next.config going",
		files: map[string]string{
			"next.config.ts": "import { Here } from './source/Here';\nexport default { Here };\n",
		},
		judged: "source/Here.ts",
		source: "export const Here = import.meta.dirname;\n",
		edit:   removing("next.config.ts"),
	},
	{
		// No import statement changes, so the rule's own fingerprint, the program's import cycles, holds still.
		rule: "nexus/correctness-no-import-cycle-load-time-read",
		data: "whether an import along the cycle is used as a value",
		files: map[string]string{
			"source/B.ts": "import { readDoubled } from './C';\nexport const Limit = 2;\n" +
				"export const use = () => readDoubled();\n",
			"source/C.ts": "import { Doubled } from './A';\nexport type DoubledType = typeof Doubled;\n" +
				"export const readDoubled = () => 1;\n",
		},
		judged: "source/A.ts",
		source: "import { Limit } from './B';\nexport const Doubled = Limit * 2;\n",
		edit: writing("source/C.ts",
			"import { Doubled } from './A';\nexport const readDoubled = () => Doubled;\n"),
		movesTypes: true,
	},
	{
		rule: "nexus/correctness-no-import-cycle-load-time-read",
		data: "a server module along the cycle, whose importers get no module",
		files: map[string]string{
			"source/B.ts": "'use server';\nimport { Doubled } from './A';\nexport const Limit = 2;\n" +
				"export const read = () => Doubled;\n",
		},
		judged: "source/A.ts",
		source: "import { Limit } from './B';\nexport const Doubled = Limit * 2;\n",
		edit: writing("source/B.ts",
			"import { Doubled } from './A';\nexport const Limit = 2;\nexport const read = () => Doubled;\n"),
		movesTypes: true,
	},
	{
		rule: "nexus/consistency-require-constant-casing",
		data: "a computed import that loads the judged file's folder",
		files: map[string]string{
			"source/Loader.ts": "export function load(name: string): string {\n    return name;\n}\n",
		},
		judged: "source/pieces/Numbers.ts",
		source: fingerprintRowCasedNumbers,
		edit: writing("source/Loader.ts", "export function load(name: string): Promise<unknown> {\n"+
			"    return import(`./pieces/${name}`);\n}\n"),
	},
	{
		rule:   "nexus/consistency-require-constant-casing",
		data:   "the names another file imports",
		files:  map[string]string{"source/Barrel.ts": "export {};\n"},
		judged: "source/pieces/Numbers.ts",
		source: fingerprintRowCasedNumbers,
		edit:   writing("source/Barrel.ts", "export * from './pieces/Numbers';\n"),
	},
	{
		rule: "nexus/consistency-require-constant-casing",
		data: "where an importer's import resolves",
		files: map[string]string{
			"tsconfig.json":      withPaths(`"@pieces/*": ["./overrides/*", "./source/pieces/*"]`),
			"source/Consumer.ts": "import { numberAbsent } from '@pieces/Numbers';\nexport const Shown = numberAbsent;\n",
		},
		judged: "source/pieces/Numbers.ts",
		source: fingerprintRowCasedNumbers,
		edit:   writing("overrides/Numbers.ts", "export const numberAbsent = '+';\n"),
	},
	{
		// Base.ts imports the same name throughout, so the importers the rule's own fingerprint holds stay the same.
		rule: "nexus/consistency-require-constant-casing",
		data: "a base of the class an exported instance is made from",
		files: map[string]string{
			"source/Declaration.ts": "export interface DeclarationInterface {}\n",
			"source/Base.ts": "import type { DeclarationInterface } from './Declaration';\n" +
				"export type HeldType = DeclarationInterface;\n" +
				"export class BaseFunction implements DeclarationInterface {}\n",
			"source/Read.ts": "import { BaseFunction } from './Base';\nexport class ReadFunction extends BaseFunction {}\n",
		},
		judged: "source/Posts.ts",
		source: "import { ReadFunction } from './Read';\nexport const PostRead = new ReadFunction();\n",
		edit: writing("source/Base.ts", "import type { DeclarationInterface } from './Declaration';\n"+
			"export type HeldType = DeclarationInterface;\nexport class BaseFunction {}\n"),
		movesTypes: true,
	},
	{
		rule:   "nexus/consistency-no-node-buffer",
		data:   "the file nexus's byte encodings map to",
		files:  fingerprintRowNodeProject(nil),
		judged: "source/Settings.ts",
		source: fingerprintRowDecodes,
		edit:   writing(fingerprintRowEncodings, fingerprintRowEncodes),
	},
	{
		rule: "nexus/consistency-no-node-buffer",
		data: "the type of an argument, two files away",
		files: fingerprintRowNodeProject(map[string]string{
			fingerprintRowEncodings:   fingerprintRowEncodes,
			"source/EncodingValue.ts": "export const Encoding = 'hex';\n",
			"source/Encoding.ts":      "export * from './EncodingValue';\n",
		}),
		judged: "source/Settings.ts",
		source: "import { Encoding } from './Encoding';\n" +
			"export const decode = (text: string) => Buffer.from(text, Encoding);\n",
		edit:       writing("source/EncodingValue.ts", "export const Encoding = 'base64';\n"),
		movesTypes: true,
	},
	{
		rule: "nexus/consistency-no-node-buffer",
		data: "the package that declares Buffer",
		files: fingerprintRowNodeProject(map[string]string{
			fingerprintRowEncodings:  fingerprintRowEncodes,
			fingerprintRowNodeBuffer: fingerprintRowBufferTypes(false),
		}),
		judged:     "source/Settings.ts",
		source:     fingerprintRowDecodes,
		edit:       writing(fingerprintRowNodeBuffer, fingerprintRowBufferTypes(true)),
		movesTypes: true,
	},
}
