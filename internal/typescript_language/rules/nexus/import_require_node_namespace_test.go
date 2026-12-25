package nexus

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

func TestImportRequireNodeNamespaceFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name    string
		source  string
		wantIds []string
	}{
		{
			name:    "default import of a built-in",
			source:  "import fs from 'node:fs';\n",
			wantIds: []string{"requireNamespaceImport"},
		},
		{
			name:    "named import of a built-in",
			source:  "import { readFileSync } from 'node:fs';\n",
			wantIds: []string{"requireNamespaceImport"},
		},
		{
			name:    "namespace import with a lowercase alias",
			source:  "import * as fs from 'node:fs';\n",
			wantIds: []string{"requireCorrectAlias"},
		},
		{
			name:    "namespace import missing the node prefix",
			source:  "import * as NodeFileSystem from 'fs';\n",
			wantIds: []string{"requireNodePrefix"},
		},
		{
			// Two independent defects on one line. Both must be reported: returning after the
			// first would hide the second until the first was fixed and the gate run again.
			name:    "missing prefix and wrong alias together",
			source:  "import * as fs from 'fs';\n",
			wantIds: []string{"requireNodePrefix", "requireCorrectAlias"},
		},
		{
			name:    "underscored module name expands to PascalCase",
			source:  "import * as cp from 'node:child_process';\n",
			wantIds: []string{"requireCorrectAlias"},
		},
		{
			name:    "subpath export has its own alias",
			source:  "import * as fsp from 'node:fs/promises';\n",
			wantIds: []string{"requireCorrectAlias"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ImportRequireNodeNamespace, "probe.ts", testCase.source)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

func TestImportRequireNodeNamespaceStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{
			name:   "canonical namespace import",
			source: "import * as NodeFileSystem from 'node:fs';\n",
		},
		{
			name:   "expanded abbreviation",
			source: "import * as NodeOperatingSystem from 'node:os';\n",
		},
		{
			name:   "underscored module, correct alias",
			source: "import * as NodeChildProcess from 'node:child_process';\n",
		},
		{
			name:   "subpath export, correct alias",
			source: "import * as NodeFileSystemPromises from 'node:fs/promises';\n",
		},
		{
			// The rule must discriminate, not merely detect. A package that happens to be named
			// like a built-in is not one, and a default import of it is ordinary code.
			name:   "a third-party package is not a built-in",
			source: "import react from 'react';\n",
		},
		{
			name:   "a relative import is not a built-in",
			source: "import { thing } from './local-module';\n",
		},
		{
			// "path-browserify" starts with "path" but is not "path".
			name:   "a package whose name begins with a built-in",
			source: "import pathBrowserify from 'path-browserify';\n",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ImportRequireNodeNamespace, "probe.ts", testCase.source)
			rule_testing.ExpectClean(test, result)
		})
	}
}

func TestExpectedAlias(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"node:fs":             "NodeFileSystem",
		"fs":                  "NodeFileSystem",
		"node:path":           "NodePath",
		"node:child_process":  "NodeChildProcess",
		"node:os":             "NodeOperatingSystem",
		"node:v8":             "NodeV8",
		"node:fs/promises":    "NodeFileSystemPromises",
		"node:worker_threads": "NodeWorkerThreads",
	}
	for source, want := range cases {
		if got := expectedAlias(source); got != want {
			test.Errorf("expectedAlias(%q) = %q, want %q", source, got, want)
		}
	}
}

// The fix rewrites the module specifier, and until now nothing checked what it wrote.
//
// This rule was the first one ported and it carries an autofix, but every fixture asserted message
// ids alone. Corrupting the replacement text so the fix produced `'CORRUPTED:fs'` instead of
// `'node:fs'` left the whole suite green: a rewrite that breaks every import it touches, invisible
// to the tests. A fix is the one part of a rule that changes source, so it is the one part where an
// id assertion proves the least.
func TestTheNodePrefixFixWritesTheSpecifierItPromises(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTyped(test, ImportRequireNodeNamespace, "app/Probe.ts",
		"import * as NodeFileSystem from 'fs';\n")

	rule_testing.ExpectFindings(test, result, "requireNodePrefix")
	rule_testing.ExpectFixedSource(test, result,
		"import * as NodeFileSystem from 'node:fs';\n")
}

