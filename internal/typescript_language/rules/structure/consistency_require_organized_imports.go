package structure

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequireOrganizedImportsText is the rule's message, whose wording lives in
// `policy/messages/typescript/consistency-require-organized-imports.json`.
var consistencyRequireOrganizedImportsText = policy.MessageOf(
	"structure/consistency-require-organized-imports",
	"importsNotOrganized",
)

// messageImportsNotOrganized is the finding, rendered when it is reported so the text comes from the current catalog.
func messageImportsNotOrganized() rule.Message {
	return rule.Message{
		Id:          consistencyRequireOrganizedImportsText.Id,
		Description: consistencyRequireOrganizedImportsText.Render(nil),
	}
}

// ConsistencyRequireOrganizedImports flags a file whose import section is not in canonical form.
//
//	valid:   // Dependencies - Platform
//	         import React from 'react';
//
//	         // Dependencies - Structure
//	         import { titleCase } from '@structure/source/utilities/Strings';
//
//	invalid: import { titleCase } from '@structure/source/utilities/Strings';
//	         import React from 'react';
//
// # What canonical means, exactly
//
// Every import sits under a heading named by where its code comes from, farthest to nearest
// (#76rs2g8), so a reader writing an import knows its heading from the line being typed:
//
//	Platform        what the code runs on, a closed list: `node:` and the bare Node built-ins, `cloudflare:`,
//	                `@cloudflare/workers-types`, and `react`, `react-dom` and `next` with their subpaths
//	Third-party     every other package
//	Nexus           `@nexus/`
//	Base, Structure `@base/` or `@structure/`, whichever the tree is built on
//	Nexus Project   `@nexus-project/`
//	Project         `@project/`
//	(another alias) its own heading, its name in title case: `@connected/` is Connected
//	Local           every relative path, one through a folder named nexus among them
//
// The aliases come from the tree: they are the `paths` keys shaped `@name/*` in the program's compiler options, so
// an alias the tree does not declare is Third-party, and a program with no `paths` has none
// (imports.PathAliases). The headings are emitted in that order, each preceded by `// Dependencies - <Heading>`,
// with one blank line between consecutive headings and none before the first. An empty heading emits nothing at
// all. Inside a heading, statements sort by module path (imports.CompareModulePaths), with no subheadings and no
// package first.
//
// One statement per module: a module's imports merge into one, type-only names inline,
// `import { AnimatedButton, type AnimatedButtonProperties }`, where the language allows it (planMerges).
//
// A `'use client'` or `'use server'` directive, when it is the first statement and an import is the second, is
// re-emitted with a fixed trailing comment and a blank line under it, above every group header. The comments between
// the two stay there, as they were written. With another directive or any code between, nothing above the imports is
// part of the section.
//
// # A side-effect import is a barrier
//
// A side-effect import (`import './RegisterRuntime'`, one with no import clause) never moves. The
// imports split, in source order, into those barriers and the runs of other imports between them.
// Each run is laid out as the paragraphs above lay out a whole section, and each barrier stays where
// it was written, as a block of its own under its own group's header. Every block, a run's groups
// and each barrier alike, is separated from the next by one blank line, so a group can head more
// than one block in a section:
//
//	valid:   // Dependencies - Local
//	         import './RegisterRuntime';
//
//	         // Dependencies - Nexus
//	         import { Alpha } from '@nexus/source/Alpha';
//	         import { Thing } from '@nexus/source/Thing';
//
//	         // Dependencies - Local
//	         import { Command } from './Command';
//
// Imports evaluate in the order they are written, and a side-effect import exists to run: a runtime
// registration that makes the imports below it resolvable, a preload that installs error handlers
// before the modules below it load. A canonical form that moved one, or moved another import across
// one, would change what the program does, and its fix would break the file. This is what
// simple-import-sort and the TypeScript language service's organizeImports do too. A section with
// no side-effect import is a single run.
//
// What the barrier does not guard: a plain import whose module registers something when it is
// evaluated (a provider that adds itself to a registry) depends on evaluation order just the same,
// but nothing in its syntax says so, so it sorts like any other import. Keeping that order is the
// importer's job, by making the registration explicit rather than leaning on import order. The
// barrier is not a promise that evaluation order holds everywhere.
//
// # This is one of our own rules, so there is no oxc corpus
//
// The headings and the merge are the design on #76rs2g8, and this rule is where they are built first; an ESLint
// twin follows it. The section mechanics below, the directive, the comments and the fix's declines, were pinned by
// running that twin through its Linter API on constructed inputs, and the barrier was built in both engines
// together.
//
// # What the fix writes, and what it declines
//
// The fix writes the canonical rendering over the section, the same text the comparison used, in the
// file's own line endings. Which ones a file has is the formatter's to say, so they are no finding here. The
// original's fixer carries three defects, each measured on the real rule:
//
//	a suppression above the first import is left above the first group header. `importSectionStart`
//	  is set to `firstImport.range[0]`, which is past the comment, so the replaced range starts below
//	  it, and the rewrite writes a header between the suppression and the import it silenced.
//	a trailing comment migrates to a different import. `import z from 'zebra'; // note about zebra`
//	  followed by `import a from 'alpha'` came back with `// note about zebra` sitting above the
//	  alpha import, because a trailing comment reads as a leading comment of the next node.
//	a statement written between two imports is moved below both, which changes evaluation order.
//
// Here a trailing comment travels with the import it trails, a next-line suppression written directly
// above an import travels with that import, and any other comment above the first import is
// outside the replaced span. Three shapes are reported without a fix, because no rewrite of
// them keeps what the file means: a statement between two imports has no correct home once the
// imports around it are reordered, a suppression can end up covering something else (movesASuppression),
// and a suppression carried by a statement that merges would come to cover the merged one. A reader
// reorders those by hand.
//
// # It reads the program's compiler options
//
// The aliases are the program's `paths`, so the rule declares ReadsCompilerOptions. The findings cache already keys
// on the tsconfig and every file its `extends` chain reads, so a changed alias replays no stale verdict.
//
// # The finding points at the first import declaration
//
// Measured on the original: the report is anchored on `imports[0]` in every reporting case,
// including the ones where the import that is out of place is somewhere else entirely, and
// including the `'use client'` cases where the thing that is wrong is the directive's comment. The
// span is that declaration's own text.
var ConsistencyRequireOrganizedImports = rule.Rule[rule.NoOptions]{
	Name:         "structure/consistency-require-organized-imports",
	ProgramReads: rule.ReadsCompilerOptions,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) {
				checkImportOrganization(ruleContext, node)
			},
		}
	},
}

