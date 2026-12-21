package adamic

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// plainOriginDepth is how far plainOrigin follows a value through consts and returns before it stops proving.
const plainOriginDepth = 8

// prototypeMemberLoss is the member a copy may not have, and the class whose accessor would lose it, "" for a callable
// member any class's prototype can supply.
type prototypeMemberLoss struct {
	member string
	class  string
}

// prototypeMemberCopies judges one file's copies for adamic/no-prototype-member-copy: its checker and program, each
// accessor class's instance type at its constraints, each class and source type's assignability, each function's
// plainness, all kept for the file, and the declarations and functions plainOrigin is judging further out. A
// declaration is added while its value is judged and taken back out after, so only a true cycle ends as unproven.
type prototypeMemberCopies struct {
	typeChecker *checker.Checker
	program     rule.Program
	instances   map[*ast.Node]*checker.Type
	assignable  map[[2]any]bool
	plain       map[*ast.Node]bool
	judging     map[*ast.Node]bool
	byName      map[string][]*ast.Node
}

// newPrototypeMemberCopies is a file's judgment with nothing kept yet.
func newPrototypeMemberCopies(typeChecker *checker.Checker, program rule.Program) *prototypeMemberCopies {
	return &prototypeMemberCopies{
		typeChecker: typeChecker,
		program:     program,
		instances:   map[*ast.Node]*checker.Type{},
		assignable:  map[[2]any]bool{},
		plain:       map[*ast.Node]bool{},
		judging:     map[*ast.Node]bool{},
	}
}

// judgeAssignedRest judges an object literal destructuring target written as an assignment's left side,
// `({ a, ...rest } = v)`, whose last member is a rest: it copies v's members but those named before it.
func (copies *prototypeMemberCopies) judgeAssignedRest(
	literal *ast.Node,
	report func(node *ast.Node, copyKind string, lost prototypeMemberLoss),
) {
	members := literal.AsObjectLiteralExpression().Properties.Nodes
	if len(members) == 0 || members[len(members)-1].Kind != ast.KindSpreadAssignment {
		return
	}
	target := literal
	for target.Parent != nil && target.Parent.Kind == ast.KindParenthesizedExpression {
		target = target.Parent
	}
	parent := target.Parent
	if parent == nil || parent.Kind != ast.KindBinaryExpression {
		return
	}
	binary := parent.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindEqualsToken || binary.Left != target {
		return
	}
	var named []string
	for _, member := range members[:len(members)-1] {
		key := ast.GetPropertyNameForPropertyNameNode(member.Name())
		if key == ast.InternalSymbolNameMissing {
			named = nil
			break
		}
		named = append(named, key)
	}
	sourceType := copies.typeChecker.GetTypeAtLocation(binary.Right)
	if lost, found := copies.lostFromType(sourceType, binary.Right, named); found {
		report(members[len(members)-1], "rest copy", lost)
	}
}

// restNamedBefore is the keys an object binding pattern's elements before its rest take, which the rest doesn't copy,
// and false when one of them is computed so its key can't be read.
func restNamedBefore(elements []*ast.Node) ([]string, bool) {
	named := make([]string, 0, len(elements))
	for _, element := range elements {
		binding := element.AsBindingElement()
		name := binding.PropertyName
		if name == nil {
			name = element.Name()
		}
		if name == nil || name.Kind == ast.KindComputedPropertyName {
			return nil, false
		}
		key := ast.GetPropertyNameForPropertyNameNode(name)
		if key == ast.InternalSymbolNameMissing {
			return nil, false
		}
		named = append(named, key)
	}
	return named, true
}

// lostFrom is the member a copy of expression may not have, and whether there is one: none when the expression is
// proven plain, and otherwise as its type says (lostFromType).
func (copies *prototypeMemberCopies) lostFrom(expression *ast.Node, named []string) (prototypeMemberLoss, bool) {
	return copies.lostFromType(copies.typeChecker.GetTypeAtLocation(expression), expression, named)
}

// lostFromType is the first member a copy of a value of sourceType, from origin, may not have, the keys in named left
// out, and whether there is one. A plain origin loses nothing. A union loses what any member does.
func (copies *prototypeMemberCopies) lostFromType(
	sourceType *checker.Type,
	origin *ast.Node,
	named []string,
) (prototypeMemberLoss, bool) {
	if sourceType == nil || (origin != nil && copies.plainOrigin(origin, 0)) {
		return prototypeMemberLoss{}, false
	}
	for part := range type_checking.UnionTypePartsSequence(sourceType) {
		if part.Flags()&checker.TypeFlagsInstantiable != 0 {
			part = checker.CheckerGetBaseConstraintOfType(copies.typeChecker, part)
			if part == nil {
				continue
			}
			for member := range type_checking.UnionTypePartsSequence(part) {
				if lost, found := copies.lostFromPart(member, named); found {
					return lost, true
				}
			}
			continue
		}
		if lost, found := copies.lostFromPart(part, named); found {
			return lost, true
		}
	}
	return prototypeMemberLoss{}, false
}

