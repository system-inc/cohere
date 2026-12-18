package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// isDeclaredValueLiteral reports whether node, a literal type, is a string literal type our code declares as the
// values a thing can hold, and whose spelling is ours: the judgment
// nexus/consistency-require-pascal-case-string-literal and nexus/consistency-no-replaced-word share, the one asking a
// literal's shape and the other its words, so both read the same literals and leave the same ones alone (#rdj544w).
//
// A literal is one when it is a string, without whitespace, since a literal holding a space is text a person reads
// rather than the name of a value; in a TypeScript file, since a JSDoc type in a `.js` file is a vendored loader's or
// generated code's; at a position that declares values (pascalCaseLiteralDeclaresValues), never a type argument, an
// indexed access, a mapped or conditional type; outside a type named `...ExternalType`, `...ExternalInterface` or
// `...ExternalKindType` (rule.IsInExternalContractType); and not the type of a property a dependency or an External
// type declares too (pascalCaseLiteralFixedByAContract). The checker is asked last, only of a literal every other
// question let through.
func isDeclaredValueLiteral(ruleContext rule.Context, node *ast.Node) bool {
	literal := node.AsLiteralTypeNode().Literal
	if literal == nil ||
		(literal.Kind != ast.KindStringLiteral && literal.Kind != ast.KindNoSubstitutionTemplateLiteral) ||
		strings.ContainsFunc(literal.Text(), text.IsWhitespace) || ast.IsInJSFile(node) {
		return false
	}
	declaresValues, property := pascalCaseLiteralDeclaresValues(node)
	return declaresValues && !rule.IsInExternalContractType(node) &&
		!pascalCaseLiteralFixedByAContract(ruleContext, property)
}