// TestImportRequireNodeNamespaceNamesTheModuleAndPointsWhereTheOriginalDoes asserts each arm's whole
// message and span against the TypeScript original.
//
// Three defects, found by comparing with ESLint. The namespace message carried a hardcoded example,
// "import * as NodeFileSystem from 'node:fs'", so `import NodePath from 'node:path'` was told to
// import the wrong module under the wrong alias; the original interpolates the module and its
// expected alias. The alias message dropped the expected and actual names the original gives ("must
// be 'NodeFileSystemPromises', got 'NodeFileSystem'"). And the alias finding pointed at the alias
// name where the original reports the whole `* as alias` specifier, column 13 against 8, while the
// prefix finding pointed at the specifier where the original reports the declaration.
func TestImportRequireNodeNamespaceNamesTheModuleAndPointsWhereTheOriginalDoes(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name     string
		source   string
		wantId   string
		wantText string
		wantSpan string
	}{
		{"a default import names its own module and alias",
			"import NodePath from 'node:path';\n",
			"requireNamespaceImport",
			"Node built-in 'node:path' must use a namespace import, so every call site says which module " +
				"it came from. Use: import * as NodePath from 'node:path'",
			"import NodePath from 'node:path';"},
		{"an alias names what it should be and what it is",
			"import * as NodeFileSystem from 'node:fs/promises';\n",
			"requireCorrectAlias",
			"Node namespace alias must be 'NodeFileSystemPromises', got 'NodeFileSystem'. The alias is the " +
				"Node-prefixed expansion of the module, so a reader forty lines down knows what they are " +
				"looking at without finding the import. Use: import * as NodeFileSystemPromises from " +
				"'node:fs/promises'",
			"* as NodeFileSystem"},
		{"a missing prefix names the module",
			"import * as NodeChildProcess from 'child_process';\n",
			"requireNodePrefix",
			"Node built-in 'child_process' must use the 'node:' prefix, which says the module is Node's " +
				"rather than a package that happens to share its name. Use: import * as NodeChildProcess " +
				"from 'node:child_process'",
			"import * as NodeChildProcess from 'child_process';"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			result := rule_testing.RunTyped(test, ImportRequireNodeNamespace, "probe.ts", testCase.source)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("want 1 finding, got %d", len(result.Diagnostics))
			}
			diagnostic := result.Diagnostics[0]
			if diagnostic.Message.Id != testCase.wantId {
				test.Errorf("message id is %q, want %q", diagnostic.Message.Id, testCase.wantId)
			}
			if diagnostic.Message.Description != testCase.wantText {
				test.Errorf("description is\n%q\nwant\n%q", diagnostic.Message.Description, testCase.wantText)
			}
			if span := testCase.source[diagnostic.Range.Pos():diagnostic.Range.End()]; span != testCase.wantSpan {
				test.Errorf("the finding covers %q, want %q", span, testCase.wantSpan)
			}
		})
	}
}

// runEveryNodeImport runs the rule with everyNodeImport on, the reading every fixture below exercises.
func runEveryNodeImport(test *testing.T, fileName string, source string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunWithOptions(test, ImportRequireNodeNamespace, fileName, source,
		ImportRequireNodeNamespaceOptions{EveryNodeImport: true})
}

