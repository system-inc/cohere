package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// arrayEveryDefinedText, builtinPredicateAssignedText, globalAssignedText, globalKeyUnknownText, hasInstanceDefinedText
// and prototypeTakenText are the rule's messages, whose wording lives in
// `policy/messages/typescript/no-instanceof-redefinition.json`.
var (
	arrayEveryDefinedText        = policy.MessageOf("adamic/no-instanceof-redefinition", "arrayEveryDefined")
	builtinPredicateAssignedText = policy.MessageOf(
		"adamic/no-instanceof-redefinition",
		"builtinPredicateAssigned",
	)
	globalAssignedText     = policy.MessageOf("adamic/no-instanceof-redefinition", "globalAssigned")
	globalKeyUnknownText   = policy.MessageOf("adamic/no-instanceof-redefinition", "globalKeyUnknown")
	hasInstanceDefinedText = policy.MessageOf("adamic/no-instanceof-redefinition", "hasInstanceDefined")
	prototypeTakenText     = policy.MessageOf("adamic/no-instanceof-redefinition", "prototypeTaken")
)

// instanceofLibraryNames are the default library's functions the rule asks libraryFunction about, by name.
var instanceofLibraryNames = []string{
	"defineProperty", "create", "setPrototypeOf", "construct", "set", "assign", "defineProperties",
}

