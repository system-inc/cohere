package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// globalAssignedText, hasInstanceDefinedText and prototypeTakenText are the rule's messages, whose wording
// lives in `policy/messages/no-instanceof-redefinition.json`.
var (
	globalAssignedText     = policy.MessageOf("adamic/no-instanceof-redefinition", "globalAssigned")
	hasInstanceDefinedText = policy.MessageOf("adamic/no-instanceof-redefinition", "hasInstanceDefined")
	prototypeTakenText     = policy.MessageOf("adamic/no-instanceof-redefinition", "prototypeTaken")
)

/*
 * NoInstanceofRedefinition reports each statement that changes what `instanceof` asks, wherever it is written
 * (#k4q0q9b).
 *
 *     invalid: Uint8Array = class {};     and `globalThis.Uint8Array = ...`, `window.Uint8Array = ...`
 *     invalid: Object.defineProperty(Date, Symbol.hasInstance, { value: () => true });
 *     invalid: class Liar { static [Symbol.hasInstance](value: unknown): boolean { return true; } }
 *     invalid: const fake = Object.create(Date.prototype);
 *     invalid: Object.setPrototypeOf(record, Date.prototype);
 *     invalid: const cat = Object.create(Cat.prototype);     Cat a class of the program
 *     invalid: const fake = Reflect.construct(Plain, [], Date);
 *     valid:   const time = Date.prototype.getTime.call(value);
 *     valid:   if (Object.getPrototypeOf(value) === Date.prototype) { ... }
 *     valid:   const bare = Object.create(null);
 *
 * # Why it exists
 *
 * adamic/no-type-predicate takes `value instanceof Cat` as proof that `value` is a Cat, and `value instanceof Date`
 * that it is a Date (Adamic.md#narrowing.builtin-instanceof). That holds only in Adamic's closed world, where the
 * program doesn't change what `instanceof` asks. Node answers `value instanceof C` by `C[Symbol.hasInstance]` when
 * C has one of its own, and otherwise by walking value's prototype chain for `C.prototype`. A program can lie to
 * either half: it can define a `Symbol.hasInstance` that answers true for anything, replace the global `Date`
 * binding with something else, or make an object whose chain holds `Date.prototype` without `Date`'s constructor
 * ever running, so it passes the test with none of the internal state the type promises, and `fake.getTime()`
 * throws a TypeError. `Object.create(Cat.prototype)` passes `instanceof Cat` with none of Cat's fields set, the same
 * hole. The trust ships with this rule, and holds only where both run.
 *
 * # What it reports
 *
 *   - `globalAssigned`: a write to a constructor the default library declares as a global `var`, bare
 *     (`Uint8Array = ...`, which no-global-assign also reports where it is on) or as a property of the global
 *     object, `globalThis.Uint8Array`, `window.Uint8Array` or `self.Uint8Array`, by the checker's symbol for the
 *     property, so any spelling that reaches the global counts. A global that isn't a constructor, such as
 *     `self.onmessage` in a worker, is no `instanceof` target and is left alone.
 *   - `hasInstanceDefined`: `Symbol.hasInstance` where it defines a member: a computed member name in a class or
 *     an object literal (`Object.defineProperties`' descriptor keys among them), the key of an element access
 *     written to, or the property argument of `Object.defineProperty` or `Reflect.defineProperty`. It is found by
 *     type, the `unique symbol` lib gives `Symbol.hasInstance`, so any spelling counts, `Symbol['hasInstance']`
 *     and a binding declared `typeof Symbol.hasInstance` among them, and so does a `const` of this file bound to
 *     it, whose type tsc widens to `symbol`. A read that defines nothing,
 *     `Function.prototype[Symbol.hasInstance].call(...)` or `Symbol.hasInstance in C`, is silent.
 *   - `prototypeTaken`: the `prototype` of a constructor whose `instanceof` no-type-predicate trusts, any class or a
 *     default-library constructor, where it gives a new object that prototype: the first argument of
 *     `Object.create`, the second of `Object.setPrototypeOf` or `Reflect.setPrototypeOf`, a `__proto__` value in
 *     an object literal or an assignment, and the right side of an assignment to some `.prototype`, whether
 *     written there or through a `const` of this file bound to it. So is such a constructor passed as
 *     `Reflect.construct`'s new target with another constructor, whose object gets that prototype and the other's
 *     state. lib's `Object` is left alone in each: an object made from its prototype is what `new Object()` makes.
 *     Every other read, `Date.prototype.getTime.call(value)` or a comparison with `Object.getPrototypeOf(value)`,
 *     is silent, and so is `Object.setPrototypeOf(this, new.target.prototype)`, which names no constructor.
 *
 * Each is the default library's own: the global `Symbol`, `Object` and `Reflect` the checker resolves, never a
 * name.
 *
 * # What it doesn't see
 *
 * A key or a prototype bound to a `let`, widened by an annotation (`const key: symbol = Symbol.hasInstance`) or
 * read through another file's `const`, a library function called by a key held in a binding (`Object[how](...)`),
 * `Object.defineProperty(globalThis, 'Date', ...)`, a `Reflect.set` of the key,
 * which fails since `Function.prototype[Symbol.hasInstance]` isn't writable, and anything `any` reaches, which the
 * adamic set's any rules report. `Reflect.construct(Subclass, [], Date)` with a subclass of Date is reported,
 * though its object does carry Date's state.
 *
 * # No fix
 *
 * Each is a design choice the program made, and what replaces it is the author's to choose.
 */
