package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// holdsMoreThanBooleans reports a key, node, of an object written in a list where the same key of another object in
// that list holds something other than a boolean, `[{ asks: 5000 }, { asks: false }]`. The rows of a list share their
// keys, so such a key holds a time or `false`, or a value of any kind, and names no state. Undefined and null say
// nothing, as in a type that may be either.
func holdsMoreThanBooleans(ruleContext rule.Context, node *ast.Node) bool {
	member := objectLiteralMember(node)
	if member == nil {
		return false
	}
	row := member.Parent
	for ast.IsParenthesizedExpression(row.Parent) || ast.IsAssertionExpression(row.Parent) ||
		ast.IsSatisfiesExpression(row.Parent) {
		row = row.Parent
	}
	if row.Parent.Kind != ast.KindArrayLiteralExpression {
		return false
	}
	// The answer is one for every row, so a long list is read once for each key and not once for each row.
	answers := rule.Cached(ruleContext.FileCache, "nexus/list-row-keys", func() map[listRowKey]bool {
		return map[listRowKey]bool{}
	})
	asked := listRowKey{list: row.Parent, name: declaredNameText(node)}
	answer, isKnown := answers[asked]
	if !isKnown {
		answer = asked.holdsMoreThanBooleans(ruleContext)
		answers[asked] = answer
	}
	return answer
}

// listRowKey is a key the objects written in a list share.
type listRowKey struct {
	list *ast.Node
	name string
}

// holdsMoreThanBooleans is the answer for the key in any row of its list.
func (asked listRowKey) holdsMoreThanBooleans(ruleContext rule.Context) bool {
	return slices.ContainsFunc(asked.list.Elements(), func(element *ast.Node) bool {
		row := ast.SkipOuterExpressions(element, ast.OEKParentheses|ast.OEKAssertions|ast.OEKSatisfies)
		return row.Kind == ast.KindObjectLiteralExpression &&
			slices.ContainsFunc(row.Properties(), func(property *ast.Node) bool {
				key := property.Name()
				if key == nil || objectLiteralMember(key) == nil || declaredNameText(key) != asked.name {
					return false
				}
				held := declaredNameType(ruleContext, key)
				return !isBooleanNameType(held) && held.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) == 0
			})
	})
}
