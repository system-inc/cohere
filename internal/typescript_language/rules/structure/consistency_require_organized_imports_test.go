package structure

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The corpus is written rather than imported, because this is one of our own rules and no oxc implementation exists.
// The headings and the merge are Kirk's rulings on #76rs2g8; the section mechanics, the directive, the comments and the
// fix's declines, were run against the ESLint twin before they were written down.
//
// A program's aliases come from its tsconfig, so every row runs in a program built under one. A row names its tree,
// and an empty tree is a Structure tree, the shape ahra and www declare.
//
// The tables live at package scope so TestConsistencyOrganizeImportsNeverRendersAnImportAcrossASideEffectImport
// can render every one of them.

// organizedTree is the tsconfig a fixture's program is built under, by the aliases its `paths` declare.
type organizedTree string

const (
	// structureTree declares what ahra's and www's Structure declares.
	structureTree organizedTree = ""
	// baseTree declares what api's Base declares.
	baseTree organizedTree = "Base"
	// connectedTree declares connected's aliases, `@connected/*` beyond the five.
	connectedTree organizedTree = "Connected"
	// noPathsTree declares no `paths` at all.
	noPathsTree organizedTree = "NoPaths"
)

// organizedTreeAliases are the aliases each tree's tsconfig declares.
var organizedTreeAliases = map[organizedTree][]string{
	structureTree: {"@structure", "@nexus", "@project", "@nexus-project"},
	baseTree:      {"@base", "@nexus", "@project", "@nexus-project"},
	connectedTree: {"@structure", "@nexus", "@project", "@connected"},
	noPathsTree:   {},
}

// organizedFixtureFile is the file every typed row is written as.
const organizedFixtureFile = "Component.tsx"

// organizedTsConfiguration is the tsconfig a tree's fixture is built under: the harness's own options, with `paths`
// mapping each alias to a folder of its name.
func organizedTsConfiguration(tree organizedTree) string {
	entries := []string{}
	for _, alias := range organizedTreeAliases[tree] {
		entries = append(entries, `"`+alias+`/*": ["./`+strings.TrimPrefix(alias, "@")+`/*"]`)
	}
	paths := ""
	if len(entries) > 0 {
		paths = `, "paths": {` + strings.Join(entries, ", ") + `}`
	}
	return `{"compilerOptions": {"strict": true, "target": "ES2022", "lib": ["ES2022"], "moduleDetection": "force", ` +
		`"types": [], "jsx": "preserve"` + paths + `}, "include": ["**/*.ts", "**/*.tsx"]}`
}

// runOrganized runs the rule on source in a program built under tree's tsconfig.
func runOrganized(test *testing.T, tree organizedTree, source string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, ConsistencyRequireOrganizedImports, map[string]string{
		organizedFixtureFile: source,
		"tsconfig.json":      organizedTsConfiguration(tree),
	}, organizedFixtureFile)
}

var organizedImportsFiringCases = []struct {
	name   string
	tree   organizedTree
	source string
	// reported is the exact source text the finding must span.
	reported string
}{
	{
		// react has no place of its own inside Platform: `next/link` sorts before it like any path.
		name:     "react written above a Platform path that sorts before it",
		source:   "// Dependencies - Platform\nimport React from 'react';\nimport a from 'next/link';\n\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		name:     "alphabetical inside a group",
		source:   "import b from 'zebra';\nimport a from 'alpha';\n\nexport const X = 1;\n",
		reported: "import b from 'zebra';",
	},
	{
		name:     "a single group with no header at all still needs one",
		source:   "import React from 'react';\n\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		name:     "a header naming a heading that does not exist",
		source:   "// Dependencies - Bogus\nimport React from 'react';\n\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		name:     "an old role header",
		source:   "// Dependencies - Frameworks\nimport React from 'react';\n\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		name:     "a bare Dependencies header is not a group header",
		source:   "// Dependencies\nimport React from 'react';\n\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		name:     "a directive with no trailing comment",
		source:   "'use client';\n\nimport React from 'react';\n\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		// The other side of telling the two directives apart: a server directive carrying the client comment is
		// wrong and reports.
		name:     "use server carrying the client comment",
		source:   "'use server'; // Uses client-only features\n\n// Dependencies - Platform\nimport React from 'react';\n\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		name:     "use server takes its own comment",
		source:   "'use server';\nimport React from 'react';\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		name:     "a type-only import beside the value import of its module",
		source:   "// Dependencies - Third-party\nimport type { T } from 'alpha';\nimport v from 'alpha';\n\nexport const X = 1;\n",
		reported: "import type { T } from 'alpha';",
	},
	{
		name:     "a statement written between two imports",
		source:   "// Dependencies - Platform\nimport React from 'react';\n\ninterface Thing { a: number }\n\n// Dependencies - Structure\nimport x from '@structure/source/utilities/A';\n\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		// Byte order would put `Zebra` first, since every capital sorts before every lowercase letter.
		name:     "a capitalised path written above a lowercase one that sorts before it",
		source:   "// Dependencies - Nexus\nimport { Zebra } from '@nexus/source/Zebra';\nimport { apple } from '@nexus/source/apple';\n\nexport const X = 1;\n",
		reported: "import { Zebra } from '@nexus/source/Zebra';",
	},
	{
		// The Structure tree declares no `@base/*`, so the import is a package like any other.
		name:     "an undeclared alias under a heading of its own name",
		source:   "// Dependencies - Base\nimport { Thing } from '@base/source/Thing';\n\nexport const X = 1;\n",
		reported: "import { Thing } from '@base/source/Thing';",
	},
	{
		name:     "with no paths, a nexus import under Nexus",
		tree:     noPathsTree,
		source:   "// Dependencies - Nexus\nimport { Thing } from '@nexus/source/Thing';\n\nexport const X = 1;\n",
		reported: "import { Thing } from '@nexus/source/Thing';",
	},
}

