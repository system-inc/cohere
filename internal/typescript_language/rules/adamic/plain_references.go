package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// plainReferences is a file's judgment of origins decided by references, for adamic/no-prototype-member-copy: whether
// a function React alone renders, a function the program alone calls, or a record only ever read makes a value plain.
// It reads and keeps what its copies hold for the file, the references to each declaration among them.
type plainReferences struct {
	*prototypeMemberCopies
}

/*
 * referencesTo is every identifier that refers to declaration, its own name left out, each resolved through the checker
 * past any alias. Its askers ask only of what no other module can name but by an export the module writes apart from
 * the declaration, `export { merged }`: a parameter's binding, or a function or a const with no `export` of its own.
 * That export is a reference too, one no asker allows, so the file that declares it answers for the whole program, by
 * the one name it has there.
 *
 * A global script's name is the exception (globalName): any file may write it, so every file of the project is read. No
 * question covers what they write, so the judged file's findings are never kept (copyQuestions.cannotKeep).
 */
func (copies plainReferences) referencesTo(declaration *ast.Node) []*ast.Node {
	if references, known := copies.references[declaration]; known {
		return references
	}
	name := declaration.Name()
	if name == nil || name.Kind != ast.KindIdentifier {
		copies.references[declaration] = nil
		return nil
	}
	files := []*ast.SourceFile{ast.GetSourceFileOfNode(declaration)}
	if globalName(declaration) {
		copies.questions.cannotKeep()
		files = nil
		for _, sourceFile := range copies.program.SourceFiles() {
			if !isOutsideProject(copies.program, sourceFile) {
				files = append(files, sourceFile)
			}
		}
	}
	var references []*ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && node != name && node.Text() == name.Text() &&
			slices.Contains(declarationsNamed(copies.typeChecker, node), declaration) {
			references = append(references, node)
		}
		node.ForEachChild(visit)
		return false
	}
	for _, sourceFile := range files {
		sourceFile.AsNode().ForEachChild(visit)
	}
	copies.references[declaration] = references
	return references
}

// globalName is whether a declaration stands at the top of a file with no import or export, a global script, whose
// names every file of the program sees with nothing imported. What refers to one is in no list of a file's own, so a
// judgment that asks for its references follows from the text of every file.
func globalName(declaration *ast.Node) bool {
	return !ast.IsExternalOrCommonJSModule(ast.GetSourceFileOfNode(declaration)) &&
		ast.GetEnclosingBlockScopeContainer(declaration).Kind == ast.KindSourceFile
}

// declarationsNamed is each declaration of the symbol an identifier names, past any alias, its export's among them. A
// shorthand property's name is both the property's and the value's, and the checker answers with the property, so the
// value it reads, or writes in a destructuring target, is asked for.
func declarationsNamed(typeChecker *checker.Checker, identifier *ast.Node) []*ast.Node {
	symbol := typeChecker.GetSymbolAtLocation(identifier)
	if parent := identifier.Parent; parent.Kind == ast.KindShorthandPropertyAssignment && parent.Name() == identifier {
		symbol = typeChecker.GetShorthandAssignmentValueSymbol(parent)
	}
	return declarationsOf(typeChecker, symbol)
}

/*
 * declarationsRead is each declaration of the member node reads out of a value by a written key or a pattern, where no
 * identifier names the member:
 *
 *     UI['Card']               an element access
 *     const { Card } = UI      a binding pattern's element, a parameter's among them
 *     ({ Card } = UI)          a destructuring assignment's property, whose own name is the binding it writes
 *
 * It is nil for any other node, for a key that isn't written out, and for one that members lacks (memberNamesOf), which
 * reads no function or const, so no type is asked for.
 */
