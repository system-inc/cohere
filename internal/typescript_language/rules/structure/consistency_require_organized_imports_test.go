package structure

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The corpus is written rather than imported, because this is a house rule and no oxc
// implementation exists. Every case below was run against the live TypeScript rule through
// ESLint's Linter API before it was written down, so each records a measured verdict rather than
// a belief about one. A rule with no imported floor is a weaker artifact than a ported one and
// the next reader should know which kind this is.
//
// The probe that produced these needed `files: ['**/*.ts', '**/*.tsx']` in its flat configuration. Without
// it ESLint matches no configuration for a TypeScript file and reports nothing, and the first run
// of 400 real files came back clean for exactly that reason. The control that caught it was the
// tree's own fixture, which is a known violation and must report.
//
// The tables live at package scope so TestConsistencyOrganizeImportsNeverRendersAnImportAcrossASideEffectImport
// can render every one of them.
var organizedImportsFiringCases = []struct {
	name   string
	source string
	// reported is the exact source text the finding must span. The rule carries no fix, so
	// the span is the only thing that can catch it pointing at the wrong node.
	reported string
}{
	{
		name:     "react sorts ahead of every other framework package",
		source:   "import a from 'next/link';\nimport React from 'react';\nimport b from 'react-dom';\n\nexport const X = 1;\n",
		reported: "import a from 'next/link';",
	},
	{
		// The react-first tiebreak, from the reporting side. `next/link` sorts before `react`
		// by string comparison, so a block written in plain alphabetical order is wrong.
		name:     "inside Frameworks, plain alphabetical order is not canonical order",
		source:   "// Dependencies - Frameworks\nimport a from 'next/link';\nimport React from 'react';\n\nexport const X = 1;\n",
		reported: "import a from 'next/link';",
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
		name:     "a header naming a group that does not exist",
		source:   "// Dependencies - Bogus\nimport React from 'react';\n\nexport const X = 1;\n",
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
		// The other side of telling the two directives apart: a server directive carrying the
		// client comment is wrong and reports. Without this the comment table could map both
		// directives to one string and nothing would notice.
		name:     "use server carrying the client comment",
		source:   "'use server'; // Uses client-only features\n\n// Dependencies - Frameworks\nimport React from 'react';\n\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		name:     "use server takes its own comment",
		source:   "'use server';\nimport React from 'react';\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
	{
		name:     "a type-only import splits away from the value import of the same module",
		source:   "import type { T } from 'alpha';\nimport v from 'alpha';\n\nexport const X = 1;\n",
		reported: "import type { T } from 'alpha';",
	},
	{
		name:     "a statement written between two imports",
		source:   "// Dependencies - Frameworks\nimport React from 'react';\n\ninterface Thing { a: number }\n\n// Dependencies - Utilities\nimport x from '@structure/source/utilities/A';\n\nexport const X = 1;\n",
		reported: "import React from 'react';",
	},
}

func TestConsistencyOrganizeImportsFires(test *testing.T) {
	test.Parallel()

	for _, testCase := range organizedImportsFiringCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(
				test,
				ConsistencyRequireOrganizedImports,
				"/repository/app/Thing.tsx",
				testCase.source,
			)
			rule_testing.ExpectFindings(test, result, "importsNotOrganized")

			span := result.Diagnostics[0].Range
			got := testCase.source[span.Pos():span.End()]
			if got != testCase.reported {
				test.Fatalf("finding spans %q, want %q", got, testCase.reported)
			}
		})
	}
}

