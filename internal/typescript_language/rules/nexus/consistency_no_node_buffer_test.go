package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// nodeBufferSubject is the file the cases judge, a module of the product.
const nodeBufferSubject = "source/settings/Settings.ts"

// nodeBufferModuleFile is where the fixture's `paths` map `@nexus/source/encoding/ByteEncoding`.
const nodeBufferModuleFile = "libraries/nexus/source/encoding/ByteEncoding.ts"

// nodeBufferTsconfig is a project that reaches nexus by its alias, as every Structure project does, with Node's
// types installed.
const nodeBufferTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": ["node"],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// nodeBufferModule stands in for nexus's ByteEncoding.
const nodeBufferModule = `
export function base64ToBytes(base64: string): Uint8Array {
    return new Uint8Array(base64.length);
}
`

// nodeBufferTypes stands in for `@types/node`'s buffer.d.ts, in its shape: `node:buffer` declares `Buffer` in a
// global block and exports the global, beside exports that aren't `Buffer`, and `buffer` re-exports it all.
const nodeBufferTypes = `declare module "node:buffer" {
    export { Buffer };
    export const constants: { MAX_LENGTH: number };
    export interface Blob { readonly size: number }
    global {
        type BufferEncoding =
            "ascii" | "utf8" | "utf-8" | "utf16le" | "base64" | "base64url" | "latin1" | "binary" | "hex";
        interface BufferConstructor {
            new (size: number): Buffer;
            new (text: string, encoding?: BufferEncoding): Buffer;
            from(text: string, encoding?: BufferEncoding): Buffer;
            from(data: Uint8Array | readonly number[] | ArrayBuffer, byteOffset?: number, length?: number): Buffer;
            alloc(size: number, fill?: number): Buffer;
            allocUnsafe(size: number): Buffer;
            concat(list: readonly Uint8Array[], totalLength?: number): Buffer;
            byteLength(text: string, encoding?: BufferEncoding): number;
            isBuffer(value: unknown): value is Buffer;
            isEncoding(encoding: string): boolean;
            compare(first: Uint8Array, second: Uint8Array): -1 | 0 | 1;
        }
        interface Buffer extends Uint8Array {
            toString(encoding?: BufferEncoding): string;
            equals(other: Uint8Array): boolean;
        }
        var Buffer: BufferConstructor;
    }
}
declare module "buffer" {
    export * from "node:buffer";
}
`

// nodeBufferUse is a subject that decodes base64 through the global `Buffer`.
const nodeBufferUse = "export const decode = (text: string) => Buffer.from(text, 'base64');\n"

// nodeBufferBaseline is a subject that converts through nexus, for a case whose judged file is another.
const nodeBufferBaseline = "import { base64ToBytes } from '@nexus/source/encoding/ByteEncoding';\n" +
	"export const decode = (text: string) => base64ToBytes(text);\n"

// nodeBufferFiles is the fixture's program with source as the subject, nexus's ByteEncoding among its files when
// withModule says so.
func nodeBufferFiles(source string, withModule bool) map[string]string {
	files := map[string]string{
		"tsconfig.json":                         nodeBufferTsconfig,
		"node_modules/@types/node/index.d.ts":   "/// <reference path=\"buffer.d.ts\" />\n",
		"node_modules/@types/node/buffer.d.ts":  nodeBufferTypes,
		"node_modules/@types/node/package.json": `{ "name": "@types/node", "types": "index.d.ts" }`,
		nodeBufferSubject:                       source,
	}
	if withModule {
		files[nodeBufferModuleFile] = nodeBufferModule
	}
	return files
}

