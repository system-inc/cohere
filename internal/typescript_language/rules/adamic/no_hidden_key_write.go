package adamic

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/no-hidden-key-write.json`.
var (
	hiddenKeyText                     = policy.MessageOf("adamic/no-hidden-key-write", "hiddenKey")
	hiddenKeyOnArrayText              = policy.MessageOf("adamic/no-hidden-key-write", "hiddenKeyOnArray")
	hiddenKeyOnFunctionText           = policy.MessageOf("adamic/no-hidden-key-write", "hiddenKeyOnFunction")
	hiddenKeyOnFunctionExpressionText = policy.MessageOf("adamic/no-hidden-key-write",
		"hiddenKeyOnFunctionExpression")
	unknownKeyText           = policy.MessageOf("adamic/no-hidden-key-write", "unknownKey")
	memberBeyondBaseText     = policy.MessageOf("adamic/no-hidden-key-write", "memberBeyondBase")
	exactKeyWriteText        = policy.MessageOf("adamic/no-hidden-key-write", "exactKeyWrite")
	unknownKeyOntoExactText  = policy.MessageOf("adamic/no-hidden-key-write", "unknownKeyOntoExact")
	exactResultWriteText     = policy.MessageOf("adamic/no-hidden-key-write", "exactResultWrite")
	unknownKeyOntoResultText = policy.MessageOf("adamic/no-hidden-key-write",
		"unknownKeyOntoExactResult")
)

// hiddenKeyWriteNames are the default library's functions that write keys the rule asks libraryFunction about, and
// freshTargetNames the one that makes a fresh target, by name.
var (
	hiddenKeyWriteNames = []string{"assign", "defineProperty", "defineProperties", "set"}
	freshTargetNames    = []string{"create"}
	symbolForNames      = []string{"for"}
)

// arrayCarriers are the default library's typed arrays, whose values are arrays the checker's own array test doesn't
// name, and functionCarrier the global whose values are functions, each a carrier no member beyond its own may be
// added to, by name. `Array` and `ReadonlyArray` are the checker's own (libraryCarrier).
var (
	arrayCarriers = []string{
		"Int8Array", "Uint8Array", "Uint8ClampedArray", "Int16Array", "Uint16Array", "Int32Array", "Uint32Array",
		"Float16Array", "Float32Array", "Float64Array", "BigInt64Array", "BigUint64Array",
	}
	functionCarrier = "Function"
)

// carrierKind is what a value the rule never lets carry a member beyond its own is: an array, a typed array among
// them, or a function, a class among them. carrierNone is any other value.
type carrierKind int

const (
	carrierNone carrierKind = iota
	carrierArray
	carrierFunction
)

/*
 * NoHiddenKeyWrite reports a call that writes a key onto an object that already exists when the object's type
 * doesn't name that key (#m9vy9pw).
 *
 *     invalid: const First = { a: 1 };  Object.assign(First, { b: 2 });
 *     invalid: Reflect.set(First, 'b', 2);     and `Object.defineProperties(First, { b: { value: 2 } })`
 *     invalid: Object.defineProperty(First, key, { value: 2 });     key a `string`, which can be any key
 *     invalid: Object.assign(target, source);     source typed `any`, `unknown` or with an index signature
 *     invalid: Object.assign(...parts);     the target is whatever the spread holds first
 *     invalid: Object.assign(['a'], { timeout: 1 });     an array is never fresh enough to carry a member
 *     invalid: Object.assign((value: string) => rule(value), { check });     nor is a function
 *     invalid: function Root() {}  Root.Header = Header;     an expando, though tsc adds it to Root's type
 *     invalid: class Rows extends Array<Row> { total = 0; }     an array carrying `total`
 *     valid:   return Object.assign(function(...) {...}, { declaration });     its declared type names it readonly
 *     valid:   class Rules { static check = check; }     a static is a class's own
 *     valid:   Object.assign(this, props);     the class declares every key props' type names
 *     valid:   Object.assign({}, defaults, overrides);     a fresh object has no type to hide a key from
 *     valid:   class Rows extends Array<Row> { static of(): Rows; }     a static lives on the class
 *     valid:   Object.defineProperty(record, 'a', { value: 1 });     record's type names `a`
 *     valid:   Object.assign(registry, { b: 2 });     registry typed `Record<string, number>`
 *     valid:   Object.defineProperty(globalThis, Symbol.for('app.registry'), { value: registry });     a slot
 *
 * # Why it exists
 *
 * adamic/single-spread trusts a spread of an exact const, `{ ...First, b: 2 }` after `const First = { a: 1 }`,
 * because that object carries exactly the keys its type names. A call that adds a key to it later breaks the
 * trust with no write tsc sees as one: `Object.assign(First, { b: 'x' })` leaves First typed `{ a: number }` and
 * holding a `b`, and a later `{ c: 1, ...First }` copies that `b` over whatever a declared `b` held. The same goes
 * for any value whose type a spread relies on, so the rule asks it of every target, not only exact consts.
 *
 * # A guard
 *
 * The rule is also the guard for Adamic.md#narrowing.object-shape: in the closed world an array or a function never
 * gains a member by a write or a subclass. adamic/no-type-predicate's object-shape proof (#dgzsng8) trusts that for
 * arrays only while this rule is on for every file the program lints (rule.Context.RuleOnEverywhere). A probe of the
 * value's type can't hold it, since an intersection, `string[] & { timeout: number }`, hides the array from one; a
 * guard on every write that could add the member can. So the rule reports a key written onto an array or a function
 * whatever the target's freshness, and a class that extends one and declares a member beyond its base (#83cdhyj).
 *
 * The guard leaves to the proof's own conditions what no write adds: lib's own members, an array's `length` and
 * methods or a function's `name` and `length`, which its probe of the claimed type sees exactly. Functions are left
 * to the proof's object test, not to this guard: a class's statics make `typeof Rules` carry a member with no write
 * at all, so the test admits functions, `typeof value === 'function'` beside `'object'`, and a function that has
 * every member is rightly one. The function half of the rule stands on Adamic.md#shapes.expandos alone.
 *
 * # What it reports
 *
 * The default library's own `Object.assign`, `Object.defineProperty`, `Object.defineProperties`, `Reflect.set` and
 * `Reflect.defineProperty`, resolved through the checker (libraryFunction), so a program's own `assign` is none of
 * them. The target is the first argument, or `Reflect.set`'s receiver, its fourth, when one is given, since that
 * is where the write lands. A fresh target is never reported: past parentheses and type assertions, an object
 * literal, a `new` expression or a call of lib's `Object.create`, which no other code holds yet, so only the call's
 * result, typed with every key it writes, reaches anything.
 *
 * A carrier is never fresh (judgedTarget): a target whose type is an array, a tuple, lib's `ReadonlyArray` or a typed
 * array, or a function, one with a call or construct signature or lib's `Function`, an instance of a class deriving
 * from any of them included, by the checker's own global declared in a default library (libraryCarrier). An array
 * literal and a function, arrow function or class expression are carriers, as is `new Array(3)`. A target that is a
 * carrier past parentheses and type assertions is judged by its own type, so `list as any` takes no key `list`'s type
 * doesn't name.
 *
 * A class declaration or expression that extends lib's `Array`, a typed array or `Function`, directly or through
 * another class, reports each instance member it declares that its base type doesn't name, a field, method,
 * accessor or parameter property, at the member's name (memberBeyondBase). An override adds nothing; a static member
 * lives on the class, whose type declares it; and a `#private` member is no property a read, an `in` test or a
 * spread outside the class sees.
 *
 * An assignment of a member to a function by a name as written, `Root.Header = Header` or `Root['Header'] = Header`,
 * is reported when the member is none of the function's own (expando), as Adamic.md#shapes.expandos refuses it,
 * though tsc adds it to the type of a function declared in the same file.
 *
 * A callable built with its members is construction, not an expando (Adamic.md#shapes.callable-construction,
 * #z8m7w3r), and is not reported (callableConstruction): lib's own `Object.assign` whose first argument is a
 * function or arrow expression written in place, with no name, and whose second and last is an object literal of
 * written keys, identifiers or string literals, with no spread, computed key or `__proto__`; the call directly a
 * `return` or a `const` initializer whose written type is no union and has a call signature, a function type
 * intersected with an object type or an interface with one; and each key no function's own member (`name`,
 * `length`, `prototype`, `arguments`, `caller`, `call`, `apply`, `bind`, `toString`), a data property in the literal
 * and readonly in the declared type, where it is no accessor. No reference to the function exists before its members
 * are on it, so nothing observes it without its whole shape, and a readonly member makes the construction its last
 * write. Any one condition short leaves the call judged as any other, and a statement-form expando,
 * `run.declaration = declaration`, stays reported. Stage 0 answers such a callable NotYet, which is the compiler's
 * to say, not this rule's.
 *
 * The keys a call writes:
 *   - `Object.assign`: every key of each source after the target. `Object.defineProperties`: every key of its map.
 *     An object literal is read member by member: a name as written, a computed name by its key's type, and a
 *     spread by its value's type. Any other object is read by its type: each of its properties, through a union's
 *     every member and a type parameter's constraint, and each index signature as a key it can't name. A class's
 *     methods and accessors live on its prototype, which neither call copies, so they write nothing. A source
 *     typed `any`, `unknown`, `object` or a type parameter with no constraint can write any key, and a spread
 *     argument writes the keys of its elements' type.
 *   - `Object.defineProperty`, `Reflect.defineProperty` and `Reflect.set`: the key argument, by its type. A string,
 *     number or `unique symbol` literal is the key it names, a union of them is each, and anything wider, `string`,
 *     `symbol`, a template literal type or `PropertyKey`, is a key the rule can't name. A generic `keyof T`, or a
 *     type parameter constrained to it, `Name extends keyof Target`, names a key of T, so it is declared on a
 *     target of type T.
 *
 * A process-wide slot on the global object is not reported (globalSymbolSlot), as Adamic rules (#fx409cc), when all
 * four hold: the call is lib's `Object.defineProperty` or `Reflect.defineProperty`; the target is `globalThis`
 * itself, the checker's own; the key is a `Symbol.for(...)` call or a module-level `const` the checker types as a
 * symbol; and the descriptor is an object literal whose `enumerable` is absent or the literal `false`. A spread never
 * copies a property left out of enumeration, and the global object is never exact. A `Reflect.set` slot is
 * enumerable and stays reported, as does a string key, an `enumerable: true`, a descriptor that isn't a literal and
 * any other target.
 *
 * A key is declared when the target's type, in every member of a union (`null` and `undefined` passed over), has a
 * property of that name, through its apparent type so a type parameter's constraint and `this`'s class count, or
 * an index signature the key fits. A key the rule can't name is declared only by an index signature that covers
 * it, and a key that can be any key needs both a string and a symbol index signature. A target typed `any` names
 * every key. On a function, a member of the target's type that is a function, a key is declared only when it is
 * one of the function's own (functionCarries): lib's or an installed package's, a class's static or `prototype`,
 * or a merged namespace's. Whatever else the function's type declares, an interface's member beside its call
 * signature or a key tsc took from an expando, is the published-shape member Adamic.md#shapes.expandos refuses.
 * The first key that isn't declared is reported at the call:
 *   - `hiddenKey`: a key the rule can name, named in the message.
 *   - `hiddenKeyOnArray`: the same onto an array, which the message advises keeping beside the key in an object of
 *     their own. On an array, an object type intersected with it declares nothing (declaringTypes), so
 *     `string[] & { timeout?: number }` takes no `timeout` either.
 *   - `hiddenKeyOnFunction`: the same onto a function, by a call or an expando. The message names the fixes
 *     Adamic.md#shapes.expandos gives: an object with a call method, `{ run: Root, Header }`, or a namespace beside
 *     the function, and for a class a `static` field.
 *   - `hiddenKeyOnFunctionExpression`: the same onto a function made in place (madeInPlace), whose message has no
 *     name to quote.
 *   - `unknownKey`: a key it can't, with the expression it comes from. A target spread into the arguments,
 *     `Object.assign(...parts)` or `Reflect.set(First, 'b', ...rest)` with the receiver in rest, is one too, whatever
 *     the keys: the rule can't read which object the write lands on, so any key may be one its type hides.
 *
 * # A key the type declares `ExactType`
 *
 * A property signature marked `ExactType<Shape>` is one whose value adamic/single-spread checks wherever a value
 * acquires its type, and reads as exact through it (exact_property.go, #thx4gr8). A declared key is no hidden one, so
 * the loop above passes it, yet each of the five calls writes it past `readonly` with a value nothing checked. So
 * before any key is judged as hidden, a call onto a target whose type carries a marked property (exactPropertyNames,
 * through a union's members, an intersection and a type parameter's constraint), or a readonly property declaring a
 * marked record (exactMarkedRecordNames, #3b0v08n), is reported (exactKeyWrite):
 *   - `exactKeyWrite`: a key the rule can name that the target's type marks.
 *   - `unknownKeyOntoExact`: a key it can't name, which can be the marked one.
 * A fresh target holds no checked value yet and stays unreported, as for any key.
 *
 * Only the marker declares a property exact. A doc tag, a bare `@exact` on the property, is read by no rule, so no
 * rule trusts a value it calls exact and there is no checked value for this one to guard: a project running this rule
 * without adamic/single-spread fails closed. The tag is adamic/single-spread's to report (#6bjfem3), and this rule
 * leaves it alone, so one tag is one finding.
 *
 * # A method or getter declaring its result exact
 *
 * adamic/single-spread trusts a call of an instance method or getter whose declared return type is the ExactType
 * marker, through a receiver trusted to be an instance of its class, to run the body the contract holds
 * (exact_result.go). A class's methods are writable, on an instance and on its prototype, so the trust holds only
 * while nothing replaces one (Adamic's ruling on form 2's receiver, #3b0v08n). Every write of such a member's name
 * through a type holding it (exactResultNames: the class, a subclass, `typeof Class.prototype`) is reported, by any of
 * the five calls and by an assignment, a compound one, `++`, `--` or a destructuring target (resultAssignment):
 *   - `exactResultWrite`: a key the rule can name that is such a member's.
 *   - `unknownKeyOntoExactResult`: a key it can't name, which can be one.
 *
 * # What it doesn't see
 *
 * A key carried by a source but hidden by its type: the rule reads a non-literal source by what its type
 * declares, and a value that already hides a key is the hole the adamic set closes where the key was added. A
 * library function called by a key held in a binding (`Object[how](...)`), or passed around and called later.
 *
 * # No fix
 *
 * Whether the value should be a new object or its type should declare the key is the author's to choose.
 */
var NoHiddenKeyWrite = rule.Rule[rule.NoOptions]{
	Name: "adamic/no-hidden-key-write",
	// The checker resolves each callee to the default library's own function, and the compiler options' `lib`
	// with the library read answer whether a declaration is lib's. Module resolution answers whether a function's
	// member is declared by an installed package (functionCarries).
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	// Contents, the default, said here because whether a method or getter declares its result exact depends on a
	// declaration of it having a body (exactResultHolder), which no shape of its file promises to the reader of
	// another: a body added or taken away there alone can turn a verdict here.
	TypeReach: rule.TypeReachContents,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return rule.Listeners{}
		}
		writes := noHiddenKeyWrite{ruleContext: ruleContext}
		return rule.Listeners{
			ast.KindPropertyAccessExpression: writes.resultAssignment,
			ast.KindElementAccessExpression:  writes.resultAssignment,
			ast.KindCallExpression: func(node *ast.Node) {
				call := node.AsCallExpression()
				arguments := call.Arguments.Nodes
				written := libraryFunction(ruleContext.TypeChecker, ruleContext.Program, call.Expression,
					hiddenKeyWriteNames)
				if written == "" || writes.callableConstruction(written, node) {
					return
				}
				if spread := spreadTarget(written, arguments); spread != nil {
					// The key is the one named before the spread, `Reflect.set`'s second argument, or else the
					// spread's own.
					key := spread
					if written == "Reflect.set" && len(arguments) > 1 && arguments[1] != spread {
						key = arguments[1]
					}
					ruleContext.ReportNode(node, rule.Message{
						Id: "unknownKey",
						Description: unknownKeyText.Render(map[string]string{
							"key":    ruleContext.NodeText(key),
							"target": ruleContext.NodeText(spread),
						}),
					})
					return
				}
				if len(arguments) < 2 {
					return
				}
				target := arguments[0]
				if written == "Reflect.set" && len(arguments) > 3 {
					target = arguments[3]
				}
				targetType, carrier := writes.judgedTarget(target)
				if (carrier == carrierNone && writes.fresh(target)) || writes.globalSymbolSlot(written, arguments) {
					return
				}
				var keys []writtenKey
				switch written {
				case "ObjectConstructor.assign":
					for _, source := range arguments[1:] {
						keys = append(keys, writes.objectKeys(source)...)
					}
				case "ObjectConstructor.defineProperties":
					keys = writes.objectKeys(arguments[1])
				case "ObjectConstructor.defineProperty", "Reflect.defineProperty", "Reflect.set":
					keys = writes.keyArgument(arguments[1])
				}
				if writes.exactKeyWrite(node, target, targetType, keys) {
					return
				}
				for _, key := range keys {
					if writes.declares(targetType, key, carrier) {
						continue
					}
					if key.named && carrier == carrierFunction && madeInPlace(target) {
						ruleContext.ReportNode(node, rule.Message{
							Id: "hiddenKeyOnFunctionExpression",
							Description: hiddenKeyOnFunctionExpressionText.Render(map[string]string{
								"key": type_checking.StablePropertyName(key.name),
							}),
						})
						return
					}
					if key.named && carrier == carrierFunction {
						ruleContext.ReportNode(node, rule.Message{
							Id: "hiddenKeyOnFunction",
							Description: hiddenKeyOnFunctionText.Render(map[string]string{
								"key":    type_checking.StablePropertyName(key.name),
								"target": ruleContext.NodeText(target),
							}),
						})
						return
					}
					if key.named && carrier == carrierArray {
						ruleContext.ReportNode(node, rule.Message{
							Id: "hiddenKeyOnArray",
							Description: hiddenKeyOnArrayText.Render(map[string]string{
								"key":    type_checking.StablePropertyName(key.name),
								"target": ruleContext.NodeText(target),
							}),
						})
						return
					}
					if key.named {
						ruleContext.ReportNode(node, rule.Message{
							Id: "hiddenKey",
							Description: hiddenKeyText.Render(map[string]string{
								"key":    type_checking.StablePropertyName(key.name),
								"target": ruleContext.NodeText(target),
							}),
						})
						return
					}
					ruleContext.ReportNode(node, rule.Message{
						Id: "unknownKey",
						Description: unknownKeyText.Render(map[string]string{
							"key":    ruleContext.NodeText(key.from),
							"target": ruleContext.NodeText(target),
						}),
					})
					return
				}
			},
			ast.KindBinaryExpression: writes.expando,
			ast.KindClassDeclaration: writes.membersBeyondBase,
			ast.KindClassExpression:  writes.membersBeyondBase,
		}
	},
}

// noHiddenKeyWrite answers the rule's questions of one file.
type noHiddenKeyWrite struct {
	ruleContext rule.Context
}

// writtenKey is one key a call can write.
type writtenKey struct {
	// named is whether the rule knows the key, name, the property name as the checker spells it (a `unique
	// symbol`'s late-bound name among them).
	named bool
	name  string

	// keyType is the key's type, a literal's own when named, and otherwise what the key can be, `string`,
	// `number`, `symbol`, a template literal type or a generic `keyof T`, which only an index signature, or T
	// itself, can declare.
	keyType *checker.Type

	// from is the expression the key is read from, which unknownKey quotes.
	from *ast.Node
}

// exactKeyWrite reports a call writing a key onto a target whose type marks it ExactType (exact_property.go), or a
// key it can't name onto a target whose type declares any property so, and says whether it did. A declared key is no
// hidden one, so the loop over keys would pass it, and the write replaces a value the contract checked.
func (writes noHiddenKeyWrite) exactKeyWrite(call *ast.Node, target *ast.Node, targetType *checker.Type,
	keys []writtenKey) bool {
	if targetType == nil {
		return false
	}
	// A marked readonly record's property is one too: the write replaces a record whose every value the contract
	// checked (exact_reading_marked_record_property.go).
	names := append(exactPropertyNames(writes.ruleContext.TypeChecker, targetType),
		exactMarkedRecordNames(writes.ruleContext.TypeChecker, targetType)...)
	if len(names) == 0 {
		return writes.exactResultKeyWrite(call, target, targetType, keys)
	}
	for _, key := range keys {
		if key.named && !slices.Contains(names, key.name) &&
			writes.exactResultKeyWrite(call, target, targetType, []writtenKey{key}) {
			return true
		}
		if key.named && slices.Contains(names, key.name) {
			writes.ruleContext.ReportNode(call, rule.Message{
				Id: "exactKeyWrite",
				Description: exactKeyWriteText.Render(map[string]string{
					"key":    type_checking.StablePropertyName(key.name),
					"target": writes.ruleContext.NodeText(target),
				}),
			})
			return true
		}
		if !key.named {
			writes.ruleContext.ReportNode(call, rule.Message{
				Id: "unknownKeyOntoExact",
				Description: unknownKeyOntoExactText.Render(map[string]string{
					"key":    writes.ruleContext.NodeText(key.from),
					"target": writes.ruleContext.NodeText(target),
				}),
			})
			return true
		}
	}
	return false
}

// exactResultKeyWrite reports a write, at node, of a key onto target whose type holds an instance method or getter
// declaring its result exact (exactResultNames): the key, named, is that member's, or the rule can't name it. It says
// whether it did. adamic/single-spread trusts a call of the member through a class-typed receiver to run the body
// the contract holds (exactReceiverTrusted), which a write replaces, on one instance or on the prototype.
func (writes noHiddenKeyWrite) exactResultKeyWrite(node *ast.Node, target *ast.Node, targetType *checker.Type,
	keys []writtenKey) bool {
	names := exactResultNames(writes.ruleContext.TypeChecker, targetType)
	if len(names) == 0 {
		return false
	}
	for _, key := range keys {
		if key.named && slices.Contains(names, key.name) {
			writes.ruleContext.ReportNode(node, rule.Message{
				Id: "exactResultWrite",
				Description: exactResultWriteText.Render(map[string]string{
					"key":    type_checking.StablePropertyName(key.name),
					"target": writes.ruleContext.NodeText(target),
				}),
			})
			return true
		}
		if !key.named {
			writes.ruleContext.ReportNode(node, rule.Message{
				Id: "unknownKeyOntoExactResult",
				Description: unknownKeyOntoResultText.Render(map[string]string{
					"key":    writes.ruleContext.NodeText(key.from),
					"target": writes.ruleContext.NodeText(target),
				}),
			})
			return true
		}
	}
	return false
}

// resultAssignment reports an access written as a plain or compound assignment's target, `++`, `--` or a
// destructuring target, through a cast or not, that names an instance method or getter declaring its result exact on
// a receiver whose type holds it, or a key the rule can't name onto one (exactResultKeyWrite). The library's writes
// are the call listener's.
func (writes noHiddenKeyWrite) resultAssignment(access *ast.Node) {
	if !type_checking.IsWriteTarget(access) {
		return
	}
	receiver := access.Expression()
	var keys []writtenKey
	switch access.Kind {
	case ast.KindPropertyAccessExpression:
		name := access.AsPropertyAccessExpression().Name()
		if name.Kind != ast.KindIdentifier {
			return
		}
		keys = []writtenKey{{named: true, name: name.Text(), from: name}}
	case ast.KindElementAccessExpression:
		keys = writes.keyArgument(access.AsElementAccessExpression().ArgumentExpression)
	default:
		return
	}
	writes.exactResultKeyWrite(access, receiver, writes.ruleContext.TypeChecker.GetTypeAtLocation(receiver), keys)
}

// spreadTarget is the spread argument a call's target can come from, and nil when none can: a spread first argument,
// or for `Reflect.set` a spread at or before its receiver, the fourth, where the write lands. The rule can't read
// which object such a target is, so the call is reported rather than passed over.
func spreadTarget(written string, arguments []*ast.Node) *ast.Node {
	last := 0
	if written == "Reflect.set" {
		last = 3
	}
	for index, argument := range arguments {
		if index > last {
			break
		}
		if argument.Kind == ast.KindSpreadElement {
			return argument
		}
	}
	return nil
}

// fresh reports whether a target, past parentheses and type assertions, is an object no other code holds yet: an
// object literal, a `new` expression, or a call of the default library's `Object.create`. An array literal and a
// function, arrow function or class expression are never fresh, and neither is a `new` of an array or a function
// carrier: the caller asks only of a target that is no carrier (judgedTarget).
func (writes noHiddenKeyWrite) fresh(target *ast.Node) bool {
	value := ast.SkipOuterExpressions(target, ast.OEKParentheses|ast.OEKAssertions)
	switch value.Kind {
	case ast.KindObjectLiteralExpression, ast.KindNewExpression:
		return true
	case ast.KindCallExpression:
		return libraryFunction(
			writes.ruleContext.TypeChecker,
			writes.ruleContext.Program,
			value.AsCallExpression().Expression,
			freshTargetNames,
		) == "ObjectConstructor.create"
	}
	return false
}

// globalSymbolSlot reports whether a call defines a process-wide slot on the global object, which Adamic rules no
// hidden key (#fx409cc): lib's `Object.defineProperty` or `Reflect.defineProperty` onto `globalThis` itself, by a
// symbol key, with a descriptor that leaves the property out of enumeration. A spread copies only own enumerable
// properties, so it never copies such a slot, and the global object is never an exact value a spread trusts. Each of
// the four is its own question (globalThisItself, symbolSlotKey, nonEnumerableDescriptor), and any one unanswered
// leaves the call judged as any other. A `Reflect.set` slot is enumerable, so it stays reported, and its fix is a
// defineProperty.
func (writes noHiddenKeyWrite) globalSymbolSlot(written string, arguments []*ast.Node) bool {
	if written != "ObjectConstructor.defineProperty" && written != "Reflect.defineProperty" {
		return false
	}
	if len(arguments) < 3 {
		return false
	}
	return writes.globalThisItself(arguments[0]) &&
		writes.symbolSlotKey(arguments[1]) &&
		nonEnumerableDescriptor(arguments[2])
}

// globalThisItself reports whether a target, past parentheses, is the checker's own `globalThis`, by the symbol its
// name resolves to, so a binding a program names `globalThis` is not it. A property read off it, a cast around it
// or a value that may hold it, `holder ?? globalThis`, is not the global object itself.
func (writes noHiddenKeyWrite) globalThisItself(target *ast.Node) bool {
	value := ast.SkipParentheses(target)
	if value.Kind != ast.KindIdentifier {
		return false
	}
	global := checker.GlobalsOfChecker(writes.ruleContext.TypeChecker).Get("globalThis")
	return global != nil && writes.ruleContext.TypeChecker.GetSymbolAtLocation(value) == global
}

// symbolSlotKey reports whether a key, past parentheses, is a symbol a slot is held under: a call of lib's
// `Symbol.for`, resolved through libraryFunction; a name bound to a `const` of any scope whose initializer is that
// call, since a const holds the registry symbol it was bound to and can't be rebound (#ekwx5e4); or a name bound to a
// module-level `const` whose type the checker gives as a symbol, every member of a union one. A name is followed
// through an import. The type or the call decides, never the name: a `const` bound to a string, a `let`, a const a
// function binds to any symbol but `Symbol.for`'s, or one bound to a call of a function that returns `Symbol.for`'s,
// is no such key.
func (writes noHiddenKeyWrite) symbolSlotKey(key *ast.Node) bool {
	typeChecker := writes.ruleContext.TypeChecker
	value := ast.SkipParentheses(key)
	switch value.Kind {
	case ast.KindCallExpression:
		return writes.symbolForCall(value)
	case ast.KindIdentifier:
		symbol := typeChecker.GetSymbolAtLocation(value)
		if symbol == nil {
			return false
		}
		symbol = checker.SkipAlias(symbol, typeChecker)
		declaration := symbol.ValueDeclaration()
		// IsVarConst refuses `let`, `var`, `using` and `await using`, whose flags share const's bit.
		if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) {
			return false
		}
		if initializer := declaration.Initializer(); initializer != nil &&
			ast.SkipParentheses(initializer).Kind == ast.KindCallExpression &&
			writes.symbolForCall(ast.SkipParentheses(initializer)) {
			return true
		}
		statement := declaration.Parent.Parent
		if statement == nil || statement.Kind != ast.KindVariableStatement || statement.Parent == nil ||
			statement.Parent.Kind != ast.KindSourceFile {
			return false
		}
		for part := range type_checking.UnionTypePartsSequence(typeChecker.GetTypeOfSymbol(symbol)) {
			if part.Flags()&checker.TypeFlagsESSymbolLike == 0 {
				return false
			}
		}
		return true
	}
	return false
}

// symbolForCall reports whether call, a call expression, calls the default library's `Symbol.for`, as
// libraryFunction resolves its callee: a program's own `Symbol` or a look-alike `for` is no such call.
func (writes noHiddenKeyWrite) symbolForCall(call *ast.Node) bool {
	return libraryFunction(writes.ruleContext.TypeChecker, writes.ruleContext.Program,
		call.AsCallExpression().Expression, symbolForNames) == "SymbolConstructor.for"
}

// nonEnumerableDescriptor reports whether a descriptor, past parentheses, is an object literal that leaves its
// property out of enumeration: no `enumerable` member, or one written as the literal `false`. A spread or a computed
// member name could carry an `enumerable` the rule can't read, so either leaves the descriptor unread, as does any
// value that isn't a literal, a descriptor held in a variable among them.
func nonEnumerableDescriptor(descriptor *ast.Node) bool {
	literal := ast.SkipParentheses(descriptor)
	if literal.Kind != ast.KindObjectLiteralExpression {
		return false
	}
	for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
		if member.Kind == ast.KindSpreadAssignment {
			return false
		}
		name := member.Name()
		if name == nil || name.Kind == ast.KindComputedPropertyName {
			return false
		}
		if ast.GetPropertyNameForPropertyNameNode(name) != "enumerable" {
			continue
		}
		if member.Kind != ast.KindPropertyAssignment ||
			ast.SkipParentheses(member.AsPropertyAssignment().Initializer).Kind != ast.KindFalseKeyword {
			return false
		}
	}
	return true
}