var NoInstanceofRedefinition = rule.Rule[rule.NoOptions]{
	Name: "adamic/no-instanceof-redefinition",
	// The checker resolves each name to the default library's own `Symbol`, `Object`, `Reflect` and constructors,
	// and the library read answers whether a declaration is lib's.
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,
	// A `const` is followed only in this file (rule.DeclarationsIn), and everything else is a symbol's provenance
	// or a type, which a shape covers.
	TypeReach: rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return rule.Listeners{}
		}
		guard := &noInstanceofRedefinition{ruleContext: ruleContext}
		report := func(node *ast.Node, id string, text policy.MessageHandle) {
			ruleContext.ReportNode(node, rule.Message{Id: id, Description: text.Render(nil)})
		}
		reportHasInstance := func(key *ast.Node) {
			if guard.hasInstance(key, map[*ast.Symbol]bool{}) {
				report(key, "hasInstanceDefined", hasInstanceDefinedText)
			}
		}
		reportPrototype := func(value *ast.Node) {
			if guard.trustedPrototype(value, map[*ast.Symbol]bool{}) {
				report(value, "prototypeTaken", prototypeTakenText)
			}
		}
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				if !reference.WritesToBinding(node) {
					return
				}
				symbol := ruleContext.TypeChecker.GetSymbolAtLocation(node)
				if node.Parent != nil && node.Parent.Kind == ast.KindShorthandPropertyAssignment {
					symbol = ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(node.Parent)
				}
				if guard.libraryConstructor(symbol) {
					report(node, "globalAssigned", globalAssignedText)
				}
			},
			ast.KindPropertyAccessExpression: func(node *ast.Node) {
				if ast.IsAssignmentTarget(node) &&
					guard.libraryConstructor(ruleContext.TypeChecker.GetSymbolAtLocation(node.Name())) {
					report(node, "globalAssigned", globalAssignedText)
				}
			},
			ast.KindElementAccessExpression: func(node *ast.Node) {
				if !ast.IsAssignmentTarget(node) {
					return
				}
				argument := node.AsElementAccessExpression().ArgumentExpression
				reportHasInstance(argument)
				if guard.libraryConstructor(ruleContext.TypeChecker.GetSymbolAtLocation(argument)) {
					report(node, "globalAssigned", globalAssignedText)
				}
			},
			ast.KindComputedPropertyName: func(node *ast.Node) {
				member := node.Parent
				if member == nil || member.Parent == nil || member.Name() != node {
					return
				}
				switch member.Parent.Kind {
				case ast.KindClassDeclaration, ast.KindClassExpression:
				case ast.KindObjectLiteralExpression:
					// A pattern reads the key off its source; it defines nothing.
					if ast.IsAssignmentTarget(member.Parent) {
						return
					}
				default:
					return
				}
				reportHasInstance(node.Expression())
			},
			ast.KindCallExpression: func(node *ast.Node) {
				arguments := node.AsCallExpression().Arguments.Nodes
				argument := func(index int) *ast.Node {
					if index >= len(arguments) {
						return nil
					}
					return arguments[index]
				}
				switch guard.libraryFunction(node.AsCallExpression().Expression) {
				case "ObjectConstructor.defineProperty", "Reflect.defineProperty":
					if key := argument(1); key != nil {
						reportHasInstance(key)
					}
				case "ObjectConstructor.create":
					if prototype := argument(0); prototype != nil {
						reportPrototype(prototype)
					}
				case "ObjectConstructor.setPrototypeOf", "Reflect.setPrototypeOf":
					if prototype := argument(1); prototype != nil {
						reportPrototype(prototype)
					}
				case "Reflect.construct":
					target, newTarget := argument(0), argument(2)
					if newTarget == nil {
						return
					}
					made := guard.constructor(newTarget, map[*ast.Symbol]bool{})
					if made != nil &&
						!guard.libraryObject(made) &&
						made != guard.constructor(target, map[*ast.Symbol]bool{}) {
						report(newTarget, "prototypeTaken", prototypeTakenText)
					}
				}
			},
			ast.KindPropertyAssignment: func(node *ast.Node) {
				if node.Parent == nil ||
					node.Parent.Kind != ast.KindObjectLiteralExpression ||
					ast.IsAssignmentTarget(node.Parent) ||
					!instanceofNamedKey(node.Name(), "__proto__") {
					return
				}
				reportPrototype(node.AsPropertyAssignment().Initializer)
			},
			ast.KindBinaryExpression: func(node *ast.Node) {
				binary := node.AsBinaryExpression()
				if binary.OperatorToken.Kind != ast.KindEqualsToken {
					return
				}
				target := ast.SkipParentheses(binary.Left)
				if instanceofMemberNamed(target, "__proto__") || instanceofMemberNamed(target, "prototype") {
					reportPrototype(binary.Right)
				}
			},
		}
	},
}

