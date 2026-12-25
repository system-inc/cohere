package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// exactReading is one judgment of an expression, for exactConst or exactHeld: the checker, whether values an
// ExactType contract holds count (held), whether every class is nominal (nominalClasses, adamic/nominal-class on for
// every file the program lints, asked only when a receiver needs it), which a method's declared exact result reads its
// receiver by (exactReceiverTrusted), and the
// declarations being judged further out (judging). A variable declaration, a member's property assignment or a field
// is added while its value is judged and taken back out after, so a value two paths reach (a diamond) is judged twice
// and only a true cycle ends as not exact.
type exactReading struct {
	typeChecker    *checker.Checker
	held           bool
	nominalClasses func() bool
	judging        map[*ast.Node]bool
}

// newExactReading is a reading with nothing being judged yet.
func newExactReading(typeChecker *checker.Checker, held bool, nominalClasses func() bool) *exactReading {
	return &exactReading{typeChecker: typeChecker, held: held, nominalClasses: nominalClasses,
		judging: map[*ast.Node]bool{}}
}

// value is whether expression is exact under the reading.
func (reading *exactReading) value(expression *ast.Node) bool {
	node := ast.SkipParentheses(expression)
	if reading.held {
		if literal := objectLiteralPastWrappers(node); literal != nil {
			return reading.literal(literal)
		}
		if node.Kind == ast.KindConditionalExpression {
			// tsc reduces a conditional's type by subtype, so `flag ? Fits : Wider` is typed as Fits alone and hides
			// Wider's other keys. Each branch fits the conditional's own type, as a value fits a slot.
			conditional := node.AsConditionalExpression()
			conditionalType := reading.typeChecker.GetTypeAtLocation(node)
			return reading.fits(conditional.WhenTrue, conditionalType) &&
				reading.fits(conditional.WhenFalse, conditionalType)
		}
	}
	switch node.Kind {
	case ast.KindCallExpression:
		// A call to a function that declares its result exact, which holds its body to it (#3b0v08n, form 2).
		return reading.held && exactResultCalled(reading.typeChecker, reading.nominalClasses, node)
	case ast.KindElementAccessExpression:
		// A value read from a marked readonly record, exact for any key (#3b0v08n, form 3).
		return reading.held && exactMarkedRecordRead(reading.typeChecker, node)
	case ast.KindIdentifier:
		symbol := reading.typeChecker.GetSymbolAtLocation(node)
		// A binding of one of a marked record's values, straight off lib's `Object.values` or `Object.entries`.
		if reading.held && (exactParameterHeld(reading.typeChecker, symbol) || reading.recordBuilt(symbol, node) ||
			exactYieldOf(reading.typeChecker, node, node) == yieldValue) {
			return true
		}
		return reading.binding(symbol)
	case ast.KindPropertyAccessExpression:
		access := node.AsPropertyAccessExpression()
		if isNamespaceImport(reading.typeChecker, access.Expression) {
			return reading.binding(reading.typeChecker.GetSymbolAtLocation(access.Name()))
		}
		return reading.member(access.Expression, reading.typeChecker.GetSymbolAtLocation(access.Name()))
	}
	return false
}

// member is whether the value base holds under property is exact under the reading: under a held reading a readonly
// field held exact, or a property base's type marks ExactType (exactPropertyCarried), and under any reading a readonly
// property of an exact value whose own value is exact.
func (reading *exactReading) member(base *ast.Node, property *ast.Symbol) bool {
	if reading.held && (reading.heldField(property) ||
		exactResultRead(reading.typeChecker, reading.nominalClasses, base, property)) {
		return true
	}
	if reading.held && property != nil &&
		exactPropertyCarried(reading.typeChecker, reading.typeChecker.GetTypeAtLocation(base), property.Name()) {
		return true
	}
	return reading.value(base) && reading.readonlyMember(property)
}

// readonlyMember is whether property, a member of a value already judged exact, holds an exact value too: a readonly
// property written in place as a property assignment, whose value is an object literal by the same definition, past
// `satisfies` and `as const` but never a cast, or an exact value it names. Readonly is what holds it, since a
// writable member can be swapped for a value with hidden keys (Adamic's ruling on #wj299b1).
func (reading *exactReading) readonlyMember(property *ast.Symbol) bool {
	if property == nil || !checker.CheckerIsReadonlySymbol(reading.typeChecker, property) {
		return false
	}
	declaration := property.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindPropertyAssignment || reading.judging[declaration] {
		return false
	}
	reading.judging[declaration] = true
	defer delete(reading.judging, declaration)
	initializer := declaration.AsPropertyAssignment().Initializer
	if literal := objectLiteralPastWrappers(initializer); literal != nil {
		return reading.literal(literal)
	}
	return reading.value(initializer)
}