var organizedImportsSilentCases = []struct {
	name string
	// fileName is the path the rule is handed. Empty means the default below, and it exists so
	// a case can say something about the file rather than about its contents.
	fileName string
	source   string
}{
	{
		name:   "two groups already in canonical order",
		source: "// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Utilities\nimport x from '@structure/source/utilities/A';\n\nexport const X = 1;\n",
	},
	{
		// The half that can see the react-first tiebreak. Every other Frameworks fixture is
		// unsorted anyway and reports with or without the tiebreak, so both paths reach the same
		// verdict and none of them can catch a mutation that removes it. This block is clean
		// only because react jumps the queue: by string comparison `next/link` sorts first.
		name:   "inside Frameworks, react sits above a package that sorts before it",
		source: "// Dependencies - Frameworks\nimport React from 'react';\nimport a from 'next/link';\n\nexport const X = 1;\n",
	},
	{
		// Two imports in one group, already ascending. Every other clean case here holds at most
		// one import per group, so the comparison inside a group is never exercised by them and
		// a mutation flipping it to descending changed no verdict at all. Measured on the
		// original: this input is clean.
		name:   "two imports in one group, already in ascending order",
		source: "// Dependencies - Third-party\nimport a from 'alpha';\nimport z from 'zebra';\n\nexport const X = 1;\n",
	},
	{
		// use server takes its own comment, not the client one. Nothing else here can see the
		// two directives being told apart: the reporting cases pass through a directive with no
		// comment at all, which reports whichever text the rule would have written.
		name:   "use server already carrying the server comment",
		source: "'use server'; // Uses server-only features\n\n// Dependencies - Frameworks\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		// Only the first statement is a directive, which is what the language says too. A
		// string expression written below the imports is an ordinary statement, so it is not
		// re-emitted with a comment and its presence does not make the file unorganized.
		name:   "a directive-shaped string below the imports is not a directive",
		source: "// Dependencies - Frameworks\nimport React from 'react';\n\n'use client';\n\nexport const X = 1;\n",
	},
	{
		name:   "a directive that already carries its comment",
		source: "'use client'; // Uses client-only features\n\n// Dependencies - Frameworks\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "a file description block between the directive and the headers",
		source: "'use client'; // Uses client-only features\n\n/*\n * What this file does.\n */\n\n// Dependencies - Frameworks\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "a comment a reader wrote above an import travels with it",
		source: "// Dependencies - Frameworks\n// why we need react\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "a disable comment above an import is preserved when a header sits above it",
		source: "// Dependencies - Frameworks\n// eslint-disable-next-line no-restricted-imports\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "a file with no imports has no section to organize",
		source: "export const X = 1;\n",
	},
	{
		name:   "a preamble comment above the section stays preamble",
		source: "// Copyright 2026\n\n// Dependencies - Frameworks\nimport React from 'react';\n\nexport const X = 1;\n",
	},
	{
		name:   "no blank line before the first statement after the section",
		source: "// Dependencies - Frameworks\nimport React from 'react';\nexport const X = 1;\n",
	},
	{
		name:   "every group in canonical order, which is the ordering itself under test",
		source: "// Dependencies - Node\nimport NodePath from 'node:path';\n\n// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Third-party\nimport lodash from 'lodash';\n\n// Dependencies - Nexus\nimport n from '@nexus/source/Thing';\n\n// Dependencies - Base\nimport b from '@base/source/Thing';\n\n// Dependencies - Theme\nimport t from '@structure/source/theme/Theme';\n\n// Dependencies - Types\nimport type { T } from '@structure/source/Thing';\n\n// Dependencies - APIs\nimport api from '@structure/source/api/Api';\n\n// Dependencies - Hooks\nimport h from '@structure/source/hooks/useThing';\n\n// Dependencies - Components\nimport c from '@structure/source/components/Button';\n\n// Dependencies - Local Components\nimport l from './Thing';\n\n// Dependencies - Animations\nimport m from 'motion/react';\n\n// Dependencies - Assets\nimport icon from '@phosphor-icons/react';\n\n// Dependencies - Utilities\nimport u from '@structure/source/utilities/Strings';\n\nexport const X = 1;\n",
	},
	{
		// Base is the house's own framework, built on Nexus, so its imports sit in a group of their own
		// right after Nexus rather than among the packages from outside.
		name:   "Third-party, then Nexus, then Base",
		source: "// Dependencies - Third-party\nimport { eq } from 'drizzle-orm';\n\n// Dependencies - Nexus\nimport { Thing } from '@nexus/source/Thing';\n\n// Dependencies - Base\nimport { BaseThing } from '@base/source/BaseThing';\n\nexport const X = 1;\n",
	},
	{
		// Base's command line, organized. The registration that makes `@nexus` resolvable stays
		// first under its own header, and the run below it is sorted. Sorting the side-effect import
		// by its specifier would put it below the Nexus group, so no order of this file could be clean.
		name:   "a side-effect import first, then a sorted run after it",
		source: "// Dependencies - Local Components\nimport './RegisterRuntime';\n\n// Dependencies - Nexus\nimport { Alpha } from '@nexus/source/Alpha';\nimport { Thing } from '@nexus/source/Thing';\n\nexport const X = 1;\n",
	},
	{
		// Sorted across the barrier this would be alpha then beta, but nothing sorts across it:
		// each run here is one import, so each is already in order.
		name:   "a run on each side of a side-effect import is sorted on its own",
		source: "// Dependencies - Third-party\nimport b from 'beta';\n\n// Dependencies - Local Components\nimport './x';\n\n// Dependencies - Third-party\nimport a from 'alpha';\n\nexport const X = 1;\n",
	},
	{
		name:   "two adjacent side-effect imports keep their written order, each under its header",
		source: "// Dependencies - Third-party\nimport 'zeta-polyfill';\n\n// Dependencies - Third-party\nimport 'alpha-polyfill';\n\nexport const X = 1;\n",
	},
	{
		// A layout's styles import, written last and alone under its group's header, is canonical
		// whether it is read as a barrier or sorted by its specifier.
		name:   "a side-effect import alone at the end under its own header",
		source: "// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Local Components\nimport './globals.css';\n\nexport const X = 1;\n",
	},
	{
		// An empty clause is still a clause, so this is an ordinary import that sorts with its group
		// rather than a barrier.
		name:   "an import with empty braces is not a side-effect import",
		source: "// Dependencies - Third-party\nimport a from 'alpha';\nimport {} from 'zebra';\n\nexport const X = 1;\n",
	},
}