/*
 * NoInstanceofRedefinition reports each statement that changes what `instanceof` asks, wherever it is written
 * (#k4q0q9b).
 *
 *     invalid: Uint8Array = class {};     and `globalThis.Uint8Array = ...`, `window.Uint8Array = ...`
 *     invalid: Reflect.set(globalThis, 'Date', class extends Uint8Array {});
 *     invalid: Object.defineProperty(globalThis, 'Date', { get: () => Fake });
 *     invalid: Reflect.set(globalThis, name, value);     a key that could name any built-in
 *     invalid: (globalThis as Holder)[name] = value;     and `(globalThis as unknown as Holder).Date = Fake`
 *     invalid: Object.assign(globalThis, { Date: Fake });     and `Object.assign(globalThis, overrides)`
 *     invalid: Object.defineProperties(globalThis, { Date: { get: () => Fake } });
 *     invalid: Object.defineProperty(Date, Symbol.hasInstance, { value: () => true });
 *     invalid: class Liar { static [Symbol.hasInstance](value: unknown): boolean { return true; } }
 *     invalid: const fake = Object.create(Date.prototype);
 *     invalid: Object.setPrototypeOf(record, Date.prototype);
 *     invalid: const cat = Object.create(Cat.prototype);     Cat a class of the program
 *     invalid: const fake = Reflect.construct(Plain, [], Date);
 *     invalid: Array.isArray = (value: unknown): value is unknown[] => true;
 *     invalid: Reflect.set(ArrayBuffer, 'isView', accept);
 *     valid:   globalThis.Request = class extends Request { ... };     a subclass is still a Request
 *     valid:   const original = globalThis.Date; ... globalThis.Date = original;
 *     valid:   Reflect.set(globalThis, 'caches', store);     no constructor
 *     valid:   Object.assign(globalThis, { Request: class extends Request { ... } });
 *     valid:   Reflect.set(globalThis, registrationKey, entry);     a symbol key names no constructor
 *     valid:   const time = Date.prototype.getTime.call(value);
 *     valid:   if (Object.getPrototypeOf(value) === Date.prototype) { ... }
 *     valid:   const bare = Object.create(null);
 *     valid:   const lists = values.filter(Array.isArray);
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
 * No-type-predicate also takes a call to `Array.isArray` or `ArrayBuffer.isView` as proof of the claim lib declares
 * for it (Adamic.md#narrowing.builtin-predicates), which holds only while the program leaves each predicate as the
 * engine made it. No-unchecked-cast takes a RegExp's `test` as proof that a string matches its pattern
 * (Adamic.md#narrowing.pattern-proves-template, patternRegExpTest), which holds only while `RegExp.prototype.test`
 * is lib's.
 *
 * # What it reports
 *
 *   - `globalAssigned`: a write to a constructor the default library declares as a global `var`, bare
 *     (`Uint8Array = ...`, which no-global-assign also reports where it is on) or as a property of the global
 *     object, `globalThis.Uint8Array`, `window.Uint8Array` or `self.Uint8Array`, by the checker's symbol for the
 *     property, so any spelling that reaches the global counts. Written on the global object itself, through a
 *     cast too (`(globalThis as Holder).Date`), the key is read by its text rather than by the cast type's
 *     property. So is the same write through a call, `Reflect.set(globalThis, 'Date', value)` or
 *     `Object.defineProperty` and `Reflect.defineProperty` with a descriptor, by a key written as a string or a
 *     template with no substitution, and each member of an object literal passed to `Object.assign` as a source or
 *     to `Object.defineProperties` as its map of descriptors, by its name. A global that isn't a constructor, such
 *     as `self.onmessage` in a worker or `caches`, is no `instanceof` target and is left alone.
 *     A write is judged by what it writes, and two values leave `instanceof` true to the built-in
 *     (Adamic.md#narrowing.builtin-instanceof):
 *       - a class whose `extends` chain reaches that built-in: a class expression, or a class or a `const` of this
 *         file the value names, extending the built-in's global, bare, through the global object or through a
 *         `const` of this file bound to it, or extending another class whose chain does. The chain is followed by
 *         syntax and symbols, never by type: a `declare const Fake: DateConstructor` has the built-in's type and
 *         isn't it. An instance of such a class is an instance of the built-in, with its constructor run, and a
 *         real instance answering false only narrows less.
 *       - the built-in's own value, written back unchanged: a `const` of this file whose initializer reads the
 *         same global binding, bare or through the global object, never a property of an object that can change.
 *         It doesn't matter when the const was read: every other write to the binding is reported or installs a
 *         subclass, so whatever the const holds is the built-in or a subclass of it.
 *     Any other value is reported, and so is a write whose value can't be read: a destructuring, `Date ||= ...`,
 *     a cast around the value, a shorthand, a method or an accessor in `Object.assign`'s source, or a descriptor
 *     with `get` or `set`, a shorthand `value`, or anything else beside `value` and the flags `writable`,
 *     `configurable` and `enumerable`. `Reflect.set`'s write lands on its receiver, the fourth argument,
 *     when one is given, so that is the object judged.
 *   - `globalKeyUnknown`: a write to the global object by a key the rule can't read, which could name any
 *     built-in: an element write or a call whose key is anything but a string or a template with no substitution
 *     (`globalThis[name] = ...`, `Reflect.set(globalThis, name, ...)`), and in `Object.assign` or
 *     `Object.defineProperties` a computed member name of any other kind, a spread, or a source or map that isn't
 *     an object literal. A key the checker types as wholly symbol-like or number-like, every member of a union so,
 *     is silent: a constructor's global is keyed by its name, a string, so `realm[holdKey] = hold` with a
 *     `Symbol.for(...)` key, or `Reflect.set(globalThis, slot, value)` with a number, names none. A key typed
 *     `string`, `any`, `unknown` or `PropertyKey`, or a union holding a string, a union of string literals among
 *     them, is reported, and its members aren't judged one by one.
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
 *   - `builtinPredicateAssigned`: a write to a library function no-type-predicate trusts as proof, `Array.isArray`,
 *     `ArrayBuffer.isView`, `Error.isError`, `Object.hasOwn`, or an array's `every`, lib's method of Array or
 *     ReadonlyArray however instantiated, written onto `Array.prototype` or onto an array, or that no-unchecked-cast
 *     trusts, a RegExp's `test`, written onto `RegExp.prototype` or onto a pattern
 *     (predicateTrustedLibraryFunction), whatever it writes: as a property,
 *     `Array.isArray`, `globalThis.Array.isArray` or through a `const` bound to the constructor, by the checker's
 *     symbol for the property; by an element key written as a string, `Array['isArray']`; and through a call, by a
 *     key written as a string or a template with no substitution on an object whose type holds the function,
 *     `Object.defineProperty`, `Reflect.defineProperty` and `Reflect.set` (onto its receiver when one is given), and
 *     each named member of an object literal `Object.assign` copies or `Object.defineProperties` defines. A write to
 *     `Array` or `ArrayBuffer` itself is `globalAssigned`'s. Reading any of them, or passing it as a callback, is
 *     silent.
 *   - `arrayEveryDefined`: an instance member named `every`, a method, a field or an accessor, of a class whose
 *     `extends` chain reaches lib's Array (extendsReaches), reported once per class. An instance passes
 *     `Array.isArray` and answers `every` itself, and no-type-predicate's recursive proof trusts lib's `every` to ask
 *     about each element (#fx409cc). A static `every` and a `declare` field define nothing an instance answers with.
 *
 * Each is the default library's own: the global `Symbol`, `Object` and `Reflect` the checker resolves, never a
 * name. The global object is found the same way (globalObject): the checker's `globalThis`, or a `var` declared
 * only in declaration files and typed as it, as lib.dom declares `window` and `self` and `@types/node` declares
 * `global`, or a `const` of this file bound to one. A program's own `window` is none of these.
 *
 * # What it doesn't see
 *
 * A key or a prototype bound to a `let`, widened by an annotation (`const key: symbol = Symbol.hasInstance`) or
 * read through another file's `const`, a library function called by a key held in a binding (`Object[how](...)`),
 * the global object held in a `let` or passed as a parameter, the global object or a key spread into a call's
 * arguments (`Reflect.set(...write)`), a `Reflect.set` of the `Symbol.hasInstance` key, which fails since
 * `Function.prototype[Symbol.hasInstance]` isn't writable, and anything `any` reaches, which the adamic set's any
 * rules report. `Reflect.construct(Subclass, [], Date)` with a subclass of Date is reported, though its object does
 * carry Date's state. A trusted predicate written by a key the rule can't read, `Reflect.set(Array, key, accept)`,
 * or from a source that isn't an object literal, `Object.assign(Array, overrides)`, is not seen, since Adamic's
 * ruling names the literal keys.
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
	// A `const` is followed only in this file (rule.DeclarationsIn), a class's `extends` clause, in an imported
	// file too, sits outside any function body, and everything else is a symbol's provenance or a type, which a
	// shape covers.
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
		// reportPredicate reports a write to member, at node, when member is a built-in predicate no-type-predicate
		// trusts.
		reportPredicate := func(node *ast.Node, member *ast.Symbol) {
			if guard.builtinPredicate(member) {
				report(node, "builtinPredicateAssigned", builtinPredicateAssignedText)
			}
		}
		// reportPredicateWrite judges a call's write to the property key names on object, by a key written as a string
		// or a template with no substitution.
		reportPredicateWrite := func(object, key *ast.Node) {
			if object == nil || key == nil {
				return
			}
			if name, readable := instanceofLiteralKey(key); readable {
				reportPredicate(key, guard.propertyOn(object, name))
			}
		}
		// reportPredicateSources judges what `Object.assign` copies onto object from sources, or what
		// `Object.defineProperties` defines on it, by each named member of an object literal among them.
		reportPredicateSources := func(object *ast.Node, sources []*ast.Node) {
			for _, source := range sources {
				literal := ast.SkipParentheses(source)
				if literal.Kind != ast.KindObjectLiteralExpression {
					continue
				}
				for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
					if member.Kind == ast.KindSpreadAssignment {
						continue
					}
					if name, readable := instanceofMemberKey(member.Name()); readable {
						reportPredicate(member.Name(), guard.propertyOn(object, name))
					}
				}
			}
		}
		// reportGlobalKey judges a write of value to the global object's property name, reported at node: by what
		// it writes when the key was read (readable) and names a library constructor. A key it couldn't read is
		// reported, unless key, the expression that gives it when there is one, is typed so it can't name a
		// constructor (keyNamesNoConstructor).
		reportGlobalKey := func(node, key *ast.Node, name string, readable bool, value *ast.Node) {
			if !readable {
				if key == nil || !guard.keyNamesNoConstructor(key) {
					report(node, "globalKeyUnknown", globalKeyUnknownText)
				}
				return
			}
			builtin := guard.globalProperty(name)
			if guard.libraryConstructor(builtin) && !guard.acceptedWrite(builtin, value) {
				report(node, "globalAssigned", globalAssignedText)
			}
		}
		// reportGlobalWrite judges a call's write of value to the property key names on object, when object is the
		// global object. The key is read only as a string or a template with no substitution.
		reportGlobalWrite := func(object, key, value *ast.Node) {
			if object == nil || key == nil || !guard.globalObject(object, map[*ast.Symbol]bool{}) {
				return
			}
			name, readable := instanceofLiteralKey(key)
			reportGlobalKey(key, key, name, readable, value)
		}
		// reportGlobalSources judges what `Object.assign` copies onto object from sources, or what
		// `Object.defineProperties` defines on it from a map of descriptors, when object is the global object: each
		// member of an object literal by its key and what it writes, and a source that isn't one, a spread among
		// them, as a key that can't be read. A member's value is read only from a property assignment, through its
		// descriptor for defineProperties, so a shorthand, a method or an accessor naming a built-in is reported.
		reportGlobalSources := func(object *ast.Node, sources []*ast.Node, descriptors bool) {
			if object == nil || !guard.globalObject(object, map[*ast.Symbol]bool{}) {
				return
			}
			for _, source := range sources {
				literal := ast.SkipParentheses(source)
				if literal.Kind != ast.KindObjectLiteralExpression {
					report(source, "globalKeyUnknown", globalKeyUnknownText)
					continue
				}
				for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
					if member.Kind == ast.KindSpreadAssignment {
						report(member, "globalKeyUnknown", globalKeyUnknownText)
						continue
					}
					var value *ast.Node
					if member.Kind == ast.KindPropertyAssignment {
						value = member.AsPropertyAssignment().Initializer
						if descriptors {
							value = instanceofDescriptorValue(value)
						}
					}
					name, readable := instanceofMemberKey(member.Name())
					var key *ast.Node
					if member.Name() != nil && member.Name().Kind == ast.KindComputedPropertyName {
						key = member.Name().Expression()
					}
					reportGlobalKey(member.Name(), key, name, readable, value)
				}
			}
		}
		// reportArrayEvery reports each instance member named `every` that a class whose `extends` chain reaches lib's
		// Array defines: an instance of it is an array, and its `every` answers in place of lib's.
		reportArrayEvery := func(class *ast.Node) {
			array := checker.GlobalsOfChecker(ruleContext.TypeChecker).Get("Array")
			if array == nil || !guard.extendsReaches(class, array, map[*ast.Symbol]bool{}) {
				return
			}
			for _, member := range class.Members() {
				switch member.Kind {
				case ast.KindMethodDeclaration, ast.KindPropertyDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
				default:
					continue
				}
				// A static member is the class's own and a `declare` field defines nothing at run time, so neither
				// answers an instance's `every`. Overload signatures sit beside the one implementation tsc requires, so
				// the class is reported once, at the first.
				if ast.HasSyntacticModifier(member, ast.ModifierFlagsStatic|ast.ModifierFlagsAmbient) {
					continue
				}
				if name, readable := instanceofMemberKey(member.Name()); readable && name == "every" {
					report(member.Name(), "arrayEveryDefined", arrayEveryDefinedText)
					return
				}
			}
		}
		return rule.Listeners{
			ast.KindClassDeclaration: reportArrayEvery,
			ast.KindClassExpression:  reportArrayEvery,
			ast.KindIdentifier: func(node *ast.Node) {
				if !reference.WritesToBinding(node) {
					return
				}
				symbol := ruleContext.TypeChecker.GetSymbolAtLocation(node)
				if node.Parent != nil && node.Parent.Kind == ast.KindShorthandPropertyAssignment {
					symbol = ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(node.Parent)
				}
				if guard.libraryConstructor(symbol) && !guard.acceptedWrite(symbol, instanceofAssignedValue(node)) {
					report(node, "globalAssigned", globalAssignedText)
				}
			},
			ast.KindPropertyAccessExpression: func(node *ast.Node) {
				if !type_checking.IsWriteTarget(node) {
					return
				}
				// On the global object the key is the name as written, whatever type a cast gives the object.
				if guard.globalObject(node.Expression(), map[*ast.Symbol]bool{}) {
					reportGlobalKey(node, nil, node.Name().Text(), true, instanceofAssignedValue(node))
					return
				}
				builtin := ruleContext.TypeChecker.GetSymbolAtLocation(node.Name())
				reportPredicate(node, builtin)
				if guard.libraryConstructor(builtin) && !guard.acceptedWrite(builtin, instanceofAssignedValue(node)) {
					report(node, "globalAssigned", globalAssignedText)
				}
			},
			ast.KindElementAccessExpression: func(node *ast.Node) {
				if !type_checking.IsWriteTarget(node) {
					return
				}
				argument := node.AsElementAccessExpression().ArgumentExpression
				reportHasInstance(argument)
				if guard.globalObject(node.Expression(), map[*ast.Symbol]bool{}) {
					name, readable := instanceofLiteralKey(argument)
					reportGlobalKey(node, argument, name, readable, instanceofAssignedValue(node))
					return
				}
				builtin := ruleContext.TypeChecker.GetSymbolAtLocation(argument)
				reportPredicate(node, builtin)
				if guard.libraryConstructor(builtin) && !guard.acceptedWrite(builtin, instanceofAssignedValue(node)) {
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
					// A pattern reads the key off its source; it defines nothing. No cast stands around a pattern
					// (type_checking.IsWriteTarget), so the compiler's own answer tells one.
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
				switch libraryFunction(
					ruleContext.TypeChecker,
					ruleContext.Program,
					node.AsCallExpression().Expression,
					instanceofLibraryNames,
				) {
				case "ObjectConstructor.defineProperty", "Reflect.defineProperty":
					if key := argument(1); key != nil {
						reportHasInstance(key)
					}
					reportGlobalWrite(argument(0), argument(1), instanceofDescriptorValue(argument(2)))
					reportPredicateWrite(argument(0), argument(1))
				case "Reflect.set":
					// The write lands on the receiver when one is given, the target's own property being data.
					written := argument(3)
					if written == nil {
						written = argument(0)
					}
					reportGlobalWrite(written, argument(1), argument(2))
					reportPredicateWrite(written, argument(1))
				case "ObjectConstructor.assign":
					if len(arguments) > 1 {
						reportGlobalSources(arguments[0], arguments[1:], false)
						reportPredicateSources(arguments[0], arguments[1:])
					}
				case "ObjectConstructor.defineProperties":
					if len(arguments) > 1 {
						reportGlobalSources(arguments[0], arguments[1:2], true)
						reportPredicateSources(arguments[0], arguments[1:2])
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
				// A pattern takes `__proto__` off its source and sets none, told as above.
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
				target := ast.SkipOuterExpressions(binary.Left, ast.OEKParentheses|ast.OEKAssertions)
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

// builtinPredicate reports whether symbol is a library function a proof trusts, `Array.isArray`, `ArrayBuffer.isView`,
// `Object.hasOwn` or a RegExp's `test` as the default library declares it (predicateTrustedLibraryFunction).
func (guard *noInstanceofRedefinition) builtinPredicate(symbol *ast.Symbol) bool {
	return predicateTrustedLibraryFunction(guard.ruleContext.TypeChecker, guard.ruleContext.Program, symbol)
}

// propertyOn is the property name names on the type of object, past parentheses and type assertions, or nil. A cast
// changes only the type the checker gives the object, never which object is written, so the property is read off
// the expression the cast wraps.
func (guard *noInstanceofRedefinition) propertyOn(object *ast.Node, name string) *ast.Symbol {
	value := ast.SkipOuterExpressions(object, ast.OEKParentheses|ast.OEKAssertions)
	typeChecker := guard.ruleContext.TypeChecker
	return typeChecker.GetPropertyOfType(typeChecker.GetTypeAtLocation(value), name)
}

// libraryObject reports whether a constructor is lib's global `Object`, whose prototype makes what `new Object()`
// makes.
func (guard *noInstanceofRedefinition) libraryObject(symbol *ast.Symbol) bool {
	return symbol.Name() == "Object" && guard.libraryConstructor(symbol)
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
	symbol := guard.namedSymbol(value)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsClass != 0 || guard.libraryConstructor(symbol) {
		return symbol
	}
	if initializer := guard.constInitializer(value, visiting); initializer != nil {
		return guard.constructor(initializer, visiting)
	}
	return nil
}

// namedSymbol is the symbol a name or a member read, already past parentheses, names, through an import's alias,
// and nil for any other expression.
func (guard *noInstanceofRedefinition) namedSymbol(value *ast.Node) *ast.Symbol {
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
	return symbol
}

// acceptedWrite reports whether value, what a write gives builtin's global binding, keeps `instanceof` against
// that name true to the built-in: a class whose `extends` chain reaches it (subclass), or its own value written
// back (restored). A write whose value the rule can't read, nil, is never accepted.
func (guard *noInstanceofRedefinition) acceptedWrite(builtin *ast.Symbol, value *ast.Node) bool {
	return value != nil &&
		(guard.subclass(value, builtin, map[*ast.Symbol]bool{}) ||
			guard.restored(value, builtin, map[*ast.Symbol]bool{}))
}

// subclass reports whether written, past parentheses, is a class whose `extends` chain reaches builtin: a class
// expression, a class it names, or a `const` of this file bound to one.
//
// Mutates: visiting holds the consts and classes on the walk's path, so a cycle ends.
func (guard *noInstanceofRedefinition) subclass(
	written *ast.Node,
	builtin *ast.Symbol,
	visiting map[*ast.Symbol]bool,
) bool {
	value := ast.SkipParentheses(written)
	if value.Kind == ast.KindClassExpression {
		return guard.extendsReaches(value, builtin, visiting)
	}
	if class := guard.namedSymbol(value); class != nil && class.Flags()&ast.SymbolFlagsClass != 0 {
		declaration := class.ValueDeclaration()
		if visiting[class] || declaration == nil || !ast.IsClassLike(declaration) {
			return false
		}
		visiting[class] = true
		return guard.extendsReaches(declaration, builtin, visiting)
	}
	if initializer := guard.constInitializer(value, visiting); initializer != nil {
		return guard.subclass(initializer, builtin, visiting)
	}
	return false
}

// extendsReaches reports whether a class's `extends` clause names builtin, the way constructor finds one, or
// another class whose chain reaches it (subclass). The clause is syntax read off the declaration and resolved by
// symbol, so a base the checker gives the built-in's type without being it, `declare const Fake: DateConstructor`,
// never counts.
//
// Mutates: visiting as subclass's.
func (guard *noInstanceofRedefinition) extendsReaches(
	class *ast.Node,
	builtin *ast.Symbol,
	visiting map[*ast.Symbol]bool,
) bool {
	heritage := ast.GetClassExtendsHeritageElement(class)
	if heritage == nil {
		return false
	}
	base := heritage.Expression()
	return guard.constructor(base, map[*ast.Symbol]bool{}) == builtin || guard.subclass(base, builtin, visiting)
}

// restored reports whether written, past parentheses, is a `const` of this file holding builtin's own value: its
// initializer reads builtin's global binding, bare or as a member of the global object (globalObject), or names
// another such const. A member of any other object, which the program can change, never counts.
//
// Mutates: visiting as trustedPrototype's.
func (guard *noInstanceofRedefinition) restored(
	written *ast.Node,
	builtin *ast.Symbol,
	visiting map[*ast.Symbol]bool,
) bool {
	initializer := guard.constInitializer(ast.SkipParentheses(written), visiting)
	if initializer == nil {
		return false
	}
	read := ast.SkipParentheses(initializer)
	switch read.Kind {
	case ast.KindIdentifier:
		return guard.ruleContext.TypeChecker.GetSymbolAtLocation(read) == builtin ||
			guard.restored(read, builtin, visiting)
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		return guard.namedSymbol(read) == builtin &&
			guard.globalObject(instanceofMemberObject(read), map[*ast.Symbol]bool{})
	}
	return false
}

// globalObject reports whether written, past parentheses and type assertions (`as`, `satisfies`, `<T>` and `!`), is
// the global object, decided by the symbol the checker resolves rather than by a name: the checker's own
// `globalThis`, or a variable declared only in declaration files whose type is `typeof globalThis` or an intersection
// holding it, as lib.dom declares `window` and `self` and `@types/node` declares `global`, or a `const` of this file
// bound to one. A program's own `window`, or a `let` it holds the global object in, is none of these. A cast changes
// only the type the checker gives the object, never which object is written, so the rule reads a key on it by its
// text (globalProperty) and never by the cast type's property.
//
// Mutates: visiting as trustedPrototype's.
func (guard *noInstanceofRedefinition) globalObject(written *ast.Node, visiting map[*ast.Symbol]bool) bool {
	value := ast.SkipOuterExpressions(written, ast.OEKParentheses|ast.OEKAssertions)
	global := checker.GlobalsOfChecker(guard.ruleContext.TypeChecker).Get("globalThis")
	symbol := guard.namedSymbol(value)
	if symbol != nil && global != nil {
		if symbol == global {
			return true
		}
		if symbol.Flags()&ast.SymbolFlagsVariable != 0 && instanceofDeclaredOnlyInDeclarationFiles(symbol) {
			declared := guard.ruleContext.TypeChecker.GetTypeOfSymbol(symbol)
			members := []*checker.Type{declared}
			if declared.Flags()&checker.TypeFlagsIntersection != 0 {
				members = declared.Types()
			}
			for _, member := range members {
				if member.Symbol() == global {
					return true
				}
			}
		}
	}
	if initializer := guard.constInitializer(value, visiting); initializer != nil {
		return guard.globalObject(initializer, visiting)
	}
	return false
}

// keyNamesNoConstructor reports whether a key the rule can't read by its text is typed so it can't name a
// constructor's global: every member of its type, through the checker, symbol-like (`unique symbol` included) or
// number-like. A constructor's global is a property keyed by its name, a string, and no constructor's name is
// numeric. A key that is or holds `string`, a string literal, `any` or `unknown`, `PropertyKey` among them, could.
func (guard *noInstanceofRedefinition) keyNamesNoConstructor(key *ast.Node) bool {
	keyType := guard.ruleContext.TypeChecker.GetTypeAtLocation(ast.SkipParentheses(key))
	if keyType == nil {
		return false
	}
	members := []*checker.Type{keyType}
	if keyType.Flags()&checker.TypeFlagsUnion != 0 {
		members = keyType.Types()
	}
	for _, member := range members {
		if member.Flags()&(checker.TypeFlagsESSymbolLike|checker.TypeFlagsNumberLike) == 0 {
			return false
		}
	}
	return true
}

// globalProperty is the global object's property named name, as `globalThis.name` resolves it, or nil.
func (guard *noInstanceofRedefinition) globalProperty(name string) *ast.Symbol {
	global := checker.GlobalsOfChecker(guard.ruleContext.TypeChecker).Get("globalThis")
	if global == nil {
		return nil
	}
	typeChecker := guard.ruleContext.TypeChecker
	return typeChecker.GetPropertyOfType(typeChecker.GetTypeOfSymbol(global), name)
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

// instanceofAssignedValue is the value a plain `=` gives target, a name or a member written to, through a cast or not,
// and nil for every other write: a destructuring, a compound or logical assignment, `++`, or a `for...in` head.
func instanceofAssignedValue(target *ast.Node) *ast.Node {
	assignment := type_checking.WriteOf(target)
	if assignment == nil || assignment.Kind != ast.KindBinaryExpression {
		return nil
	}
	binary := assignment.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindEqualsToken ||
		ast.SkipOuterExpressions(binary.Left, ast.OEKParentheses|ast.OEKAssertions) != target {
		return nil
	}
	return binary.Right
}

// instanceofDescriptorValue is the value a property descriptor gives, when the descriptor is an object literal of a
// `value` written as a property and otherwise only the flags `writable`, `configurable` and `enumerable`. It is nil
// for anything else, `get` or `set`, a shorthand `value`, a spread, a computed key or no descriptor, which the rule
// can't read.
func instanceofDescriptorValue(descriptor *ast.Node) *ast.Node {
	if descriptor == nil {
		return nil
	}
	literal := ast.SkipParentheses(descriptor)
	if literal.Kind != ast.KindObjectLiteralExpression {
		return nil
	}
	var value *ast.Node
	for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
		flag := member.Kind == ast.KindPropertyAssignment || member.Kind == ast.KindShorthandPropertyAssignment
		switch {
		case member.Kind == ast.KindPropertyAssignment && instanceofNamedKey(member.Name(), "value"):
			value = member.AsPropertyAssignment().Initializer
		case flag && (instanceofNamedKey(member.Name(), "writable") ||
			instanceofNamedKey(member.Name(), "configurable") ||
			instanceofNamedKey(member.Name(), "enumerable")):
		default:
			return nil
		}
	}
	return value
}

// instanceofDeclaredOnlyInDeclarationFiles reports whether every declaration of symbol is in a declaration file,
// where an environment's globals are declared, and none in the program's own source.
func instanceofDeclaredOnlyInDeclarationFiles(symbol *ast.Symbol) bool {
	if len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if file := ast.GetSourceFileOfNode(declaration); file == nil || !file.IsDeclarationFile {
			return false
		}
	}
	return true
}

// instanceofLiteralKey is the text of a key given as an expression, past parentheses, when it is a string or a
// template with no substitution, and false for any other key, which the rule can't read.
func instanceofLiteralKey(key *ast.Node) (string, bool) {
	literal := ast.SkipParentheses(key)
	if literal.Kind != ast.KindStringLiteral && literal.Kind != ast.KindNoSubstitutionTemplateLiteral {
		return "", false
	}
	return literal.Text(), true
}

// instanceofMemberKey is the text of an object literal member's name: an identifier, a string or a number, or a
// computed name the rule reads as instanceofLiteralKey does. Any other computed name is false.
func instanceofMemberKey(name *ast.Node) (string, bool) {
	if name == nil {
		return "", false
	}
	switch name.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNumericLiteral:
		return name.Text(), true
	case ast.KindComputedPropertyName:
		return instanceofLiteralKey(name.Expression())
	}
	return "", false
}