func TestConsistencyOrganizeImportsFires(test *testing.T) {
	test.Parallel()

	for _, testCase := range organizedImportsFiringCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runOrganized(test, testCase.tree, testCase.source)
			rule_testing.ExpectFindings(test, result, "importsNotOrganized")

			span := result.Diagnostics[0].Range
			got := result.SourceFile.Text()[span.Pos():span.End()]
			if got != testCase.reported {
				test.Fatalf("finding spans %q, want %q", got, testCase.reported)
			}
		})
	}
}

var organizedImportsSilentCases = []struct {
	name   string
	tree   organizedTree
	source string
}{
	{
		name:   "two headings already in canonical order",
		source: "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Structure\nimport x from '@structure/source/utilities/A';\n\nexport const X = 1;\n",
	},
	{
		// Platform sorts like every heading, so `next/link` sits above `react`.
		name:   "inside Platform, a path that sorts before react sits above it",
		source: "// Dependencies - Platform\nimport a from 'next/link';\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "two imports in one heading, already in ascending order",
		source: "// Dependencies - Third-party\nimport a from 'alpha';\nimport z from 'zebra';\n\nexport const X = 1;\n",
	},
	{
		// Case folded, `apple` comes before `Zebra`. Byte order would report this.
		name:   "a lowercase path above a capitalised one it sorts before",
		source: "// Dependencies - Nexus\nimport { apple } from '@nexus/source/apple';\nimport { Zebra } from '@nexus/source/Zebra';\n\nexport const X = 1;\n",
	},
	{
		name:   "use server already carrying the server comment",
		source: "'use server'; // Uses server-only features\n\n// Dependencies - Platform\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		// Only the first statement is a directive, which is what the language says too.
		name:   "a directive-shaped string below the imports is not a directive",
		source: "// Dependencies - Platform\nimport React from 'react';\n\n'use client';\n\nexport const X = 1;\n",
	},
	{
		name:   "a directive that already carries its comment",
		source: "'use client'; // Uses client-only features\n\n// Dependencies - Platform\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "a file description block between the directive and the headers",
		source: "'use client'; // Uses client-only features\n\n/*\n * What this file does.\n */\n\n// Dependencies - Platform\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "a comment a reader wrote above an import travels with it",
		source: "// Dependencies - Platform\n// why we need react\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "a disable comment above an import is preserved when a header sits above it",
		source: "// Dependencies - Platform\n// eslint-disable-next-line no-restricted-imports\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "a file with no imports has no section to organize",
		source: "export const X = 1;\n",
	},
	{
		name:   "a preamble comment above the section stays preamble",
		source: "// Copyright 2026\n\n// Dependencies - Platform\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "no blank line before the first statement after the section",
		source: "// Dependencies - Platform\nimport React from 'react';\nexport const X = 1;\n",
	},
	{
		name:   "every heading of a Structure tree in order",
		source: "// Dependencies - Platform\nimport NodePath from 'node:path';\n\n// Dependencies - Third-party\nimport lodash from 'lodash';\n\n// Dependencies - Nexus\nimport n from '@nexus/source/Thing';\n\n// Dependencies - Structure\nimport s from '@structure/source/Thing';\n\n// Dependencies - Nexus Project\nimport np from '@nexus-project/source/Thing';\n\n// Dependencies - Project\nimport p from '@project/source/Thing';\n\n// Dependencies - Local\nimport l from './Thing';\n\nexport const X = 1;\n",
	},
	{
		name:   "every heading of a Base tree in order",
		tree:   baseTree,
		source: "// Dependencies - Platform\nimport { WorkerEntrypoint } from 'cloudflare:workers';\n\n// Dependencies - Third-party\nimport { eq } from 'drizzle-orm';\n\n// Dependencies - Nexus\nimport { Thing } from '@nexus/source/Thing';\n\n// Dependencies - Base\nimport { BaseThing } from '@base/source/BaseThing';\n\n// Dependencies - Nexus Project\nimport { ApiWorkerSchema } from '@nexus-project/source/workers/api/ApiWorkerSchema';\n\n// Dependencies - Project\nimport { Settings } from '@project/source/Settings';\n\n// Dependencies - Local\nimport { Command } from './Command';\n\nexport const X = 1;\n",
	},
	{
		// connected declares `@connected/*` beside the four, and it heads its own imports after Project.
		name:   "a declared alias beyond the five under its own heading after Project",
		tree:   connectedTree,
		source: "// Dependencies - Structure\nimport { Button } from '@structure/source/components/Button';\n\n// Dependencies - Project\nimport { Settings } from '@project/Settings';\n\n// Dependencies - Connected\nimport { Feed } from '@connected/app/Feed';\n\n// Dependencies - Local\nimport { Thing } from './Thing';\n\nexport const X = 1;\n",
	},
	{
		name:   "an undeclared alias is Third-party",
		source: "// Dependencies - Third-party\nimport { BaseThing } from '@base/source/BaseThing';\nimport { eq } from 'drizzle-orm';\n\nexport const X = 1;\n",
	},
	{
		name:   "with no paths, every alias is Third-party",
		tree:   noPathsTree,
		source: "// Dependencies - Third-party\nimport { Thing } from '@nexus/source/Thing';\nimport { Button } from '@structure/source/Button';\n\nexport const X = 1;\n",
	},
	{
		// The product's nexus has a heading of its own, after the tree's Structure.
		name:   "the product nexus under Nexus Project, after Nexus",
		source: "// Dependencies - Nexus\nimport { BaseFoundationSchema } from '@nexus/source/base/BaseFoundationSchema';\n\n// Dependencies - Nexus Project\nimport { ApiWorkerSchema } from '@nexus-project/source/workers/api/ApiWorkerSchema';\n\nexport const X = 1;\n",
	},
	{
		name:   "a relative path through a nexus folder is Local",
		source: "// Dependencies - Local\nimport { Thing } from '../../libraries/nexus/source/Thing';\n\nexport const X = 1;\n",
	},
	{
		name:   "react-dom/client is Platform",
		source: "// Dependencies - Platform\nimport { createRoot } from 'react-dom/client';\n\nexport const X = 1;\n",
	},
	{
		name:   "a merged statement with a type name inline",
		source: "// Dependencies - Structure\nimport { AnimatedButton, type AnimatedButtonProperties } from '@structure/source/components/AnimatedButton';\n\nexport const X = 1;\n",
	},
	{
		// Under verbatimModuleSyntax `import { type A }` alone still loads the module, so the statement form stays.
		name:   "a lone import type stays as it is",
		source: "// Dependencies - Third-party\nimport type { T } from 'alpha';\n\nexport const X = 1;\n",
	},
	{
		// `import * as N, { a }` is a syntax error.
		name:   "a namespace import beside a named one stays two statements",
		source: "// Dependencies - Third-party\nimport * as Alpha from 'alpha';\nimport { a } from 'alpha';\n\nexport const X = 1;\n",
	},
	{
		// `import type D, { a }` is TS1363, and a clause binds one default.
		name:   "a type default beside a value default stays two statements",
		source: "// Dependencies - Third-party\nimport type BetterSqlite3 from 'better-sqlite3';\nimport Database from 'better-sqlite3';\n\nexport const X = 1;\n",
	},
	{
		name:   "two value defaults stay two statements",
		source: "// Dependencies - Third-party\nimport Alpha from 'alpha';\nimport Beta from 'alpha';\n\nexport const X = 1;\n",
	},
	{
		// Base's command line, organized. The registration that makes `@nexus` resolvable stays first under its own
		// header, and the run below it is sorted.
		name:   "a side-effect import first, then a sorted run after it",
		source: "// Dependencies - Local\nimport './RegisterRuntime';\n\n// Dependencies - Nexus\nimport { Alpha } from '@nexus/source/Alpha';\nimport { Thing } from '@nexus/source/Thing';\n\nexport const X = 1;\n",
	},
	{
		name:   "a run on each side of a side-effect import is sorted on its own",
		source: "// Dependencies - Third-party\nimport b from 'beta';\n\n// Dependencies - Local\nimport './x';\n\n// Dependencies - Third-party\nimport a from 'alpha';\n\nexport const X = 1;\n",
	},
	{
		// A value import of one module on each side of a barrier: neither side holds only types, so each stays.
		name:   "a value import of one module on each side of a side-effect import stays two",
		source: "// Dependencies - Third-party\nimport { a } from 'alpha';\n\n// Dependencies - Local\nimport './x';\n\n// Dependencies - Third-party\nimport { b } from 'alpha';\n\nexport const X = 1;\n",
	},
	{
		name:   "two adjacent side-effect imports keep their written order, each under its header",
		source: "// Dependencies - Third-party\nimport 'zeta-polyfill';\n\n// Dependencies - Third-party\nimport 'alpha-polyfill';\n\nexport const X = 1;\n",
	},
	{
		name:   "a side-effect import alone at the end under its own header",
		source: "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Local\nimport './globals.css';\n\nexport const X = 1;\n",
	},
	{
		// An empty clause is still a clause, so this is an ordinary import that sorts with its group rather than a
		// barrier.
		name:   "an import with empty braces is not a side-effect import",
		source: "// Dependencies - Third-party\nimport a from 'alpha';\nimport {} from 'zebra';\n\nexport const X = 1;\n",
	},
}