// objectKeys is the keys an object gives a call that copies or defines its properties, `Object.assign`'s source or
// `Object.defineProperties`' map: an object literal past parentheses and type assertions member by member, a
// spread argument by its elements' type, and anything else by its type (typeKeys).
func (writes noHiddenKeyWrite) objectKeys(object *ast.Node) []writtenKey {
	typeChecker := writes.ruleContext.TypeChecker
	if object.Kind == ast.KindSpreadElement {
		elements := typeChecker.GetTypeAtLocation(object.Expression())
		element := checker.CheckerGetIndexTypeOfType(typeChecker, elements, typeChecker.GetNumberType())
		if element == nil {
			return writes.anyKey(object)
		}
		return writes.typeKeys(element, object)
	}
	literal := ast.SkipOuterExpressions(object, ast.OEKParentheses|ast.OEKAssertions)
	if literal.Kind != ast.KindObjectLiteralExpression {
		return writes.typeKeys(typeChecker.GetTypeAtLocation(object), object)
	}
	var keys []writtenKey
	for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
		if member.Kind == ast.KindSpreadAssignment {
			keys = append(keys,
				writes.typeKeys(typeChecker.GetTypeAtLocation(member.Expression()), member.Expression())...)
			continue
		}
		name := member.Name()
		if name.Kind == ast.KindComputedPropertyName {
			keys = append(keys,
				writes.keyTypeKeys(typeChecker.GetTypeAtLocation(name.Expression()), name.Expression())...)
			continue
		}
		written := ast.GetPropertyNameForPropertyNameNode(name)
		keys = append(keys, writtenKey{
			named:   true,
			name:    written,
			keyType: typeChecker.GetStringLiteralType(written),
			from:    name,
		})
	}
	return keys
}