func declarationsRead(typeChecker *checker.Checker, members map[string]bool, node *ast.Node) []*ast.Node {
	switch node.Kind {
	case ast.KindElementAccessExpression:
		if key := memberKeyWritten(node); key != nil && members[key.Text()] {
			return declarationsOf(typeChecker, typeChecker.GetSymbolAtLocation(key))
		}
	case ast.KindBindingElement:
		if node.Parent.Kind != ast.KindObjectBindingPattern {
			return nil
		}
		name := node.PropertyName()
		if name == nil {
			name = node.Name()
		}
		if key := ast.GetPropertyNameForPropertyNameNode(name); members[key] {
			return declarationsOf(typeChecker,
				typeChecker.GetPropertyOfType(typeChecker.GetTypeAtLocation(node.Parent), key))
		}
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		name := node.Name()
		if (name.Kind == ast.KindIdentifier || name.Kind == ast.KindStringLiteral) && members[name.Text()] {
			return declarationsOf(typeChecker, typeChecker.GetPropertySymbolOfDestructuringAssignment(name))
		}
	}
	return nil
}

// memberKeyWritten is the key of an element access when it is written out, `'Card'` in `UI['Card']`, and nil for any
// other.
func memberKeyWritten(access *ast.Node) *ast.Node {
	key := access.AsElementAccessExpression().ArgumentExpression
	if key == nil || !ast.IsStringLiteralLike(key) {
		return nil
	}
	return key
}

// declarationsOf is each declaration of a symbol, past any alias, its export's among them, and nil for no symbol.
func declarationsOf(typeChecker *checker.Checker, symbol *ast.Symbol) []*ast.Node {
	if symbol == nil {
		return nil
	}
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		return declarationsOf(typeChecker, checker.SkipAlias(symbol, typeChecker))
	}
	declarations := symbol.Declarations()
	if exported := symbol.ExportSymbol(); exported != nil {
		declarations = append(slices.Clip(declarations), exported.Declarations()...)
	}
	return declarations
}

// typeOnlyReference is a reference written in a type, `typeof Card` or `ComponentProps<typeof Card>`, which carries no
// value and calls nothing.
func typeOnlyReference(identifier *ast.Node) bool {
	for current := identifier; current != nil && current.Parent != nil; current = current.Parent {
		if current.Parent.Kind == ast.KindTypeQuery {
			return true
		}
		if !ast.IsEntityName(current.Parent) && current.Parent.Kind != ast.KindPropertyAccessExpression {
			break
		}
	}
	return ast.IsPartOfTypeNode(identifier)
}

// bindingPlumbing is a reference in an import or an export, which names the value without using it.
func bindingPlumbing(identifier *ast.Node) bool {
	switch identifier.Parent.Kind {
	case ast.KindImportSpecifier, ast.KindImportClause, ast.KindNamespaceImport, ast.KindExportSpecifier,
		ast.KindExportAssignment:
		return true
	}
	return false
}

// referencedExpression is the expression a reference stands as: the identifier, or the property access naming it,
// `UI.Card`, past parentheses, `as`, `satisfies` and `!` around it.
func referencedExpression(identifier *ast.Node) *ast.Node {
	current := identifier
	if current.Parent.Kind == ast.KindPropertyAccessExpression &&
		current.Parent.AsPropertyAccessExpression().Name() == current {
		current = current.Parent
	}
	for current.Parent != nil && ast.IsOuterExpression(current.Parent, ast.OEKAll) {
		current = current.Parent
	}
	return current
}

/*
 * renderedOnly is whether every use of a function is React rendering it (origin 1 of Adamic's second ruling): each
 * reference is a JSX tag name, the component given to React's `memo`, `forwardRef` or `lazy` whose result is used the
 * same way, an import or an export, or a type's `typeof`, and none calls it directly. A function the checker can't
 * place, a method, is never one. This rests on React building props fresh from own enumerable keys, which `jsx` and
 * `createElement` do; an outside call of a component as a function is outside React's contract.
 *
 * At least one use must render it, a JSX tag name or a React wrapper's argument, since a function the program only
 * exports, or never names, is one any caller may call directly: with no rendering use, nothing says it is a component.
 *
 * A function written in place is used first as its own file writes it, and then as the const it initializes is. Every
 * other use is asked of the index by name (copyQuestions.usesOf), so a function its own file already uses otherwise
 * asks nothing of the others.
 */