func TestConsistencyOrganizeImportsStaysSilent(test *testing.T) {
	test.Parallel()

	for _, testCase := range organizedImportsSilentCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runOrganized(test, testCase.tree, testCase.source))
		})
	}
}

// A file with no program, which a syntax-only run hands the rule, reads as a program with no `paths`: an alias is
// Third-party there, and the rule reads no compiler options it cannot have. A heading no alias names, Platform,
// reads the same either way.
func TestConsistencyOrganizeImportsWithNoProgramHasNoAliases(test *testing.T) {
	test.Parallel()
	const fileName = "/repository/app/Thing.tsx"
	underPlatform := rule_testing.Run(test, ConsistencyRequireOrganizedImports, fileName,
		"// Dependencies - Platform\nimport React from 'react';\n\nexport const X = 1;\n")
	rule_testing.ExpectClean(test, underPlatform)
	underThirdParty := rule_testing.Run(test, ConsistencyRequireOrganizedImports, fileName,
		"// Dependencies - Third-party\nimport { Thing } from '@nexus/source/Thing';\nimport { eq } from 'drizzle-orm';\n\nexport const X = 1;\n")
	rule_testing.ExpectClean(test, underThirdParty)
	underNexus := rule_testing.Run(test, ConsistencyRequireOrganizedImports, fileName,
		"// Dependencies - Nexus\nimport { Thing } from '@nexus/source/Thing';\n\nexport const X = 1;\n")
	rule_testing.ExpectFindings(test, underNexus, "importsNotOrganized")
}

