package typescript

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// wrapperObjectTypes are the six object types that wrap a primitive.
//
// Each names a boxed object rather than the primitive value: `String` is the object `new String("x")`
// produces, `string` is the value `"x"` is. Annotating with the wrapper accepts the object and
// rejects the primitive under some operations, which is the reverse of what almost every author
// means, and the two read almost identically at a glance.
//
// `Function` is a seventh member of the same family and lives in its own rule upstream, so it stays
// in its own rule here.
var wrapperObjectTypes = map[string]string{
	"BigInt":  "bigint",
	"Boolean": "boolean",
	"Number":  "number",
	"Object":  "object",
	"String":  "string",
	"Symbol":  "symbol",
}

var messageBannedWrapperObjectType = rule.Message{
	Id: "bannedWrapperObjectType",
	Description: "This names the boxed object rather than the primitive: `String` is what " +
		"`new String('x')` produces, and `string` is what `'x'` is. The wrapper accepts the object " +
		"and behaves differently from the primitive under comparison and truthiness, which is the " +
		"reverse of what the annotation almost always means. Use the lowercase primitive.",
}

// NoWrapperObjectTypes flags `BigInt`, `Boolean`, `Number`, `Object`, `String`, and `Symbol` in a
// type position.
//
//	valid:   let value: number
//	valid:   let value: NumberLike
//	valid:   class Thing extends Number {}
//	invalid: let value: Number
//	invalid: interface Thing extends Number {}
//	invalid: class Thing implements Number {}
//
// Ported from oxc's `no_wrapper_object_types`, which is what the gate runs.
//
// The `extends` case is the one worth reading, and it came from oxc's own corpus rather than from
// reasoning: `class Thing extends Number {}` is valid and `class Thing implements Number {}` is not.
// A class extends a value, and `Number` the value is a real constructor, so extending it is legal
// TypeScript that means what it says. A class implements a *type*, which puts the wrapper back in a
// type position.
//
// typescript-go draws that line in the parse, which took a probe to learn rather than a reading:
//
//	class C extends Number     ExpressionWithTypeArguments
//	interface I extends Number TypeReference
//	class C implements Number  TypeReference
//
// So listening to type references alone gets the distinction for free, and an explicit exemption for
// class-extends is unreachable. One was written here first, from the assumption that all three
// heritage forms parse alike, and removing it changed no fixture. That assumption also produced a
// dead listener in `no-unsafe-function-type` earlier, in the opposite direction: there the original
// registered three visitors where one suffices, here the rule guarded a case that never arrives.
//
// A fix is offered only in a plain type-reference position. oxc makes the same distinction: replacing
// `Number` with `number` inside `implements` would produce code that does not compile, since a class
// cannot implement a primitive.
var NoWrapperObjectTypes = rule.Rule[rule.NoOptions]{
	Name: "@typescript-eslint/no-wrapper-object-types",

	// Whether a wrapper name is the global or a declaration of this file's
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		// Unreachable through registration, which acquires the checker NeedsTypeChecker asks for; a
		// Context built by hand without one declines rather than guess at shadows.
		if ruleContext.SourceFile == nil || ruleContext.TypeChecker == nil {
			return nil
		}

		// Upstream reports a name only where `isReferenceToGlobalFunction` finds its scope resolves it
		// to no declaration, so anything this file declares under the name is a shadow: an interface,
		// alias, class or enum, an import, and a type parameter, `infer` included. A walk collecting
		// the first four by name missed the last two, and reported typescript-eslint 8.71.0's own row
		// `type T<Symbol> = Symbol` (16c270efcd89), which upstream pins clean; a walk adding them by
		// name would go silent on another alias's global `Symbol`, which upstream reports. So the
		// checker resolves the reference, which knows scope. Lib's declarations, and another file's
		// global merges, which upstream's single-file scope never sees, are not this file's.
		//
		// A `declare global` block's declaration is this file's too, and still no shadow outside the
		// block: it adds to the global wrapper rather than replacing it, so `declare global { interface
		// Symbol { x: 1 } }` then `let value: Symbol` names the wrapper, and upstream reports it. Inside
		// the block upstream's scope holds the declaration and reports nothing, and so does this.
		//
		// A script is the one place the checker answers lib where upstream answers the file. Its top
		// level is the global scope, so `type Number = 0 | 1` there duplicates lib's `Number` (TS2300)
		// and the checker resolves the name to lib's, while upstream's global scope holds the file's
		// declaration; typescript-eslint's row 69f28152ebf6 is that shape. So a script's top-level
		// type declarations are counted by name.
		//
		// Two shapes report here and not upstream, by the checker's reading and by choice: a same-scope
		// value with an initializer, `let Number = 1; let value: Number`, and a conditional's false
		// branch reusing an `infer` name. In both the annotation names lib's wrapper, since a value
		// declares no type and an `infer` reaches only the true branch, and upstream misses it only
		// because its lookup takes the first `Number` reference the scope holds, the initializer's write
		// and the true branch's.
		scriptDeclares := map[string]bool{}
		if !ast.IsExternalModule(ruleContext.SourceFile) {
			for _, statement := range ruleContext.SourceFile.Statements.Nodes {
				switch statement.Kind {
				case ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration, ast.KindClassDeclaration,
					ast.KindEnumDeclaration:
					if declared := statement.Name(); declared != nil && declared.Kind == ast.KindIdentifier {
						scriptDeclares[declared.Text()] = true
					}
				}
			}
		}
		isShadowed := func(name *ast.Node) bool {
			if scriptDeclares[name.Text()] {
				return true
			}
			symbol := ruleContext.TypeChecker.GetSymbolAtLocation(name)
			for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
				augmentation := enclosingGlobalAugmentation(declaration)
				if augmentation == nil || ast.IsNodeDescendantOf(name, augmentation) {
					return true
				}
			}
			return false
		}

		return rule.Listeners{
			ast.KindTypeReference: func(node *ast.Node) {
				typeReference := node.AsTypeReferenceNode()
				if typeReference == nil {
					return
				}

				name := typeReference.TypeName
				if name == nil || name.Kind != ast.KindIdentifier {
					return
				}

				primitive, isWrapper := wrapperObjectTypes[name.Text()]
				if !isWrapper || isShadowed(name) {
					return
				}

				if isImplementsHeritage(node) {
					// No fix. `class Thing implements number {}` does not compile, so the repair a
					// reader would expect is not available here.
					ruleContext.ReportNode(name, messageBannedWrapperObjectType)
					return
				}

				ruleContext.ReportNodeWithFixes(
					name,
					messageBannedWrapperObjectType,
					ruleContext.ReplaceNode(name, primitive),
				)
			},
		}
	},
}

// enclosingGlobalAugmentation finds the `declare global` block a declaration sits in, or nil for one
// outside every such block.
func enclosingGlobalAugmentation(declaration *ast.Node) *ast.Node {
	for ancestor := declaration.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if ancestor.Kind == ast.KindModuleDeclaration && ast.IsGlobalScopeAugmentation(ancestor) {
			return ancestor
		}
	}
	return nil
}

// isImplementsHeritage reports whether this type reference is the target of an `implements` clause.
func isImplementsHeritage(node *ast.Node) bool {
	clause, isHeritage := enclosingHeritageClause(node)
	return isHeritage && clause.Token == ast.KindImplementsKeyword
}

// enclosingHeritageClause finds the heritage clause a type reference sits in, if any.
//
// The walk is bounded: a heritage clause is at most two levels above its type reference, so a deeper
// ancestor is a different construct that happens to contain one.
func enclosingHeritageClause(node *ast.Node) (*ast.HeritageClause, bool) {
	for ancestor, depth := node.Parent, 0; ancestor != nil && depth < 2; ancestor, depth = ancestor.Parent, depth+1 {
		if ancestor.Kind == ast.KindHeritageClause {
			return ancestor.AsHeritageClause(), true
		}
	}
	return nil, false
}
