package next_configuration

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/property"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// An object the configuration is read from, reached by a second name. writeOf finds a change made through the name the
// reader followed, and an object may have others: `const other = settings` gives it one, and so does a function that
// hands it back to two callers, or a second import (react_compiler_second_import.go). A change made through one of
// those reads as a change to something else, so the reader answers only where no such name exists.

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

// handedBackReason is why the configuration can't be read when a function hands back an object declared outside it
// (handedBack) and has another use: whoever calls it there is handed the same object. Empty when none does.
func handedBackReason(program rule.Program, reading *reactCompilerReading) string {
	for _, read := range reading.handedBack {
		if use := reading.uses[read.function]; use != nil {
			return read.name.Text() + " comes from a function also used at " + location(program, use) +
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
		return len(keys) > 1 && leavesObjects(keys[:len(keys)-1])
	}
	if leavesObjects(keys) {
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

// firstMember is the access that reads a member of what read reads, given that one does.
func firstMember(read *ast.Node) *ast.Node {
	access := read.Parent
	for !ast.IsAccessExpression(access) {
		access = access.Parent
	}
	return access
}

// leavesObjects says whether the keys that lead to a member pass one the reader doesn't read on into. A key the syntax
// doesn't settle could be any.
func leavesObjects(keys []string) bool {
	return slices.ContainsFunc(keys, func(key string) bool {
		return key != "" && !slices.Contains(objectKeys, key)
	})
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
