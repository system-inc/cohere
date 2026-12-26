package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// declaredPlace is what the place a literal stands in declares of its keys. A key somebody declared is given, and a key
// nobody declared is chosen where it's written, though a generic call infers a type from it, or from a literal beside
// it.
//
// A generic call's types are therefore never taken as the checker inferred them. What it infers from two literals rests
// on whether it has type-checked them yet, so a rule would pass a key on one run and refuse it on the next. The
// parameter is read as its declaration writes it, and only what stands in the call and is no literal fixes its type
// parameters: a name, a class, an annotation, or what the call's own place declares. The checker is asked the types of
// those the ordinary way, and keeps its first answer, so no question asked before changes them.
type declaredPlace struct {
	// types are the types the place is declared as, each a reading of its own: a key any of them gives is given.
	types []*checker.Type
	// bounds are the types a constraint holds the place to, whatever fixes its type parameter. A key one declares is
	// given where no type gives it, and an index signature of one gives none, since the types say more.
	bounds []*checker.Type
	// call is the outermost generic call the literal's value flows into, whose literals declare nothing. Nil for none.
	call *ast.Node
}

// declaredPlaceOf is the place literal, an object's or an array's, stands in. Every rule that asks whether a key is
// given asks it here.
func declaredPlaceOf(ruleContext rule.Context, literal *ast.Node) declaredPlace {
	reader := rule.Cached(ruleContext.FileCache, "nexus/declared-places", func() declaredPlaceReader {
		return declaredPlaceReader{
			typeChecker: ruleContext.TypeChecker,
			wanted:      map[*ast.Node]declaredPlace{},
			calls:       map[*ast.Node]declaredCall{},
		}
	})
	return reader.placeOf(literal, checker.ContextFlagsNone)
}

// properties are each property named name that the place gives and somebody declared, or that has no declaration at
// all, as a mapped type's hasn't.
func (place declaredPlace) properties(typeChecker *checker.Checker, name string) []*ast.Symbol {
	if given := place.propertiesOf(typeChecker, place.types, name); len(given) != 0 {
		return given
	}
	return place.propertiesOf(typeChecker, place.bounds, name)
}

// propertiesOf is properties for some of the place's types.
func (place declaredPlace) propertiesOf(
	typeChecker *checker.Checker,
	types []*checker.Type,
	name string,
) []*ast.Symbol {
	var given []*ast.Symbol
	for _, wanted := range types {
		for _, alternative := range type_checking.ContextualAlternatives(typeChecker, wanted) {
			if symbol := typeChecker.GetPropertyOfType(alternative, name); place.isGiven(symbol) {
				given = append(given, symbol)
			}
		}
	}
	return given
}

// isGiven reports a property that something other than the call's own literals declares.
func (place declaredPlace) isGiven(symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	return len(symbol.Declarations()) == 0 || slices.ContainsFunc(symbol.Declarations(), place.isDeclaration)
}

// isDeclaration reports a member that isn't a key of a literal in what the call is handed. A literal the call is made
// on, as a schema's in `schema({ ... }).default({ ... })`, is made before it and does declare.
func (place declaredPlace) isDeclaration(member *ast.Node) bool {
	owner := member.Parent
	if place.call == nil || owner == nil || owner.Kind != ast.KindObjectLiteralExpression {
		return true
	}
	handed := slices.Concat(argumentsOf(place.call), childrenOf(place.call))
	return ast.FindAncestor(owner, func(node *ast.Node) bool { return slices.Contains(handed, node) }) == nil
}

// withType is types with one more, once.
func withType(types []*checker.Type, wanted *checker.Type) []*checker.Type {
	if wanted == nil || slices.Contains(types, wanted) {
		return types
	}
	return append(types, wanted)
}

// argumentAround is the argument a node's value flows into, or a JSX element's attributes, and nil where a statement
// takes it first. It may name one the value stops short of, at an annotation between them, where the checker's own
// climb stops too.
func argumentAround(node *ast.Node) *ast.Node {
	for current := node; current != nil && current.Parent != nil; {
		parent := current.Parent
		switch {
		case parent.Kind == ast.KindReturnStatement, parent.Kind == ast.KindYieldExpression:
			current = ast.GetContainingFunction(parent)
			continue
		case parent.Kind == ast.KindTemplateSpan && parent.Parent.Parent.Kind == ast.KindTaggedTemplateExpression,
			slices.Contains(argumentsOf(parent), current):
			return current
		case parent.Kind == ast.KindJsxElement && current.Kind == ast.KindJsxExpression:
			return parent.AsJsxElement().OpeningElement.Attributes()
		case ast.IsStatement(parent):
			return nil
		}
		current = parent
	}
	return nil
}

// callHandedTo is the call an argument is handed to, a template's tag being a call of what stands in the template.
func callHandedTo(argument *ast.Node) *ast.Node {
	if argument.Parent.Kind == ast.KindTemplateSpan {
		return argument.Parent.Parent.Parent
	}
	return argument.Parent
}

// argumentsOf is what a call, a `new`, a JSX element or a template's tag is handed, and nothing for any other node.
func argumentsOf(call *ast.Node) []*ast.Node {
	switch call.Kind {
	case ast.KindCallExpression, ast.KindNewExpression:
		return call.Arguments()
	case ast.KindJsxOpeningElement, ast.KindJsxSelfClosingElement:
		return []*ast.Node{call.Attributes()}
	case ast.KindTaggedTemplateExpression:
		template := call.AsTaggedTemplateExpression().Template
		if template.Kind == ast.KindTemplateExpression {
			var handed []*ast.Node
			for _, span := range template.AsTemplateExpression().TemplateSpans.Nodes {
				handed = append(handed, span.Expression())
			}
			return handed
		}
	}
	return nil
}

// childrenOf is what a JSX element's opening tag is handed between its tags, and nothing for any other call.
func childrenOf(call *ast.Node) []*ast.Node {
	if call.Kind != ast.KindJsxOpeningElement {
		return nil
	}
	return call.Parent.Children().Nodes
}