// keyArgument is the key a defineProperty or a `Reflect.set` names, by its type (keyTypeKeys). A spread argument
// in its place can be any key. A name declared as a generic `keyof T`, or as a type parameter constrained to it,
// `name: Name` with `Name extends keyof Target`, is that `keyof T`, which declares compares with the target's type.
// It is read off the name's declared type, since an argument's own type is its constraint's constraint wherever
// the parameter it is passed to isn't generic: `string | number | symbol`.
func (writes noHiddenKeyWrite) keyArgument(key *ast.Node) []writtenKey {
	if key.Kind == ast.KindSpreadElement {
		return writes.anyKey(key)
	}
	typeChecker := writes.ruleContext.TypeChecker
	if name := ast.SkipParentheses(key); name.Kind == ast.KindIdentifier {
		if symbol := typeChecker.GetSymbolAtLocation(name); symbol != nil {
			if keyOf := writes.keyOf(typeChecker.GetTypeOfSymbol(symbol)); keyOf != nil {
				return []writtenKey{{keyType: keyOf, from: key}}
			}
		}
	}
	return writes.keyTypeKeys(typeChecker.GetTypeAtLocation(key), key)
}

// keyTypeKeys is the keys a key of keyType, read from from, can be: each string, number or `unique symbol` literal
// in it by name, a type parameter as its constraint, `any` and `unknown` as any key, and anything else, `string`
// or `symbol` or a template literal type, as a key the rule can't name.
func (writes noHiddenKeyWrite) keyTypeKeys(keyType *checker.Type, from *ast.Node) []writtenKey {
	var keys []writtenKey
	for part := range type_checking.UnionTypePartsSequence(keyType) {
		switch {
		case part.Flags()&checker.TypeFlagsStringOrNumberLiteralOrUnique != 0:
			keys = append(keys, writtenKey{
				named:   true,
				name:    checker.GetPropertyNameFromType(part),
				keyType: part,
				from:    from,
			})
		case part.Flags()&checker.TypeFlagsAnyOrUnknown != 0:
			keys = append(keys, writes.anyKey(from)...)
		case part.Flags()&checker.TypeFlagsInstantiable != 0:
			constraint := checker.CheckerGetBaseConstraintOfType(writes.ruleContext.TypeChecker, part)
			if constraint == nil || constraint == part {
				keys = append(keys, writes.anyKey(from)...)
				continue
			}
			keys = append(keys, writes.keyTypeKeys(constraint, from)...)
		default:
			keys = append(keys, writtenKey{keyType: part, from: from})
		}
	}
	return keys
}