// TestEveryNodeImportFires holds the wider reading: every "node:" specifier is a built-in, so the
// modules that exist only with the prefix and every subpath are held to the namespace form.
func TestEveryNodeImportFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name    string
		source  string
		wantIds []string
	}{
		{
			// `node:test` exists only with the prefix, so no list of bare names holds it. The prefix
			// is what makes it a built-in.
			name:    "named import from a prefix-only module",
			source:  "import { describe } from 'node:test';\n",
			wantIds: []string{"requireNamespaceImport"},
		},
		{
			name:    "default import from a prefix-only module",
			source:  "import sqlite from 'node:sqlite';\n",
			wantIds: []string{"requireNamespaceImport"},
		},
		{
			name:    "wrong alias on the strict assert subpath",
			source:  "import * as assert from 'node:assert/strict';\n",
			wantIds: []string{"requireCorrectAlias"},
		},
		{
			name:    "named import from a subpath",
			source:  "import { join } from 'node:path/posix';\n",
			wantIds: []string{"requireNamespaceImport"},
		},
		{
			name:    "wrong alias on a prefix-only subpath",
			source:  "import * as Wrong from 'node:test/reporters';\n",
			wantIds: []string{"requireCorrectAlias"},
		},
		{
			// A bare subpath Node also loads is a built-in, and is told to take the prefix.
			name:    "bare subpath missing the node prefix",
			source:  "import * as NodePathPosix from 'path/posix';\n",
			wantIds: []string{"requireNodePrefix"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runEveryNodeImport(test, "probe.ts", testCase.source)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// TestEveryNodeImportStaysSilent holds the wider reading to the imports it must accept.
func TestEveryNodeImportStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{
			name:   "prefix-only module, correct alias",
			source: "import * as NodeTest from 'node:test';\n",
		},
		{
			// The strict subpath takes the module's own alias rather than NodeAssertStrict.
			name:   "strict assert under NodeAssert",
			source: "import * as NodeAssert from 'node:assert/strict';\n",
		},
		{
			name:   "prefix-only subpath, correct alias",
			source: "import * as NodeTestReporters from 'node:test/reporters';\n",
		},
		{
			// A bare `test` is a package, not Node's: only the prefix makes it a built-in.
			name:   "a bare name Node loads only with the prefix",
			source: "import { describe } from 'test';\n",
		},
		{
			// `buffer/` is how code asks for the npm package rather than Node's module.
			name:   "a bare path under a built-in's name is a package",
			source: "import { Buffer } from 'buffer/';\n",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runEveryNodeImport(test, "probe.ts", testCase.source)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestEveryNodeImportIsOffByDefault holds the rule without the option to the reading it has always
// had: what only everyNodeImport reads stays silent, and a named or default import of a listed module
// is reported with no fix.
func TestEveryNodeImportIsOffByDefault(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name    string
		source  string
		wantIds []string
	}{
		{"a prefix-only module", "import { describe } from 'node:test';\ndescribe('suite', () => {});\n", nil},
		{"a subpath off the list", "import * as Wrong from 'node:test/reporters';\n", nil},
		{"the strict assert subpath", "import assert from 'node:assert/strict';\nassert.equal(1, 1);\n", nil},
		{"a bare subpath off the list", "import * as NodePathPosix from 'path/posix';\n", nil},
		{"a listed module's named import, unfixed",
			"import { readFileSync } from 'node:fs';\nreadFileSync('a');\n",
			[]string{"requireNamespaceImport"}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ImportRequireNodeNamespace, "probe.ts", testCase.source)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			for _, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Errorf("the finding carries a fix writing %q, want none without everyNodeImport",
						diagnostic.Fixes[0].Text)
				}
			}
		})
	}
}

// TestExpectedAliasOfEveryNodeImport holds the aliases only the wider reading reaches: the modules
// that exist only with the prefix, and each subpath as Node plus each segment's expansion.
func TestExpectedAliasOfEveryNodeImport(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"node:test":           "NodeTest",
		"node:sqlite":         "NodeSqlite",
		"node:sea":            "NodeSea",
		"node:assert/strict":  "NodeAssert",
		"assert/strict":       "NodeAssert",
		"node:path/posix":     "NodePathPosix",
		"node:util/types":     "NodeUtilTypes",
		"node:stream/web":     "NodeStreamWeb",
		"node:test/reporters": "NodeTestReporters",
		// Each promises subpath keeps the alias we already write.
		"node:stream/promises": "NodeStreamPromises",
		"node:timers/promises": "NodeTimersPromises",
		"node:dns/promises":    "NodeDnsPromises",
	}
	for source, want := range cases {
		if got := expectedAlias(source); got != want {
			test.Errorf("expectedAlias(%q) = %q, want %q", source, got, want)
		}
	}
}