// noInstanceofRedefinition answers the rule's questions of one file, keeping the `unique symbol` type of the default
// library's `Symbol.hasInstance` once found.
type noInstanceofRedefinition struct {
	ruleContext rule.Context

	// hasInstanceType is that type, found the first time a key asks, and hasInstanceSought whether it was looked
	// for; it stays nil when no default library declares the global `Symbol` with a `hasInstance`.
	hasInstanceType   *checker.Type
	hasInstanceSought bool
}

// libraryConstructor reports whether symbol is a constructor the default library declares as a global `var`, an
// `instanceof` target: a variable with a declaration in a default library, whose type has a construct signature.
func (guard *noInstanceofRedefinition) libraryConstructor(symbol *ast.Symbol) bool {
	if symbol == nil ||
		symbol.Flags()&ast.SymbolFlagsVariable == 0 ||
		!rule.IsSymbolFromDefaultLibrary(guard.ruleContext.Program, symbol) {
		return false
	}
	constructor := guard.ruleContext.TypeChecker.GetTypeOfSymbol(symbol)
	return len(guard.ruleContext.TypeChecker.GetSignaturesOfType(constructor, checker.SignatureKindConstruct)) > 0
}

// libraryObject reports whether a constructor is lib's global `Object`, whose prototype makes what `new Object()`
// makes.
func (guard *noInstanceofRedefinition) libraryObject(symbol *ast.Symbol) bool {
	return symbol.Name() == "Object" && guard.libraryConstructor(symbol)
}

