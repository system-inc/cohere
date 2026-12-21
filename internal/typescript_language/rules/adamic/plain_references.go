package adamic

import (
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// reactWrapperNames are React's functions whose argument is a component and whose result is one, which a props
// origin's references may pass through (Adamic's second ruling on #bhn8acw, origin 1), each matched with its package by
// the call's resolved declaration.
var reactWrapperNames = []string{"memo", "forwardRef", "lazy"}

// reactPackageNames are the packages declaring React's own wrappers.
var reactPackageNames = []string{"react", "@types/react"}

// plainReferences is a file's judgment of origins decided by references, for adamic/no-prototype-member-copy: whether
// a function React alone renders, a function the program alone calls, or a record only ever read makes a value plain.
// It reads and keeps what its copies hold for the file, the references to each declaration among them.
type plainReferences struct {
	*prototypeMemberCopies
}

// referenceIndexes holds, for one program, every identifier its own source files write, by text. A plain origin of
// adamic/no-prototype-member-copy is decided by every reference to a function or a record, which any file may hold, so
// the index is read from every file, once per program, from what is written alone.
var referenceIndexes struct {
	sync.Mutex
	program        rule.ProgramIdentity
	identifiers    map[string][]*ast.Node
	defaultImports []*ast.Node
	made           bool
}

// writtenReferences is the program's reference index: every identifier its own source files write, by text, and
// every default import's name, which may name its export anything. The default library's and installed packages'
// files are left out, since no reference a body makes sits there.
func writtenReferences(program rule.Program) (map[string][]*ast.Node, []*ast.Node) {
	cache := &referenceIndexes
	cache.Lock()
	defer cache.Unlock()
	if !cache.made || cache.program != program.Identity() {
		identifiers := map[string][]*ast.Node{}
		var defaultImports []*ast.Node
		for _, sourceFile := range program.SourceFiles() {
			if sourceFile.IsDeclarationFile || rule.IsSourceFileDefaultLibrary(program, sourceFile) ||
				program.IsSourceFileFromExternalLibrary(sourceFile) {
				continue
			}
			var visit func(node *ast.Node) bool
			visit = func(node *ast.Node) bool {
				if node.Kind == ast.KindIdentifier {
					identifiers[node.Text()] = append(identifiers[node.Text()], node)
					if node.Parent != nil && node.Parent.Kind == ast.KindImportClause {
						defaultImports = append(defaultImports, node)
					}
				}
				node.ForEachChild(visit)
				return false
			}
			sourceFile.AsNode().ForEachChild(visit)
		}
		cache.program, cache.identifiers, cache.defaultImports, cache.made = program.Identity(), identifiers,
			defaultImports, true
	}
	return cache.identifiers, cache.defaultImports
}

// referencesTo is every identifier of the program that refers to declaration, the declaration's own name left out:
// one written with its name, and one written with a name an import, a default import or an export specifier gives
// it, followed until no new name appears. Each candidate is resolved through the checker, its alias followed, and
// counts when the symbol it names declares declaration.
func (copies plainReferences) referencesTo(declaration *ast.Node) []*ast.Node {
	if references, known := copies.references[declaration]; known {
		return references
	}
	name := declaration.Name()
	if name == nil || name.Kind != ast.KindIdentifier {
		copies.references[declaration] = nil
		return nil
	}
	identifiers, defaultImports := writtenReferences(copies.program)
	texts := []string{name.Text(), "default"}
	seen := map[*ast.Node]bool{}
	var references []*ast.Node
	defaultExported := ast.HasSyntacticModifier(declaration, ast.ModifierFlagsDefault)
	defaultsRead := false
	for index := 0; index < len(texts); index++ {
		for _, identifier := range identifiers[texts[index]] {
			if seen[identifier] || identifier == name || !copies.namesDeclaration(identifier, declaration) {
				continue
			}
			seen[identifier] = true
			references = append(references, identifier)
			if renamed := renamedBinding(identifier); renamed != "" && !slices.Contains(texts, renamed) {
				texts = append(texts, renamed)
			}
			defaultExported = defaultExported || identifier.Parent.Kind == ast.KindExportAssignment ||
				(identifier.Parent.Kind == ast.KindExportSpecifier && identifier.Parent.Name() != nil &&
					identifier.Parent.Name().Text() == "default")
		}
		// A default import may give the export any name, so once the declaration is seen exported as the default,
		// every default import naming it adds its name.
		if defaultExported && !defaultsRead {
			defaultsRead = true
			for _, imported := range defaultImports {
				if copies.namesDeclaration(imported, declaration) && !slices.Contains(texts, imported.Text()) {
					texts = append(texts, imported.Text())
				}
			}
		}
	}
	copies.references[declaration] = references
	return references
}

// namesDeclaration is whether identifier, resolved through the checker past any alias, names a symbol declaring
// declaration.
func (copies plainReferences) namesDeclaration(identifier *ast.Node, declaration *ast.Node) bool {
	symbol := copies.typeChecker.GetSymbolAtLocation(identifier)
	if symbol == nil {
		return false
	}
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, copies.typeChecker)
	}
	if symbol.ExportSymbol() != nil && rule.HasDeclaration(symbol.ExportSymbol(), declaration) {
		return true
	}
	return rule.HasDeclaration(symbol, declaration)
}