// TestTheNamespaceFixReRootsEveryUse asserts what the named-import fix writes: one namespace import,
// and every use of each name re-rooted at it, so the file still resolves every name after the fix.
// The harness parses each fix's output as it runs, so a rewrite that breaks the syntax fails here.
func TestTheNamespaceFixReRootsEveryUse(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name      string
		fileName  string
		source    string
		wantFixed string
	}{
		{"two names from node:test",
			"app/Probe.Test.ts",
			"import { describe, test } from 'node:test';\n\n" +
				"describe('suite', () => {\n\ttest('case', () => {});\n});\n",
			"import * as NodeTest from 'node:test';\n\n" +
				"NodeTest.describe('suite', () => {\n\tNodeTest.test('case', () => {});\n});\n"},
		{"a shorthand property keeps its key",
			"probe.ts",
			"import { describe } from 'node:test';\nconst suite = { describe };\n",
			"import * as NodeTest from 'node:test';\nconst suite = { describe: NodeTest.describe };\n"},
		{"an aliased name is re-rooted at the name it imports",
			"probe.ts",
			"import { describe as group } from 'node:test';\ngroup('suite', () => {});\n",
			"import * as NodeTest from 'node:test';\nNodeTest.describe('suite', () => {});\n"},
		{"property names spelled like the import are left alone",
			"probe.ts",
			"import { join } from 'node:path';\nconst options = { join: 1 };\noptions.join;\njoin('a', 'b');\n",
			"import * as NodePath from 'node:path';\nconst options = { join: 1 };\noptions.join;\nNodePath.join('a', 'b');\n"},
		{"a type-only import becomes a type-only namespace",
			"probe.ts",
			"import type { TestContext } from 'node:test';\nfunction run(context: TestContext) {}\n",
			"import type * as NodeTest from 'node:test';\nfunction run(context: NodeTest.TestContext) {}\n"},
		{"a bare spelling gains the prefix in the same fix",
			"probe.ts",
			"import { readFileSync } from 'fs';\nreadFileSync('a');\n",
			"import * as NodeFileSystem from 'node:fs';\nNodeFileSystem.readFileSync('a');\n"},
		{"a second import of a namespace already bound folds into it",
			"probe.ts",
			"import * as NodeTest from 'node:test';\nimport type { TestContext } from 'node:test';\n" +
				"NodeTest.test('case', (context: TestContext) => {});\n",
			"import * as NodeTest from 'node:test';\n" +
				"NodeTest.test('case', (context: NodeTest.TestContext) => {});\n"},
		{"strict assert's members re-root",
			"probe.ts",
			"import assert from 'node:assert/strict';\nassert.ok(value);\nassert.equal(1, 1);\nassert.deepEqual(a, b, 'said');\n",
			"import * as NodeAssert from 'node:assert/strict';\nNodeAssert.ok(value);\nNodeAssert.equal(1, 1);\n" +
				"NodeAssert.deepEqual(a, b, 'said');\n"},
		{"a property named like strict assert is left alone",
			"probe.ts",
			"import assert from 'node:assert/strict';\nconst checks = { assert: 1 };\nchecks.assert;\nassert.ok(checks);\n",
			"import * as NodeAssert from 'node:assert/strict';\nconst checks = { assert: 1 };\nchecks.assert;\nNodeAssert.ok(checks);\n"},
		{"strict assert folds into the namespace already imported",
			"probe.ts",
			"import * as NodeAssert from 'node:assert/strict';\nimport assert from 'node:assert/strict';\n" +
				"assert.ok(NodeAssert.equal);\n",
			"import * as NodeAssert from 'node:assert/strict';\nNodeAssert.ok(NodeAssert.equal);\n"},
		{"a value import folds into a type-only namespace and lifts it to a value import",
			"probe.ts",
			"import { describe, test } from 'node:test';\nimport type * as NodeTest from 'node:test';\n" +
				"describe('suite', () => {\n\ttest('case', (context: NodeTest.TestContext) => {});\n});\n",
			"import * as NodeTest from 'node:test';\n" +
				"NodeTest.describe('suite', () => {\n\tNodeTest.test('case', (context: NodeTest.TestContext) => {});\n});\n"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, ImportRequireNodeNamespace, testCase.fileName,
				testCase.source, ImportRequireNodeNamespaceOptions{EveryNodeImport: true})
			rule_testing.ExpectFindings(test, result, "requireNamespaceImport")
			rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
		})
	}
}