// organizedImportsGeneratedSource is the section TestConsistencyOrganizeImportsHoldsGeneratedFilesToTheRule runs
// under both spellings of a generated file's name.
const organizedImportsGeneratedSource = "import z from 'zebra';\nimport a from 'alpha';\n\nexport const X = 1;\n"

// Generated code is held to the rule like hand-written code (Kirk's ruling on generated code, #c076xbg): the
// generator writes our form, so a finding here is a defect in the generator.
func TestConsistencyOrganizeImportsHoldsGeneratedFilesToTheRule(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{"/repository/app/generated/Thing.tsx", "/repository/app/Thing.generated.ts"} {
		result := rule_testing.Run(
			test,
			ConsistencyRequireOrganizedImports,
			fileName,
			organizedImportsGeneratedSource,
		)
		rule_testing.ExpectFindings(test, result, "importsNotOrganized")
	}
}

// organizedImportsFixCase is a section the rule reports and the exact text its fix writes.
type organizedImportsFixCase struct {
	name   string
	tree   organizedTree
	source string
	fixed  string
}

// organizedImportsFixCases pins what the fixer writes.
//
// The original's fixer carries three defects, each measured on the real rule: a suppression above the first import
// is left above a group header, a trailing comment migrates to a different import, and a statement between two
// imports is moved below both. Two are repaired here, a trailing comment travels with the import it trails and a
// next-line suppression on the first import travels with it, and the third is declined
// (organizedImportsUnfixableCases).
var organizedImportsFixCases = []organizedImportsFixCase{
	{
		name:   "two headings written in the wrong order",
		source: "import alpha from 'alpha';\nimport React from 'react';\n",
		fixed:  "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\n",
	},
	{
		name:   "every heading written in reverse",
		source: "import { Thing } from './Thing';\nimport { Settings } from '@project/source/Settings';\nimport { Schema } from '@nexus-project/source/Schema';\nimport { Button } from '@structure/source/Button';\nimport { Clock } from '@nexus/source/Clock';\nimport { eq } from 'drizzle-orm';\nimport NodePath from 'node:path';\n",
		fixed:  "// Dependencies - Platform\nimport NodePath from 'node:path';\n\n// Dependencies - Third-party\nimport { eq } from 'drizzle-orm';\n\n// Dependencies - Nexus\nimport { Clock } from '@nexus/source/Clock';\n\n// Dependencies - Structure\nimport { Button } from '@structure/source/Button';\n\n// Dependencies - Nexus Project\nimport { Schema } from '@nexus-project/source/Schema';\n\n// Dependencies - Project\nimport { Settings } from '@project/source/Settings';\n\n// Dependencies - Local\nimport { Thing } from './Thing';\n",
	},
	{
		// Each role heading the rule used to write is dropped and the imports are written under their origin.
		name:   "old role headers are dropped and written fresh",
		source: "// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Utilities\nimport { titleCase } from '@structure/source/utilities/Strings';\n\n// Dependencies - Local Components\nimport { Thing } from './Thing';\n",
		fixed:  "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Structure\nimport { titleCase } from '@structure/source/utilities/Strings';\n\n// Dependencies - Local\nimport { Thing } from './Thing';\n",
	},
	{
		name:   "a bare header and a misspelled one are dropped",
		source: "// Dependencies\nimport React from 'react';\n// Depdencies - Utilities\nimport { titleCase } from '@structure/source/utilities/Strings';\n// Dependency - Local\nimport { Thing } from './Thing';\n",
		fixed:  "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Structure\nimport { titleCase } from '@structure/source/utilities/Strings';\n\n// Dependencies - Local\nimport { Thing } from './Thing';\n",
	},
	{
		name:   "a capitalised path sorts after a lowercase one that folds before it",
		source: "import { Zebra } from '@nexus/source/Zebra';\nimport { apple } from '@nexus/source/apple';\n",
		fixed:  "// Dependencies - Nexus\nimport { apple } from '@nexus/source/apple';\nimport { Zebra } from '@nexus/source/Zebra';\n",
	},
	{
		name:   "a Base import written among the others renders under Base after Nexus",
		tree:   baseTree,
		source: "import { BaseThing } from '@base/source/BaseThing';\nimport { Thing } from '@nexus/source/Thing';\nimport { eq } from 'drizzle-orm';\n",
		fixed:  "// Dependencies - Third-party\nimport { eq } from 'drizzle-orm';\n\n// Dependencies - Nexus\nimport { Thing } from '@nexus/source/Thing';\n\n// Dependencies - Base\nimport { BaseThing } from '@base/source/BaseThing';\n",
	},
	{
		name:   "a connected import moves under Connected, after Project and before Local",
		tree:   connectedTree,
		source: "import { Thing } from './Thing';\nimport { Feed } from '@connected/app/Feed';\nimport { Settings } from '@project/Settings';\n",
		fixed:  "// Dependencies - Project\nimport { Settings } from '@project/Settings';\n\n// Dependencies - Connected\nimport { Feed } from '@connected/app/Feed';\n\n// Dependencies - Local\nimport { Thing } from './Thing';\n",
	},
	{
		// The product's nexus used to share Nexus's header. It has its own now, and a relative path through a nexus
		// folder is Local.
		name:   "the product nexus and a relative nexus path leave Nexus",
		source: "// Dependencies - Nexus\nimport { Schema } from '@nexus-project/source/Schema';\nimport { Thing } from '../libraries/nexus/source/Thing';\nimport { Clock } from '@nexus/source/Clock';\n",
		fixed:  "// Dependencies - Nexus\nimport { Clock } from '@nexus/source/Clock';\n\n// Dependencies - Nexus Project\nimport { Schema } from '@nexus-project/source/Schema';\n\n// Dependencies - Local\nimport { Thing } from '../libraries/nexus/source/Thing';\n",
	},
	{
		name:   "react-dom/client joins react under Platform",
		source: "import { createRoot } from 'react-dom/client';\nimport { motion } from 'motion/react';\nimport React from 'react';\n",
		fixed:  "// Dependencies - Platform\nimport React from 'react';\nimport { createRoot } from 'react-dom/client';\n\n// Dependencies - Third-party\nimport { motion } from 'motion/react';\n",
	},
	{
		// A trailing comment stays on the import it trails.
		name:   "a trailing comment stays on the import it trails",
		source: "import zebra from 'zebra'; // note about zebra\nimport React from 'react';\n",
		fixed:  "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Third-party\nimport zebra from 'zebra'; // note about zebra\n",
	},
	{
		// The section ends past the comment trailing its last import, so the fix writes the comment once.
		name:   "a block comment trailing the last import is written once",
		source: "import React from 'react';\nimport alpha from 'alpha'; /* x */\n",
		fixed:  "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Third-party\nimport alpha from 'alpha'; /* x */\n",
	},
	{
		name:   "a block comment trailing the last import across lines is written once",
		source: "import React from 'react';\nimport alpha from 'alpha'; /* one\n   two */\n\nexport const X = 1;\n",
		fixed:  "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Third-party\nimport alpha from 'alpha'; /* one\n   two */\n\nexport const X = 1;\n",
	},
	{
		name:   "a comment above a later import travels with it",
		source: "import React from 'react';\n// eslint-disable-next-line no-explicit-any\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Third-party\n// eslint-disable-next-line no-explicit-any\nimport alpha from 'alpha';\n",
	},
	{
		// api-phi-health's shape: a next-line suppression directly above the first import is that import's.
		name:   "a next-line suppression on the first import stays directly above it",
		source: "// cohere-disable-next-line nexus/import-no-node-builtin -- the loader reads synchronously\nimport * as NodeFileSystem from 'node:fs';\nimport zebra from 'zebra';\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Platform\n// cohere-disable-next-line nexus/import-no-node-builtin -- the loader reads synchronously\nimport * as NodeFileSystem from 'node:fs';\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\nimport zebra from 'zebra';\n",
	},
	{
		name:   "a next-line suppression on the first import moves with it when it sorts later",
		source: "// eslint-disable-next-line no-explicit-any\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\n// eslint-disable-next-line no-explicit-any\nimport zebra from 'zebra';\n",
	},
	{
		name:   "a run of next-line suppressions on the first import moves whole",
		source: "// eslint-disable-next-line no-explicit-any\n// cohere-disable-next-line no-explicit-any\nimport zebra from 'zebra';\nimport React from 'react';\n",
		fixed:  "// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Third-party\n// eslint-disable-next-line no-explicit-any\n// cohere-disable-next-line no-explicit-any\nimport zebra from 'zebra';\n",
	},
	{
		name:   "a preamble stays above the header while the first import's suppression moves",
		source: "// Copyright 2026\n\n// eslint-disable-next-line no-explicit-any\nimport zebra from 'zebra';\nimport React from 'react';\n",
		fixed:  "// Copyright 2026\n\n// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Third-party\n// eslint-disable-next-line no-explicit-any\nimport zebra from 'zebra';\n",
	},
}