// renamedBinding is the name a reference in an import or export specifier binds when it differs from the one it
// reads, `C2` for `import { Card as C2 }` and `Box` for `export { Card as Box }`, and a default import's own name, so
// references under that name are looked for too.
func renamedBinding(identifier *ast.Node) string {
	parent := identifier.Parent
	switch parent.Kind {
	case ast.KindImportSpecifier, ast.KindExportSpecifier:
		if bound := parent.Name(); bound != nil && bound != identifier && bound.Kind == ast.KindIdentifier {
			return bound.Text()
		}
	case ast.KindImportClause:
		return identifier.Text()
	}
	return ""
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
 * reference is a JSX tag name, an argument to React's `memo`, `forwardRef` or `lazy` whose result is used the same way,
 * an import or an export, or a type's `typeof`, and none calls it directly. A function the checker can't place, a
 * method, is never one. This rests on React building props fresh from own enumerable keys, which `jsx` and
 * `createElement` do; an outside call of a component as a function is outside React's contract.
 *
 * At least one use must render it, a JSX tag name or a React wrapper's argument, since a function the program only
 * exports, or never names, is one any caller may call directly: with no rendering use, nothing says it is a component.
 */
func (copies plainReferences) renderedOnly(function *ast.Node) bool {
	if rendered, known := copies.rendered[function]; known {
		return rendered
	}
	copies.rendered[function] = false
	allowed, rendering := false, false
	switch function.Kind {
	case ast.KindFunctionDeclaration:
		allowed, rendering = copies.referencesRendered(function)
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		allowed, rendering = copies.valueRendered(function)
		if allowed && function.Kind == ast.KindFunctionExpression && function.Name() != nil {
			ownAllowed, ownRendering := copies.referencesRendered(function)
			allowed, rendering = ownAllowed, rendering || ownRendering
		}
	}
	rendered := allowed && rendering
	copies.rendered[function] = rendered
	return rendered
}

// referencesRendered is whether every reference to declaration is one renderedOnly allows, and whether one of them
// renders it.
func (copies plainReferences) referencesRendered(declaration *ast.Node) (bool, bool) {
	rendering := false
	for _, reference := range copies.referencesTo(declaration) {
		if typeOnlyReference(reference) || bindingPlumbing(reference) {
			continue
		}
		allowed, renders := copies.valueRendered(referencedExpression(reference))
		if !allowed {
			return false, false
		}
		rendering = rendering || renders
	}
	return true, rendering
}

// valueRendered is whether an expression holding a component is used only as renderedOnly allows, and whether that use
// renders it: as a JSX tag name, as the argument to a React wrapper whose result is used so, as the initializer of a
// const all of whose references are, or exported.
func (copies plainReferences) valueRendered(value *ast.Node) (bool, bool) {
	current := value
	for current.Parent != nil && ast.IsOuterExpression(current.Parent, ast.OEKAll) {
		current = current.Parent
	}
	parent := current.Parent
	if parent == nil {
		return false, false
	}
	switch parent.Kind {
	case ast.KindJsxOpeningElement, ast.KindJsxSelfClosingElement, ast.KindJsxClosingElement:
		return parent.TagName() == current, true
	case ast.KindExportAssignment:
		return true, false
	case ast.KindCallExpression:
		if !slices.Contains(parent.Arguments(), current) || !copies.reactWrapper(parent) {
			return false, false
		}
		allowed, _ := copies.valueRendered(parent)
		return allowed, true
	case ast.KindVariableDeclaration:
		if parent.Initializer() != current || !ast.IsVarConst(parent) || parent.Name().Kind != ast.KindIdentifier {
			return false, false
		}
		return copies.referencesRendered(parent)
	}
	return false, false
}

// reactWrapper is whether a call is to React's own `memo`, `forwardRef` or `lazy`, by its resolved declaration.
func (copies plainReferences) reactWrapper(call *ast.Node) bool {
	declared, found := rule.PackageDeclarationOf(copies.program, copies.typeChecker.GetResolvedSignature(call))
	return found && slices.Contains(reactPackageNames, declared.Package) &&
		(slices.Contains(reactWrapperNames, declared.Name) ||
			slices.ContainsFunc(reactWrapperNames, func(name string) bool { return declared.Name == "React."+name }))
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