// TestTheNamespaceFixIsRefusedWhereANameCouldMeanSomethingElse asserts each finding the fix must not
// touch is still reported, with no fix. The uses are found by name, so every shape where a name could
// mean something other than the import has to refuse rather than rewrite.
func TestTheNamespaceFixIsRefusedWhereANameCouldMeanSomethingElse(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name     string
		fileName string
		source   string
	}{
		{"the alias is already bound",
			"probe.ts",
			"import { describe } from 'node:test';\nconst NodeTest = 1;\ndescribe('suite', () => {});\n"},
		{"a name is re-exported",
			"probe.ts",
			"import { describe } from 'node:test';\nexport { describe };\n"},
		{"a name is the default export",
			"probe.ts",
			"import { describe } from 'node:test';\nexport default describe;\n"},
		{"a use is written to",
			"probe.ts",
			"import { describe } from 'node:test';\ndescribe++;\n"},
		{"a local shadows the name",
			"probe.ts",
			"import { test } from 'node:test';\nfunction run(test: number) {\n\treturn test;\n}\n"},
		{"a default beside named imports",
			"probe.ts",
			"import run, { test } from 'node:test';\ntest('case', () => {});\nrun();\n"},
		{"a default import is never the namespace",
			"probe.ts",
			"import fs from 'node:fs';\nfs.readFileSync('a');\n"},
		{"the default of plain assert is not the strict one the probe covers",
			"probe.ts",
			"import assert from 'node:assert';\nassert.equal(1, 1);\n"},
		{"strict assert called directly, since its default is not the namespace's ok",
			"probe.ts",
			"import assert from 'node:assert/strict';\nassert(value);\nassert.equal(1, 1);\n"},
		{"strict assert passed as a value",
			"probe.ts",
			"import assert from 'node:assert/strict';\nrun(assert);\n"},
		{"strict assert spread",
			"probe.ts",
			"import assert from 'node:assert/strict';\nconst copy = { ...assert };\n"},
		{"strict assert member the probe did not check",
			"probe.ts",
			"import assert from 'node:assert/strict';\nassert.unchecked(1);\n"},
		{"strict assert member written",
			"probe.ts",
			"import assert from 'node:assert/strict';\nassert.equal = other;\n"},
		{"strict assert member written through a cast",
			"probe.ts",
			"import assert from 'node:assert/strict';\n(assert.equal as unknown) = other;\n"},
		{"a named import written through a cast",
			"probe.ts",
			"import { describe } from 'node:test';\n(describe as unknown) = other;\n"},
		{"strict assert member deleted",
			"probe.ts",
			"import assert from 'node:assert/strict';\ndelete assert.equal;\n"},
		{"strict assert with its alias already bound",
			"probe.ts",
			"import assert from 'node:assert/strict';\nconst NodeAssert = 1;\nassert.equal(1, 1);\n"},
		{"strict assert shadowed",
			"probe.ts",
			"import assert from 'node:assert/strict';\nfunction check(assert: unknown) {}\nassert.equal(1, 1);\n"},
		{"strict assert re-exported",
			"probe.ts",
			"import assert from 'node:assert/strict';\nexport { assert };\n"},
		{"the alias names a global the import would shadow",
			"probe.ts",
			"import { describe } from 'node:test';\nNodeTest.run();\n"},
		{"a lowercase JSX tag is an intrinsic element, not the import",
			"probe.tsx",
			"import { test } from 'node:test';\nconst element = <test />;\ntest('case', () => {});\n"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runEveryNodeImport(test, testCase.fileName, testCase.source)
			var namespaceFindings int
			for _, diagnostic := range result.Diagnostics {
				if diagnostic.Message.Id != "requireNamespaceImport" {
					continue
				}
				namespaceFindings++
				if len(diagnostic.Fixes) != 0 {
					test.Errorf("the finding carries a fix writing %q, want none", diagnostic.Fixes[0].Text)
				}
			}
			if namespaceFindings == 0 {
				test.Fatalf("want a requireNamespaceImport finding, got %v", result.MessageIds())
			}
		})
	}
}

// The fix writes one line over the whole import, so it's held for a comment in the import, whether or not the names are
// used, and lands past one that stays.
func TestTheNamespaceFixIsHeldForACommentInItsImport(test *testing.T) {
	test.Parallel()

	for name, row := range map[string]struct {
		source      string
		wouldDelete []string
	}{
		"beside a name in use": {
			"import {\n    join, // why this one\n    resolve,\n} from 'node:path';\njoin('a', resolve('b'));\n",
			[]string{"// why this one"},
		},
		"beside a name nobody uses": {
			"import {\n    join, // why this one\n    resolve,\n} from 'node:path';\n", []string{"// why this one"},
		},
		"two of them": {
			"import { /* first */ join /* second */ } from 'node:path';\n", []string{"/* first */", "/* second */"},
		},
		"before `from`": {"import { join } /* why */ from 'node:path';\njoin('a');\n", []string{"/* why */"}},
		"on lines the import leaves": {
			"// why\nimport { join } from 'node:path'; // why not\njoin(/* the first */ 'a');\n", nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runEveryNodeImport(test, "probe.ts", row.source)
			rule_testing.ExpectFindings(test, result, "requireNamespaceImport")
			finding := result.Diagnostics[0]
			if !slices.Equal(finding.WouldDelete, row.wouldDelete) ||
				(len(finding.Fixes) == 0) != (len(row.wouldDelete) > 0) {
				test.Errorf("the fix is held for %q with %d edits left, want %q", finding.WouldDelete,
					len(finding.Fixes), row.wouldDelete)
			}
		})
	}
}

