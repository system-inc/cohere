package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

/*
 * # A Record built key by key (#3b0v08n, Adamic's ruling on form 1)
 *
 * A value typed `Record<string, V>` names every string key, but the type alone proves nothing: a wider object
 * assigns to it, and tsc checks no symbol-keyed property against a string index signature, so `{ [symbol]: 1, a: v }`
 * is a `Record<string, V>` whose spread copies the symbol. So the record is exact by its origin, never its type
 * (exactReading.recordBuilt), only where all of these hold at the read:
 *
 *  - the binding is a `const` initialized with a fresh `{}` written in place, and declared a type with no properties
 *    and only string or number index signatures;
 *  - every reference to it before the read is an indexed assignment `fields[key] = value` whose key is typed
 *    `string`, `number` or a union of their literals. tsc refuses a symbol key there (TS2538), and holds the value to
 *    the record's value type;
 *  - nothing else touches it before the read: no other form of write (`Object.assign`, `defineProperty`, a spread into
 *    it), no alias, no pass to a call. A reference inside a loop the read sits in, and the declaration doesn't, runs
 *    before the read's next pass, so it counts as before;
 *  - no function or class static block captures it anywhere in its region, before the read or after: a capture runs
 *    whenever it is called, and a function declaration written after the read is hoisted, so a call before the read
 *    runs its body first. A capture is a write whose order can't be read.
 *
 * The read itself sits where the binding is declared, never in a function nested inside, which could run at any time,
 * nor in another file reading a script's global.
 */

// recordBuilt is whether symbol, read at read, is a record built key by key and touched no other way before the read.
func (reading *exactReading) recordBuilt(symbol *ast.Symbol, read *ast.Node) bool {
	return reading.recordBuiltWith(symbol, read, nil, false)
}

// recordBuiltWith is recordBuilt with two more conditions a caller can ask: written, when given, holds of the value of
// every indexed write before the read, and untouchedAfter refuses every reference after the read but a plain read of
// a member (exactOnlyMemberRead). A marked record's acquisition asks both (exact_reading_marked_record.go): the
// record is read by its callee for as long as the callee holds it, so its values have to be exact and stay so.
func (reading *exactReading) recordBuiltWith(symbol *ast.Symbol, read *ast.Node, written func(value *ast.Node) bool,
	untouchedAfter bool) bool {
	if symbol == nil {
		return false
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) {
		return false
	}
	variable := declaration.AsVariableDeclaration()
	if variable.Name().Kind != ast.KindIdentifier || variable.Initializer == nil {
		return false
	}
	initializer := ast.SkipParentheses(variable.Initializer)
	if initializer.Kind != ast.KindObjectLiteralExpression ||
		len(initializer.AsObjectLiteralExpression().Properties.Nodes) != 0 {
		return false
	}
	if !exactRecordType(reading.typeChecker, checker.CheckerGetTypeOfSymbol(reading.typeChecker, symbol)) {
		return false
	}
	container := exactBindingContainer(declaration)
	if container == nil || exactCapturedBetween(read, container) {
		return false
	}
	loops := exactLoopsAround(read, container, declaration)
	built := true
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if !built {
			return true
		}
		if node.Kind == ast.KindIdentifier && node != read && node != variable.Name() &&
			exactReferenceTo(reading.typeChecker, node, symbol) {
			// A capture runs whenever its function is called, a hoisted declaration's before the read included, so
			// one anywhere refuses the build whatever its position. A plain reference counts only before the read.
			before := exactBefore(node, read, loops)
			if exactCapturedBetween(node, container) ||
				(before && !exactIndexedWrite(reading.typeChecker, node)) ||
				(before && written != nil && !written(node.Parent.Parent.AsBinaryExpression().Right)) ||
				(!before && untouchedAfter && !exactOnlyMemberRead(node)) {
				built = false
				return true
			}
		}
		return node.ForEachChild(visit)
	}
	container.ForEachChild(visit)
	return built
}