// keyOf is the generic `keyof T` a type is, or a type parameter is constrained to, through a chain of type
// parameters each constrained to the next, as `Name extends keyof Target`, and nil for any other type.
func (writes noHiddenKeyWrite) keyOf(subjectType *checker.Type) *checker.Type {
	seen := map[*checker.Type]bool{}
	for current := subjectType; current != nil && !seen[current]; {
		seen[current] = true
		if current.Flags()&checker.TypeFlagsIndex != 0 {
			return current
		}
		if current.Flags()&checker.TypeFlagsTypeParameter == 0 {
			return nil
		}
		current = writes.ruleContext.TypeChecker.GetConstraintOfTypeParameter(current)
	}
	return nil
}

// typeKeys is the keys a value of objectType, read from from, gives `Object.assign` or `Object.defineProperties`:
// through every member of a union, each property a copy can find on the value, and each index signature as a key
// the rule can't name. A type parameter is read as its constraint. `any`, `unknown`, `object` and a type parameter
// with no constraint can be any key. A string copies its indexes, a key typed `number`, and every other primitive,
// `null` and `undefined` among them, copies nothing.
func (writes noHiddenKeyWrite) typeKeys(objectType *checker.Type, from *ast.Node) []writtenKey {
	typeChecker := writes.ruleContext.TypeChecker
	var keys []writtenKey
	for part := range type_checking.UnionTypePartsSequence(objectType) {
		switch {
		case part.Flags()&(checker.TypeFlagsAnyOrUnknown|checker.TypeFlagsNonPrimitive) != 0:
			keys = append(keys, writes.anyKey(from)...)
		case part.Flags()&checker.TypeFlagsInstantiable != 0:
			constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, part)
			if constraint == nil || constraint == part {
				keys = append(keys, writes.anyKey(from)...)
				continue
			}
			keys = append(keys, writes.typeKeys(constraint, from)...)
		case part.Flags()&checker.TypeFlagsStringLike != 0:
			keys = append(keys, writtenKey{keyType: typeChecker.GetNumberType(), from: from})
		case part.Flags()&checker.TypeFlagsPrimitive != 0:
		default:
			for _, property := range typeChecker.GetPropertiesOfType(part) {
				if hiddenKeyOnPrototype(property) {
					continue
				}
				keyType := typeChecker.GetStringLiteralType(property.Name())
				if strings.HasPrefix(property.Name(), ast.InternalSymbolNamePrefix+"@") {
					keyType = typeChecker.GetESSymbolType()
				}
				keys = append(keys, writtenKey{named: true, name: property.Name(), keyType: keyType, from: from})
			}
			for _, index := range typeChecker.GetIndexInfosOfType(part) {
				keys = append(keys, writtenKey{keyType: index.KeyType(), from: from})
			}
		}
	}
	return keys
}