// binding is whether a symbol, followed through any import or re-export, is an exact const, an unannotated const
// whose initializer is an exact member path, or under a held reading a const whose initializer is exact: unannotated,
// or, when the initializer is no object literal, annotated with a type that adds nothing (annotationAddsNothing).
func (reading *exactReading) binding(symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	declaration := checker.SkipAlias(symbol, reading.typeChecker).ValueDeclaration()
	// IsVarConst refuses `let`, `var`, `using` and `await using`, whose flags share const's bit.
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) ||
		reading.judging[declaration] {
		return false
	}
	variable := declaration.AsVariableDeclaration()
	if variable.Name().Kind != ast.KindIdentifier || variable.Initializer == nil {
		return false
	}
	literal := objectLiteralPastWrappers(variable.Initializer)
	// An annotated literal is the exact-const contract's, which never holds one exact; the annotated-const ruling
	// reads a const whose initializer is another exact origin.
	if variable.Type != nil && (!reading.held || literal != nil || !reading.annotationAddsNothing(variable)) {
		return false
	}
	// A member path read into a binding is the same object, so it is exact as the path is (Adamic's ruling on
	// #wj299b1): `const parts = Schema.types`. Any other initializer that is no literal is a held reading's alone.
	if literal == nil && !reading.held &&
		ast.SkipParentheses(variable.Initializer).Kind != ast.KindPropertyAccessExpression {
		return false
	}
	reading.judging[declaration] = true
	defer delete(reading.judging, declaration)
	if literal == nil {
		return reading.value(variable.Initializer)
	}
	return reading.literal(literal)
}

/*
 * annotationAddsNothing is whether a const's annotation leaves its initializer's type as it is, so a held reading of
 * the const keeps the initializer's exactness (Adamic's ruling on form 3's annotated const, #3b0v08n): the annotation
 * is identical to the initializer's own type by the checker's identity relation. The ruling's other case, the
 * indexed-access type of the same marked record, `ByStatus[Each]` over `byStatus[status]`, is one of these: the
 * checker types that read as that very indexed-access type.
 *
 * A type the initializer merely fits is a widening, the very thing the contract exists to catch, and holds nothing.
 * An annotated object literal is left to the exact-const contract, which holds no annotated const exact; whether the
 * identity clause reaches it too is a question for Adamic, so it fails closed.
 */
func (reading *exactReading) annotationAddsNothing(variable *ast.VariableDeclaration) bool {
	return exactTypesIdentical(reading.typeChecker,
		checker.CheckerGetTypeFromTypeNode(reading.typeChecker, variable.Type),
		reading.typeChecker.GetTypeAtLocation(variable.Initializer))
}

// exactTypesIdentical is whether two types are one, by the checker's identity relation.
func exactTypesIdentical(typeChecker *checker.Checker, first *checker.Type, second *checker.Type) bool {
	return first != nil && second != nil &&
		(first == second || checker.CheckerIsTypeIdenticalTo(typeChecker, first, second))
}