// organizedImportsMergeCases pins one statement per module: each shape that merges, and what it merges into.
var organizedImportsMergeCases = []organizedImportsFixCase{
	{
		name:   "a type-only import joins the value import of its module, the type inline",
		source: "import { AnimatedButton } from '@structure/source/components/AnimatedButton';\nimport type { AnimatedButtonProperties } from '@structure/source/components/AnimatedButton';\n",
		fixed:  "// Dependencies - Structure\nimport { AnimatedButton, type AnimatedButtonProperties } from '@structure/source/components/AnimatedButton';\n",
	},
	{
		// Names follow nexus/consistency-require-sorted-named-imports: case folded, `type` ignored.
		name:   "merged names sort as the named-imports rule sorts them",
		source: "import { zeta, Beta } from 'alpha';\nimport type { Alpha, gamma } from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport { type Alpha, Beta, type gamma, zeta } from 'alpha';\n",
	},
	{
		name:   "a default import and a type-only import merge into one",
		source: "import type { ImageProperties } from 'next/image';\nimport Image from 'next/image';\n",
		fixed:  "// Dependencies - Platform\nimport Image, { type ImageProperties } from 'next/image';\n",
	},
	{
		name:   "two value imports of one module merge",
		source: "import { b } from 'alpha';\nimport { a } from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport { a, b } from 'alpha';\n",
	},
	{
		name:   "two type-only imports of one module merge and stay type-only",
		source: "import type { B } from 'alpha';\nimport type { A } from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport type { A, B } from 'alpha';\n",
	},
	{
		name:   "a default import and a named import merge",
		source: "import { useState } from 'react';\nimport React from 'react';\n",
		fixed:  "// Dependencies - Platform\nimport React, { useState } from 'react';\n",
	},
	{
		// An alias and an inline `type` already written travel as written.
		name:   "an aliased name and an inline type keep their spelling",
		source: "import { a as b, type C } from 'alpha';\nimport { d } from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport { a as b, type C, d } from 'alpha';\n",
	},
	{
		name:   "a namespace import stays beside the merged named imports",
		source: "import { b } from 'alpha';\nimport * as Alpha from 'alpha';\nimport type { A } from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport { type A, b } from 'alpha';\nimport * as Alpha from 'alpha';\n",
	},
	{
		// A merged statement has nowhere to write the attributes, so the import carrying them stays its own.
		name:   "an import with attributes stays beside the value import of its module",
		source: "import { b } from 'alpha';\nimport { a } from 'alpha' with { type: 'json' };\n",
		fixed:  "// Dependencies - Third-party\nimport { b } from 'alpha';\nimport { a } from 'alpha' with { type: 'json' };\n",
	},
	{
		name:   "a source phase import stays beside the value import of its module",
		source: "import { b } from 'alpha';\nimport source alpha from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport { b } from 'alpha';\nimport source alpha from 'alpha';\n",
	},
	{
		name:   "a deferred import stays beside the value import of its module",
		source: "import { b } from 'alpha';\nimport defer * as Alpha from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport { b } from 'alpha';\nimport defer * as Alpha from 'alpha';\n",
	},
	{
		// The comments of every merged statement stack above it, leading then trailing, in source order. The header
		// puts the first comment inside the section; with none above it, it would be the file's preamble.
		name:   "the comments of merged statements stack above the merged one",
		source: "// Dependencies - Third-party\n// the value\nimport { b } from 'alpha'; // b trails\n// the type\nimport type { A } from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\n// the value\n// b trails\n// the type\nimport { type A, b } from 'alpha';\n",
	},
	{
		// A type-only import moves down across the barrier into the value import, which still loads where it did.
		name:   "a type-only import above a side-effect import joins the value import below it",
		source: "import type { Settings } from '@project/source/Settings';\nimport './RegisterRuntime';\nimport { readSettings } from '@project/source/Settings';\n",
		fixed:  "// Dependencies - Local\nimport './RegisterRuntime';\n\n// Dependencies - Project\nimport { readSettings, type Settings } from '@project/source/Settings';\n",
	},
	{
		name:   "a type-only import below a side-effect import joins the value import above it",
		source: "import { readSettings } from '@project/source/Settings';\nimport './RegisterRuntime';\nimport type { Settings } from '@project/source/Settings';\n",
		fixed:  "// Dependencies - Project\nimport { readSettings, type Settings } from '@project/source/Settings';\n\n// Dependencies - Local\nimport './RegisterRuntime';\n",
	},
}