// anyKey is a key that can be any key, read from from: a string one and a symbol one, which only a target with an
// index signature for each declares. A number key is a string one to an index signature.
func (writes noHiddenKeyWrite) anyKey(from *ast.Node) []writtenKey {
	typeChecker := writes.ruleContext.TypeChecker
	return []writtenKey{
		{keyType: typeChecker.GetStringType(), from: from},
		{keyType: typeChecker.GetESSymbolType(), from: from},
	}
}

// declares reports whether every member of the target's type, `null` and `undefined` passed over, declares key: a
// property of its name on the member's apparent type, or an index signature the key's type fits. `any` declares
// every key, and a generic `keyof T` key declares itself on T.
func (writes noHiddenKeyWrite) declares(targetType *checker.Type, key writtenKey, carrier carrierKind) bool {
	typeChecker := writes.ruleContext.TypeChecker
	for part := range type_checking.UnionTypePartsSequence(targetType) {
		if part.Flags()&(checker.TypeFlagsNullable|checker.TypeFlagsAny) != 0 {
			continue
		}
		if key.keyType.Flags()&checker.TypeFlagsIndex != 0 && key.keyType.AsIndexType().Target() == part {
			continue
		}
		if carrier == carrierFunction && writes.carrierOf(part) == carrierFunction {
			if !key.named || !writes.functionCarries(part, key.name) {
				return false
			}
			continue
		}
		if !slices.ContainsFunc(writes.declaringTypes(part, carrier), func(declaring *checker.Type) bool {
			return key.named && typeChecker.GetPropertyOfType(declaring, key.name) != nil ||
				checker.CheckerGetApplicableIndexInfo(typeChecker, declaring, key.keyType) != nil
		}) {
			return false
		}
	}
	return true
}

