package structure

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequireOrganizedImportsText is the rule's message, whose wording lives in
// `policy/messages/consistency-require-organized-imports.json`.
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
//	valid:   // Dependencies - Frameworks
//	         import React from 'react';
//
//	         // Dependencies - Utilities
//	         import { titleCase } from '@structure/source/utilities/Strings';
//
//	invalid: import { titleCase } from '@structure/source/utilities/Strings';
//	         import React from 'react';
//
// # What canonical means, exactly
//
// Every import is classified into one of twenty-three groups (`imports.OrganizedGroupOrder`). The groups are emitted
// in that fixed order, each preceded by `// Dependencies - <Group>`, with one blank line between
// consecutive groups and none before the first. An empty group emits nothing at all. Inside a
// group, imports sort by their module specifier string, byte-comparison ascending, with one
// exception: inside Frameworks, `react` sorts ahead of everything regardless of spelling, because
// it is the import every React file has and putting it first makes the block scannable.
//
// A `'use client'` or `'use server'` directive, when it is the first statement, is re-emitted with a
// fixed trailing comment and a blank line under it, above every group header.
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
//	valid:   // Dependencies - Local Components
//	         import './RegisterRuntime';
//
//	         // Dependencies - Nexus
//	         import { Alpha } from '@nexus/source/Alpha';
//	         import { Thing } from '@nexus/source/Thing';
//
//	         // Dependencies - Local Components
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
// # This is a house rule, so there is no oxc corpus
//
// The authority is `modules/cohere/eslint/structure/rules/ConsistencyRequireOrganizedImportsRule.ts`
// in the ahra tree, and every classification and mechanic below was pinned by running that rule
// through ESLint's Linter API on constructed inputs rather than by reading it. Where this comment
// states a behavior, a probe established it. The barrier was built in both engines together.
//
// # What the fix writes, and what it declines
//
// The fix writes the canonical rendering over the section, the same text the comparison used. The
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
// above the first import travels with that import, and any other comment above the first import is
// outside the replaced span. The other two shapes are reported without a fix, because no rewrite of
// them keeps what the file means: a statement between two imports has no correct home once the
// imports around it are reordered, and any other suppression above the section would end up
// silencing a group header. A reader reorders those by hand.
//
// # The finding points at the first import declaration
//
// Measured on the original: the report is anchored on `imports[0]` in every reporting case,
// including the ones where the import that is out of place is somewhere else entirely, and
// including the `'use client'` cases where the thing that is wrong is the directive's comment. The
// span is that declaration's own text.
var ConsistencyRequireOrganizedImports = rule.Rule[rule.NoOptions]{
	Name: "structure/consistency-require-organized-imports",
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
	sectionStart       int
	sectionEnd         int
	// rendering is the canonical text of the span from sectionStart to sectionEnd, which is also what
	// the fix writes there.
	rendering   string
	interleaved []string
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
	if sourceText[section.sectionStart:section.sectionEnd] == section.rendering {
		return
	}

	/*
	 * The fix is the rendering the comparison just used, written back over the span it was compared
	 * against. Nothing is recomputed: a fix derived from a second rendering could disagree with the
	 * verdict that produced it, and a rule that reports one thing and writes another is worse than
	 * one that only reports.
	 *
	 * `canRenderSafely` is what makes this shippable. Two of the original fixer's three defects are
	 * repaired at the rendering (a trailing comment now travels with the import it trails, and a
	 * comment above the section is either the first import's own next-line suppression, which travels
	 * with it, or outside the replaced span), and the third cannot be: a statement written between two
	 * imports has no correct home in a section whose imports are being reordered. Those files are
	 * reported without a fix, and so is the one other shape whose fix would change what the file
	 * means, a suppression above the section. A side-effect import needs no check here, because the
	 * rendering never moves one (canonicalBlocks).
	 */
	if !canRenderSafely(section.interleaved) ||
		suppressionPrecedesSection(sourceText, comments.ForFile(ruleContext), section.sectionStart) {
		ruleContext.ReportNode(section.importDeclarations[0], messageImportsNotOrganized())
		return
	}

	ruleContext.ReportNodeWithFixes(section.importDeclarations[0], messageImportsNotOrganized(),
		rule.ReplaceRange(core.NewTextRange(section.sectionStart, section.sectionEnd), section.rendering))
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
		sourceText,
		fileComments,
		importDeclarations[0],
		comments.LeadingRunFor(ruleContext, importDeclarations[0]),
		directiveNode,
	)

	descriptionBlock := fileDescriptionBlock(sourceFileNode, fileComments, importDeclarations[0], directiveNode)

	classified := classifyDeclarations(
		sourceFileNode,
		sourceText,
		fileComments,
		importDeclarations,
		sectionStart,
		descriptionBlock,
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

	rendering := renderSection(directive, descriptionBlock, classified, canonicalBlocks(classified), interleaved)
	return organizedImportSection{
		importDeclarations: importDeclarations,
		sectionStart:       sectionStart,
		sectionEnd:         sectionEnd,
		rendering:          rendering,
		interleaved:        interleaved,
	}, true
}
