package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/no-value-class-key.json`.
var (
	valueClassKeyText     = policy.MessageOf("adamic/no-value-class-key", "valueClassKey")
	valueClassWeakKeyText = policy.MessageOf("adamic/no-value-class-key", "valueClassWeakKey")
)

// keyedCollectionNames are the default library's global collections that find a key by reference, each with whether
// it holds its keys weakly, which only an object may be, so its way out is another collection.
var keyedCollectionNames = map[string]bool{
	"Map":         false,
	"ReadonlyMap": false,
	"Set":         false,
	"ReadonlySet": false,
	"WeakMap":     true,
	"WeakSet":     true,
}

/*
 * NoValueClassKey reports a Map, Set, WeakMap or WeakSet, or a Readonly view of one, whose key type holds a value
 * class: a class that declares or inherits a method `equals` taking one argument the class is assignable to (#vyyq335,
 * child 5 #dd4we7t).
 *
 *     invalid: const seen = new Map<Instant, number>();
 *     invalid: const moments = new Set([instant]);                    the key type is inferred from the array
 *     invalid: function count(seen: ReadonlyMap<Instant | undefined, number>) {}
 *     invalid: const held = new WeakMap<Instant, Session>();
 *     valid:   const seen = new Map<string, number>();                  keyed by instant.toRfc3339DateTime()
 *     valid:   const at = new Map<string, Instant>();                   the value, not the key, is the class
 *
 * # Why it exists
 *
 * A value class says with `equals` when two of its values are the same: the same moment for an Instant, the same
 * fields for a calendar date. A collection's `get`, `has` and `delete` ask by reference instead, so two equal moments
 * made apart are two keys, and a lookup with an equal value finds nothing, with no error. A key is the value's text,
 * for an Instant its `toRfc3339DateTime()`, which compares as the value does.
 *
 * # What it reports
 *
 * Each place a key type is written or made, once:
 *
 *   - a type reference, a heritage clause or an instantiation expression naming lib's collection,
 *     `Map<Instant, number>`, `class Seen extends Map<Instant, number>` or `const Seen = Map<Instant, number>`, whose
 *     first type argument holds a value class. Each is read as the checker reads it: a type reference as a type, a
 *     heritage clause as the type or the base it names, and an instantiation expression, which is a value, by the type
 *     its construct signature makes. A value is never asked for as a type, since that lookup fails and records an
 *     error in the file's diagnostics, which the type check reports whenever the walk reached the file first;
 *   - a reference to a generic type alias whose instantiation there is such a collection while the alias's own type is
 *     not, `KeyedBy<Instant>` for `type KeyedBy<Key> = Map<Key, number>`. A non-generic alias's key is written in its
 *     own body and reported there, so its uses are quiet;
 *   - a `new` of lib's collection constructor whose instantiated key type holds one, written in its type arguments or
 *     inferred from its arguments, unless its contextual type already is such a collection, itself, through a union
 *     member, or through an interface's or class's base type: the key came from that annotation, which is reported.
 *
 * The collections are lib's globals, resolved by their default-library declaration and matched by the generic type a
 * reference instantiates, so a class of the program's own named Map is no collection. A key type holds a value class
 * when it is one, or a union or intersection member is. A value class is the instance type of a class, never an
 * interface, since a structural value may be keyed by reference on purpose. Its `equals` is read from the type, so an
 * inherited one counts, and is a method (a property holding a function is not) with a call signature taking one
 * argument to which the key's class is assignable, `unknown` included.
 *
 * # What it can't judge
 *
 * A key type that is `any`, `unknown` or a type parameter, whatever its constraint, says nothing about the class, so it
 * is left alone. A constructor reached through a binding with no type arguments,
 * `const Keyed = Map; new Keyed<Instant, number>()`, is not lib's name at the `new`. A collection type an installed
 * package declares under a non-generic alias or as an interface's base is judged in the package, never at its uses.
 *
 * # No fix
 *
 * The key's text depends on the class, and every read and write of the collection changes with it.
 */
var NoValueClassKey = rule.Rule[rule.NoOptions]{
	Name: "adamic/no-value-class-key",
	// The checker resolves each collection to lib's own global, and the compiler options' `lib` with the library read
	// answer whether a declaration is lib's.
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,
	TypeReach:        rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return nil
		}
		return valueClassKeyListeners(ruleContext, ruleContext.Program)
	},
}

// keyedCollection is one of lib's collections as the file's checker declares it: its global symbol, its name, and
// whether it holds its keys weakly.
type keyedCollection struct {
	global *ast.Symbol
	name   string
	weak   bool
}

// valueClassKeyListeners is the listeners reporting every collection in ruleContext's file keyed by a value class.
func valueClassKeyListeners(ruleContext rule.Context, program rule.Program) rule.Listeners {
	typeChecker := ruleContext.TypeChecker
	// collections is each of lib's collections by the generic type its references instantiate.
	collections := map[*checker.Type]keyedCollection{}
	for name, weak := range keyedCollectionNames {
		global := checker.GlobalsOfChecker(typeChecker).Get(name)
		if global == nil || !rule.IsSymbolFromDefaultLibrary(program, global) {
			continue
		}
		collections[checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, global)] = keyedCollection{
			global: global,
			name:   name,
			weak:   weak,
		}
	}
	if len(collections) == 0 {
		return nil
	}

	// valueKeyed is the collection valueType instantiates and the value class its key type holds, and false when
	// valueType is no collection of lib's or its key holds none.
	valueKeyed := func(valueType *checker.Type) (keyedCollection, *checker.Type, bool) {
		if valueType == nil || valueType.Flags()&checker.TypeFlagsObject == 0 ||
			valueType.ObjectFlags()&checker.ObjectFlagsReference == 0 || valueType.Target() == nil {
			return keyedCollection{}, nil, false
		}
		collection, found := collections[valueType.Target()]
		if !found {
			return keyedCollection{}, nil, false
		}
		arguments := checker.CheckerGetTypeArguments(typeChecker, valueType)
		if len(arguments) == 0 {
			return keyedCollection{}, nil, false
		}
		valueClass := heldValueClass(typeChecker, arguments[0])
		return collection, valueClass, valueClass != nil
	}

	// keyedByContext is whether a contextual type already is a collection keyed by a value class: itself, a union
	// member, or a base type of a class or interface, followed through seen so a cycle of bases ends.
	var keyedByContext func(contextual *checker.Type, seen map[*checker.Type]bool) bool
	keyedByContext = func(contextual *checker.Type, seen map[*checker.Type]bool) bool {
		if seen[contextual] {
			return false
		}
		seen[contextual] = true
		if contextual.Flags()&checker.TypeFlagsUnion != 0 {
			for _, member := range contextual.Types() {
				if keyedByContext(member, seen) {
					return true
				}
			}
			return false
		}
		if _, _, keyed := valueKeyed(contextual); keyed {
			return true
		}
		if contextual.Flags()&checker.TypeFlagsObject == 0 ||
			contextual.ObjectFlags()&checker.ObjectFlagsClassOrInterface == 0 {
			return false
		}
		for _, base := range typeChecker.GetBaseTypes(contextual) {
			if keyedByContext(base, seen) {
				return true
			}
		}
		return false
	}

	report := func(node *ast.Node, collection keyedCollection, valueClass *checker.Type) {
		text := valueClassKeyText
		if collection.weak {
			text = valueClassWeakKeyText
		}
		ruleContext.ReportNode(node, rule.Message{Id: text.Id, Description: text.Render(map[string]string{
			"collection": collection.name,
			"type":       typeChecker.TypeToString(valueClass),
		})})
	}

	// judgeWritten reports node, written with name, when written, the type the checker reads it as, is a collection
	// keyed by a value class and the key is written here: name is lib's collection itself, or a type alias whose own
	// type is keyed by no value class, so its type arguments here make the key.
	judgeWritten := func(node *ast.Node, name *ast.Node, written *checker.Type) {
		collection, valueClass, keyed := valueKeyed(written)
		if !keyed {
			return
		}
		symbol := typeChecker.GetSymbolAtLocation(name)
		if symbol == nil {
			return
		}
		named := checker.SkipAlias(symbol, typeChecker)
		if named != collection.global {
			if named.Flags()&ast.SymbolFlagsTypeAlias == 0 {
				return
			}
			if _, _, declared := valueKeyed(checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, named)); declared {
				return
			}
		}
		report(node, collection, valueClass)
	}

	return rule.Listeners{
		ast.KindTypeReference: func(node *ast.Node) {
			judgeWritten(node, node.AsTypeReferenceNode().TypeName,
				checker.CheckerGetTypeFromTypeNode(typeChecker, node))
		},
		// The checker's own reading of the node: the type an `implements` or an interface's `extends` names, the base
		// instance type a class's `extends` makes, and anywhere else the value an instantiation expression is.
		ast.KindExpressionWithTypeArguments: func(node *ast.Node) {
			read := typeChecker.GetTypeAtLocation(node)
			if read == nil {
				return
			}
			if node.Parent != nil && ast.IsHeritageClause(node.Parent) {
				judgeWritten(node, node.Expression(), read)
				return
			}
			for _, signature := range checker.CheckerGetSignaturesOfType(typeChecker, read,
				checker.SignatureKindConstruct) {
				made := typeChecker.GetReturnTypeOfSignature(signature)
				if _, _, keyed := valueKeyed(made); keyed {
					judgeWritten(node, node.Expression(), made)
					return
				}
			}
		},
		ast.KindNewExpression: func(node *ast.Node) {
			collection, valueClass, keyed := valueKeyed(typeChecker.GetTypeAtLocation(node))
			if !keyed {
				return
			}
			callee := ast.SkipParentheses(node.Expression())
			if callee.Kind == ast.KindPropertyAccessExpression {
				callee = callee.Name()
			}
			symbol := typeChecker.GetSymbolAtLocation(callee)
			if symbol == nil || checker.SkipAlias(symbol, typeChecker) != collection.global {
				return
			}
			contextual := checker.CheckerGetContextualType(typeChecker, node, checker.ContextFlagsNone)
			if contextual != nil && keyedByContext(contextual, map[*checker.Type]bool{}) {
				return
			}
			report(node, collection, valueClass)
		},
	}
}

// heldValueClass is the value class keyType holds: keyType itself, or the first union or intersection member that is
// one, and nil when it holds none. A value class is a class's instance type with a method `equals`, its own or
// inherited, one of whose call signatures takes one argument the instance is assignable to.
func heldValueClass(typeChecker *checker.Checker, keyType *checker.Type) *checker.Type {
	if keyType.Flags()&(checker.TypeFlagsUnion|checker.TypeFlagsIntersection) != 0 {
		for _, member := range keyType.Types() {
			if valueClass := heldValueClass(typeChecker, member); valueClass != nil {
				return valueClass
			}
		}
		return nil
	}
	if !isClassInstance(keyType) {
		return nil
	}
	equals := checker.CheckerGetPropertyOfType(typeChecker, keyType, "equals")
	if equals == nil || equals.Flags()&ast.SymbolFlagsMethod == 0 {
		return nil
	}
	signatures := checker.CheckerGetSignaturesOfType(typeChecker, checker.CheckerGetTypeOfSymbol(typeChecker, equals),
		checker.SignatureKindCall)
	for _, signature := range signatures {
		if len(signature.Parameters()) != 0 && signature.MinArgumentCount() <= 1 &&
			checker.CheckerIsTypeAssignableTo(typeChecker, keyType, typeChecker.GetTypeAtPosition(signature, 0)) {
			return keyType
		}
	}
	return nil
}
