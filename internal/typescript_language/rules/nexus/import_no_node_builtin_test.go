package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// nodeBuiltinSubject is the file the cases judge, a module of the product.
const nodeBuiltinSubject = "source/settings/Settings.ts"

// nodeBuiltinNexusFile is where the fixture's `paths` map `@nexus/source/file-system/File`.
const nodeBuiltinNexusFile = "libraries/nexus/source/file-system/File.ts"

// nodeBuiltinNexusPaths is the `paths` entry by which a project reaches nexus by its alias, as every Structure
// project does.
const nodeBuiltinNexusPaths = `"paths": { "@nexus/*": ["./libraries/nexus/*"] }`

// nodeBuiltinTsconfig is a project that maps nexus.
const nodeBuiltinTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		` + nodeBuiltinNexusPaths + `
	},
	"include": ["**/*.ts"]
}`

// nodeBuiltinNexusModule stands in for nexus's File: a failure comes back as a value.
const nodeBuiltinNexusModule = `
export type FileReadResult = { readonly outcome: 'Read'; readonly text: string } | { readonly outcome: 'Missing' };
export const File = {
    readText(path: string): FileReadResult {
        return path === '' ? { outcome: 'Missing' } : { outcome: 'Read', text: path };
    },
};
`

// nodeBuiltinCleanSubject is a subject that imports no built-in, for a case whose judged file is another.
const nodeBuiltinCleanSubject = "export const settings = 1;\n"

// nodeBuiltinStaticImport is a file that imports Node's file system the way we used to.
const nodeBuiltinStaticImport = "import * as NodeFileSystem from 'node:fs';\n" +
	"export const exists = NodeFileSystem.existsSync;\n"

// nodeBuiltinNexusOthers are nexus's other modules a message names, on disk beside File.
var nodeBuiltinNexusOthers = []string{"file-system/Directory", "file-system/Path", "system/Program", "system/Machine",
	"time/Clock", "encoding/Hash"}

// nodeBuiltinFiles is the fixture's program with source as the subject, nexus's File and the modules beside it among
// its files when withNexus says so.
func nodeBuiltinFiles(source string, withNexus bool) map[string]string {
	files := map[string]string{
		"tsconfig.json":    nodeBuiltinTsconfig,
		nodeBuiltinSubject: source,
	}
	if withNexus {
		files[nodeBuiltinNexusFile] = nodeBuiltinNexusModule
		for _, module := range nodeBuiltinNexusOthers {
			files["libraries/nexus/source/"+module+".ts"] = "export {};\n"
		}
	}
	return files
}

// nodeBuiltinCase is one source the rule reports, the message it reports it with, and the specifier it reports on.
type nodeBuiltinCase struct {
	name       string
	sourceText string
	wantId     string
	specifier  string
}

// nodeBuiltinReportedCases are each form a built-in is loaded by, with `node:fs`, then the other spellings: a bare
// name, a subpath, and a built-in nexus has no one module in place of.
func nodeBuiltinReportedCases() []nodeBuiltinCase {
	return []nodeBuiltinCase{
		{"static import", nodeBuiltinStaticImport, "fileSystemImport", "node:fs"},
		{"an import whose every name is an inline type",
			"import { type Stats } from 'node:fs';\nexport type FileStats = Stats;\n", "fileSystemImport", "node:fs"},
		{"a default import beside an inline type", "import NodeFileSystem, { type Stats } from 'node:fs';\n" +
			"export type FileStats = Stats;\nvoid NodeFileSystem;\n", "fileSystemImport", "node:fs"},
		{"an export whose every name is an inline type", "export { type Stats } from 'node:fs';\n",
			"fileSystemImport", "node:fs"},
		{"export from", "export { existsSync } from 'node:fs';\n", "fileSystemImport", "node:fs"},
		{"export star from", "export * from 'node:fs';\n", "fileSystemImport", "node:fs"},
		{"import equals require", "import NodeFileSystem = require('node:fs');\nvoid NodeFileSystem;\n",
			"fileSystemImport", "node:fs"},
		{"dynamic import", "export const fileSystem = import('node:fs');\n", "fileSystemImport", "node:fs"},
		{"require", "const fileSystem = require('node:fs');\nvoid fileSystem;\n", "fileSystemImport", "node:fs"},
		{"getBuiltinModule", "const fileSystem = process.getBuiltinModule('node:fs');\nvoid fileSystem;\n",
			"fileSystemImport", "node:fs"},
		{"bare path", "import * as NodePath from 'path';\nvoid NodePath;\n", "pathImport", "path"},
		{"bare path through require", "const NodePath = require('path');\nvoid NodePath;\n", "pathImport", "path"},
		{"node:fs/promises", "import * as NodeFileSystemPromises from 'node:fs/promises';\n" +
			"void NodeFileSystemPromises;\n", "fileSystemImport", "node:fs/promises"},
		{"bare fs/promises", "export { readFile } from 'fs/promises';\n", "fileSystemImport", "fs/promises"},
		{"child_process", "import * as NodeChildProcess from 'node:child_process';\nvoid NodeChildProcess;\n",
			"childProcessImport", "node:child_process"},
		{"getBuiltinModule of node:os",
			"const NodeOperatingSystem = process.getBuiltinModule('node:os');\nvoid NodeOperatingSystem;\n",
			"operatingSystemImport", "node:os"},
		{"a module only Node's prefix names", "import * as NodeTest from 'node:test';\nvoid NodeTest;\n",
			"nodeBuiltinImport", "node:test"},
	}
}

// A program whose nexus wraps Node reports a built-in in each form it is loaded by, on the specifier itself, with a
// message that names the module, and with no fix, since nexus's API is not Node's.
func TestImportNoNodeBuiltinReportsEachForm(test *testing.T) {
	test.Parallel()

	// The baseline first: a file that uses nexus's File is clean, so a finding below is the import's.
	baseline := "import { File } from '@nexus/source/file-system/File';\n" +
		"export const settings = File.readText('a');\n"
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(
		test, ImportNoNodeBuiltin, nodeBuiltinFiles(baseline, true), nodeBuiltinSubject,
	))

	for _, testCase := range nodeBuiltinReportedCases() {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test, ImportNoNodeBuiltin, nodeBuiltinFiles(testCase.sourceText, true), nodeBuiltinSubject,
			)
			rule_testing.ExpectFindings(test, result, testCase.wantId)
			finding := result.Diagnostics[0]
			if len(finding.Fixes) != 0 {
				test.Fatalf("expected no fix, since nexus's API is not Node's, got %d", len(finding.Fixes))
			}
			quoted := "'" + testCase.specifier + "'"
			if reported := result.SourceFile.Text()[finding.Range.Pos():finding.Range.End()]; reported != quoted {
				test.Errorf("expected the finding on the specifier %s, got %q", quoted, reported)
			}
			if !strings.Contains(finding.Message.Description, quoted) {
				test.Errorf("the message doesn't name %s: %q", quoted, finding.Message.Description)
			}
		})
	}
}

// Each message that names a replacement names nexus's module for it: File and Directory for the file system, in the
// words of import-no-forbidden-source's node:fs entry, Path for paths, Program for child processes, Clock for the
// performance timer, Machine and Directory.createTemporary for the operating system, and Hash for cryptography's
// hashes (#jdyqrh5), each a name ahra's nexus exports. A built-in with none still gets the general message.
func TestImportNoNodeBuiltinNamesTheReplacement(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		sourceText string
		wantId     string
		wantNames  []string
	}{
		{"the file system", nodeBuiltinStaticImport, "fileSystemImport",
			[]string{"'@nexus/source/file-system/File'", "'@nexus/source/file-system/Directory'"}},
		{"the file system's promises", "import * as Promises from 'fs/promises';\nvoid Promises;\n",
			"fileSystemImport", []string{"'@nexus/source/file-system/File'"}},
		{"paths", "import * as NodePath from 'node:path/posix';\nvoid NodePath;\n", "pathImport",
			[]string{"'@nexus/source/file-system/Path'", "`PortablePath`"}},
		{"child processes", "const NodeChildProcess = require('child_process');\nvoid NodeChildProcess;\n",
			"childProcessImport", []string{"'@nexus/source/system/Program'"}},
		{"the performance timer", "import * as NodePerfHooks from 'node:perf_hooks';\nvoid NodePerfHooks;\n",
			"performanceImport", []string{"`Clock.elapsedInMilliseconds()`", "'@nexus/source/time/Clock'",
				"`performance.now()`"}},
		{"the bare performance timer", "const NodePerfHooks = require('perf_hooks');\nvoid NodePerfHooks;\n",
			"performanceImport", []string{"'@nexus/source/time/Clock'"}},
		{"the operating system", "import * as NodeOperatingSystem from 'node:os';\nvoid NodeOperatingSystem;\n",
			"operatingSystemImport", []string{"`Machine`", "'@nexus/source/system/Machine'",
				"`Directory.createTemporary(prefix)`", "'@nexus/source/file-system/Directory'"}},
		{"cryptography", "import * as NodeCrypto from 'node:crypto';\nvoid NodeCrypto;\n", "cryptographyImport",
			[]string{"`Hash`", "'@nexus/source/encoding/Hash'", "`Hash.digest`",
				"`Hash.digestAsynchronously`", "`cohere-disable-next-line`"}},
		{"the bare cryptography module", "export { createHash } from 'crypto';\n", "cryptographyImport",
			[]string{"'@nexus/source/encoding/Hash'"}},
		{"the terminal, which nexus has no one module in place of",
			"import * as NodeTty from 'node:tty';\nvoid NodeTty;\n", "nodeBuiltinImport",
			[]string{"'node:tty'", "nexus wraps"}},
		{"a built-in with no one module in its place", "import * as NodeVm from 'node:vm';\nvoid NodeVm;\n",
			"nodeBuiltinImport", []string{"'node:vm'", "nexus wraps", "`cohere-disable-next-line`"}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test, ImportNoNodeBuiltin, nodeBuiltinFiles(testCase.sourceText, true), nodeBuiltinSubject,
			)
			rule_testing.ExpectFindings(test, result, testCase.wantId)
			for _, name := range testCase.wantNames {
				if !strings.Contains(result.Diagnostics[0].Message.Description, name) {
					test.Errorf("the message doesn't name %s: %q", name, result.Diagnostics[0].Message.Description)
				}
			}
		})
	}
}

// A message names a module only where the project's nexus has it. One that has File and not the module in a built-in's
// place has nothing to name yet, so the finding is the general one, and each message is judged by its own modules.
func TestImportNoNodeBuiltinNamesOnlyWhatNexusHas(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ builtin, lacks, wantId string }{
		{"node:fs", "file-system/Path", "fileSystemImport"},
		{"node:fs", "file-system/Directory", "nodeBuiltinImport"},
		{"node:path", "file-system/Path", "nodeBuiltinImport"},
		{"node:child_process", "system/Program", "nodeBuiltinImport"},
		{"node:perf_hooks", "time/Clock", "nodeBuiltinImport"},
		{"node:os", "system/Machine", "nodeBuiltinImport"},
		{"node:os", "file-system/Directory", "nodeBuiltinImport"},
		{"node:crypto", "encoding/Hash", "nodeBuiltinImport"},
	} {
		test.Run(row.builtin+" without "+row.lacks, func(test *testing.T) {
			test.Parallel()
			files := nodeBuiltinFiles("import * as Builtin from '"+row.builtin+"';\nvoid Builtin;\n", true)
			delete(files, "libraries/nexus/source/"+row.lacks+".ts")
			result := rule_testing.RunTypedFiles(test, ImportNoNodeBuiltin, files, nodeBuiltinSubject)
			rule_testing.ExpectFindings(test, result, row.wantId)
		})
	}
}

// A finding has to land on the line the author can suppress, so the remaining imports can carry a
// `cohere-disable-next-line` above them. A node's Pos() includes its leading comments, so anchoring on the
// declaration would put the finding on the first comment's line.
func TestImportNoNodeBuiltinReportsOnTheImportLine(test *testing.T) {
	test.Parallel()

	sourceText := "// Dependencies - Node\n" +
		"// Nexus has no wrapper for this one yet\n" +
		"import * as NodeVirtualMachine from 'node:vm';\n" +
		"void NodeVirtualMachine;\n"
	result := rule_testing.RunTypedFiles(test, ImportNoNodeBuiltin, nodeBuiltinFiles(sourceText, true),
		nodeBuiltinSubject)
	rule_testing.ExpectFindings(test, result, "nodeBuiltinImport")

	line, _ := scanner.GetECMALineAndByteOffsetOfPosition(result.SourceFile, result.Diagnostics[0].Range.Pos())
	const importLine = 2 // zero-based, so the third line
	if line != importLine {
		test.Fatalf("expected the finding on the import line (%d), got line %d", importLine+1, line+1)
	}
}

// A program whose nexus doesn't wrap Node has nothing to use instead, so it isn't judged: a project with no nexus,
// one whose nexus predates File, and one with no `paths` at all.
func TestImportNoNodeBuiltinJudgesOnlyWhereNexusWrapsNode(test *testing.T) {
	test.Parallel()

	// The baseline first: the same file in a program whose nexus wraps Node reports, so the silence below is the
	// program's.
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(
		test, ImportNoNodeBuiltin, nodeBuiltinFiles(nodeBuiltinStaticImport, true), nodeBuiltinSubject,
	), "fileSystemImport")

	withTsconfig := func(tsconfig string) func(source string) map[string]string {
		return func(source string) map[string]string {
			files := nodeBuiltinFiles(source, true)
			files["tsconfig.json"] = tsconfig
			return files
		}
	}
	programs := map[string]func(source string) map[string]string{
		"a program whose nexus predates File": func(source string) map[string]string {
			return nodeBuiltinFiles(source, false)
		},
		"a program whose paths don't map nexus": withTsconfig(strings.Replace(
			nodeBuiltinTsconfig, nodeBuiltinNexusPaths, `"paths": { "@project/*": ["./*"] }`, 1)),
		"a program with no paths at all": withTsconfig(strings.Replace(
			nodeBuiltinTsconfig, nodeBuiltinNexusPaths, `"noEmit": true`, 1)),
	}
	for name, program := range programs {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			for _, testCase := range nodeBuiltinReportedCases() {
				test.Run(testCase.name, func(test *testing.T) {
					test.Parallel()
					rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(
						test, ImportNoNodeBuiltin, program(testCase.sourceText), nodeBuiltinSubject,
					))
				})
			}
		})
	}
}

// Nexus wraps Node, so its own source imports Node by design: File itself, a module anywhere else in nexus, and a
// test of nexus's are never judged.
func TestImportNoNodeBuiltinSkipsNexusOwnSource(test *testing.T) {
	test.Parallel()

	// The baseline first: the same import in a module of the product reports, so the silence below is the path's.
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(
		test, ImportNoNodeBuiltin, nodeBuiltinFiles(nodeBuiltinStaticImport, true), nodeBuiltinSubject,
	), "fileSystemImport")

	for name, subject := range map[string]string{
		"File itself":                 nodeBuiltinNexusFile,
		"a module elsewhere in nexus": "libraries/nexus/source/system/Machine.ts",
		"a test of nexus's":           "libraries/nexus/source/system/tests/Machine.Test.ts",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := nodeBuiltinFiles(nodeBuiltinCleanSubject, true)
			files[subject] = nodeBuiltinStaticImport
			if subject == nodeBuiltinNexusFile {
				files[subject] = nodeBuiltinStaticImport + nodeBuiltinNexusModule
			}
			rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ImportNoNodeBuiltin, files, subject))
		})
	}

	// A folder whose name only begins like nexus's is not nexus.
	files := nodeBuiltinFiles(nodeBuiltinCleanSubject, true)
	neighbour := "libraries/nexus-project/source/Settings.ts"
	files[neighbour] = nodeBuiltinStaticImport
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, ImportNoNodeBuiltin, files, neighbour),
		"fileSystemImport")
}

// Nexus's own source is told by its path from the project root (#cqzwpnc): a project checked out under a folder named
// libraries/nexus judges its own file as a plain root does, and nexus's folder inside the root is still skipped.
func TestImportNoNodeBuiltinJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	planted := []string{"work/libraries/nexus/project"}
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, ImportNoNodeBuiltin, planted,
		nodeBuiltinFiles(nodeBuiltinStaticImport, true), nodeBuiltinSubject, rule.Given[rule.NoOptions]{}, true)
	nexusModule := "libraries/nexus/source/system/Machine.ts"
	files := nodeBuiltinFiles(nodeBuiltinCleanSubject, true)
	files[nexusModule] = nodeBuiltinStaticImport
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, ImportNoNodeBuiltin, planted, files, nexusModule,
		rule.Given[rule.NoOptions]{}, false)
}

// Only a specifier that names a built-in is reported. A string that only holds a module's name, a package whose
// name merely starts like one, a relative file and a specifier that isn't a literal are not.
func TestImportNoNodeBuiltinStaysSilent(test *testing.T) {
	test.Parallel()

	// The baseline first: the program reports a built-in, so the silence below is each source's.
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(
		test, ImportNoNodeBuiltin, nodeBuiltinFiles(nodeBuiltinStaticImport, true), nodeBuiltinSubject,
	), "fileSystemImport")

	for _, testCase := range []struct {
		name       string
		sourceText string
	}{
		{"a module's name as data", "export const name = 'node:fs';\n"},
		{"a test's expectation that names a module", "declare function expect(value: string): " +
			"{ toContain(part: string): void };\nconst text = 'x';\nexpect(text).toContain('node:path');\n"},
		{"a module's name in a template", "export const name = `node:fs`;\n"},
		{"react", "import * as React from 'react';\nvoid React;\n"},
		{"fsevents, a package whose name starts like fs", "import * as Events from 'fsevents';\nvoid Events;\n"},
		{"a package named like a built-in with a slash", "import * as Buffer from 'buffer/';\nvoid Buffer;\n"},
		{"a relative file", "import * as FileSystem from './fs';\nvoid FileSystem;\n"},
		{"a relative file through require", "const FileSystem = require('./path');\nvoid FileSystem;\n"},
		{"a computed dynamic import", "declare const where: string;\nexport const module = import(where);\n"},
		{"a computed getBuiltinModule", "declare const where: string;\n" +
			"export const module = process.getBuiltinModule(where);\n"},
		{"another object's getBuiltinModule", "declare const loader: { getBuiltinModule(name: string): unknown };\n" +
			"export const module = loader.getBuiltinModule('node:os');\n"},
		{"an export with no from", "const value = 'node:fs';\nexport { value };\n"},
		{"nexus's own module", "import { File } from '@nexus/source/file-system/File';\nvoid File;\n"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(
				test, ImportNoNodeBuiltin, nodeBuiltinFiles(testCase.sourceText, true), nodeBuiltinSubject,
			))
		})
	}
}

// A type-only form emits nothing, so it carries no Node dependency and is never reported: a third-party API typed by
// Node's own types (ws takes Node's request and socket) can only be typed that way. Each sits beside its value form,
// which reports, so the silence is the `type`'s.
func TestImportNoNodeBuiltinLeavesTypeOnlyForms(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name     string
		typeOnly string
		value    string
	}{
		{"a namespace import type, as ws's handler is typed",
			"import type * as NodeHttp from 'node:http';\nimport type * as NodeStream from 'node:stream';\n" +
				"export type UpgradeHandlerType = " +
				"(request: NodeHttp.IncomingMessage, socket: NodeStream.Duplex) => void;\n",
			"import * as NodeHttp from 'node:http';\nexport type RequestType = NodeHttp.IncomingMessage;\n"},
		{"a named import type", "import type { Stats } from 'node:fs';\nexport type FileStats = Stats;\n",
			"import { Stats } from 'node:fs';\nexport type FileStats = Stats;\n"},
		{"a default import type", "import type NodeFileSystem from 'node:fs';\n" +
			"export type FileSystem = typeof NodeFileSystem;\n",
			"import NodeFileSystem from 'node:fs';\nexport type FileSystem = typeof NodeFileSystem;\n"},
		{"an export type from", "export type { Stats } from 'node:fs';\n", "export { Stats } from 'node:fs';\n"},
		{"an export type star from", "export type * from 'node:fs';\n", "export * from 'node:fs';\n"},
		{"an import type require", "import type NodeFileSystem = require('node:fs');\n" +
			"export type FileSystem = typeof NodeFileSystem;\n",
			"import NodeFileSystem = require('node:fs');\nvoid NodeFileSystem;\n"},
		{"a typeof import type", "export type FileSystem = typeof import('node:fs');\n",
			"export const fileSystem = import('node:fs');\n"},
		{"an import type's member", "export type FileStats = import('node:fs').Stats;\n",
			"export const fileSystem = import('node:fs');\n"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(
				test, ImportNoNodeBuiltin, nodeBuiltinFiles(testCase.value, true), nodeBuiltinSubject,
			), importNoNodeBuiltinIdOf(testCase.value))
			rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(
				test, ImportNoNodeBuiltin, nodeBuiltinFiles(testCase.typeOnly, true), nodeBuiltinSubject,
			))
		})
	}
}

// importNoNodeBuiltinIdOf is the message a value form in TestImportNoNodeBuiltinLeavesTypeOnlyForms reports with: the
// file system's, or the general one for any other built-in.
func importNoNodeBuiltinIdOf(sourceText string) string {
	if strings.Contains(sourceText, "'node:fs'") {
		return "fileSystemImport"
	}
	return "nodeBuiltinImport"
}

// nodeBuiltinFingerprintOf is the rule's program fingerprint over a fixture, read through a probe that runs the rule's
// own ProgramFingerprint with the view the walk hands it.
func nodeBuiltinFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ImportNoNodeBuiltin
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = ImportNoNodeBuiltin.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, nodeBuiltinSubject)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// A project gaining nexus's File turns a file the rule passed into one it reports, with the file's own bytes
// unchanged, so the module's file is the cache's input: the fingerprint moves with it, and holds across an edit that
// can't change whether the program is judged.
func TestImportNoNodeBuiltinFingerprintsTheModuleItRequires(test *testing.T) {
	test.Parallel()
	before := nodeBuiltinFiles(nodeBuiltinStaticImport, false)
	after := nodeBuiltinFiles(nodeBuiltinStaticImport, true)

	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ImportNoNodeBuiltin, before, nodeBuiltinSubject))
	rule_testing.ExpectFindings(test,
		rule_testing.RunTypedFiles(test, ImportNoNodeBuiltin, after, nodeBuiltinSubject),
		"fileSystemImport")

	gained := nodeBuiltinFingerprintOf(test, after)
	if nodeBuiltinFingerprintOf(test, before) == gained {
		test.Error("the project gaining the module left the fingerprint unchanged, so a file's clean verdict " +
			"would replay")
	}
	edited := func(name string, contents string) map[string]string {
		files := nodeBuiltinFiles(nodeBuiltinStaticImport, true)
		files[name] = contents
		return files
	}
	for name, files := range map[string]map[string]string{
		"an edit to the subject":        edited(nodeBuiltinSubject, nodeBuiltinStaticImport+"\n"),
		"an edit to the module's text":  edited(nodeBuiltinNexusFile, nodeBuiltinNexusModule+"\n"),
		"another module of the project": edited("source/world/World.ts", "export const world = 1;\n"),
	} {
		if nodeBuiltinFingerprintOf(test, files) != gained {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}