func TestConsistencyOrganizeImportsFixesTheSection(test *testing.T) {
	test.Parallel()
	for _, testCase := range append(append([]organizedImportsFixCase{}, organizedImportsFixCases...),
		organizedImportsMergeCases...) {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expectOrganizedFix(test, testCase)
		})
	}
}

// expectOrganizedFix asserts the fix writes testCase.fixed, and that the rule finds that text organized, so the fix
// converges in one pass.
func expectOrganizedFix(test *testing.T, testCase organizedImportsFixCase) {
	test.Helper()
	result := runOrganized(test, testCase.tree, testCase.source)
	rule_testing.ExpectFindings(test, result, "importsNotOrganized")
	rule_testing.ExpectFixedSource(test, result, testCase.fixed)
	rule_testing.ExpectClean(test, runOrganized(test, testCase.tree, testCase.fixed))
}

// organizedImportsBarrierCases pins the barrier: a side-effect import never moves, and imports sort only within the
// runs between side-effect imports. Each section reports, and its fix writes each run sorted and each side-effect
// import where it was written, under its own heading.
var organizedImportsBarrierCases = []organizedImportsFixCase{
	{
		// Base's command line: the registration that makes `@nexus` resolvable is written first, and it stays first
		// while the run below it is sorted.
		name:   "the registration Base's command line writes first stays first",
		source: "import './RegisterRuntime';\nimport { Thing } from '@nexus/source/Thing';\nimport { Alpha } from '@nexus/source/Alpha';\nimport { Command } from './Command';\n\nexport const X = 1;\n",
		fixed:  "// Dependencies - Local\nimport './RegisterRuntime';\n\n// Dependencies - Nexus\nimport { Alpha } from '@nexus/source/Alpha';\nimport { Thing } from '@nexus/source/Thing';\n\n// Dependencies - Local\nimport { Command } from './Command';\n\nexport const X = 1;\n",
	},
	{
		name:   "a run out of order on each side of a side-effect import",
		source: "import zebra from 'zebra';\nimport alpha from 'alpha';\nimport 'mid-polyfill';\nimport { Thing } from './Thing';\nimport React from 'react';\n",
		fixed:  "// Dependencies - Third-party\nimport alpha from 'alpha';\nimport zebra from 'zebra';\n\n// Dependencies - Third-party\nimport 'mid-polyfill';\n\n// Dependencies - Platform\nimport React from 'react';\n\n// Dependencies - Local\nimport { Thing } from './Thing';\n",
	},
	{
		name:   "a run is sorted within itself and never across a side-effect import",
		source: "import zebra from 'zebra';\nimport beta from 'beta';\nimport './x';\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport beta from 'beta';\nimport zebra from 'zebra';\n\n// Dependencies - Local\nimport './x';\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\n",
	},
	{
		name:   "two adjacent side-effect imports keep their order, each under its header",
		source: "import 'zeta-polyfill';\nimport 'alpha-polyfill';\n",
		fixed:  "// Dependencies - Third-party\nimport 'zeta-polyfill';\n\n// Dependencies - Third-party\nimport 'alpha-polyfill';\n",
	},
	{
		name:   "an import written above a side-effect import stays above it",
		source: "import thing from './Thing';\nimport 'alpha-polyfill';\n",
		fixed:  "// Dependencies - Local\nimport thing from './Thing';\n\n// Dependencies - Third-party\nimport 'alpha-polyfill';\n",
	},
	{
		name:   "a side-effect import written last stays last",
		source: "import alpha from 'alpha';\nimport zebra from 'zebra';\nimport 'mid-polyfill';\n",
		fixed:  "// Dependencies - Third-party\nimport alpha from 'alpha';\nimport zebra from 'zebra';\n\n// Dependencies - Third-party\nimport 'mid-polyfill';\n",
	},
	{
		name:   "a side-effect import written last keeps its place below a sorted run",
		source: "import zebra from 'zebra';\nimport alpha from 'alpha';\nimport './RegisterRuntime';\n",
		fixed:  "// Dependencies - Third-party\nimport alpha from 'alpha';\nimport zebra from 'zebra';\n\n// Dependencies - Local\nimport './RegisterRuntime';\n",
	},
	{
		name:   "a side-effect import written first stays first",
		source: "import 'zzz-side';\nimport a from 'alpha';\n\nexport const X = 1;\n",
		fixed:  "// Dependencies - Third-party\nimport 'zzz-side';\n\n// Dependencies - Third-party\nimport a from 'alpha';\n\nexport const X = 1;\n",
	},
	{
		name:   "a side-effect import in the middle keeps an import on each side",
		source: "import zebra from 'zebra';\nimport 'mid-polyfill';\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport zebra from 'zebra';\n\n// Dependencies - Third-party\nimport 'mid-polyfill';\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\n",
	},
	{
		name:   "a section sorted across a side-effect import under one header",
		source: "// Dependencies - Third-party\nimport alpha from 'alpha';\nimport 'mid-polyfill';\nimport zebra from 'zebra';\n\nexport const X = 1;\n",
		fixed:  "// Dependencies - Third-party\nimport alpha from 'alpha';\n\n// Dependencies - Third-party\nimport 'mid-polyfill';\n\n// Dependencies - Third-party\nimport zebra from 'zebra';\n\nexport const X = 1;\n",
	},
	{
		name:   "a side-effect import keeps the comments it carries",
		source: "import zebra from 'zebra';\n// installs the error handlers\nimport './Preload'; // first\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport zebra from 'zebra';\n\n// Dependencies - Local\n// installs the error handlers\nimport './Preload'; // first\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\n",
	},
}

