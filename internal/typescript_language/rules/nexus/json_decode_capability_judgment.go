package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// jsonDecodeCapabilityJudgment is one file's state: nexus's Json module, read of the program on the first use of a
// `parse` off a name spelled `JSON`, since most files have none. decode and decodeOrThrow each ask whether the module
// exports one of the two calls the message names, and the program is judged only where it exports both.
type jsonDecodeCapabilityJudgment struct {
	decode        *capabilityJudgment
	decodeOrThrow *capabilityJudgment
}

// checkPropertyAccess reports `JSON.parse`, `JSON?.parse` and `globalThis.JSON.parse`.
func (judgment *jsonDecodeCapabilityJudgment) checkPropertyAccess(node *ast.Node) {
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier || name.Text() != jsonParseProperty {
		return
	}
	if judgment.isJsonGlobal(node.AsPropertyAccessExpression().Expression) {
		judgment.report(node)
	}
}

// checkElementAccess reports `JSON['parse']`, a key written as a string. A computed key names no property the rule
// can read.
func (judgment *jsonDecodeCapabilityJudgment) checkElementAccess(node *ast.Node) {
	access := node.AsElementAccessExpression()
	if access.ArgumentExpression == nil || !ast.IsStringLiteralLike(access.ArgumentExpression) ||
		access.ArgumentExpression.Text() != jsonParseProperty {
		return
	}
	if judgment.isJsonGlobal(access.Expression) {
		judgment.report(node)
	}
}

// checkBindingPattern reports each element of a declared pattern that takes `parse` from `JSON`: the pattern of a
// variable, a parameter or a nested element whose initializer is the global.
func (judgment *jsonDecodeCapabilityJudgment) checkBindingPattern(node *ast.Node) {
	parent := node.Parent
	if parent == nil || parent.Name() != node {
		return
	}
	switch parent.Kind {
	case ast.KindVariableDeclaration, ast.KindParameter, ast.KindBindingElement:
	default:
		return
	}
	initializer := parent.Initializer()
	if initializer == nil {
		return
	}
	for _, element := range node.AsBindingPattern().Elements.Nodes {
		binding := element.AsBindingElement()
		if binding.DotDotDotToken != nil {
			// A rest element takes every property but none by name, and `parse` lands in an object, not a call.
			continue
		}
		key := binding.PropertyName
		if key == nil {
			key = binding.Name()
		}
		if jsonPatternKeyIsParse(key) && judgment.isJsonGlobal(initializer) {
			judgment.report(element)
		}
	}
}

// checkAssignmentPattern reports each member of an assigned pattern, `({ parse } = JSON)`, that takes `parse`. The
// parser reads an assignment's pattern as an object literal, so only one on the left of an `=` is a pattern.
func (judgment *jsonDecodeCapabilityJudgment) checkAssignmentPattern(node *ast.Node) {
	parent := node.Parent
	if parent == nil || !ast.IsAssignmentExpression(parent, true) {
		return
	}
	assignment := parent.AsBinaryExpression()
	if assignment.Left != node {
		return
	}
	for _, member := range node.AsObjectLiteralExpression().Properties.Nodes {
		var key *ast.Node
		switch member.Kind {
		case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
			key = member.Name()
		default:
			continue
		}
		if jsonPatternKeyIsParse(key) && judgment.isJsonGlobal(assignment.Right) {
			judgment.report(member)
		}
	}
}

// jsonPatternKeyIsParse says whether a pattern's key names `parse`: written as a name, a string, or a computed string.
func jsonPatternKeyIsParse(key *ast.Node) bool {
	if key == nil {
		return false
	}
	written := key
	if key.Kind == ast.KindComputedPropertyName {
		written = key.AsComputedPropertyName().Expression
	}
	if written.Kind != ast.KindIdentifier && !ast.IsStringLiteralLike(written) {
		return false
	}
	return written.Text() == jsonParseProperty
}

// isJsonGlobal says whether an expression, through parentheses, is the global `JSON` in a program whose nexus exports
// both calls the message names. The name is compared before the checker is asked anything.
func (judgment *jsonDecodeCapabilityJudgment) isJsonGlobal(expression *ast.Node) bool {
	return judgment.decode.isGlobal(ast.SkipParentheses(expression), jsonParseGlobal) &&
		judgment.decodeOrThrow.programHasCapability()
}

// report reports one use of `JSON.parse` on node, with no fix: see CorrectnessRequireJsonDecode for why neither call is
// the same.
func (judgment *jsonDecodeCapabilityJudgment) report(node *ast.Node) {
	judgment.decode.ruleContext.ReportNode(node, rule.Message{
		Id:          jsonParseText.Id,
		Description: jsonParseText.Render(map[string]string{"module": jsonDecodeModule}),
	})
}
