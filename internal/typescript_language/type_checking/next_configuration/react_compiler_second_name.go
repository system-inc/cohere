package next_configuration

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/property"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// An object the configuration is read from, reached by a second name. writeOf finds a change made through the name the
// reader followed, and an object may have others: `const other = settings` gives it one, and so does a second import of
// it, or a function that hands it back to two callers. A change made through one of those reads as a change to
// something else, so the reader answers only where no such name exists.

// objectKeys are the keys whose object the reader reads on into. A member under any other key decides nothing, so what
// becomes of it is nothing to the reader.
var objectKeys = []string{"experimental", "reactCompiler", "environment", "sources"}

// handedOnReason is why a value can't be read when handed, a place it is handed on under another name, is one, and
// empty when nothing could change it there. A function can't be changed, but each of its callers holds what it
// returns, so its other use is noted for handedBackReason.
func handedOnReason(
	program rule.Program,
	reading *reactCompilerReading,
	name string,
	value *ast.Node,
	handed *ast.Node,
) string {
	if handed == nil {
		return ""
	}
	if written := ast.SkipOuterExpressions(value, ast.OEKAll); isFunction(written) {
		reading.noteUse(written, handed)
		return ""
	}
	if !canBeChanged(value) {
		return ""
	}
	return name + " is handed on at " + location(program, handed) + ", where it could be changed under another name"
}

// handedBackReason is why a value read inside a function can't be, when it is declared outside that function, in
// scope, and the function has another use: whoever calls it there is handed the same object. A value the function makes
// is a new one for each caller.
func handedBackReason(
	program rule.Program,
	reading *reactCompilerReading,
	identifier *ast.Node,
	value *ast.Node,
	scope *ast.Node,
) string {
	if !canBeChanged(value) {
		return ""
	}
	for function := identifier.Parent; function != nil && function != scope; function = function.Parent {
		if use := reading.uses[function]; use != nil {
			return identifier.Text() + " comes from a function also used at " + location(program, use) +
				", where it could be changed under another name"
		}
	}
	return ""
}

// handedOn is the first place in scope that might reach the object a name holds by another name, through which it
// could be changed unseen. Every read of the name counts but identifier, whose holder the reader is following and
// checks in its turn, and one that keeps nothing of it (keepsNothing). Nil when there is none. Matched by name, as
// writeOf is, so a same-named binding in an inner scope counts too, which can only turn an answer Undecided.
func handedOn(identifier *ast.Node, value *ast.Node, scope *ast.Node) *ast.Node {
	name := identifier.Text()
	var handed *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && node.Text() == name && node != identifier && readsBinding(node) &&
			!keepsNothing(node, value) {
			handed = node
			return true
		}
		return node.ForEachChild(visit)
	}
	scope.ForEachChild(visit)
	return handed
}

// readsBinding says whether an identifier reads a binding's value, rather than declaring one, naming a type, or naming
// a member of an object or a module, as `reactCompiler` does in `settings.reactCompiler`, in `{ reactCompiler: true }`
// and in `import { reactCompiler as on }`. Alone between braces it does both.
func readsBinding(identifier *ast.Node) bool {
	parent := identifier.Parent
	switch parent.Kind {
	case ast.KindShorthandPropertyAssignment:
		return true
	case ast.KindPropertyAccessExpression:
		return parent.Expression() == identifier
	case ast.KindImportSpecifier:
		return false
	case ast.KindBindingElement:
		return parent.Initializer() == identifier
	}
	return !ast.IsDeclarationName(identifier) && !ast.IsPartOfTypeNode(identifier)
}

// keepsNothing says whether a read of an object leaves nobody holding it, or an object inside it that the reader reads
// on into. value is what the object is, as far as the reader has followed it. An export hands it to another file,
// which the reader checks when it opens that file.
func keepsNothing(read *ast.Node, value *ast.Node) bool {
	if ast.IsPartOfTypeQuery(read) {
		return true
	}
	reached, keys := memberReached(read)
	parent := reached.Parent
	if isCalled(reached) {
		// A method is handed the object it is called on, as `this`.
		return len(keys) > 1 && !isObjectKey(keys[0])
	}
	if len(keys) > 0 && !isObjectKey(keys[0]) {
		return true
	}
	switch parent.Kind {
	case ast.KindExportSpecifier, ast.KindExportAssignment:
		return true
	case ast.KindIfStatement, ast.KindTypeOfExpression, ast.KindPrefixUnaryExpression:
		return true
	case ast.KindConditionalExpression:
		return parent.AsConditionalExpression().Condition == reached
	case ast.KindBinaryExpression:
		operator := parent.AsBinaryExpression().OperatorToken.Kind
		return operator == ast.KindEqualsEqualsEqualsToken || operator == ast.KindExclamationEqualsEqualsToken
	}
	held, settled := memberAt(value, keys)
	if !settled {
		return false
	}
	if len(keys) > 0 && (held == nil || !canBeChanged(held)) {
		return true
	}
	// A spread copies an object's members into another, which then holds each object among them.
	return parent.Kind == ast.KindSpreadAssignment && !holdsObject(held)
}