func TestConsistencyOrganizeImportsSortsOnlyBetweenSideEffectImports(test *testing.T) {
	test.Parallel()
	for _, testCase := range organizedImportsBarrierCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expectOrganizedFix(test, testCase)
		})
	}
}

// organizedImportsUnfixableCases are the sections the rule reports without a fix.
//
// Each still reports. A reader reorders the section by hand, and the fixer says nothing rather than guessing.
var organizedImportsUnfixableCases = []struct {
	name   string
	source string
}{
	{
		// A statement between two imports runs before the imports below it, and the canonical form has no place to
		// put it once the imports around it are reordered.
		name:   "a file with an interleaved statement",
		source: "import alpha from 'alpha';\nconsole.info('between');\nimport React from 'react';\n",
	},
	{
		name:   "a next-line suppression with a blank line under it",
		source: "// eslint-disable-next-line no-explicit-any\n\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
	{
		name:   "a next-line suppression with a comment between it and the first import",
		source: "// eslint-disable-next-line no-explicit-any\n// why zebra\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
	{
		name:   "a next-line suppression trailing code above the section",
		source: "export const before = 1; // eslint-disable-next-line no-explicit-any\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
	{
		name:   "a range disable directly above the first import",
		source: "/* cohere-disable no-explicit-any */\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
	{
		name:   "an oxlint range disable directly above the first import",
		source: "/* oxlint-disable no-explicit-any */\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
	{
		name:   "a file-wide disable at the top of the file",
		source: "/* eslint-disable */\n\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
	// The rest are merges a fix cannot write without changing what a comment covers. connected's Structure writes
	// the first: a next-line disable above each of `next/image`'s two statements.
	{
		name:   "a suppression on a statement that would merge",
		source: "// Dependencies - Platform\n// eslint-disable-next-line no-restricted-imports\nimport Image from 'next/image';\nimport type { ImageProps } from 'next/image';\n",
	},
	{
		name:   "an oxlint suppression on a statement that would merge",
		source: "// Dependencies - Third-party\nimport { a } from 'alpha';\n// oxlint-disable-next-line no-restricted-imports\nimport type { B } from 'alpha';\n",
	},
	{
		name:   "a TypeScript directive on a statement that would merge",
		source: "// Dependencies - Third-party\nimport { a } from 'alpha';\n// @ts-expect-error the types lag the package\nimport { b } from 'alpha';\n",
	},
	{
		name:   "a trailing suppression on a statement that would merge",
		source: "// Dependencies - Third-party\nimport { a } from 'alpha'; // cohere-disable-line nexus/import-no-forbidden-source\nimport type { B } from 'alpha';\n",
	},
	{
		name:   "a comment inside a statement that would merge",
		source: "// Dependencies - Third-party\nimport {\n    a, // the one we need\n} from 'alpha';\nimport type { B } from 'alpha';\n",
	},
}

func TestConsistencyOrganizeImportsDeclinesToFixWhatItCannotMove(test *testing.T) {
	test.Parallel()
	for _, testCase := range organizedImportsUnfixableCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runOrganized(test, structureTree, testCase.source)
			rule_testing.ExpectFindings(test, result, "importsNotOrganized")
			if len(result.Diagnostics) > 0 && len(result.Diagnostics[0].Fixes) > 0 {
				test.Errorf("%s must not be fixed", testCase.name)
			}
		})
	}
}

// TestConsistencyOrganizeImportsNeverRendersAnImportAcrossASideEffectImport renders every fixture above and asserts
// that no import that loads its module lands on the other side of a side-effect import from where it was written.
//
// The rendering is the verdict and the fix both, so a rendering that moved a loading import across a side-effect
// import would change the order modules evaluate in. canonicalBlocks never does, by construction, so there is no
// check for it in the rule. This pins the construction instead.
//
// Merged statements are matched by module: a written import that loads its module must find a rendered statement of
// that module that loads it on the same side of each side-effect import. A statement-level `import type` loads
// nothing, so it is the one import free to cross, and it must still be rendered somewhere.
func TestConsistencyOrganizeImportsNeverRendersAnImportAcrossASideEffectImport(test *testing.T) {
	test.Parallel()

	sources := []string{organizedImportsGeneratedSource}
	for _, testCase := range organizedImportsFiringCases {
		sources = append(sources, testCase.source)
	}
	for _, testCase := range organizedImportsSilentCases {
		sources = append(sources, testCase.source)
	}
	for _, testCases := range [][]organizedImportsFixCase{
		organizedImportsFixCases, organizedImportsMergeCases, organizedImportsBarrierCases,
	} {
		for _, testCase := range testCases {
			sources = append(sources, testCase.source)
		}
	}
	for _, testCase := range organizedImportsUnfixableCases {
		sources = append(sources, testCase.source)
	}

	sectionsWithASideEffectImport := 0
	for _, source := range sources {
		var section organizedImportSection
		hasSection := false
		probe := rule.Rule[rule.NoOptions]{
			Name: "test/organized-imports-rendering",
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{
					ast.KindSourceFile: func(node *ast.Node) {
						section, hasSection = renderImportSection(ruleContext, node)
					},
				}
			},
		}
		written := writtenImports(rule_testing.Run(test, probe, "/repository/app/Thing.tsx", source).SourceFile)
		if !hasSection {
			continue
		}
		rendered := writtenImports(
			rule_testing.Run(test, probe, "/repository/app/Thing.tsx", section.rendering).SourceFile,
		)

		writtenBarriers := sideEffectPositions(written)
		renderedBarriers := sideEffectPositions(rendered)
		if len(writtenBarriers) != len(renderedBarriers) {
			test.Errorf("the rendering of %q does not hold the side-effect imports the source writes:\n%q",
				source, section.rendering)
			continue
		}
		for barrier := range writtenBarriers {
			if written[writtenBarriers[barrier]].text != rendered[renderedBarriers[barrier]].text {
				test.Errorf("the rendering of %q reorders its side-effect imports:\n%q", source, section.rendering)
			}
		}
		sectionsWithASideEffectImport += len(writtenBarriers)

		for writtenIndex, writtenImport := range written {
			if writtenImport.isSideEffect {
				continue
			}
			if !holdsModule(rendered, writtenImport.module, func(int) bool { return true }) {
				test.Errorf("the rendering of %q drops %q:\n%q", source, writtenImport.text, section.rendering)
			}
			if !writtenImport.loads {
				continue
			}
			for barrier := range writtenBarriers {
				isAbove := writtenIndex < writtenBarriers[barrier]
				renderedBarrier := renderedBarriers[barrier]
				if !holdsModule(rendered, writtenImport.module, func(renderedIndex int) bool {
					return rendered[renderedIndex].loads && (renderedIndex < renderedBarrier) == isAbove
				}) {
					test.Errorf("the rendering of %q moves %q across %q:\n%q",
						source, writtenImport.text, written[writtenBarriers[barrier]].text, section.rendering)
				}
			}
		}
	}

	// Without fixtures holding a side-effect import the loop above checks nothing, and passes.
	if sectionsWithASideEffectImport < len(organizedImportsBarrierCases) {
		test.Fatalf("only %d side-effect imports were rendered, which cannot pin the barrier",
			sectionsWithASideEffectImport)
	}
}

// writtenImport is one import declaration as a file writes it, for the barrier test.
type writtenImport struct {
	text         string
	module       string
	isSideEffect bool
	// loads is whether the statement loads its module at run time, which a statement-level `import type` does not.
	loads bool
}

// writtenImports lists a file's top-level imports in source order.
func writtenImports(sourceFile *ast.SourceFile) []writtenImport {
	listed := []writtenImport{}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindImportDeclaration {
			continue
		}
		listed = append(listed, writtenImport{
			text:         sourceFile.Text()[tokenStart(sourceFile, statement):statement.End()],
			module:       moduleSpecifierText(statement),
			isSideEffect: isSideEffectImport(statement),
			loads:        !isTypeOnlyImport(statement),
		})
	}
	return listed
}

// sideEffectPositions are the indices of the side-effect imports among listed, in order.
func sideEffectPositions(listed []writtenImport) []int {
	positions := []int{}
	for index := range listed {
		if listed[index].isSideEffect {
			positions = append(positions, index)
		}
	}
	return positions
}

// holdsModule reports whether listed holds a statement of module, other than a side-effect import, at an index
// accept takes.
func holdsModule(listed []writtenImport, module string, accept func(index int) bool) bool {
	for index := range listed {
		if !listed[index].isSideEffect && listed[index].module == module && accept(index) {
			return true
		}
	}
	return false
}
