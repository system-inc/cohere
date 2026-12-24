package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// saysUnitBeside reports a number whose unit is declared beside it, `interval` in
// `{ interval: number; intervalUnit: 'day' | 'month' }`: a neighbour with the same whole name and Unit after it, which
// holds text or an enum's member. The two are one time together, and a Duration can't hold it, since a month is no
// fixed length. A `weightUnit` beside it is another number's, and a plain `unit` could be.
func saysUnitBeside(ruleContext rule.Context, fields *schemaFieldReader, name *ast.Node) bool {
	declaration := namedDeclaration(name)
	unitName := foldedName(name) + "unit"
	for _, neighbour := range declaredBeside(declaration) {
		key := declaredKey(neighbour)
		if key != nil && foldedName(key) == unitName &&
			(isUnitType(declaredNameType(ruleContext, key)) || fields.holds(key, isUnitType)) {
			return true
		}
	}
	return false
}

// declaredBeside are the declarations of the type, the class, the object or the parameter list a declaration is in,
// itself among them, and none for one that is in none of these, as a variable is.
func declaredBeside(declaration *ast.Node) []*ast.Node {
	owner := declaration.Parent
	switch {
	case declaration.Kind == ast.KindParameter:
		return owner.Parameters()
	case owner.Kind == ast.KindObjectLiteralExpression:
		return owner.Properties()
	case owner.Kind == ast.KindInterfaceDeclaration, owner.Kind == ast.KindTypeLiteral, ast.IsClassLike(owner):
		return owner.Members()
	}
	return nil
}

// declaredKey is the node that spells a declaration's name, inside its brackets for a key written `['interval']`, and
// nil for a declaration with no such name, a spread or a destructured parameter.
func declaredKey(declaration *ast.Node) *ast.Node {
	name := declaration.Name()
	if name != nil && name.Kind == ast.KindComputedPropertyName {
		name = name.Expression()
	}
	if name == nil || name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral &&
		name.Kind != ast.KindPrivateIdentifier {
		return nil
	}
	return name
}

// foldedName is a name with its case and its underscores set aside, so `interval_unit` and `INTERVAL_UNIT` read as
// `intervalUnit` does.
func foldedName(name *ast.Node) string {
	return strings.ToLower(strings.ReplaceAll(declaredNameText(name), "_", ""))
}

// isUnitType reports a type that can say a unit: text or an enum's members, alone or with undefined or null.
func isUnitType(valueType *checker.Type) bool {
	if valueType == nil {
		return false
	}
	saysUnit := false
	for part := range type_checking.UnionTypePartsSequence(valueType) {
		switch {
		case part.Flags()&(checker.TypeFlagsStringLike|checker.TypeFlagsEnumLike) != 0:
			saysUnit = true
		case part.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) == 0:
			return false
		}
	}
	return saysUnit
}