// TestTwoImportsOfOneModuleNeverFixInOnePass asserts that the fixes for two declarations of one module
// overlap, so the fix pass applies one per pass. Each alone writes `import * as NodeTest`, and both
// landing together would bind the alias twice in a file that still parses.
//
// The first import's name has no use, so its fix alone covers only its own line and would not reach
// the second's: the overlap here comes from the widening and from nothing else.
func TestTwoImportsOfOneModuleNeverFixInOnePass(test *testing.T) {
	test.Parallel()

	result := runEveryNodeImport(test, "probe.ts",
		"import { describe } from 'node:test';\nimport { test } from 'node:test';\n"+
			"test('case', () => {});\n")
	rule_testing.ExpectFindings(test, result, "requireNamespaceImport", "requireNamespaceImport")
	if len(result.Diagnostics[0].Fixes) != 1 || len(result.Diagnostics[1].Fixes) != 1 {
		test.Fatalf("want one fix on each finding")
	}
	first, second := result.Diagnostics[0].Fixes[0].Range, result.Diagnostics[1].Fixes[0].Range
	if first.End() <= second.Pos() || second.End() <= first.Pos() {
		test.Errorf("the fixes cover [%d,%d) and [%d,%d), which do not overlap, so both could land in one pass",
			first.Pos(), first.End(), second.Pos(), second.End())
	}
}

// strictAssertRecording is testdata/import_require_node_namespace/strict_assert_probe.json: what Node
// answered when asked, by hand, how `node:assert/strict`'s default export compares with its namespace.
type strictAssertRecording struct {
	Node                 string                                `json:"node"`
	Command              string                                `json:"command"`
	DefaultIsNamespaceOk bool                                  `json:"defaultIsNamespaceOk"`
	Members              map[string]strictAssertRecordedMember `json:"members"`
}

// strictAssertRecordedMember is whether a member is the same object on the default and the namespace.
type strictAssertRecordedMember struct {
	Identical bool `json:"identical"`
}

// TestStrictAssertMembersAreTheRecordedOnes holds the strict assert fix to what Node answered rather
// than to what the code claims. The recording is made by hand, with the script beside it, so no test
// starts Node. strictAssertMembers must be exactly the members the recording shows identical: one
// added to the code without a recording fails here, and so does one the recording shows differing.
func TestStrictAssertMembersAreTheRecordedOnes(test *testing.T) {
	test.Parallel()

	raw, readError := os.ReadFile(
		filepath.Join("testdata", "import_require_node_namespace", "strict_assert_probe.json"),
	)
	if readError != nil {
		test.Fatalf("reading the recording: %v", readError)
	}
	var recording strictAssertRecording
	if decodeError := json.Unmarshal(raw, &recording); decodeError != nil {
		test.Fatalf("decoding the recording: %v", decodeError)
	}
	if recording.Node == "" || recording.Command == "" || len(recording.Members) == 0 {
		// An empty recording would agree with an empty table, the vacuous pass this test exists to refuse.
		test.Fatalf("the recording names no Node version, command or members")
	}

	recordedIdentical := []string{}
	for member, recorded := range recording.Members {
		if recorded.Identical {
			recordedIdentical = append(recordedIdentical, member)
		}
	}
	inCode := slices.Collect(maps.Keys(strictAssertMembers))
	slices.Sort(recordedIdentical)
	slices.Sort(inCode)
	if !slices.Equal(inCode, recordedIdentical) {
		test.Errorf("strictAssertMembers is\n%v\nbut Node %s answered identical for\n%v\nrun %s to record a change",
			inCode, recording.Node, recordedIdentical, recording.Command)
	}

	// A direct call refuses the fix because the default is not `ok`; a recording that said otherwise
	// would be a reason to look again, not a quiet change.
	if recording.DefaultIsNamespaceOk {
		test.Errorf(
			"Node %s answered that the default is the namespace's ok, which the fix assumes it is not",
			recording.Node,
		)
	}
}

// While a specifier isn't finished, what stands in its place is any expression, and names no module.
func TestImportRequireNodeNamespaceWaitsForASpecifier(test *testing.T) {
	test.Parallel()
	for _, source := range []string{"import { Buffer } from buffer/';\n", "import * as Path from path;\n"} {
		test.Run(source, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.Run(test, ImportRequireNodeNamespace, "/repository/source/Thing.ts", source))
		})
	}
}