func TestConsistencyOrganizeImportsStaysSilent(test *testing.T) {
	test.Parallel()

	for _, testCase := range organizedImportsSilentCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			fileName := testCase.fileName
			if fileName == "" {
				fileName = "/repository/app/Thing.tsx"
			}
			result := rule_testing.Run(test, ConsistencyRequireOrganizedImports, fileName, testCase.source)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// organizedImportsGeneratedSource is the section TestConsistencyOrganizeImportsHoldsGeneratedFilesToTheRule runs
// under both spellings of a generated file's name.
const organizedImportsGeneratedSource = "import z from 'zebra';\nimport a from 'alpha';\n\nexport const X = 1;\n"

// Generated code is held to the rule like hand-written code (Kirk's ruling on generated code, #c076xbg):
// the generator writes the house form, so a finding here is a defect in the generator. The rule used to
// decline these files, and both spellings of generated output are reported now.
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
	source string
	fixed  string
}

// organizedImportsFixCases pins what the fixer writes.
//
// # Why this rule ships a fixer now, having declined one
//
// The original's fixer carries three defects, each measured on the real rule and each invisible
// until applied: a suppression above the first import is left above a group header, a trailing
// comment migrates to a different import, and a statement between two imports is moved below both.
// This port declined to carry them, which left every reported file to be reordered by hand.
//
// All three are addressed rather than reproduced. Two are repaired: a trailing comment now travels
// with the import it trails, and the section span was extended to cover it so the fix cannot leave a
// duplicate behind. The third cannot be repaired, because a statement written mid-section has no
// correct home once the imports around it are reordered, so those files are reported without a fix.
// A next-line suppression written directly above the first import is that import's, and travels with
// it. Any other suppression above the section boundary is declined for the same reason as the
// statement: preserving it displaced is safer than deleting it and still not right.
//
// Each case below was run against the original for comparison, and the divergences are the point.
var organizedImportsFixCases = []organizedImportsFixCase{
	{
		// The ordinary case, which is every one of the 109 files this landed for.
		name:   "two groups written in the wrong order",
		source: "import alpha from 'alpha';\nimport React from 'react';\n",
		fixed:  "// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\n",
	},
	{
		// A trailing comment stays on the import it trails. The original moves it above whichever
		// import sorts next, because a trailing comment is syntactically the leading trivia of the
		// following statement, so the note ends up describing a module it was never about.
		name:   "a trailing comment stays on the import it trails",
		source: "import zebra from 'zebra'; // note about zebra\nimport React from 'react';\n",
		fixed:  "// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Third-party\nimport zebra from 'zebra'; // note about zebra\n",
	},
	{
		// A comment above a non-first import travels with it and keeps suppressing what it suppressed.
		name:   "a comment above a later import travels with it",
		source: "import React from 'react';\n// eslint-disable-next-line no-explicit-any\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Third-party\n// eslint-disable-next-line no-explicit-any\nimport alpha from 'alpha';\n",
	},
	{
		// api-phi-health's shape: a next-line suppression directly above the first import is that
		// import's. It renders directly above its import, under the import's own group header, where
		// left outside the section it would sit above the header and silence it.
		name:   "a next-line suppression on the first import stays directly above it",
		source: "// cohere-disable-next-line nexus/import-no-node-builtin -- the loader reads synchronously\nimport * as NodeFileSystem from 'node:fs';\nimport zebra from 'zebra';\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Node\n// cohere-disable-next-line nexus/import-no-node-builtin -- the loader reads synchronously\nimport * as NodeFileSystem from 'node:fs';\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\nimport zebra from 'zebra';\n",
	},
	{
		name:   "a Base import written among the others renders under its own header after Nexus",
		source: "import { BaseThing } from '@base/source/BaseThing';\nimport { Thing } from '@nexus/source/Thing';\nimport { eq } from 'drizzle-orm';\n",
		fixed:  "// Dependencies - Third-party\nimport { eq } from 'drizzle-orm';\n\n// Dependencies - Nexus\nimport { Thing } from '@nexus/source/Thing';\n\n// Dependencies - Base\nimport { BaseThing } from '@base/source/BaseThing';\n",
	},
	{
		// The section a file organized before Base had a group of its own: `@base` sorted first among
		// the third-party packages.
		name:   "a Base import under the Third-party header moves under Base",
		source: "// Dependencies - Third-party\nimport { BaseThing } from '@base/source/BaseThing';\nimport { eq } from 'drizzle-orm';\n\n// Dependencies - Nexus\nimport { Thing } from '@nexus/source/Thing';\n",
		fixed:  "// Dependencies - Third-party\nimport { eq } from 'drizzle-orm';\n\n// Dependencies - Nexus\nimport { Thing } from '@nexus/source/Thing';\n\n// Dependencies - Base\nimport { BaseThing } from '@base/source/BaseThing';\n",
	},
	{
		// The first import sorts below React and below a third-party module, and its suppression
		// moves with it.
		name:   "a next-line suppression on the first import moves with it when it sorts later",
		source: "// eslint-disable-next-line no-explicit-any\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\n// eslint-disable-next-line no-explicit-any\nimport zebra from 'zebra';\n",
	},
	{
		// Both spellings stacked, as a file linted by both engines writes them. Each silences the line
		// under it, so the run moves whole and in order.
		name:   "a run of next-line suppressions on the first import moves whole",
		source: "// eslint-disable-next-line no-explicit-any\n// cohere-disable-next-line no-explicit-any\nimport zebra from 'zebra';\nimport React from 'react';\n",
		fixed:  "// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Third-party\n// eslint-disable-next-line no-explicit-any\n// cohere-disable-next-line no-explicit-any\nimport zebra from 'zebra';\n",
	},
	{
		// The suppression is the import's and moves into the section. The preamble above it is the
		// file's and stays above every header.
		name:   "a preamble stays above the header while the first import's suppression moves",
		source: "// Copyright 2026\n\n// eslint-disable-next-line no-explicit-any\nimport zebra from 'zebra';\nimport React from 'react';\n",
		fixed:  "// Copyright 2026\n\n// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Third-party\n// eslint-disable-next-line no-explicit-any\nimport zebra from 'zebra';\n",
	},
}