// functionCarries reports whether a function of type part may carry name, a member a function has of its own rather
// than one added to its published shape, which Adamic.md#shapes.expandos refuses: one a library declares
// (rule.IsDeclaredByLibrary), lib's Function's `name` and `length`, or an installed package's, `Error.stackTraceLimit`
// from a host's types or a component's `displayName`, a shape the program writes and never publishes; a class's
// `prototype` or static member; or a member a namespace merged with the function declares. A key the program's own
// declarations put on the function's type any other way, an interface beside its call signature, an intersection or
// the expando tsc adds for `F.check = ...`, is one more member, never its own.
func (writes noHiddenKeyWrite) functionCarries(part *checker.Type, name string) bool {
	typeChecker := writes.ruleContext.TypeChecker
	property := typeChecker.GetPropertyOfType(checker.CheckerGetApparentType(typeChecker, part), name)
	if property == nil {
		return false
	}
	if property.Flags()&ast.SymbolFlagsPrototype != 0 ||
		rule.IsDeclaredByLibrary(writes.ruleContext.Program, property) {
		return true
	}
	for _, declaration := range property.Declarations() {
		if declaration.Parent != nil && ast.IsClassLike(declaration.Parent) && ast.IsStatic(declaration) {
			return true
		}
		if namespaceMember(declaration) {
			return true
		}
	}
	return false
}