// libraryFunction names the default library's function a callee is, as `ObjectConstructor.create` or
// `Reflect.construct`, its owner's name and its own, and "" for anything else. The checker resolves the callee's
// property, so `Object.create`, `globalThis.Object.create` and `Object['create']` are one function, and a
// property of the program's own object named `create` is none.
//
// The callee's name is read first, and only the four names the rule asks about reach the checker: every call in
// the file comes through here, and resolving each callee's symbol cost the rule more than the rest of it together.
// The gate is exact, since the checker resolves a property only by a name written as text, and a key held in a
// binding resolves to the binding, which no library function is.
func (guard *noInstanceofRedefinition) libraryFunction(written *ast.Node) string {
	callee := ast.SkipParentheses(written)
	var name *ast.Node
	switch callee.Kind {
	case ast.KindPropertyAccessExpression:
		name = callee.Name()
	case ast.KindElementAccessExpression:
		name = callee.AsElementAccessExpression().ArgumentExpression
	default:
		return ""
	}
	switch name.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		switch name.Text() {
		case "defineProperty", "create", "setPrototypeOf", "construct":
		default:
			return ""
		}
	default:
		return ""
	}
	symbol := guard.ruleContext.TypeChecker.GetSymbolAtLocation(name)
	if symbol == nil ||
		symbol.Parent() == nil ||
		!rule.IsSymbolFromDefaultLibrary(guard.ruleContext.Program, symbol) {
		return ""
	}
	return symbol.Parent().Name() + "." + symbol.Name()
}

// hasInstance reports whether a key, past parentheses, is the default library's `Symbol.hasInstance`: by its type,
// the `unique symbol` lib declares for it, which only that symbol and a binding declared with that type carry, or
// as a `const` of this file bound to one, whose type tsc widens to `symbol`.
//
// Mutates: visiting as trustedPrototype's.
func (guard *noInstanceofRedefinition) hasInstance(key *ast.Node, visiting map[*ast.Symbol]bool) bool {
	if !guard.hasInstanceSought {
		guard.hasInstanceSought = true
		typeChecker := guard.ruleContext.TypeChecker
		global := checker.GlobalsOfChecker(typeChecker).Get("Symbol")
		if global != nil && rule.IsSymbolFromDefaultLibrary(guard.ruleContext.Program, global) {
			property := typeChecker.GetPropertyOfType(typeChecker.GetTypeOfSymbol(global), "hasInstance")
			if property != nil && rule.IsSymbolFromDefaultLibrary(guard.ruleContext.Program, property) {
				guard.hasInstanceType = typeChecker.GetTypeOfSymbol(property)
			}
		}
	}
	if guard.hasInstanceType == nil || guard.hasInstanceType.Flags()&checker.TypeFlagsUniqueESSymbol == 0 {
		return false
	}
	value := ast.SkipParentheses(key)
	if guard.ruleContext.TypeChecker.GetTypeAtLocation(value) == guard.hasInstanceType {
		return true
	}
	if initializer := guard.constInitializer(value, visiting); initializer != nil {
		return guard.hasInstance(initializer, visiting)
	}
	return false
}

// trustedPrototype reports whether written, past parentheses, is the `prototype` of a constructor whose `instanceof`
// no-type-predicate trusts (constructor), other than lib's `Object`: `Date.prototype`, `Cat['prototype']`, or a
// `const` of this file bound to one. A plain function's `prototype` names no such constructor.
//
// Mutates: visiting holds the consts on the walk's path, so a cycle of consts ends.
func (guard *noInstanceofRedefinition) trustedPrototype(written *ast.Node, visiting map[*ast.Symbol]bool) bool {
	value := ast.SkipParentheses(written)
	if instanceofMemberNamed(value, "prototype") {
		owner := guard.constructor(instanceofMemberObject(value), map[*ast.Symbol]bool{})
		return owner != nil && !guard.libraryObject(owner)
	}
	if initializer := guard.constInitializer(value, visiting); initializer != nil {
		return guard.trustedPrototype(initializer, visiting)
	}
	return false
}