func TestConsistencyOrganizeImportsFixesTheSection(test *testing.T) {
	test.Parallel()
	for _, testCase := range organizedImportsFixCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFixedSource(test,
				rule_testing.Run(test, ConsistencyRequireOrganizedImports, "Component.tsx", testCase.source),
				testCase.fixed)
		})
	}
}

// organizedImportsBarrierCases pins the barrier: a side-effect import never moves, and imports sort
// only within the runs between side-effect imports. Each section reports, and its fix writes each run
// sorted and each side-effect import where it was written, under its own group's header.
var organizedImportsBarrierCases = []organizedImportsFixCase{
	{
		// Base's command line: the registration that makes `@nexus` resolvable is written first,
		// and it stays first while the run below it is sorted.
		name:   "the registration Base's command line writes first stays first",
		source: "import './RegisterRuntime';\nimport { Thing } from '@nexus/source/Thing';\nimport { Alpha } from '@nexus/source/Alpha';\nimport { Command } from './Command';\n\nexport const X = 1;\n",
		fixed:  "// Dependencies - Local Components\nimport './RegisterRuntime';\n\n// Dependencies - Nexus\nimport { Alpha } from '@nexus/source/Alpha';\nimport { Thing } from '@nexus/source/Thing';\n\n// Dependencies - Local Components\nimport { Command } from './Command';\n\nexport const X = 1;\n",
	},
	{
		name:   "a run out of order on each side of a side-effect import",
		source: "import zebra from 'zebra';\nimport alpha from 'alpha';\nimport 'mid-polyfill';\nimport { Thing } from './Thing';\nimport React from 'react';\n",
		fixed:  "// Dependencies - Third-party\nimport alpha from 'alpha';\nimport zebra from 'zebra';\n\n// Dependencies - Third-party\nimport 'mid-polyfill';\n\n// Dependencies - Frameworks\nimport React from 'react';\n\n// Dependencies - Local Components\nimport { Thing } from './Thing';\n",
	},
	{
		// The run above is out of order inside itself and is sorted. Alpha sorts ahead of both, but
		// it is written below the side-effect import and stays there.
		name:   "a run is sorted within itself and never across a side-effect import",
		source: "import zebra from 'zebra';\nimport beta from 'beta';\nimport './x';\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport beta from 'beta';\nimport zebra from 'zebra';\n\n// Dependencies - Local Components\nimport './x';\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\n",
	},
	{
		name:   "two adjacent side-effect imports keep their order, each under its header",
		source: "import 'zeta-polyfill';\nimport 'alpha-polyfill';\n",
		fixed:  "// Dependencies - Third-party\nimport 'zeta-polyfill';\n\n// Dependencies - Third-party\nimport 'alpha-polyfill';\n",
	},
	{
		// Local Components sorts after Third-party, but the local import is written above the
		// polyfill and stays there.
		name:   "an import written above a side-effect import stays above it",
		source: "import thing from './Thing';\nimport 'alpha-polyfill';\n",
		fixed:  "// Dependencies - Local Components\nimport thing from './Thing';\n\n// Dependencies - Third-party\nimport 'alpha-polyfill';\n",
	},
	{
		// The polyfill would sort between alpha and zebra by its specifier. It stays last.
		name:   "a side-effect import written last stays last",
		source: "import alpha from 'alpha';\nimport zebra from 'zebra';\nimport 'mid-polyfill';\n",
		fixed:  "// Dependencies - Third-party\nimport alpha from 'alpha';\nimport zebra from 'zebra';\n\n// Dependencies - Third-party\nimport 'mid-polyfill';\n",
	},
	{
		// The stack the run ends with keeps its order, the registration first, while the run above it
		// is sorted.
		name:   "a side-effect import written last keeps its place below a sorted run",
		source: "import zebra from 'zebra';\nimport alpha from 'alpha';\nimport './RegisterRuntime';\n",
		fixed:  "// Dependencies - Third-party\nimport alpha from 'alpha';\nimport zebra from 'zebra';\n\n// Dependencies - Local Components\nimport './RegisterRuntime';\n",
	},
	{
		// By its specifier the side-effect import would sort below alpha. It stays first.
		name:   "a side-effect import written first stays first",
		source: "import 'zzz-side';\nimport a from 'alpha';\n\nexport const X = 1;\n",
		fixed:  "// Dependencies - Third-party\nimport 'zzz-side';\n\n// Dependencies - Third-party\nimport a from 'alpha';\n\nexport const X = 1;\n",
	},
	{
		// Zebra and alpha would trade places across the polyfill if they sorted as one run.
		name:   "a side-effect import in the middle keeps an import on each side",
		source: "import zebra from 'zebra';\nimport 'mid-polyfill';\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport zebra from 'zebra';\n\n// Dependencies - Third-party\nimport 'mid-polyfill';\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\n",
	},
	{
		// Sorted across its side-effect import under one header, which is canonical only if the
		// side-effect import sorts by its specifier. Each run is its own block.
		name:   "a section sorted across a side-effect import under one header",
		source: "// Dependencies - Third-party\nimport alpha from 'alpha';\nimport 'mid-polyfill';\nimport zebra from 'zebra';\n\nexport const X = 1;\n",
		fixed:  "// Dependencies - Third-party\nimport alpha from 'alpha';\n\n// Dependencies - Third-party\nimport 'mid-polyfill';\n\n// Dependencies - Third-party\nimport zebra from 'zebra';\n\nexport const X = 1;\n",
	},
	{
		// A comment a reader wrote above a side-effect import, and one trailing it, stay with it.
		name:   "a side-effect import keeps the comments it carries",
		source: "import zebra from 'zebra';\n// installs the error handlers\nimport './Preload'; // first\nimport alpha from 'alpha';\n",
		fixed:  "// Dependencies - Third-party\nimport zebra from 'zebra';\n\n// Dependencies - Local Components\n// installs the error handlers\nimport './Preload'; // first\n\n// Dependencies - Third-party\nimport alpha from 'alpha';\n",
	},
}