// organizedImportSection is one file's import section and the canonical rendering it is compared
// against.
type organizedImportSection struct {
	importDeclarations []*ast.Node
	// classified is what the rendering made of each of importDeclarations, in the same order.
	classified   []classifiedImport
	sectionStart int
	sectionEnd   int
	// importsStart is where the imports begin: at sectionStart, or below it when the section opens with directiveNode,
	// with the preamble between (importsUnderDirective).
	importsStart  int
	directiveNode *ast.Node
	preamble      []comments.Comment
	// rendering is the canonical text of the span from sectionStart to sectionEnd, which is also what
	// the fix writes there, with a line feed at the end of each line whatever the file has.
	rendering string
	// fixable is false when the rendering merges a statement it cannot write back safely (planMerges).
	fixable bool
}

// checkImportOrganization compares a file's import section against its canonical rendering.
//
// A KindSourceFile listener rather than a per-import one, because the judgment is about the section
// as a whole: no single import is wrong on its own, and reporting per-import would produce one
// finding per file times however many imports it holds.
func checkImportOrganization(ruleContext rule.Context, sourceFile *ast.Node) {
	section, hasSection := renderImportSection(ruleContext, sourceFile)
	if !hasSection {
		return
	}
	sourceText := ruleContext.SourceFile.Text()
	if withLineFeeds(sourceText[section.sectionStart:section.sectionEnd]) == section.rendering {
		return
	}

	/*
	 * The fix is the rendering the comparison just used, written back over the span it was compared
	 * against. Nothing is recomputed: a fix derived from a second rendering could disagree with the
	 * verdict that produced it, and a rule that reports one thing and writes another is worse than
	 * one that only reports.
	 *
	 * `losesAStatement` is what makes this shippable. Two of the original fixer's three defects are
	 * repaired at the rendering (a trailing comment now travels with the import it trails, and a
	 * comment above the section is either the first import's own next-line suppression, which travels
	 * with it, or outside the replaced span), and the third cannot be: a statement written between two
	 * imports has no correct home in a section whose imports are being reordered. Those files are
	 * reported without a fix, and so is the one other shape whose fix would change what the file
	 * means, a suppression that would come to cover something else. A side-effect import needs no
	 * check here, because the rendering never moves one (canonicalBlocks).
	 */
	if losesAStatement(ruleContext.SourceFile, section) || !section.fixable ||
		losesAComment(ruleContext.SourceFile, comments.ForFile(ruleContext), section) ||
		movesASuppression(ruleContext.SourceFile, comments.ForFile(ruleContext), section) {
		ruleContext.ReportNode(section.importDeclarations[0], messageImportsNotOrganized())
		return
	}

	ruleContext.Report(rule.Diagnostic{
		Range:      rule.TokenRange(ruleContext.SourceFile, section.importDeclarations[0]),
		Message:    messageImportsNotOrganized(),
		SourceFile: ruleContext.SourceFile,
		Fixes: []rule.Fix{rule.ReplaceRange(core.NewTextRange(section.sectionStart, section.sectionEnd),
			withLineEndingsOf(sourceText, section.rendering))},
		TakesOut: rewrittenComments(comments.ForFile(ruleContext), section),
	})
}