// Each form of Node's `Buffer` is refused with the call that replaces it named, and counted under its member.
func TestConsistencyNoNodeBufferRefusesEachForm(test *testing.T) {
	test.Parallel()

	// The baseline first: a file that converts through nexus is clean, so a finding below is Buffer's.
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(
		test, ConsistencyNoNodeBuffer, nodeBufferFiles(nodeBufferBaseline, true), nodeBufferSubject,
	))

	cases := []struct {
		name     string
		source   string
		wantIds  []string
		wantText string
		wantNote string
	}{
		{"from text with no encoding", "export const encode = (text: string) => Buffer.from(text);\n",
			[]string{"fromUtf8"}, "`utf8ToBytes(text)`", "Buffer.from(text)"},
		{"from text as utf8", "export const encode = (text: string) => Buffer.from(text, 'utf8');\n",
			[]string{"fromUtf8"}, "`utf8ToBytes(text)`", "Buffer.from(text, 'utf8')"},
		{"from text as utf-8", "export const encode = (text: string) => Buffer.from(text, 'utf-8');\n",
			[]string{"fromUtf8"}, "`utf8ToBytes(text)`", "Buffer.from(text, 'utf-8')"},
		{"from base64", nodeBufferUse,
			[]string{"fromBase64"}, "`base64ToBytes(text)`", "Buffer.from(text, 'base64')"},
		{"from base64url", "export const decode = (text: string) => Buffer.from(text, 'base64url');\n",
			[]string{"fromBase64Url"}, "`base64UrlToBytes(text)`", "Buffer.from(text, 'base64url')"},
		{"from hex", "export const decode = (text: string) => Buffer.from(text, 'hex');\n",
			[]string{"fromHex"}, "`hexToBytes(text)`", "Buffer.from(text, 'hex')"},
		{"from hex held in a constant",
			"const encoding = 'hex';\nexport const decode = (text: string) => Buffer.from(text, encoding);\n",
			[]string{"fromHex"}, "`hexToBytes(text)`", "Buffer.from(text, 'hex')"},
		{"from latin1", "export const encode = (text: string) => Buffer.from(text, 'latin1');\n",
			[]string{"fromLatin1"}, "`latin1ToBytes(text)`", "Buffer.from(text, 'latin1')"},
		{"from binary", "export const encode = (text: string) => Buffer.from(text, 'binary');\n",
			[]string{"fromLatin1"}, "`latin1ToBytes(text)`", "Buffer.from(text, 'binary')"},
		{"from ascii", "export const encode = (text: string) => Buffer.from(text, 'ascii');\n",
			[]string{"fromLatin1"}, "`latin1ToBytes(text)`", "Buffer.from(text, 'ascii')"},
		{"from bytes", "export const copy = (bytes: Uint8Array) => Buffer.from(bytes);\n",
			[]string{"fromBytes"}, "`new Uint8Array(...)`", "Buffer.from(bytes)"},
		{"from an array", "export const bytes = Buffer.from([1, 2, 3]);\n",
			[]string{"fromBytes"}, "`new Uint8Array(...)`", "Buffer.from(bytes)"},
		{"from an ArrayBuffer", "export const view = (buffer: ArrayBuffer) => Buffer.from(buffer, 0, 4);\n",
			[]string{"fromBytes"}, "`new Uint8Array(...)`", "Buffer.from(bytes)"},
		{"new Buffer from text", "export const decode = (text: string) => new Buffer(text, 'base64');\n",
			[]string{"fromBase64"}, "`base64ToBytes(text)`", "new Buffer(text, 'base64')"},
		{"new Buffer of a size", "export const bytes = new Buffer(4);\n",
			[]string{"allocate"}, "`new Uint8Array(size)`", "new Buffer(size)"},
		{"alloc", "export const bytes = Buffer.alloc(4);\n",
			[]string{"allocate"}, "`new Uint8Array(size)`", "Buffer.alloc"},
		{"allocUnsafe", "export const bytes = Buffer.allocUnsafe(4);\n",
			[]string{"allocate"}, "`new Uint8Array(size)`", "Buffer.allocUnsafe"},
		{"concat", "export const join = (parts: Uint8Array[]) => Buffer.concat(parts);\n",
			[]string{"concatenate"}, "`concatenateBytes(parts)`", "Buffer.concat"},
		{"byteLength", "export const size = (text: string) => Buffer.byteLength(text);\n",
			[]string{"byteLength"}, "`utf8ByteLength(text)`", "Buffer.byteLength"},
		{"isBuffer", "export const isBytes = (value: unknown) => Buffer.isBuffer(value);\n",
			[]string{"isBuffer"}, "`value instanceof Uint8Array`", "Buffer.isBuffer"},
		{"compare",
			"export const same = (first: Uint8Array, second: Uint8Array) => Buffer.compare(first, second) === 0;\n",
			[]string{"compare"}, "`bytesAreEqual(first, second)`", "Buffer.compare"},
		{"a type annotation", "export function size(bytes: Buffer): number {\n    return bytes.length;\n}\n",
			[]string{"typeReference"}, "Write `Uint8Array`", "type"},
		{"a generic argument", "export const parts: Array<Buffer> = [];\n",
			[]string{"typeReference"}, "Write `Uint8Array`", "type"},
		{"instanceof", "export const isBytes = (value: unknown) => value instanceof Buffer;\n",
			[]string{"typeReference"}, "Write `Uint8Array`", "instanceof"},
		{"typeof in a value", "export const hasBuffer = typeof Buffer !== 'undefined';\n",
			[]string{"valueReference"}, "'@nexus/source/encoding/ByteEncoding'", "value"},
		{"globalThis.Buffer", "export const bytes = globalThis.Buffer.alloc(4);\n",
			[]string{"allocate"}, "`new Uint8Array(size)`", "Buffer.alloc"},
		{"a member nexus has no call for", "export const known = Buffer.isEncoding('hex');\n",
			[]string{"noNexusCall"}, "`Buffer.isEncoding`", "no nexus call: Buffer.isEncoding"},
		{"an encoding nexus has no call for", "export const encode = (text: string) => Buffer.from(text, 'utf16le');\n",
			[]string{"noNexusCall"}, "`Buffer.from(text, 'utf16le')`", "no nexus call: Buffer.from(text, 'utf16le')"},
		{"an encoding that isn't one literal",
			"export const decode = (text: string, encoding: BufferEncoding) => Buffer.from(text, encoding);\n",
			[]string{"noNexusCall"}, "`Buffer.from(text, encoding)`", "no nexus call: Buffer.from(text, encoding)"},
		{"a value that may be text or bytes",
			"export const read = (value: string | Uint8Array) => Buffer.from(value);\n",
			[]string{"noNexusCall"}, "`Buffer.from(value)`", "no nexus call: Buffer.from(value)"},
		{"an import from node:buffer",
			"import { Buffer } from 'node:buffer';\nexport const bytes = Buffer.concat([]);\n",
			[]string{"importedBuffer", "concatenate"}, "'@nexus/source/encoding/ByteEncoding'", "import"},
		{"an import from buffer", "import { Buffer } from 'buffer';\nexport const bytes = Buffer.alloc(1);\n",
			[]string{"importedBuffer", "allocate"}, "'@nexus/source/encoding/ByteEncoding'", "import"},
		{"a renamed import and its use",
			"import { Buffer as NodeBuffer } from 'node:buffer';\nexport const bytes = NodeBuffer.alloc(1);\n",
			[]string{"importedBuffer", "allocate"}, "'@nexus/source/encoding/ByteEncoding'", "import"},
		{"a re-export", "export { Buffer } from 'node:buffer';\n",
			[]string{"importedBuffer"}, "'@nexus/source/encoding/ByteEncoding'", "import"},
		{"through the module's namespace",
			"import * as NodeBufferModule from 'node:buffer';\n" +
				"export const bytes = NodeBufferModule.Buffer.alloc(1);\n" +
				"export let held: NodeBufferModule.Buffer | undefined;\n",
			[]string{"allocate", "typeReference"}, "`new Uint8Array(size)`", "Buffer.alloc"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test, ConsistencyNoNodeBuffer, nodeBufferFiles(testCase.source, true), nodeBufferSubject,
			)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			named := false
			for _, finding := range result.Diagnostics {
				if len(finding.Fixes) != 0 {
					test.Errorf("expected no fix, since which call a site needs is a person's read, got %d",
						len(finding.Fixes))
				}
				named = named || strings.Contains(finding.Message.Description, testCase.wantText)
			}
			if !named {
				test.Errorf("no message names %s: %v", testCase.wantText, result.Diagnostics)
			}
			if result.Notes[testCase.wantNote] == 0 {
				test.Errorf("the note %q wasn't counted (all: %v)", testCase.wantNote, result.Notes)
			}
		})
	}
}

