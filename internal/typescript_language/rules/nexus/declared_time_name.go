package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// The rules that hold a time's name against its type, nexus/consistency-require-time-unit for a number and
// nexus/consistency-no-duration-at-name for a Duration, judge the same declarations in the same order, and differ in
// which names say a time and which types are wrong for one. This is what they share.

// declaredTimeName is what one of those rules asks of a name and of its type, and how it reports the name both find.
type declaredTimeName struct {
	// saysTime is whether a name's words say the time the rule is about.
	saysTime func(name string) bool
	// holdsWrongType is whether the declaration node names has the type the rule refuses.
	holdsWrongType func(node *ast.Node) bool
	// holdsWrongField is whether node names a schema's field that holds the type the rule refuses, or nil for a rule
	// that reads no schema.
	holdsWrongField func(node *ast.Node) bool
	// report reports the name, once both hold and the declaration is this file's own.
	report func(node *ast.Node, name string)
}

// declaredTimeNameListeners judge each name a file declares, once, where it was chosen. The questions run cheapest
// first: where the name is declared, then whether its words say a time, which stop nearly every name, so most
// declarations cost the checker nothing. The program and the file's path from the project root, fromRoot, are the
// rule's own, handed in so each rule reads and declares them for itself (repeatsJudgedDeclaration,
// newDeclaredNameOwnership).
func declaredTimeNameListeners(
	ruleContext rule.Context,
	program rule.Program,
	fromRoot string,
	asks declaredTimeName,
) rule.Listeners {
	ownership := newDeclaredNameOwnership(ruleContext, fromRoot)
	return declaredNameListeners(func(node *ast.Node) {
		if !declaresHeldValue(node) {
			return
		}
		name := declaredNameText(node)
		// A quoted key no identifier could spell, `'max-age'`, names something outside the language.
		if node.Kind == ast.KindStringLiteral && !scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
			return
		}
		if !asks.saysTime(name) {
			return
		}
		property, declared := ownership.declares(node, name)
		if !declared || (property && opensWithCapital(name)) {
			return
		}
		// The builders take a field's object as a record of schemas, whose index signature gives every key, so a
		// field's name is no record entry's.
		isField := asks.holdsWrongField != nil && asks.holdsWrongField(node)
		if !isField && !asks.holdsWrongType(node) {
			return
		}
		if repeatsJudgedDeclaration(ruleContext, program, node) ||
			(!isField && namesRecordEntry(ruleContext, node)) || !ownership.confirms(node, property) ||
			isMadeUpTestKey(ruleContext, node) {
			return
		}
		asks.report(node, name)
	})
}
