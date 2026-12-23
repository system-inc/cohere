package adamic

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * What a function is used for is every file's to say, since any file may call it, so each file says how it uses each
 * function and const of the project (usesIn), and what the files say is joined by name (copyUses). A use is resolved
 * from the identifier itself by the checker that owns its file, so a rename, a default import, a namespace's member and
 * an alias of an alias are all followed. A member read by a written key or a pattern is resolved from the value it is
 * read out of (declarationsRead).
 *
 * A const is listed because a component may be handed on to it, `const Memo = memo(Card)`, after which the const's uses
 * are the component's too. Most consts hold no function, and only the file that declares one writes its value, so a
 * file lists its own const only when a function reaches it there.
 */

// reactOwnWrappers are React's own wrappers, each declared by itself or in its `React` namespace.
var reactOwnWrappers = []string{"memo", "forwardRef", "lazy"}

// reactWrappers are the functions whose argument is a component React alone renders and whose result is another, by the
// package that declares them, which a props origin's uses may pass through (Adamic's second ruling on #bhn8acw,
// origin 1). Motion's `motion.create` is typed as its createMotionComponent.
var reactWrappers = map[string][]string{
	"react":         reactOwnWrappers,
	"@types/react":  reactOwnWrappers,
	"framer-motion": {"createMotionComponent"},
}

// reactWrapper is whether a call is to one of reactWrappers, by its resolved declaration.
func reactWrapper(typeChecker *checker.Checker, program rule.Program, call *ast.Node) bool {
	declared, found := rule.PackageDeclarationOf(program, typeChecker.GetResolvedSignature(call))
	return found && slices.Contains(reactWrappers[declared.Package], strings.TrimPrefix(declared.Name, "React."))
}

// wrappedValue is the argument of a call that a React wrapper takes for its component, its first, and nil for a call
// with none. A later one is something else to the wrapper: `memo`'s second compares props, and React calls it.
func wrappedValue(call *ast.Node) *ast.Node {
	arguments := call.Arguments()
	if len(arguments) == 0 {
		return nil
	}
	return arguments[0]
}

// writtenUse is one way an expression is used where it is written, into being the const it is handed on to.
type writtenUse struct {
	way  copyUseWay
	into *ast.Node
}

/*
 * writtenUsesOf is every way an expression holding a function is used where it stands: rendered as a JSX tag name,
 * rendered as the component a React wrapper takes and then used as the wrapper's result is, or handed on to the const
 * it initializes. Anything else is a use of another kind. A result of a condition is used as the condition is, whatever
 * its other result: after `const Element = asChild ? Slot : 'div'`, Element's uses are Slot's.
 *
 * A default export of a bare name, `export default Card` or `UI.Card`, is none, since a file that imports it names Card
 * itself, and neither is one of a wrapper's result, which is another value. Any other, `export default Card as Shown`,
 * is a value of its own to the checker, whose uses lead back to no function, so it is a use of another kind.
 */
func writtenUsesOf(typeChecker *checker.Checker, program rule.Program, value *ast.Node) []writtenUse {
	var uses []writtenUse
	current := value
	for {
		for current.Parent != nil && ast.IsOuterExpression(current.Parent, ast.OEKAll) {
			current = current.Parent
		}
		parent := current.Parent
		switch {
		case parent == nil:
			return append(uses, writtenUse{way: copyUseOther})
		case parent.Kind == ast.KindExportAssignment:
			if len(uses) != 0 || ast.ExpressionIsAlias(current) {
				return uses
			}
		case ast.IsJsxOpeningLikeElement(parent) || parent.Kind == ast.KindJsxClosingElement:
			if parent.TagName() == current {
				return append(uses, writtenUse{way: copyUseRendered})
			}
		case parent.Kind == ast.KindCallExpression:
			if wrappedValue(parent) == current && reactWrapper(typeChecker, program, parent) {
				uses = append(uses, writtenUse{way: copyUseRendered})
				current = parent
				continue
			}
		case slices.Contains(resultsOf(parent), current):
			current = parent
			continue
		case namedConst(parent) && parent.Initializer() == current:
			return append(uses, writtenUse{way: copyUseHandedOn, into: parent})
		}
		return append(uses, writtenUse{way: copyUseOther})
	}
}

// resultsOf is each expression a condition may give as its value: the two of `asChild ? Slot : 'div'`, its test left
// out, and either side of `??` and `||`. It is nil for any other expression, `&&` among them.
func resultsOf(expression *ast.Node) []*ast.Node {
	switch expression.Kind {
	case ast.KindConditionalExpression:
		condition := expression.AsConditionalExpression()
		return []*ast.Node{condition.WhenTrue, condition.WhenFalse}
	case ast.KindBinaryExpression:
		binary := expression.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindQuestionQuestionToken, ast.KindBarBarToken:
			return []*ast.Node{binary.Left, binary.Right}
		}
	}
	return nil
}

