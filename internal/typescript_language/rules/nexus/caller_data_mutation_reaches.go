package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// callerDataMutationReaches are the places in a file that take a member out of an object by another way than a dot, or
// by a dot out of one that may be anything. The call graph has the calls with a dot, `this.add(items)`, and knows
// nothing of `this['add'](items)` or `const { add } = this`, which reach a `private` method all the same. TypeScript
// allows the first from anywhere. A method with a hash, `#add`, can only be reached by a dot.
type callerDataMutationReaches struct {
	// byName are the objects a member is taken out of by a name that is known, and byAnyKey those it's taken out of by
	// a key that may be any name.
	byName   map[string][]*ast.Node
	byAnyKey []*ast.Node
	// byDot are the objects a member is taken out of by a dot and its name. Only one that may be anything counts, and
	// its type is asked for once a method of that name comes up.
	byDot map[string][]*ast.Node
	// isAssignedByName are the names an assigned pattern takes a member by, `({ add: put } = this)`, and
	// isAssignedByAnyKey says that one takes a member by a key that may be any. What such a pattern takes apart isn't
	// asked.
	isAssignedByName   map[string]bool
	isAssignedByAnyKey bool
}

// callerDataMutationIsReachedAnotherWay says whether the file may reach a method by another way than a call with a dot.
// One that's declared under a name in quotes or in brackets is called by none that the call graph has.
func callerDataMutationIsReachedAnotherWay(ruleContext rule.Context, method *ast.Node) bool {
	if method.Name().Kind != ast.KindIdentifier {
		return true
	}
	reaches := rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/reaches",
		func() *callerDataMutationReaches { return callerDataMutationReadReaches(ruleContext) })
	name := method.Name().Text()
	mayHold := func(object *ast.Node) bool {
		return callerDataMutationMayHold(ruleContext.TypeChecker, object, method)
	}
	return reaches.isAssignedByAnyKey || reaches.isAssignedByName[name] ||
		slices.ContainsFunc(reaches.byName[name], mayHold) || slices.ContainsFunc(reaches.byAnyKey, mayHold) ||
		slices.ContainsFunc(reaches.byDot[name], func(object *ast.Node) bool {
			return type_checking.IsTypeAnyType(ruleContext.TypeChecker.GetTypeAtLocation(object))
		})
}

// callerDataMutationMayHold says whether an object, or what a pattern takes apart, may have a method, by its type.
func callerDataMutationMayHold(typeChecker *checker.Checker, object *ast.Node, method *ast.Node) bool {
	held := type_checking.GetConstrainedTypeAtLocation(typeChecker, object)
	for part := range type_checking.UnionTypePartsSequence(held) {
		if type_checking.IsTypeAnyType(part) {
			return true
		}
		member := checker.CheckerGetPropertyOfType(typeChecker, part, method.Name().Text())
		if member != nil && slices.Contains(member.Declarations(), method) {
			return true
		}
	}
	return false
}

// callerDataMutationReadReaches walks the file once for its reaches.
func callerDataMutationReadReaches(ruleContext rule.Context) *callerDataMutationReaches {
	reaches := &callerDataMutationReaches{
		byName:           map[string][]*ast.Node{},
		byDot:            map[string][]*ast.Node{},
		isAssignedByName: map[string]bool{},
	}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		reaches.record(ruleContext.TypeChecker, node)
		return node.ForEachChild(visit)
	}
	ruleContext.SourceFile.AsNode().ForEachChild(visit)
	return reaches
}

// record files a node that takes a member out of an object, and passes over any other.
func (reaches *callerDataMutationReaches) record(typeChecker *checker.Checker, node *ast.Node) {
	take := func(object *ast.Node, key *ast.Node) {
		names, mayBeAny := callerDataMutationNamesOfKey(typeChecker, key)
		for _, name := range names {
			reaches.byName[name] = append(reaches.byName[name], object)
		}
		if mayBeAny {
			reaches.byAnyKey = append(reaches.byAnyKey, object)
		}
	}
	switch node.Kind {
	case ast.KindElementAccessExpression:
		take(node.Expression(), node.AsElementAccessExpression().ArgumentExpression)
	case ast.KindPropertyAccessExpression:
		name := node.Name().Text()
		reaches.byDot[name] = append(reaches.byDot[name], node.Expression())
	case ast.KindCallExpression:
		// `Reflect.get(this, 'add')`.
		callee := ast.SkipParentheses(node.Expression())
		if callee.Kind == ast.KindPropertyAccessExpression && callee.Name().Text() == "get" &&
			callerDataMutationIsNamedReflect(callee.Expression()) && len(node.Arguments()) > 1 {
			take(node.Arguments()[0], node.Arguments()[1])
		}
	case ast.KindBindingElement:
		if node.Parent.Kind == ast.KindObjectBindingPattern && node.AsBindingElement().DotDotDotToken == nil {
			take(node.Parent, node.PropertyNameOrName())
		}
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		if !ast.IsArrayLiteralOrObjectLiteralDestructuringPattern(node.Parent) {
			return
		}
		names, mayBeAny := callerDataMutationNamesOfKey(typeChecker, node.Name())
		for _, name := range names {
			reaches.isAssignedByName[name] = true
		}
		reaches.isAssignedByAnyKey = reaches.isAssignedByAnyKey || mayBeAny
	}
}

// callerDataMutationNamesOfKey are the names a key may be, read where it's written out and by its type where it's
// worked out, `hand[key]`. mayBeAny says it may be one its type doesn't tell. A number or a symbol names no method.
func callerDataMutationNamesOfKey(typeChecker *checker.Checker, key *ast.Node) (names []string, mayBeAny bool) {
	written := key
	switch key.Kind {
	case ast.KindIdentifier:
		if key.Parent.Kind != ast.KindElementAccessExpression && key.Parent.Kind != ast.KindCallExpression {
			// The name of a property in a pattern.
			return []string{key.Text()}, false
		}
	case ast.KindComputedPropertyName:
		written = key.Expression()
	}
	if ast.IsStringOrNumericLiteralLike(written) {
		return []string{written.Text()}, false
	}
	for part := range type_checking.UnionTypePartsSequence(
		type_checking.GetConstrainedTypeAtLocation(typeChecker, written),
	) {
		switch {
		case type_checking.IsTypeFlagSet(part, checker.TypeFlagsStringLiteral):
			if name, isWord := part.AsLiteralType().Value().(string); isWord {
				names = append(names, name)
			}
		case !type_checking.IsTypeFlagSet(part, checker.TypeFlagsNumberLike|checker.TypeFlagsESSymbolLike):
			mayBeAny = true
		}
	}
	return names, mayBeAny
}