// Only Node's `Buffer` is refused, known by its symbol: a name that resolves anywhere else is silent, whatever
// its text.
func TestConsistencyNoNodeBufferStaysSilentOnOtherBuffers(test *testing.T) {
	test.Parallel()

	for name, source := range map[string]string{
		"ArrayBuffer":       "export const memory = new ArrayBuffer(8);\nexport let held: ArrayBuffer | undefined;\n",
		"SharedArrayBuffer": "export const shared = new SharedArrayBuffer(8);\n",
		"a local class named Buffer": "class Buffer {\n    static from(text: string): string {\n" +
			"        return text;\n    }\n}\nexport const value: Buffer = new Buffer();\n" +
			"export const text = Buffer.from('a');\n",
		"a local type named Buffer": "type Buffer = { size: number };\nexport const value: Buffer = { size: 1 };\n",
		"a property named Buffer":   "const holder = { Buffer: 1 };\nexport const value = holder.Buffer;\n",
		"the word in a string and a comment": "// Buffer.from(text, 'base64') was the old way.\n" +
			"export const note = 'Buffer.from(text)';\n",
		"another export of node:buffer": "import { constants, type Blob } from 'node:buffer';\n" +
			"export const most = constants.MAX_LENGTH;\nexport let held: Blob | undefined;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(
				test, ConsistencyNoNodeBuffer, nodeBufferFiles(source, true), nodeBufferSubject,
			))
		})
	}
}