// memberReached is the member of what read reads that the expression around it goes on to use, through accesses,
// parentheses and casts, and the keys that lead there. A key the syntax doesn't settle is empty.
func memberReached(read *ast.Node) (*ast.Node, []string) {
	reached := read
	keys := []string{}
	for {
		parent := reached.Parent
		switch {
		case ast.IsOuterExpression(parent, ast.OEKParentheses|ast.OEKAssertions):
		case parent.Kind == ast.KindPropertyAccessExpression && parent.Expression() == reached:
			keys = append(keys, parent.Name().Text())
		case parent.Kind == ast.KindElementAccessExpression && parent.Expression() == reached:
			key, _ := property.Name(parent.AsElementAccessExpression().ArgumentExpression,
				property.Static&^property.Named)
			keys = append(keys, key)
		default:
			return reached, keys
		}
		reached = parent
	}
}

// isCalled says whether an expression is what a call or a tagged template calls.
func isCalled(expression *ast.Node) bool {
	switch parent := expression.Parent; parent.Kind {
	case ast.KindCallExpression:
		return parent.Expression() == expression
	case ast.KindTaggedTemplateExpression:
		return parent.AsTaggedTemplateExpression().Tag == expression
	}
	return false
}

// isObjectKey says whether a member's key is one the reader reads on into, or one the syntax doesn't settle, which
// could be.
func isObjectKey(key string) bool {
	return key == "" || slices.Contains(objectKeys, key)
}

// memberAt is what the member at keys of an object holds, as its literal is written, nil when the literal holds none,
// and false when the syntax doesn't settle it: a value that is no literal, one with a spread or a computed key, or an
// empty key, which memberReached couldn't read.
func memberAt(value *ast.Node, keys []string) (*ast.Node, bool) {
	held := value
	for _, key := range keys {
		if held = ast.SkipOuterExpressions(held, ast.OEKAll); key == "" ||
			held.Kind != ast.KindObjectLiteralExpression {
			return nil, false
		}
		var member *ast.Node
		for _, candidate := range held.Properties() {
			name, settled := "", false
			if candidate.Kind != ast.KindSpreadAssignment {
				name, settled = property.Name(candidate.Name(), property.Static)
			}
			if !settled {
				return nil, false
			}
			if name == key {
				member = candidate
			}
		}
		if member == nil {
			return nil, true
		}
		if member.Kind != ast.KindPropertyAssignment {
			return nil, false
		}
		held = member.Initializer()
	}
	return held, true
}

// holdsObject says whether an object might hold, under a key the reader reads on into, a value that can be changed.
func holdsObject(object *ast.Node) bool {
	return slices.ContainsFunc(objectKeys, func(key string) bool {
		member, settled := memberAt(object, []string{key})
		return !settled || (member != nil && canBeChanged(member))
	})
}

// canBeChanged says whether what an expression evaluates to could be changed through another name for it: anything but
// a string, `true`, `false`, or a function, of which the reader reads only what it returns.
func canBeChanged(value *ast.Node) bool {
	written := ast.SkipOuterExpressions(value, ast.OEKAll)
	switch written.Kind {
	case ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return false
	}
	return !isFunction(written)
}

// importedAgain is where file imports, under a second name, the value it takes from specifier's module as taken, an
// import's or an export's specifier, or nil. A namespace of the module holds every one of its exports. An import that
// spells the module another way isn't matched.
func importedAgain(
	program rule.Program,
	reading *reactCompilerReading,
	file *ast.SourceFile,
	specifier *ast.Node,
	taken *ast.Node,
	value *ast.Node,
	depth int,
) *ast.Node {
	if reading.comparing {
		return nil
	}
	reading.setComparing(true)
	defer reading.setComparing(false)
	var target *ast.Node
	for _, statement := range file.Statements.Nodes {
		if statement.Kind != ast.KindImportDeclaration ||
			statement.AsImportDeclaration().ModuleSpecifier.Text() != specifier.Text() {
			continue
		}
		bindings := imports.BindingsOf(statement)
		if bindings.Namespace != nil {
			return bindings.Namespace
		}
		names := bindings.Named
		if bindings.Default != nil {
			names = append([]*ast.Node{bindings.Default}, names...)
		}
		for _, name := range names {
			if name == taken {
				continue
			}
			exportName := "default"
			if name != bindings.Default {
				exportName = imports.ImportedNameOf(name)
			}
			other, reason := importedValue(program, reading, file, statement, name, exportName, depth)
			if reason != "" {
				continue
			}
			if target == nil {
				target = heldBy(program, reading, value, depth)
			}
			if target != nil && heldBy(program, reading, other, depth) == target {
				return name
			}
		}
	}
	return nil
}

// heldBy follows a value through the names that hold it to the expression that makes it, or nil when one can't be read.
func heldBy(program rule.Program, reading *reactCompilerReading, value *ast.Node, depth int) *ast.Node {
	held := value
	for followed := depth; followed <= maximumDepth; followed++ {
		written := ast.SkipOuterExpressions(held, ast.OEKAll)
		if written.Kind != ast.KindIdentifier {
			return written
		}
		bound, reason := bindingValue(program, reading, written, followed)
		if reason != "" {
			return nil
		}
		held = bound
	}
	return nil
}