// renderImportSection finds a file's import section and renders its canonical form, and is false for a
// file with no section to compare.
func renderImportSection(ruleContext rule.Context, sourceFile *ast.Node) (organizedImportSection, bool) {
	statements := sourceFile.AsSourceFile().Statements
	if statements == nil {
		return organizedImportSection{}, false
	}

	importDeclarations := []*ast.Node{}
	for _, statement := range statements.Nodes {
		if statement.Kind == ast.KindImportDeclaration {
			importDeclarations = append(importDeclarations, statement)
		}
	}
	// A file with no imports has no section to organize. The original returns here too, and it is
	// load-bearing rather than an optimization: without it every file in the tree that imports
	// nothing would render an empty section and compare unequal to itself.
	if len(importDeclarations) == 0 {
		return organizedImportSection{}, false
	}

	sourceFileNode := ruleContext.SourceFile
	sourceText := sourceFileNode.Text()
	fileComments := comments.ForFile(ruleContext)

	directive, directiveNode := leadingDirective(statements)

	sectionStart := importSectionStart(
		sourceFileNode,
		fileComments,
		importDeclarations[0],
		comments.LeadingRunFor(ruleContext, importDeclarations[0]),
	)
	importsStart := sectionStart
	var preamble []comments.Comment
	if directiveNode != nil {
		sectionStart = tokenStart(sourceFileNode, directiveNode)
		preamble, importsStart = importsUnderDirective(
			sourceFileNode,
			fileComments,
			importDeclarations[0],
			directiveNode,
		)
	}

	pathAliases := imports.PathAliasesFor(ruleContext)
	classified := classifyDeclarations(
		sourceFileNode,
		sourceText,
		fileComments,
		importDeclarations,
		importsStart,
		pathAliases,
	)

	interleaved, sectionEnd := interleavedStatements(
		sourceFileNode,
		sourceText,
		fileComments,
		statements,
		importDeclarations,
		sectionStart,
	)
	if sectionEnd > len(sourceText) {
		return organizedImportSection{}, false
	}

	blocks, fixable := canonicalBlocks(classified, pathAliases.Headings())
	return organizedImportSection{
		importDeclarations: importDeclarations,
		classified:         classified,
		sectionStart:       sectionStart,
		sectionEnd:         sectionEnd,
		importsStart:       importsStart,
		directiveNode:      directiveNode,
		preamble:           preamble,
		rendering: withLineFeeds(
			renderSection(directive, preambleText(sourceText, preamble), blocks, interleaved),
		),
		fixable: fixable,
	}, true
}
