package nexus

import (
	"crypto/sha256"
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// nodeNamespaceSubject is the file each row's import is judged in.
const nodeNamespaceSubject = "source/Thing.ts"

// nodeNamespaceProject is a project whose `paths` are given, and whose other files are laid over its tsconfig.
func nodeNamespaceProject(paths string, others ...map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"module": "ESNext", "moduleResolution": "bundler", "noEmit": true, "types": ["*"], "allowJs": true, ` +
			`"paths": { ` + paths + ` } }, "include": ["source/**/*"] }`,
	}
	for _, more := range others {
		maps.Copy(files, more)
	}
	return files
}

// nodeNamespaceTypes is @types/node with declarations, which declares each module by name in a file no import finds.
func nodeNamespaceTypes(declarations string) map[string]string {
	return map[string]string{
		"node_modules/@types/node/package.json": `{ "name": "@types/node", "version": "24.0.0", "types": "index.d.ts" }`,
		"node_modules/@types/node/index.d.ts":   "/// <reference path=\"modules.d.ts\" />\n",
		"node_modules/@types/node/modules.d.ts": declarations,
	}
}

// nodeNamespaceModernTypes declares each module in both spellings, as @types/node does.
const nodeNamespaceModernTypes = "declare module 'buffer' {\n" +
	"    export const Buffer: { alloc(size: number): string };\n}\n" +
	"declare module 'node:buffer' {\n    export * from 'buffer';\n}\n" +
	"declare module 'fs' {\n    export function readFileSync(path: string): string;\n}\n" +
	"declare module 'node:fs' {\n    export * from 'fs';\n}\n"

// nodeNamespaceOldTypes declares each module in its bare spelling alone.
const nodeNamespaceOldTypes = "declare module 'fs' {\n    export function readFileSync(path: string): string;\n}\n"

// nodeNamespaceOwnBuffer is the project's own file that its `paths` send `buffer` to.
var nodeNamespaceOwnBuffer = map[string]string{
	"shims/buffer.ts": "export const Buffer = { alloc: (size: number): string => 'x'.repeat(size) };\n",
}

const nodeNamespaceOwnBufferPaths = `"buffer": ["./shims/buffer.ts"]`

// nodeNamespaceBufferPackage is the npm package named `buffer`.
var nodeNamespaceBufferPackage = map[string]string{
	"node_modules/buffer/package.json": `{ "name": "buffer", "version": "6.0.0", "types": "index.d.ts" }`,
	"node_modules/buffer/index.d.ts":   "export declare const Buffer: { alloc(size: number): string };\n",
}

// nodeNamespaceSays is a part of how a message ends for each place a name leads.
var nodeNamespaceSays = map[nodeNameReach]string{
	nodeNameAnother: "may not be Node's own module",
	nodeNameMissing: "so update `@types/node` before",
	nodeNameUnread:  "which can't be read here",
}

// runNodeNamespaceIn runs the rule over a file of a project, with everyNodeImport on.
func runNodeNamespaceIn(test *testing.T, files map[string]string, subject string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptions(test, ImportRequireNodeNamespace, files, subject,
		ImportRequireNodeNamespaceOptions{EveryNodeImport: true})
}

// expectNodeNameReach holds a run's one finding to where its import's name leads: its message ends as reach says and no
// other way, and a note says why there is no fix, once, or not at all where there is one.
func expectNodeNameReach(test *testing.T, result rule_testing.Result, id string, reach nodeNameReach) {
	test.Helper()
	rule_testing.ExpectFindings(test, result, id)
	for ending, says := range nodeNamespaceSays {
		if strings.Contains(result.Diagnostics[0].Message.Description, says) != (ending == reach) {
			test.Errorf("the message of a name that is %s reads %q", reach, result.Diagnostics[0].Message.Description)
		}
	}
	if reach == nodeNameFound {
		if len(result.Notes) != 0 {
			test.Errorf("a fix that is offered is noted as withheld: %v", result.Notes)
		}
		return
	}
	rule_testing.ExpectNoRewrite(test, result.Diagnostics)
	if note := "no fix: " + nodeNameWithheld[reach]; result.Notes[note] != 1 {
		test.Errorf("want the note %q once, got %v", note, result.Notes)
	}
}

// A bare import of a built-in is written with the `node:` prefix only where the bare name is Node's own module and the
// prefixed one is there too. Both fixes are held to it, the one that adds the prefix and the one that turns a named
// import into the namespace, and the import is reported either way.
func TestImportRequireNodeNamespaceFixesOnlyNodesOwnModule(test *testing.T) {
	test.Parallel()
	buffer := []string{"buffer", "NodeBuffer", "Buffer"}
	fileSystem := []string{"fs", "NodeFileSystem", "readFileSync"}
	modernTypes := nodeNamespaceTypes(nodeNamespaceModernTypes)
	for _, row := range []struct {
		name   string
		module []string
		files  map[string]string
		reach  nodeNameReach
		breaks string
	}{
		{"Node's types alone, buffer", buffer, nodeNamespaceProject("", modernTypes), nodeNameFound, ""},
		{"Node's types alone, fs", fileSystem, nodeNamespaceProject("", modernTypes), nodeNameFound, ""},
		{"Node's types, and paths that don't reach the name", buffer,
			nodeNamespaceProject(`"*": ["./types/*"]`, modernTypes), nodeNameFound, ""},
		{"Node's types, and another module's own file", fileSystem,
			nodeNamespaceProject(nodeNamespaceOwnBufferPaths, modernTypes, nodeNamespaceOwnBuffer), nodeNameFound, ""},

		// TypeScript reads Node's types for the bare name whatever file it finds, so no type error shows the move.
		{"Node's types, and the project's own buffer", buffer,
			nodeNamespaceProject(nodeNamespaceOwnBufferPaths, modernTypes, nodeNamespaceOwnBuffer),
			nodeNameAnother, ""},
		{"Node's types, and the project's own node:buffer", buffer,
			nodeNamespaceProject(`"node:buffer": ["./shims/buffer.ts"]`, modernTypes, nodeNamespaceOwnBuffer),
			nodeNameAnother, ""},
		{"Node's types, and the buffer package", buffer,
			nodeNamespaceProject("", modernTypes, nodeNamespaceBufferPackage), nodeNameAnother, ""},

		{"the project's own buffer alone", buffer,
			nodeNamespaceProject(nodeNamespaceOwnBufferPaths, nodeNamespaceOwnBuffer), nodeNameAnother, "TS2580"},
		{"the buffer package alone", buffer,
			nodeNamespaceProject("", nodeNamespaceBufferPackage), nodeNameAnother, "TS2580"},
		{"Node's old types, with no prefixed name", fileSystem,
			nodeNamespaceProject("", nodeNamespaceTypes(nodeNamespaceOldTypes)), nodeNameMissing, "TS2580"},
	} {
		module, alias, member := row.module[0], row.module[1], row.module[2]
		use := "export const taken = " + alias + "." + member + ";\n"
		fixed := "import * as " + alias + " from 'node:" + module + "';\n" + use
		for _, form := range []struct {
			name   string
			id     string
			source string
		}{
			{"a namespace import", "requireNodePrefix",
				"import * as " + alias + " from '" + module + "';\n" + use},
			{"a named import", "requireNamespaceImport",
				"import { " + member + " } from '" + module + "';\nexport const taken = " + member + ";\n"},
		} {
			test.Run(row.name+", by "+form.name, func(test *testing.T) {
				test.Parallel()
				files := maps.Clone(row.files)
				files[nodeNamespaceSubject] = form.source
				expectRewriteWouldBreak(test, files, nodeNamespaceSubject, fixed, row.breaks)
				result := runNodeNamespaceIn(test, files, nodeNamespaceSubject)
				expectNodeNameReach(test, result, form.id, row.reach)
				if row.reach == nodeNameFound {
					rule_testing.ExpectFixedSource(test, result, fixed)
				}
			})
		}
	}
}

// With no Node types and no file of the name, the import keeps its fix: TypeScript says the same of both names, nothing
// in JavaScript it doesn't check, and both are Node's when the code runs.
func TestImportRequireNodeNamespaceKeepsItsFixWithoutNodesTypes(test *testing.T) {
	test.Parallel()
	source := "import { readFileSync } from 'fs';\nexport const taken = readFileSync('a');\n"
	fixed := "import * as NodeFileSystem from 'node:fs';\nexport const taken = NodeFileSystem.readFileSync('a');\n"
	for subject, errors := range map[string]string{"source/Thing.js": "", "source/Thing.ts": "TS2580"} {
		test.Run(subject, func(test *testing.T) {
			test.Parallel()
			files := nodeNamespaceProject("", map[string]string{subject: source})
			before := typeErrorsOf(test, files)
			after := typeErrorsOf(test, nodeNamespaceProject("", map[string]string{subject: fixed}))
			if before != errors || after != errors {
				test.Fatalf("the project has the type errors %q and then %q, want %q both times", before, after, errors)
			}
			result := runNodeNamespaceIn(test, files, subject)
			expectNodeNameReach(test, result, "requireNamespaceImport", nodeNameFound)
			rule_testing.ExpectFixedSource(test, result, fixed)
		})
	}
}

// The default import of `assert/strict` has a fix of its own, held to the same.
func TestImportRequireNodeNamespaceLeavesAnotherStrictAssert(test *testing.T) {
	test.Parallel()
	files := nodeNamespaceProject(`"assert/strict": ["./shims/assert.ts"]`, map[string]string{
		"shims/assert.ts": "const assert = { equal(left: unknown, right: unknown): boolean {\n" +
			"    return left === right;\n} };\nexport default assert;\n",
		nodeNamespaceSubject: "import assert from 'assert/strict';\nexport const taken = assert.equal(1, 1);\n",
	})
	expectRewriteWouldBreak(test, files, nodeNamespaceSubject,
		"import * as NodeAssert from 'node:assert/strict';\nexport const taken = NodeAssert.equal(1, 1);\n", "TS2580")
	expectNodeNameReach(test, runNodeNamespaceIn(test, files, nodeNamespaceSubject), "requireNamespaceImport",
		nodeNameAnother)
}

// A file that imports `buffer` and `node:buffer` has one folded into the other's namespace only where both are Node's,
// whichever of them the namespace already in the file names.
func TestImportRequireNodeNamespaceFoldsOnlyOneModule(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		source string
		folded string
		ids    []string
	}{
		{"into node:buffer",
			"import * as NodeBuffer from 'node:buffer';\nimport { Buffer } from 'buffer';\n" +
				"export const taken = [NodeBuffer.Buffer, Buffer];\n",
			"import * as NodeBuffer from 'node:buffer';\nexport const taken = [NodeBuffer.Buffer, NodeBuffer.Buffer];\n",
			[]string{"requireNamespaceImport"}},
		{"into buffer",
			"import * as NodeBuffer from 'buffer';\nimport { Buffer } from 'node:buffer';\n" +
				"export const taken = [NodeBuffer.Buffer, Buffer];\n",
			"import * as NodeBuffer from 'buffer';\nexport const taken = [NodeBuffer.Buffer, NodeBuffer.Buffer];\n",
			[]string{"requireNodePrefix", "requireNamespaceImport"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			subject := map[string]string{nodeNamespaceSubject: row.source}
			modernTypes := nodeNamespaceTypes(nodeNamespaceModernTypes)

			files := nodeNamespaceProject(nodeNamespaceOwnBufferPaths, modernTypes, nodeNamespaceOwnBuffer, subject)
			expectRewriteWouldBreak(test, files, nodeNamespaceSubject, row.folded, "")
			result := runNodeNamespaceIn(test, files, nodeNamespaceSubject)
			rule_testing.ExpectFindings(test, result, row.ids...)
			rule_testing.ExpectNoRewrite(test, result.Diagnostics)

			result = runNodeNamespaceIn(test, nodeNamespaceProject("", modernTypes, subject), nodeNamespaceSubject)
			rule_testing.ExpectFindings(test, result, row.ids...)
			// The fold is the last finding's, and a prefix the other adds is a fix that overlaps it.
			result.Diagnostics = result.Diagnostics[len(result.Diagnostics)-1:]
			rule_testing.ExpectFixedSource(test, result, row.folded)
		})
	}
}

// An import the compiler doesn't list, inside a module's augmentation, is reported with no fix, and so is every import
// where there is no program to ask.
func TestImportRequireNodeNamespaceLeavesANameItCannotAsk(test *testing.T) {
	test.Parallel()
	augmentation := "declare module 'fs' {\n    import * as NodeBuffer from 'buffer';\n" +
		"    export const taken: typeof NodeBuffer.Buffer;\n}\nexport {};\n"
	expectNodeNameReach(test, runNodeNamespaceIn(test, nodeNamespaceProject("",
		nodeNamespaceTypes(nodeNamespaceModernTypes), map[string]string{nodeNamespaceSubject: augmentation},
	), nodeNamespaceSubject), "requireNodePrefix", nodeNameUnread)
	expectNodeNameReach(test, rule_testing.Run(test, ImportRequireNodeNamespace, "source/Thing.ts",
		"import * as NodeFileSystem from 'fs';\nexport const taken = NodeFileSystem.readFileSync;\n"),
		"requireNodePrefix", nodeNameUnread)
}

// The program fingerprint holds each import that gets no fix and why, so what moves a verdict moves it: a package or a
// mapped file of the name, and types that stop declaring the `node:` one. Where every import can be rewritten already,
// another import of a built-in moves nothing, and neither does a package of another name.
func TestImportRequireNodeNamespaceFingerprintsWhatGetsNoFix(test *testing.T) {
	test.Parallel()
	source := "import * as NodeBuffer from 'buffer';\nimport * as NodeFileSystem from 'fs';\n" +
		"import * as NodePathPosix from 'path/posix';\n" +
		"export const taken = [NodeBuffer.Buffer, NodeFileSystem.readFileSync, NodePathPosix.sep];\n"
	fingerprintOf := func(paths string, others ...map[string]string) [sha256.Size]byte {
		files := nodeNamespaceProject(paths, append(others, map[string]string{nodeNamespaceSubject: source})...)
		return programFingerprintGiven(test, ImportRequireNodeNamespace, files, nodeNamespaceSubject,
			rule.Configured(ImportRequireNodeNamespaceOptions{EveryNodeImport: true}))
	}
	modernTypes := nodeNamespaceTypes(nodeNamespaceModernTypes)
	fixed := fingerprintOf("", modernTypes)
	packaged := fingerprintOf("", modernTypes, nodeNamespaceBufferPackage)
	seen := map[[sha256.Size]byte]string{fixed: "every import fixed", packaged: "a buffer package"}
	fileSystemPackage := map[string]string{"node_modules/fs/index.d.ts": "export {};\n"}
	for _, row := range []struct {
		name        string
		fingerprint [sha256.Size]byte
	}{
		{"an fs package", fingerprintOf("", modernTypes, fileSystemPackage)},
		{"a path/posix package", fingerprintOf("", modernTypes,
			map[string]string{"node_modules/path/posix.d.ts": "export {};\n"})},
		{"both packages", fingerprintOf("", modernTypes, nodeNamespaceBufferPackage, fileSystemPackage)},
		{"types with no node: names", fingerprintOf("", nodeNamespaceTypes(nodeNamespaceOldTypes))},
	} {
		if other, isSeen := seen[row.fingerprint]; isSeen {
			test.Errorf("%s has the fingerprint of %s", row.name, other)
		}
		seen[row.fingerprint] = row.name
	}
	if fingerprintOf(nodeNamespaceOwnBufferPaths, modernTypes, nodeNamespaceOwnBuffer) == fixed {
		test.Error("mapping the name to a file left the fingerprint as it was")
	}
	if fingerprintOf("", modernTypes, map[string]string{
		"source/Other.ts":              source,
		"node_modules/left/index.d.ts": "export {};\n",
	}) != fixed {
		test.Error("an import that can be rewritten, or a package of another name, moved the fingerprint")
	}
	if fingerprintOf("", modernTypes, nodeNamespaceBufferPackage, map[string]string{
		"source/Later.ts": "export const later = () => import('buffer');\n",
	}) != packaged {
		test.Error("an import() of the name, which the rule never reports, moved the fingerprint")
	}
}