func (copies plainReferences) renderedOnly(function *ast.Node) bool {
	if rendered, known := copies.rendered[function]; known {
		return rendered
	}
	allowed, rendering := true, false
	var asked []*ast.Node
	switch function.Kind {
	case ast.KindFunctionDeclaration:
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		for _, use := range writtenUsesOf(copies.typeChecker, copies.program, function) {
			switch use.way {
			case copyUseRendered:
				rendering = true
			case copyUseHandedOn:
				asked = append(asked, use.into)
			default:
				allowed = false
			}
		}
	default:
		allowed = false
	}
	if function.Name() != nil {
		asked = append(asked, function)
	}
	for _, declaration := range asked {
		if !allowed {
			break
		}
		var renders bool
		allowed, renders = copies.questions.usesOf(copies.names.declarations.of(copies.program, declaration))
		rendering = rendering || renders
	}
	rendered := allowed && rendering
	copies.rendered[function] = rendered
	return rendered
}

// functionHolder is the declaration that names a function for its references: a function declaration itself, or the
// const an arrow or function expression initializes, and nil for any other.
func functionHolder(function *ast.Node) *ast.Node {
	if function.Kind == ast.KindFunctionDeclaration {
		return function
	}
	if function.Kind != ast.KindArrowFunction && function.Kind != ast.KindFunctionExpression {
		return nil
	}
	current := function
	for current.Parent != nil && ast.IsOuterExpression(current.Parent, ast.OEKAll) {
		current = current.Parent
	}
	holder := current.Parent
	if holder == nil || holder.Kind != ast.KindVariableDeclaration || holder.Initializer() != current ||
		!ast.IsVarConst(holder) || holder.Name().Kind != ast.KindIdentifier {
		return nil
	}
	return holder
}

// exported is whether a function's or a const's declaration is exported by a modifier: `export`, `export default`, or
// a const in an exported statement.
func exported(holder *ast.Node) bool {
	if ast.HasSyntacticModifier(holder, ast.ModifierFlagsExport) {
		return true
	}
	if holder.Kind == ast.KindVariableDeclaration && holder.Parent != nil && holder.Parent.Parent != nil {
		return ast.HasSyntacticModifier(holder.Parent.Parent, ast.ModifierFlagsExport)
	}
	return false
}

/*
 * calledArgumentsPlain is whether a parameter of a function the program alone calls is plain (origin 6 of Adamic's
 * second ruling): the function isn't exported, every reference to it is a direct call, and every argument at the
 * parameter's position is a plain origin. An argument left out reads the parameter's default, which must be plain, or
 * `undefined`, which copies nothing. A spread argument at or before the position can't be placed, and isn't plain. A
 * parameter plain by this rule counts as a plain argument, and a cycle back to one being judged fails closed.
 */
func (copies plainReferences) calledArgumentsPlain(parameter *ast.Node, position int, depth int) bool {
	function := parameter.Parent
	holder := functionHolder(function)
	if holder == nil || exported(holder) || parameter.AsParameterDeclaration().DotDotDotToken != nil {
		return false
	}
	references := copies.referencesTo(holder)
	if function.Kind == ast.KindFunctionExpression && function.Name() != nil {
		references = append(slices.Clip(references), copies.referencesTo(function)...)
	}
	for _, reference := range references {
		if typeOnlyReference(reference) {
			continue
		}
		called := referencedExpression(reference)
		call := called.Parent
		if call == nil || call.Kind != ast.KindCallExpression || call.Expression() != called {
			return false
		}
		arguments := call.Arguments()
		for index := 0; index < len(arguments) && index <= position; index++ {
			if arguments[index].Kind == ast.KindSpreadElement {
				return false
			}
		}
		if position < len(arguments) {
			if !copies.plainOrigin(arguments[position], depth+1) {
				return false
			}
			continue
		}
		if initializer := parameter.Initializer(); initializer != nil && !copies.plainOrigin(initializer, depth+1) {
			return false
		}
	}
	return true
}