// A program without nexus's ByteEncoding has nothing to use instead of `Buffer`, so it is never judged: one whose
// `paths` map the module to no file, one whose `paths` don't map it though the file is there, and one with no
// `paths`.
func TestConsistencyNoNodeBufferJudgesOnlyWhereNexusHasByteEncoding(test *testing.T) {
	test.Parallel()

	nexusPaths := `"paths": { "@nexus/*": ["./libraries/nexus/*"] }`
	withTsconfig := func(tsconfig string) map[string]string {
		files := nodeBufferFiles(nodeBufferUse, true)
		files["tsconfig.json"] = tsconfig
		return files
	}
	for name, files := range map[string]map[string]string{
		"a program whose paths map the module to no file": nodeBufferFiles(nodeBufferUse, false),
		"a program whose paths don't map the module": withTsconfig(strings.Replace(
			nodeBufferTsconfig, nexusPaths, `"paths": { "@project/*": ["./*"] }`, 1)),
		"a program with no paths at all": withTsconfig(strings.Replace(
			nodeBufferTsconfig, nexusPaths, `"noEmit": true`, 1)),
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(
				test, ConsistencyNoNodeBuffer, files, nodeBufferSubject,
			))
		})
	}
}

// Nexus's own encoding folder converts through `Buffer` where it must, so a file there is exempt. A file elsewhere
// in nexus is not the owner, and still reports.
func TestConsistencyNoNodeBufferExemptsNexusEncodingFolder(test *testing.T) {
	test.Parallel()

	for name, subject := range map[string]string{
		"ByteEncoding itself":  nodeBufferModuleFile,
		"a module beside it":   "libraries/nexus/source/encoding/Base58.ts",
		"a test in its folder": "libraries/nexus/source/encoding/tests/Fixture.ts",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := nodeBufferFiles(nodeBufferBaseline, true)
			files[subject] = nodeBufferUse
			if subject == nodeBufferModuleFile {
				files[subject] = nodeBufferUse + nodeBufferModule
			}
			rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ConsistencyNoNodeBuffer, files, subject))
		})
	}

	elsewhere := "libraries/nexus/source/processes/Process.ts"
	files := nodeBufferFiles(nodeBufferBaseline, true)
	files[elsewhere] = nodeBufferUse
	rule_testing.ExpectFindings(
		test,
		rule_testing.RunTypedFiles(test, ConsistencyNoNodeBuffer, files, elsewhere),
		"fromBase64",
	)
}

// The encoding owner's folder is read from the project root (#cqzwpnc): a project checked out under a folder named
// source/encoding judges its own file as a plain root does, and the owner's folder inside the root still exempts.
func TestConsistencyNoNodeBufferJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	planted := []string{"work/source/encoding/project"}
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, ConsistencyNoNodeBuffer, planted,
		nodeBufferFiles(nodeBufferUse, true), nodeBufferSubject, rule.Given[rule.NoOptions]{}, true)
	owned := "libraries/nexus/source/encoding/Base58.ts"
	files := nodeBufferFiles(nodeBufferBaseline, true)
	files[owned] = nodeBufferUse
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, ConsistencyNoNodeBuffer, planted, files, owned,
		rule.Given[rule.NoOptions]{}, false)
}

// nodeBufferFingerprintOf is the rule's program fingerprint over a fixture, read through a probe that runs the
// rule's own ProgramFingerprint with the view the walk hands it.
func nodeBufferFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ConsistencyNoNodeBuffer
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = ConsistencyNoNodeBuffer.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, nodeBufferSubject)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// A project gaining nexus's ByteEncoding turns a file the rule passed into one it reports, with the file's own
// bytes unchanged, so the module's file is the cache's input: the fingerprint moves with it, and holds across an
// edit that can't change whether the rule judges.
func TestConsistencyNoNodeBufferFingerprintsTheModuleItRequires(test *testing.T) {
	test.Parallel()
	before := nodeBufferFiles(nodeBufferUse, false)
	after := nodeBufferFiles(nodeBufferUse, true)

	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ConsistencyNoNodeBuffer, before, nodeBufferSubject))
	rule_testing.ExpectFindings(test,
		rule_testing.RunTypedFiles(test, ConsistencyNoNodeBuffer, after, nodeBufferSubject), "fromBase64")

	gained := nodeBufferFingerprintOf(test, after)
	if nodeBufferFingerprintOf(test, before) == gained {
		test.Error("the project gaining the module left the fingerprint unchanged, so a file's clean verdict " +
			"would replay")
	}
	edited := func(name string, contents string) map[string]string {
		files := nodeBufferFiles(nodeBufferUse, true)
		files[name] = contents
		return files
	}
	for name, files := range map[string]map[string]string{
		"an edit to the subject":        edited(nodeBufferSubject, nodeBufferUse+"\n"),
		"an edit to the module's text":  edited(nodeBufferModuleFile, nodeBufferModule+"\n"),
		"a module the rule never reads": edited("source/world/World.ts", "export const world = 1;\n"),
	} {
		if nodeBufferFingerprintOf(test, files) != gained {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}