// lostFromPart is the first member a copy of a value of one union member, part, may not have, the keys in named left
// out. `null`, `undefined`, `any`, `unknown`, a primitive and a class's own instance type lose nothing here.
func (copies *prototypeMemberCopies) lostFromPart(part *checker.Type, named []string) (prototypeMemberLoss, bool) {
	if part.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 || isClassInstance(part) {
		return prototypeMemberLoss{}, false
	}
	var dataMembers []*ast.Symbol
	for _, property := range copies.typeChecker.GetPropertiesOfType(part) {
		if slices.Contains(named, property.Name()) || droppedFromCopyType(property) {
			continue
		}
		if copies.callableMember(property) {
			return prototypeMemberLoss{member: property.Name()}, true
		}
		dataMembers = append(dataMembers, property)
	}
	for _, property := range dataMembers {
		if class := copies.accessorClassAdmitted(part, property.Name()); class != "" {
			return prototypeMemberLoss{member: property.Name(), class: class}, true
		}
	}
	return prototypeMemberLoss{}, false
}

// droppedFromCopyType is a member tsc leaves out of a copy's type, as its isSpreadableProperty does: a method or an
// accessor a class declares, which a copy of the class's instance never has and whose type says so, and a `#` member.
func droppedFromCopyType(property *ast.Symbol) bool {
	if slices.ContainsFunc(property.Declarations(), ast.IsPrivateIdentifierClassElementDeclaration) {
		return true
	}
	if property.Flags()&(ast.SymbolFlagsMethod|ast.SymbolFlagsAccessor) == 0 {
		return false
	}
	return slices.ContainsFunc(property.Declarations(), func(declaration *ast.Node) bool {
		return declaration.Parent != nil && ast.IsClassLike(declaration.Parent)
	})
}

// callableMember is a method signature, or a property whose type, in some union member, has a call signature: a
// member a class's prototype can supply as a method (step 1 of the ruling).
func (copies *prototypeMemberCopies) callableMember(property *ast.Symbol) bool {
	if property.Flags()&ast.SymbolFlagsMethod != 0 {
		return true
	}
	propertyType := checker.CheckerGetNonMissingTypeOfSymbol(copies.typeChecker, property)
	if propertyType == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(propertyType) {
		if len(copies.typeChecker.GetSignaturesOfType(part, checker.SignatureKindCall)) != 0 {
			return true
		}
	}
	return false
}

// accessorClassAdmitted names the first class holding an accessor called name whose instance type, at its type
// parameters' constraints, is assignable to part, and "" when no class is (step 2 of the ruling). A class the checker
// gives no instance type can't be decided, and is taken as admitted, failing closed.
func (copies *prototypeMemberCopies) accessorClassAdmitted(part *checker.Type, name string) string {
	if copies.byName == nil {
		copies.byName = accessorClassesOf(copies.program, copies.typeChecker)
	}
	for _, class := range copies.byName[name] {
		instance, known := copies.instances[class]
		if !known {
			instance = classInstanceAtConstraints(copies.typeChecker, class)
			copies.instances[class] = instance
		}
		if instance == nil {
			return accessorClassName(class)
		}
		key := [2]any{class, part}
		assignable, asked := copies.assignable[key]
		if !asked {
			assignable = copies.typeChecker.IsTypeAssignableTo(instance, part)
			copies.assignable[key] = assignable
		}
		if assignable {
			return accessorClassName(class)
		}
	}
	return ""
}

// accessorClassName is the name a class declaration or expression is written with, or a class expression's binding's,
// and "an unnamed class" for one with neither.
func accessorClassName(class *ast.Node) string {
	if name := class.Name(); name != nil {
		return name.Text()
	}
	if class.Parent != nil && class.Parent.Kind == ast.KindVariableDeclaration &&
		class.Parent.Name().Kind == ast.KindIdentifier {
		return class.Parent.Name().Text()
	}
	return "an unnamed class"
}

/*
 * plainOrigin is whether expression is proven to evaluate to an object whose every property is its own (step 3 of the
 * ruling): an object literal with no `__proto__: value` member, a conditional whose branches both are plain, a call
 * to lib's `Object.fromEntries` or a `structuredClone`, a const's initializer, a rest binding, and a call to a function
 * whose every return is plain. Past parentheses, `as`, `satisfies` and `!`, which leave the value as it is. A
 * function's answer is kept for the file, and one being judged further out answers no, so recursion proves nothing.
 */