/*
 * plainRecordRead is whether a property or element read of a record is plain (origins 4 and 5 of Adamic's second
 * ruling): the record is a const no module but its own can see, not exported, initialized by an object or array
 * literal, and every reference to it is a property or element read, never written, deleted or passed as a value. An
 * element read with a key that isn't one known name needs every element's initializer plain; a read of one named field
 * needs that field's initializer plain. `as const` is a type, so it proves nothing unwritten, and the references do.
 */
func (copies plainReferences) plainRecordRead(read *ast.Node, depth int) bool {
	holder := ast.SkipOuterExpressions(read.Expression(), ast.OEKAll)
	if holder.Kind != ast.KindIdentifier {
		return false
	}
	symbol := copies.typeChecker.GetSymbolAtLocation(holder)
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsAlias != 0 || symbol.ValueDeclaration() == nil {
		return false
	}
	record := symbol.ValueDeclaration()
	if record.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(record) || exported(record) ||
		record.Name().Kind != ast.KindIdentifier || record.Initializer() == nil || copies.judging[record] {
		return false
	}
	literal := ast.SkipOuterExpressions(record.Initializer(), ast.OEKAll)
	if literal.Kind != ast.KindObjectLiteralExpression && literal.Kind != ast.KindArrayLiteralExpression {
		return false
	}
	if !copies.recordOnlyRead(record) {
		return false
	}
	copies.judging[record] = true
	defer delete(copies.judging, record)
	key, named := "", false
	if read.Kind == ast.KindPropertyAccessExpression {
		key, named = read.AsPropertyAccessExpression().Name().Text(), true
	} else if argument := read.AsElementAccessExpression().ArgumentExpression; argument != nil {
		key, named = singleKeyName(copies.typeChecker.GetTypeAtLocation(argument))
	}
	if literal.Kind == ast.KindArrayLiteralExpression {
		for _, element := range literal.AsArrayLiteralExpression().Elements.Nodes {
			if element.Kind == ast.KindSpreadElement || element.Kind == ast.KindOmittedExpression ||
				!copies.plainOrigin(element, depth+1) {
				return false
			}
		}
		return read.Kind == ast.KindElementAccessExpression
	}
	for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
		var value *ast.Node
		switch member.Kind {
		case ast.KindPropertyAssignment:
			value = member.Initializer()
		case ast.KindShorthandPropertyAssignment:
			value = member.Name()
		default:
			return false
		}
		memberKey := ast.GetPropertyNameForPropertyNameNode(member.Name())
		if memberKey == ast.InternalSymbolNameMissing {
			return false
		}
		if named && memberKey != key {
			continue
		}
		if !copies.plainOrigin(value, depth+1) {
			return false
		}
	}
	return true
}

// recordOnlyRead is whether every reference to a record's const is the object of a property or element read that
// is no write and no delete's operand, or a type's `typeof`.
func (copies plainReferences) recordOnlyRead(record *ast.Node) bool {
	if read, known := copies.recordsRead[record]; known {
		return read
	}
	read := true
	for _, reference := range copies.referencesTo(record) {
		if typeOnlyReference(reference) {
			continue
		}
		object := reference
		for object.Parent != nil && object.Parent.Kind == ast.KindParenthesizedExpression {
			object = object.Parent
		}
		access := object.Parent
		if access == nil ||
			(access.Kind != ast.KindPropertyAccessExpression && access.Kind != ast.KindElementAccessExpression) ||
			access.Expression() != object || ast.IsWriteAccess(access) ||
			(access.Parent != nil && access.Parent.Kind == ast.KindDeleteExpression) {
			read = false
			break
		}
	}
	copies.recordsRead[record] = read
	return read
}