// literal is whether an object literal's members each write a key its type names, and nothing else.
func (reading *exactReading) literal(literal *ast.Node) bool {
	for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
		switch member.Kind {
		case ast.KindShorthandPropertyAssignment:
		case ast.KindPropertyAssignment:
			if !namesOneKey(reading.typeChecker, member.Name()) {
				return false
			}
			// `__proto__: value` sets the prototype and writes no key, so the type names a key the value
			// never holds. A computed `['__proto__']` writes an own key of that name.
			if (member.Name().Kind == ast.KindIdentifier || member.Name().Kind == ast.KindStringLiteral) &&
				member.Name().Text() == "__proto__" {
				return false
			}
		case ast.KindGetAccessor, ast.KindMethodDeclaration:
			if !namesOneKey(reading.typeChecker, member.Name()) {
				return false
			}
		case ast.KindSpreadAssignment:
			if inner := objectLiteralPastWrappers(member.Expression()); inner != nil {
				if !reading.literal(inner) {
					return false
				}
				continue
			}
			if !reading.value(member.Expression()) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// heldField is whether property is a readonly field every write of which is exact and fits its declared type: a
// property declaration's initializer, a parameter property's marked parameter, and every `this.field = value` in
// the class (heldFieldWrites). A `declare` or abstract field holds what something else wrote, and is none.
func (reading *exactReading) heldField(property *ast.Symbol) bool {
	if property == nil || property.Flags()&ast.SymbolFlagsProperty == 0 {
		return false
	}
	return reading.heldFieldDeclaration(property.ValueDeclaration())
}

// heldFieldDeclaration is heldField for the field's declaration.
func (reading *exactReading) heldFieldDeclaration(declaration *ast.Node) bool {
	if declaration == nil || reading.judging[declaration] ||
		!ast.HasSyntacticModifier(declaration, ast.ModifierFlagsReadonly) {
		return false
	}
	var class *ast.Node
	switch declaration.Kind {
	case ast.KindPropertyDeclaration:
		if ast.HasSyntacticModifier(declaration, ast.ModifierFlagsAmbient|ast.ModifierFlagsAbstract) {
			return false
		}
		class = declaration.Parent
	case ast.KindParameter:
		constructor := declaration.Parent
		if constructor == nil || constructor.Kind != ast.KindConstructor ||
			!exactParameterHeld(reading.typeChecker, declaration.Symbol()) {
			return false
		}
		class = constructor.Parent
	default:
		return false
	}
	if class == nil || !ast.IsClassLike(class) {
		return false
	}
	reading.judging[declaration] = true
	defer delete(reading.judging, declaration)
	// The declared type, never an instantiation's: every write in the class is typed in the class's own terms.
	declaredType := checker.CheckerGetTypeOfSymbol(reading.typeChecker, declaration.Symbol())
	if declaration.Kind == ast.KindPropertyDeclaration {
		if initializer := declaration.Initializer(); initializer != nil && !reading.fits(initializer, declaredType) {
			return false
		}
	}
	return reading.heldFieldWrites(class, declaration, declaredType)
}

// heldFieldWrites is whether every write of the field declaration in its class is `this.field = value` with an exact
// value that fits the declared type. tsc lets a readonly field be written only in its own class's constructor, so the
// class holds every write; any other form of write, an element access, a destructuring target, a compound assignment
// or one through a cast, is one this can't judge, and so is every write of a field whose name is computed, `[key]`.
func (reading *exactReading) heldFieldWrites(class *ast.Node, declaration *ast.Node, declaredType *checker.Type) bool {
	if declaration.Name().Kind == ast.KindComputedPropertyName {
		return false
	}
	name := declaration.Name().Text()
	held := true
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if !held {
			return true
		}
		switch node.Kind {
		case ast.KindPropertyAccessExpression:
			access := node.AsPropertyAccessExpression()
			if access.Name().Text() == name && type_checking.IsWriteTarget(node) {
				written := reading.typeChecker.GetSymbolAtLocation(access.Name())
				if written != nil && written.ValueDeclaration() == declaration &&
					!reading.assignsExactly(node, declaredType) {
					held = false
					return true
				}
			}
		case ast.KindElementAccessExpression:
			argument := node.AsElementAccessExpression().ArgumentExpression
			if argument != nil && ast.IsStringOrNumericLiteralLike(argument) && argument.Text() == name &&
				type_checking.IsWriteTarget(node) {
				held = false
				return true
			}
		}
		node.ForEachChild(visit)
		return false
	}
	class.ForEachChild(visit)
	return held
}

// assignsExactly is whether a written access is the left side of a plain `=` whose value is exact and fits slotType.
func (reading *exactReading) assignsExactly(access *ast.Node, slotType *checker.Type) bool {
	target := access
	for target.Parent != nil && target.Parent.Kind == ast.KindParenthesizedExpression {
		target = target.Parent
	}
	parent := target.Parent
	if parent == nil || parent.Kind != ast.KindBinaryExpression {
		return false
	}
	binary := parent.AsBinaryExpression()
	return binary.OperatorToken.Kind == ast.KindEqualsToken && binary.Left == target &&
		reading.fits(binary.Right, slotType)
}

// fits is whether an expression is exact under the reading and its type names no key slotType leaves out.
func (reading *exactReading) fits(expression *ast.Node, slotType *checker.Type) bool {
	return reading.value(expression) &&
		exactKeysFit(reading.typeChecker, reading.typeChecker.GetTypeAtLocation(expression), slotType)
}