// exactRecordType is a type with no properties and at least one index signature, each keyed by string or number.
func exactRecordType(typeChecker *checker.Checker, recordType *checker.Type) bool {
	if recordType == nil || recordType.Flags()&checker.TypeFlagsObject == 0 ||
		len(checker.CheckerGetPropertiesOfType(typeChecker, recordType)) != 0 {
		return false
	}
	indexes := typeChecker.GetIndexInfosOfType(recordType)
	if len(indexes) == 0 {
		return false
	}
	for _, index := range indexes {
		if index.KeyType().Flags()&(checker.TypeFlagsString|checker.TypeFlagsNumber) == 0 {
			return false
		}
	}
	return true
}

// exactBindingContainer is the block, case clause, module block or file a variable declaration's statement sits in,
// the region every reference to it lies within.
func exactBindingContainer(declaration *ast.Node) *ast.Node {
	for current := declaration.Parent; current != nil; current = current.Parent {
		switch current.Kind {
		case ast.KindBlock, ast.KindSourceFile, ast.KindModuleBlock, ast.KindCaseClause, ast.KindDefaultClause:
			return current
		}
	}
	return nil
}

// exactCapturedBetween is whether the code at node runs in another order than container's: a function, or a class's
// static block, lies between them, so it runs whenever that function is called, or container doesn't hold node at
// all. A script's top-level const is a global another file can read, and no order holds between two files' code, so
// their places can't be compared either.
func exactCapturedBetween(node *ast.Node, container *ast.Node) bool {
	for current := node.Parent; current != nil; current = current.Parent {
		if current == container {
			return false
		}
		if ast.IsFunctionLikeOrClassStaticBlockDeclaration(current) {
			return true
		}
	}
	return true
}

// exactLoopsAround are the loops that hold read inside container and don't hold declaration: whatever they run after
// the read in one pass runs before it in the next.
func exactLoopsAround(read *ast.Node, container *ast.Node, declaration *ast.Node) []*ast.Node {
	var loops []*ast.Node
	for current := read.Parent; current != nil && current != container; current = current.Parent {
		switch current.Kind {
		case ast.KindForStatement, ast.KindForInStatement, ast.KindForOfStatement, ast.KindWhileStatement,
			ast.KindDoStatement:
			if !(declaration.Pos() >= current.Pos() && declaration.End() <= current.End()) {
				loops = append(loops, current)
			}
		}
	}
	return loops
}

// exactBefore is whether node runs before read: it is written earlier, or sits in a loop around the read.
func exactBefore(node *ast.Node, read *ast.Node, loops []*ast.Node) bool {
	if node.Pos() < read.Pos() {
		return true
	}
	for _, loop := range loops {
		if node.Pos() >= loop.Pos() && node.End() <= loop.End() {
			return true
		}
	}
	return false
}

// exactReferenceTo is whether an identifier refers to symbol, a shorthand property's value included.
func exactReferenceTo(typeChecker *checker.Checker, identifier *ast.Node, symbol *ast.Symbol) bool {
	if parent := identifier.Parent; parent != nil && parent.Kind == ast.KindShorthandPropertyAssignment {
		return typeChecker.GetShorthandAssignmentValueSymbol(parent) == symbol
	}
	return typeChecker.GetSymbolAtLocation(identifier) == symbol
}

// exactIndexedWrite is whether a reference is the object of `reference[key] = value`, a plain `=`, with key typed
// string, number or a union of their literals.
func exactIndexedWrite(typeChecker *checker.Checker, reference *ast.Node) bool {
	access := reference.Parent
	if access == nil || access.Kind != ast.KindElementAccessExpression || access.Expression() != reference {
		return false
	}
	assignment := access.Parent
	if assignment == nil || assignment.Kind != ast.KindBinaryExpression {
		return false
	}
	binary := assignment.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindEqualsToken || binary.Left != access {
		return false
	}
	keyType := typeChecker.GetTypeAtLocation(access.AsElementAccessExpression().ArgumentExpression)
	if keyType == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(keyType) {
		if part.Flags()&(checker.TypeFlagsString|checker.TypeFlagsNumber|checker.TypeFlagsStringLiteral|
			checker.TypeFlagsNumberLiteral) == 0 {
			return false
		}
	}
	return true
}