func TestConsistencyOrganizeImportsSortsOnlyBetweenSideEffectImports(test *testing.T) {
	test.Parallel()
	for _, testCase := range organizedImportsBarrierCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyRequireOrganizedImports, "Component.tsx", testCase.source)
			rule_testing.ExpectFindings(test, result, "importsNotOrganized")
			rule_testing.ExpectFixedSource(test, result, testCase.fixed)
		})
	}
}

// organizedImportsUnfixableCases are the sections the rule reports without a fix.
//
// Each still reports. The finding is unchanged and a reader reorders the section by hand, which is
// what the rule did for every file before it could fix anything. What changed is only that the
// fixer says nothing rather than guessing.
var organizedImportsUnfixableCases = []struct {
	name   string
	source string
}{
	{
		// A statement between two imports runs before the imports below it. The rendering appends it
		// after every one of them, which would move code across an evaluation boundary, and there is
		// no correct alternative: the canonical form has no place to put a statement mid-section when
		// the imports around it are being reordered.
		name:   "a file with an interleaved statement",
		source: "import alpha from 'alpha';\nconsole.info('between');\nimport React from 'react';\n",
	},
	// The rest are suppressions above the first import that it does not own. Each sits outside the
	// compared section, so a fix would rewrite everything beneath it and leave it silencing a group
	// header or a different stretch of the section, which is what the original's fix does and the
	// defect this refusal exists to avoid inheriting. Each differs from "a next-line suppression on
	// the first import moves with it when it sorts later", which is fixed, in the one way that makes
	// the suppression not the import's.
	{
		// The line it silences is the blank one.
		name:   "a next-line suppression with a blank line under it",
		source: "// eslint-disable-next-line no-explicit-any\n\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
	{
		// The line it silences is the comment.
		name:   "a next-line suppression with a comment between it and the first import",
		source: "// eslint-disable-next-line no-explicit-any\n// why zebra\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
	{
		// It trails the statement above, and the rendering drops a comment that trails a line it does
		// not hold, so a fix would delete it.
		name:   "a next-line suppression trailing code above the section",
		source: "export const before = 1; // eslint-disable-next-line no-explicit-any\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
	{
		// A range disable covers everything from its line down, so it is not one import's even when
		// it sits directly above one.
		name:   "a range disable directly above the first import",
		source: "/* cohere-disable no-explicit-any */\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
	{
		// The file's own disable, at the top above everything.
		name:   "a file-wide disable at the top of the file",
		source: "/* eslint-disable */\n\nimport zebra from 'zebra';\nimport React from 'react';\nimport alpha from 'alpha';\n",
	},
}

func TestConsistencyOrganizeImportsDeclinesToFixWhatItCannotMove(test *testing.T) {
	test.Parallel()
	for _, testCase := range organizedImportsUnfixableCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyRequireOrganizedImports, "Component.tsx", testCase.source)
			rule_testing.ExpectFindings(test, result, "importsNotOrganized")
			if len(result.Diagnostics) > 0 && len(result.Diagnostics[0].Fixes) > 0 {
				test.Errorf("%s must not be fixed", testCase.name)
			}
		})
	}
}