func (copies *prototypeMemberCopies) plainOrigin(expression *ast.Node, depth int) bool {
	if expression == nil || depth > plainOriginDepth {
		return false
	}
	node := ast.SkipOuterExpressions(expression, ast.OEKAll)
	switch node.Kind {
	case ast.KindObjectLiteralExpression:
		return !setsPrototype(node)
	case ast.KindConditionalExpression:
		conditional := node.AsConditionalExpression()
		return copies.plainOrigin(conditional.WhenTrue, depth+1) && copies.plainOrigin(conditional.WhenFalse, depth+1)
	case ast.KindCallExpression:
		return copies.plainCall(node, depth)
	case ast.KindIdentifier:
		symbol := copies.typeChecker.GetSymbolAtLocation(node)
		if symbol == nil {
			return false
		}
		if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
			symbol = checker.SkipAlias(symbol, copies.typeChecker)
		}
		return copies.plainBinding(symbol.ValueDeclaration(), depth)
	}
	return false
}

// setsPrototype is whether an object literal has a `__proto__: value` member, which sets its prototype and writes no
// own key. A computed `['__proto__']`, a shorthand `__proto__` and a method of that name write an own key.
func setsPrototype(literal *ast.Node) bool {
	for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
		if member.Kind != ast.KindPropertyAssignment {
			continue
		}
		name := member.Name()
		if (name.Kind == ast.KindIdentifier || name.Kind == ast.KindStringLiteral) && name.Text() == "__proto__" {
			return true
		}
	}
	return false
}

// plainBinding is whether a declaration binds a plain value: a const of a plain name whose initializer is plain, or a
// const's rest element, which binds a fresh copy.
func (copies *prototypeMemberCopies) plainBinding(declaration *ast.Node, depth int) bool {
	if declaration == nil || copies.judging[declaration] {
		return false
	}
	switch declaration.Kind {
	case ast.KindVariableDeclaration:
		variable := declaration.AsVariableDeclaration()
		if !ast.IsVarConst(declaration) || variable.Name().Kind != ast.KindIdentifier || variable.Initializer == nil {
			return false
		}
		copies.judging[declaration] = true
		defer delete(copies.judging, declaration)
		return copies.plainOrigin(variable.Initializer, depth+1)
	case ast.KindBindingElement:
		root := ast.GetRootDeclaration(declaration)
		return declaration.AsBindingElement().DotDotDotToken != nil && declaration.Parent != nil &&
			declaration.Parent.Kind == ast.KindObjectBindingPattern &&
			root.Kind == ast.KindVariableDeclaration && ast.IsVarConst(root)
	}
	return false
}

// plainCall is whether a call's result is plain: lib's `Object.fromEntries`, a `structuredClone` lib or an installed
// package declares, or a function declaration, or an arrow or function expression a const binds, neither async nor a
// generator, every return of which is plain. An answer reached while no other function is judged further out is
// kept, since one reached inside another's judgment may have stopped at that function.
func (copies *prototypeMemberCopies) plainCall(call *ast.Node, depth int) bool {
	if libraryFunction(copies.typeChecker, copies.program, call.Expression(),
		[]string{"fromEntries"}) == "ObjectConstructor.fromEntries" {
		return true
	}
	if sink, kind, found := privateStateSink(copies.typeChecker, copies.program, call); found &&
		kind == privateStateSinkFirst && (sink == "structuredClone" || strings.HasSuffix(sink, ".structuredClone")) {
		return true
	}
	signature := copies.typeChecker.GetResolvedSignature(call)
	if signature == nil {
		return false
	}
	function := implementationOf(signature.Declaration())
	if function == nil || function.Body() == nil || copies.judging[function] {
		return false
	}
	switch function.Kind {
	case ast.KindFunctionDeclaration:
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		holder := function.Parent
		for holder != nil && holder.Kind == ast.KindParenthesizedExpression {
			holder = holder.Parent
		}
		if holder == nil || holder.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(holder) {
			return false
		}
	default:
		return false
	}
	if ast.GetFunctionFlags(function)&(ast.FunctionFlagsAsync|ast.FunctionFlagsGenerator) != 0 {
		return false
	}
	if plain, known := copies.plain[function]; known {
		return plain
	}
	outermost := len(copies.judging) == 0
	copies.judging[function] = true
	defer delete(copies.judging, function)
	body := function.Body()
	plain := true
	if !ast.IsBlock(body) {
		plain = copies.plainOrigin(body, depth+1)
	} else {
		returned := false
		ast.ForEachReturnStatement(body, func(statement *ast.Node) bool {
			returned = true
			if !copies.plainOrigin(statement.AsReturnStatement().Expression, depth+1) {
				plain = false
			}
			return !plain
		})
		plain = plain && returned
	}
	if plain || outermost {
		copies.plain[function] = plain
	}
	return plain
}