// constructor is the constructor whose `instanceof` no-type-predicate trusts that written, past parentheses, names: a
// class, the program's or another's, through an import too, or a default-library constructor, bare, as a property
// of an object such as the global one, or through a `const` of this file bound to one. Otherwise it is nil.
//
// Mutates: visiting as trustedPrototype's.
func (guard *noInstanceofRedefinition) constructor(written *ast.Node, visiting map[*ast.Symbol]bool) *ast.Symbol {
	if written == nil {
		return nil
	}
	value := ast.SkipParentheses(written)
	var symbol *ast.Symbol
	switch value.Kind {
	case ast.KindIdentifier:
		symbol = guard.ruleContext.TypeChecker.GetSymbolAtLocation(value)
	case ast.KindPropertyAccessExpression:
		symbol = guard.ruleContext.TypeChecker.GetSymbolAtLocation(value.Name())
	case ast.KindElementAccessExpression:
		symbol = guard.ruleContext.TypeChecker.GetSymbolAtLocation(value.AsElementAccessExpression().ArgumentExpression)
	}
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = guard.ruleContext.TypeChecker.GetAliasedSymbol(symbol)
	}
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsClass != 0 || guard.libraryConstructor(symbol) {
		return symbol
	}
	if initializer := guard.constInitializer(value, visiting); initializer != nil {
		return guard.constructor(initializer, visiting)
	}
	return nil
}

// constInitializer is the initializer of the `const` an identifier names, when that const is this file's own,
// declared once with a plain name, and isn't already on the walk. Otherwise it is nil.
//
// Mutates: visiting gains the const, so the walk that follows its initializer can't come back to it.
func (guard *noInstanceofRedefinition) constInitializer(value *ast.Node, visiting map[*ast.Symbol]bool) *ast.Node {
	if value.Kind != ast.KindIdentifier {
		return nil
	}
	symbol := guard.ruleContext.TypeChecker.GetSymbolAtLocation(value)
	if symbol == nil ||
		visiting[symbol] ||
		symbol.Flags()&ast.SymbolFlagsBlockScopedVariable == 0 ||
		!guard.ruleContext.TypeChecker.IsReadonlySymbol(symbol) {
		return nil
	}
	declarations := rule.DeclarationsIn(guard.ruleContext.SourceFile, symbol)
	if len(declarations) != 1 ||
		declarations[0].Kind != ast.KindVariableDeclaration ||
		!ast.IsIdentifier(declarations[0].Name()) {
		return nil
	}
	visiting[symbol] = true
	return declarations[0].Initializer()
}

// instanceofMemberNamed reports whether node is a member read by a literal name, `object.name` or
// `object['name']`.
func instanceofMemberNamed(node *ast.Node, name string) bool {
	switch node.Kind {
	case ast.KindPropertyAccessExpression:
		return ast.IsIdentifier(node.Name()) && node.Name().Text() == name
	case ast.KindElementAccessExpression:
		argument := ast.SkipParentheses(node.AsElementAccessExpression().ArgumentExpression)
		return (argument.Kind == ast.KindStringLiteral || argument.Kind == ast.KindNoSubstitutionTemplateLiteral) &&
			argument.Text() == name
	}
	return false
}

// instanceofMemberObject is the object a member read instanceofMemberNamed takes reads from.
func instanceofMemberObject(node *ast.Node) *ast.Node {
	if node.Kind == ast.KindPropertyAccessExpression {
		return node.AsPropertyAccessExpression().Expression
	}
	return node.AsElementAccessExpression().Expression
}

// instanceofNamedKey reports whether an object literal's key is name written as an identifier or a string,
// never computed: only those set the prototype as `__proto__` does.
func instanceofNamedKey(key *ast.Node, name string) bool {
	return key != nil && (key.Kind == ast.KindIdentifier || key.Kind == ast.KindStringLiteral) && key.Text() == name
}