// TestConsistencyOrganizeImportsNeverRendersAnImportAcrossASideEffectImport renders every fixture above
// and asserts that no import lands on the other side of a side-effect import from where it was written.
//
// The rendering is the verdict and the fix both, so a rendering that moved an import across a
// side-effect import would change the order modules evaluate in. canonicalBlocks never does, by
// construction, so there is no check for it in the rule. This pins the construction instead.
//
// "Across" is read pairwise from the parsed rendering. For a side-effect import S and any other import
// X, X crosses S when it is above S in the source and below S in the rendering, or the other way round.
// Two side-effect imports trading places count too, since each crosses the other.
func TestConsistencyOrganizeImportsNeverRendersAnImportAcrossASideEffectImport(test *testing.T) {
	test.Parallel()

	sources := []string{organizedImportsGeneratedSource}
	for _, testCase := range organizedImportsFiringCases {
		sources = append(sources, testCase.source)
	}
	for _, testCase := range organizedImportsSilentCases {
		sources = append(sources, testCase.source)
	}
	for _, testCase := range organizedImportsFixCases {
		sources = append(sources, testCase.source)
	}
	for _, testCase := range organizedImportsBarrierCases {
		sources = append(sources, testCase.source)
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

		renderedPosition, matched := renderedPositions(written, rendered)
		if !matched {
			test.Errorf("the rendering of %q does not hold the imports the source writes:\n%q",
				source, section.rendering)
			continue
		}

		for sideEffect := range written {
			if !written[sideEffect].isSideEffect {
				continue
			}
			sectionsWithASideEffectImport++
			for other := range written {
				if other == sideEffect {
					continue
				}
				if (other < sideEffect) != (renderedPosition[other] < renderedPosition[sideEffect]) {
					test.Errorf("the rendering of %q moves %q across %q:\n%q",
						source, written[other].text, written[sideEffect].text, section.rendering)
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
	isSideEffect bool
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
			isSideEffect: isSideEffectImport(statement),
		})
	}
	return listed
}

// renderedPositions maps each written import to its position in the rendering, matching by text and
// taking repeats in order, and is false when the two do not hold the same imports.
func renderedPositions(written []writtenImport, rendered []writtenImport) ([]int, bool) {
	if len(written) != len(rendered) {
		return nil, false
	}
	taken := make([]bool, len(rendered))
	positions := make([]int, len(written))
	for writtenIndex := range written {
		found := false
		for renderedIndex := range rendered {
			if taken[renderedIndex] || rendered[renderedIndex].text != written[writtenIndex].text {
				continue
			}
			taken[renderedIndex] = true
			positions[writtenIndex] = renderedIndex
			found = true
			break
		}
		if !found {
			return nil, false
		}
	}
	return positions, true
}

// TestConsistencyOrganizeImportsGroupsTheProductNexusWithNexus pins `@nexus-project/`, the product's own nexus, in
// the Nexus group, and a package that only shares its prefix outside it. The clean case is the shape Base's schema
// command writes: one Nexus header holding both aliases, here in the canonical byte order, where `-` sorts before `/`.
func TestConsistencyOrganizeImportsGroupsTheProductNexusWithNexus(test *testing.T) {
	test.Parallel()
	for source, want := range map[string]string{
		"@nexus-project/source/api/Thing": "Nexus",
		"@nexus-projects/x":               "Third-party",
	} {
		if got := classifyImport(source, false, []string{"Thing"}); got != want {
			test.Errorf("classifyImport(%q) = %q, want %q", source, got, want)
		}
	}

	result := rule_testing.Run(test, ConsistencyRequireOrganizedImports, "ApiWorkerServedSchema.ts",
		"/*\n * Written by `base graphql schema generate`.\n */\n\n// Dependencies - Nexus\nimport { ApiWorkerSchema } from '@nexus-project/source/workers/api/ApiWorkerSchema';\nimport { BaseFoundationSchema } from '@nexus/source/base/BaseFoundationSchema';\n\nexport const ApiWorkerServedSchema = { ...BaseFoundationSchema, ...ApiWorkerSchema };\n")
	rule_testing.ExpectClean(test, result)
}

// TestConsistencyOrganizeImportsGroupsOnlyTheBaseAliasAsBase pins `@base/` in the Base group and keeps out what only
// looks like it: a package that shares the prefix without its slash, and a relative path through a folder whose name
// holds the word. A type-only Base import is still Base, as a type-only Nexus import is still Nexus.
func TestConsistencyOrganizeImportsGroupsOnlyTheBaseAliasAsBase(test *testing.T) {
	test.Parallel()
	testCases := []struct {
		source     string
		isTypeOnly bool
		localNames []string
		want       string
	}{
		{source: "@base/source/BaseThing", want: "Base"},
		{source: "@base/source/BaseThing", isTypeOnly: true, want: "Base"},
		// A hook-named import from Base is Base too, as api's email templates import useEmailTemplateSettings.
		{
			source:     "@base/source/UseEmailTemplateSettings",
			localNames: []string{"useEmailTemplateSettings"},
			want:       "Base",
		},
		{source: "@basement/x", want: "Third-party"},
		{source: "@base-ui/react", want: "Third-party"},
		{source: "../base/thing", want: "Local Components"},
		{source: "../database/x", want: "Local Components"},
	}
	for _, testCase := range testCases {
		test.Run(testCase.source, func(test *testing.T) {
			test.Parallel()
			localNames := testCase.localNames
			if localNames == nil {
				localNames = []string{"Thing"}
			}
			if got := classifyImport(testCase.source, testCase.isTypeOnly, localNames); got != testCase.want {
				test.Errorf("classifyImport(%q, %v) = %q, want %q",
					testCase.source, testCase.isTypeOnly, got, testCase.want)
			}
		})
	}
}