// namespaceMember reports whether a declaration is a statement of a namespace's body, `export const check = ...`
// inside `namespace F { }`, as against an assignment that tsc reads as declaring a member.
func namespaceMember(declaration *ast.Node) bool {
	statement := declaration
	switch declaration.Kind {
	case ast.KindVariableDeclaration:
		if declaration.Parent == nil {
			return false
		}
		statement = declaration.Parent.Parent
	case ast.KindFunctionDeclaration, ast.KindClassDeclaration, ast.KindModuleDeclaration, ast.KindEnumDeclaration:
	default:
		return false
	}
	return statement != nil && statement.Parent != nil && statement.Parent.Kind == ast.KindModuleBlock
}

// expando reports an assignment that writes a member onto a function by a name as written, `F.check = ...` or
// `F['check'] = ...`, the expando tsc adds to the type of a function declared in the same file, when the member is
// none of the function's own (functionCarries): Adamic.md#shapes.expandos refuses it as it does a call that writes
// one. The target is a function by a call or construct signature on its apparent type, in any member of a union.
// A `#private` name, `Cell.#made = ...`, is never an expando: only the class that declares it can name it, and tsc
// refuses one it doesn't declare, so the write lands on a member the class already has.
func (writes noHiddenKeyWrite) expando(node *ast.Node) {
	binary := node.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindEqualsToken {
		return
	}
	written := ast.SkipParentheses(binary.Left)
	var name string
	var object *ast.Node
	switch written.Kind {
	case ast.KindPropertyAccessExpression:
		if ast.IsPrivateIdentifier(written.Name()) {
			return
		}
		name, object = written.Name().Text(), written.Expression()
	case ast.KindElementAccessExpression:
		argument := ast.SkipParentheses(written.AsElementAccessExpression().ArgumentExpression)
		switch argument.Kind {
		case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindNumericLiteral:
			name, object = argument.Text(), written.Expression()
		default:
			return
		}
	default:
		return
	}
	typeChecker := writes.ruleContext.TypeChecker
	for part := range type_checking.UnionTypePartsSequence(typeChecker.GetTypeAtLocation(object)) {
		apparent := checker.CheckerGetApparentType(typeChecker, part)
		if len(typeChecker.GetSignaturesOfType(apparent, checker.SignatureKindCall)) == 0 &&
			len(typeChecker.GetSignaturesOfType(apparent, checker.SignatureKindConstruct)) == 0 ||
			writes.functionCarries(part, name) {
			continue
		}
		writes.ruleContext.ReportNode(node, rule.Message{
			Id: "hiddenKeyOnFunction",
			Description: hiddenKeyOnFunctionText.Render(map[string]string{
				"key":    type_checking.StablePropertyName(name),
				"target": writes.ruleContext.NodeText(object),
			}),
		})
		return
	}
}

// declaringTypes is the types whose members declare a key on a member of a target's type: its apparent type, or, on
// an array target, only the array members of an intersection, `string[]` of `string[] & { timeout?: number }`. An
// object type intersected with an array names a member the array carries, the very one the rule keeps an array
// from carrying, so it declares nothing; the intersection is how a type hides the array from a probe.
func (writes noHiddenKeyWrite) declaringTypes(part *checker.Type, carrier carrierKind) []*checker.Type {
	typeChecker := writes.ruleContext.TypeChecker
	apparent := checker.CheckerGetApparentType(typeChecker, part)
	if carrier != carrierArray || !type_checking.IsIntersectionType(apparent) {
		return []*checker.Type{apparent}
	}
	var arrays []*checker.Type
	for _, member := range type_checking.IntersectionTypeParts(apparent) {
		if writes.libraryCarrier(member, map[*ast.Symbol]bool{}) == carrierArray {
			arrays = append(arrays, member)
		}
	}
	if len(arrays) == 0 {
		return []*checker.Type{apparent}
	}
	return arrays
}

// judgedTarget is the type a call's target is judged by and the carrier it is (carrierOf). A target that is an array
// or a function past parentheses and type assertions is judged by that value's own type, so a cast, `list as any` or
// `[] as unknown as Record<string, number>`, never lets an array or a function take a key its own type doesn't name.
// Any other target is judged by its type as written, cast and all.
func (writes noHiddenKeyWrite) judgedTarget(target *ast.Node) (*checker.Type, carrierKind) {
	typeChecker := writes.ruleContext.TypeChecker
	targetType := typeChecker.GetTypeAtLocation(target)
	if carrier := writes.carrierOf(targetType); carrier != carrierNone {
		return targetType, carrier
	}
	value := ast.SkipOuterExpressions(target, ast.OEKParentheses|ast.OEKAssertions)
	if value == target {
		return targetType, carrierNone
	}
	valueType := typeChecker.GetTypeAtLocation(value)
	if carrier := writes.carrierOf(valueType); carrier != carrierNone {
		return valueType, carrier
	}
	return targetType, carrierNone
}

// carrierOf is the carrier a value of a type is. A function when a member of the type, `null` and `undefined` passed
// over, has a call or construct signature on its apparent type; otherwise what libraryCarrier makes of the member,
// a type parameter read through its constraint, its apparent type. The first function found decides, and an array
// decides only when no member is a function.
func (writes noHiddenKeyWrite) carrierOf(subjectType *checker.Type) carrierKind {
	typeChecker := writes.ruleContext.TypeChecker
	found := carrierNone
	for part := range type_checking.UnionTypePartsSequence(subjectType) {
		if part.Flags()&checker.TypeFlagsNullable != 0 {
			continue
		}
		apparent := checker.CheckerGetApparentType(typeChecker, part)
		if len(typeChecker.GetSignaturesOfType(apparent, checker.SignatureKindCall)) > 0 ||
			len(typeChecker.GetSignaturesOfType(apparent, checker.SignatureKindConstruct)) > 0 {
			return carrierFunction
		}
		switch writes.libraryCarrier(apparent, map[*ast.Symbol]bool{}) {
		case carrierFunction:
			return carrierFunction
		case carrierArray:
			found = carrierArray
		}
	}
	return found
}