// namedConst is whether a declaration is a const of a plain name with a value.
func namedConst(declaration *ast.Node) bool {
	return declaration.Kind == ast.KindVariableDeclaration && ast.IsVarConst(declaration) &&
		declaration.Name().Kind == ast.KindIdentifier && declaration.Initializer() != nil
}

/*
 * usesIn is each way sourceFile uses a function or a const of the project, by the file's own checker, in no order of
 * its own (copyPart.settle gives it one). A name in a type, an import or an export is no use, and neither is a
 * declaration's own name. A call's or a JSX element's signature is resolved before anything in its arguments is asked
 * about, as partOf does.
 */
func (reading *flowReading) usesIn(sourceFile *ast.SourceFile) []copyUse {
	written := map[*ast.Node][]writtenUse{}
	add := func(declaration *ast.Node, value *ast.Node) {
		if reading.mayHoldComponent(declaration) {
			written[declaration] = append(written[declaration],
				writtenUsesOf(reading.typeChecker, reading.program, value)...)
		}
	}
	members := memberNamesOf(reading.program)
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindCallExpression, ast.KindNewExpression, ast.KindJsxOpeningElement,
			ast.KindJsxSelfClosingElement, ast.KindTaggedTemplateExpression, ast.KindDecorator:
			reading.typeChecker.GetResolvedSignature(node)
		case ast.KindIdentifier:
			if typeOnlyReference(node) || bindingPlumbing(node) {
				return false
			}
			for _, declaration := range declarationsNamed(reading.typeChecker, node) {
				if declaration.Name() != node {
					add(declaration, referencedExpression(node))
				}
			}
		}
		for _, declaration := range declarationsRead(reading.typeChecker, members, node) {
			add(declaration, node)
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)

	var uses []copyUse
	names := declarationNamesOf(reading.program)
	listed := map[*ast.Node]bool{}
	var list func(declaration *ast.Node)
	list = func(declaration *ast.Node) {
		if listed[declaration] {
			return
		}
		listed[declaration] = true
		for _, each := range written[declaration] {
			use := copyUse{of: names.of(reading.program, declaration), way: each.way}
			if each.into != nil {
				use.into = names.of(reading.program, each.into)
				list(each.into)
			}
			uses = append(uses, use)
		}
	}
	for declaration := range written {
		if declaration.Kind != ast.KindVariableDeclaration || ast.GetSourceFileOfNode(declaration) != sourceFile ||
			reading.startsWithFunction(declaration.Initializer()) {
			list(declaration)
		}
	}
	return uses
}

// mayHoldComponent is whether a declaration is a function of the project's own, or a const of it whose value may be a
// function's, by its syntax alone, since another file may declare it.
func (reading *flowReading) mayHoldComponent(declaration *ast.Node) bool {
	switch declaration.Kind {
	case ast.KindFunctionDeclaration, ast.KindFunctionExpression:
	case ast.KindVariableDeclaration:
		if !namedConst(declaration) || !mayPassFunctionOn(declaration.Initializer()) {
			return false
		}
	default:
		return false
	}
	sourceFile := ast.GetSourceFileOfNode(declaration)
	return !rule.IsSourceFileDefaultLibrary(reading.program, sourceFile) &&
		!reading.program.IsSourceFileFromExternalLibrary(sourceFile)
}

// mayPassFunctionOn is whether a const's value is written as one a function may reach it by: a function, a name, a
// namespace's member, a call given one of these first, which may be a React wrapper's, or a condition with one of these
// as a result.
func mayPassFunctionOn(value *ast.Node) bool {
	expression := ast.SkipOuterExpressions(value, ast.OEKAll)
	switch expression.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression, ast.KindIdentifier, ast.KindPropertyAccessExpression:
		return true
	case ast.KindElementAccessExpression:
		return memberKeyWritten(expression) != nil
	case ast.KindCallExpression:
		wrapped := wrappedValue(expression)
		return wrapped != nil && mayPassFunctionOn(wrapped)
	}
	return slices.ContainsFunc(resultsOf(expression), mayPassFunctionOn)
}

// startsWithFunction is whether a const's value is a function written in place, a React wrapper of one, or a condition
// with one of these as a result.
func (reading *flowReading) startsWithFunction(value *ast.Node) bool {
	expression := ast.SkipOuterExpressions(value, ast.OEKAll)
	switch expression.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		return true
	case ast.KindCallExpression:
		wrapped := wrappedValue(expression)
		return wrapped != nil && reading.startsWithFunction(wrapped) &&
			reactWrapper(reading.typeChecker, reading.program, expression)
	}
	return slices.ContainsFunc(resultsOf(expression), reading.startsWithFunction)
}