// libraryCarrier is the carrier an object type is: an array for an array, a read-only one or a tuple, by the
// checker's own `Array` and `ReadonlyArray`, and otherwise by the default library's global it is an instance of, or
// that a class or interface it derives from is, through every base: lib's `Function`, or one of arrayCarriers, so a
// class extending `Array<Row>` is an array by its base. A member of an intersection carries for the whole, so
// `string[] & { tag: string }` is an array, as is a class whose base is a mixin's intersection over `Array`. A
// global is matched by its declared type, the checker's own global declared in a default library, so a program's own
// `Array` is none.
// Mutates: seen the walk marks each class or interface it passes, so one reached twice is walked once
func (writes noHiddenKeyWrite) libraryCarrier(objectType *checker.Type, seen map[*ast.Symbol]bool) carrierKind {
	typeChecker := writes.ruleContext.TypeChecker
	if checker.CheckerIsArrayOrTupleType(typeChecker, objectType) {
		return carrierArray
	}
	if type_checking.IsIntersectionType(objectType) {
		found := carrierNone
		for _, member := range type_checking.IntersectionTypeParts(objectType) {
			switch writes.libraryCarrier(member, seen) {
			case carrierFunction:
				return carrierFunction
			case carrierArray:
				found = carrierArray
			}
		}
		return found
	}
	if objectType.Flags()&checker.TypeFlagsObject == 0 {
		return carrierNone
	}
	symbol := classSymbol(objectType)
	if symbol == nil || seen[symbol] {
		return carrierNone
	}
	seen[symbol] = true
	declared := declaredClassType(typeChecker, objectType)
	if writes.libraryGlobalType(functionCarrier, declared) {
		return carrierFunction
	}
	for _, name := range arrayCarriers {
		if writes.libraryGlobalType(name, declared) {
			return carrierArray
		}
	}
	if declared.ObjectFlags()&(checker.ObjectFlagsClass|checker.ObjectFlagsInterface) == 0 {
		return carrierNone
	}
	for _, base := range checker.CheckerGetBaseTypes(typeChecker, declared) {
		if carrier := writes.libraryCarrier(base, seen); carrier != carrierNone {
			return carrier
		}
	}
	return carrierNone
}

// libraryGlobalType reports whether declared is the declared type of the checker's global named name, when that
// global is the default library's.
func (writes noHiddenKeyWrite) libraryGlobalType(name string, declared *checker.Type) bool {
	typeChecker := writes.ruleContext.TypeChecker
	global := checker.GlobalsOfChecker(typeChecker).Get(name)
	return global != nil &&
		rule.IsSymbolFromDefaultLibrary(writes.ruleContext.Program, global) &&
		checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, global) == declared
}

// madeInPlace reports whether a target, past parentheses and type assertions, is a function, arrow function or class
// expression, a function with no name a later direct assignment can reach.
func madeInPlace(target *ast.Node) bool {
	switch ast.SkipOuterExpressions(target, ast.OEKParentheses|ast.OEKAssertions).Kind {
	case ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindClassExpression:
		return true
	}
	return false
}

// membersBeyondBase reports each instance member a class declares beyond its base when the base is an array or a
// function carrier (libraryCarrier), lib's `Array`, a typed array or `Function` or a class deriving from one: a field,
// a method, an accessor or a constructor's parameter property whose name the base type has no property of, at the
// member's name. A member the base names overrides it and adds nothing. A static member lives on the class, a function
// whose type declares it, and a `#private` member is no property a read, an `in` test or a spread outside the class
// sees, so neither is reported.
func (writes noHiddenKeyWrite) membersBeyondBase(class *ast.Node) {
	typeChecker := writes.ruleContext.TypeChecker
	heritage := ast.GetClassExtendsHeritageElement(class)
	if heritage == nil || class.Symbol() == nil {
		return
	}
	declared := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, class.Symbol())
	if declared == nil || declared.ObjectFlags()&checker.ObjectFlagsClass == 0 {
		return
	}
	bases := checker.CheckerGetBaseTypes(typeChecker, declared)
	if len(bases) == 0 {
		return
	}
	base := bases[0]
	carrier := writes.libraryCarrier(base, map[*ast.Symbol]bool{})
	if carrier == carrierNone {
		return
	}
	carried := "an array"
	if carrier == carrierFunction {
		carried = "a function"
	}
	className := "this class"
	if name := class.Name(); name != nil {
		className = name.Text()
	}
	for _, property := range typeChecker.GetPropertiesOfType(declared) {
		declaration := declaredIn(property, class)
		if declaration == nil || declaration.Name() == nil || ast.IsPrivateIdentifier(declaration.Name()) ||
			typeChecker.GetPropertyOfType(base, property.Name()) != nil {
			continue
		}
		writes.ruleContext.ReportNode(declaration.Name(), rule.Message{
			Id: "memberBeyondBase",
			Description: memberBeyondBaseText.Render(map[string]string{
				"class":   className,
				"base":    writes.ruleContext.NodeText(heritage.Expression()),
				"member":  writes.ruleContext.NodeText(declaration.Name()),
				"carrier": carried,
			}),
		})
	}
}

// declaredIn is a property's first declaration in class's own body, a member of it or a parameter property of its
// constructor, and nil when the class declares none of it and inherits it instead.
func declaredIn(property *ast.Symbol, class *ast.Node) *ast.Node {
	for _, declaration := range property.Declarations() {
		if declaration.Parent == class {
			return declaration
		}
		if declaration.Kind == ast.KindParameter &&
			ast.IsParameterPropertyDeclaration(declaration, declaration.Parent) &&
			declaration.Parent.Parent == class {
			return declaration
		}
	}
	return nil
}

// hiddenKeyOnPrototype reports whether a property lives on a class's prototype or is the class's own `prototype`,
// which `Object.assign` and `Object.defineProperties` never copy, since neither is an own enumerable property: every
// declaration is a method or an accessor of a class.
func hiddenKeyOnPrototype(property *ast.Symbol) bool {
	if property.Flags()&ast.SymbolFlagsPrototype != 0 {
		return true
	}
	if len(property.Declarations()) == 0 {
		return false
	}
	for _, declaration := range property.Declarations() {
		switch declaration.Kind {
		case ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
			if declaration.Parent == nil || !ast.IsClassLike(declaration.Parent) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
