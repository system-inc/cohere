package adamic

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// hiddenKeyText, hiddenKeyOnFunctionText and unknownKeyText are the rule's messages, whose wording lives in
// `policy/messages/no-hidden-key-write.json`.
var (
	hiddenKeyText           = policy.MessageOf("adamic/no-hidden-key-write", "hiddenKey")
	hiddenKeyOnFunctionText = policy.MessageOf("adamic/no-hidden-key-write", "hiddenKeyOnFunction")
	unknownKeyText          = policy.MessageOf("adamic/no-hidden-key-write", "unknownKey")
)

// hiddenKeyWriteNames are the default library's functions that write keys the rule asks libraryFunction about, and
// freshTargetNames the one that makes a fresh target, by name.
var (
	hiddenKeyWriteNames = []string{"assign", "defineProperty", "defineProperties", "set"}
	freshTargetNames    = []string{"create"}
	symbolForNames      = []string{"for"}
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
 *     valid:   Object.assign(this, props);     the class declares every key props' type names
 *     valid:   Object.assign({}, defaults, overrides);     a fresh object has no type to hide a key from
 *     valid:   Object.assign((value: string) => rule(value), { check });     a fresh function too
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
 * # What it reports
 *
 * The default library's own `Object.assign`, `Object.defineProperty`, `Object.defineProperties`, `Reflect.set` and
 * `Reflect.defineProperty`, resolved through the checker (libraryFunction), so a program's own `assign` is none of
 * them. The target is the first argument, or `Reflect.set`'s receiver, its fourth, when one is given, since that
 * is where the write lands. A fresh target is never reported: past parentheses and type assertions, an object or
 * array literal, a function, arrow function or class expression, a `new` expression or a call of lib's
 * `Object.create`, which no other code holds yet, so only the call's result, typed with every key it writes, reaches
 * anything.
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
 * every key. The first key that isn't declared is reported at the call:
 *   - `hiddenKey`: a key the rule can name, named in the message.
 *   - `hiddenKeyOnFunction`: the same onto a function, whose type has a call or construct signature. A spread of a
 *     function loses its call, so the message advises a direct property assignment, `Root.Header = Header`, which
 *     tsc adds to the type of a function declared in the same file, or declaring the key in the function's type, as
 *     a `static` field for a class, whose type a direct assignment doesn't change.
 *   - `unknownKey`: a key it can't, with the expression it comes from. A target spread into the arguments,
 *     `Object.assign(...parts)` or `Reflect.set(First, 'b', ...rest)` with the receiver in rest, is one too, whatever
 *     the keys: the rule can't read which object the write lands on, so any key may be one its type hides.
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
	// with the library read answer whether a declaration is lib's.
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,
	// Everything the rule reads past its own file is a type, a property or an index signature, which a shape
	// covers.
	TypeReach: rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return rule.Listeners{}
		}
		writes := noHiddenKeyWrite{ruleContext: ruleContext}
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				call := node.AsCallExpression()
				arguments := call.Arguments.Nodes
				written := libraryFunction(ruleContext.TypeChecker, ruleContext.Program, call.Expression,
					hiddenKeyWriteNames)
				if written == "" {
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
				if writes.fresh(target) || writes.globalSymbolSlot(written, arguments) {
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
				targetType := ruleContext.TypeChecker.GetTypeAtLocation(target)
				for _, key := range keys {
					if writes.declares(targetType, key) {
						continue
					}
					if key.named && writes.callable(targetType) {
						ruleContext.ReportNode(node, rule.Message{
							Id: "hiddenKeyOnFunction",
							Description: hiddenKeyOnFunctionText.Render(map[string]string{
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
// object or array literal, a function, arrow function or class expression, a `new` expression, or a call of the
// default library's `Object.create`.
func (writes noHiddenKeyWrite) fresh(target *ast.Node) bool {
	value := ast.SkipOuterExpressions(target, ast.OEKParentheses|ast.OEKAssertions)
	switch value.Kind {
	case ast.KindObjectLiteralExpression,
		ast.KindArrayLiteralExpression,
		ast.KindFunctionExpression,
		ast.KindArrowFunction,
		ast.KindClassExpression,
		ast.KindNewExpression:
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
func (writes noHiddenKeyWrite) declares(targetType *checker.Type, key writtenKey) bool {
	typeChecker := writes.ruleContext.TypeChecker
	for part := range type_checking.UnionTypePartsSequence(targetType) {
		if part.Flags()&(checker.TypeFlagsNullable|checker.TypeFlagsAny) != 0 {
			continue
		}
		if key.keyType.Flags()&checker.TypeFlagsIndex != 0 && key.keyType.AsIndexType().Target() == part {
			continue
		}
		apparent := checker.CheckerGetApparentType(typeChecker, part)
		if key.named && typeChecker.GetPropertyOfType(apparent, key.name) != nil {
			continue
		}
		if checker.CheckerGetApplicableIndexInfo(typeChecker, apparent, key.keyType) == nil {
			return false
		}
	}
	return true
}

// callable reports whether the target is a function: a member of its type, `null` and `undefined` passed over, has a
// call or construct signature on its apparent type. A spread of a function copies its keys and loses its call, so
// such a target is told to declare the key instead of being rebuilt as an object.
func (writes noHiddenKeyWrite) callable(targetType *checker.Type) bool {
	typeChecker := writes.ruleContext.TypeChecker
	for part := range type_checking.UnionTypePartsSequence(targetType) {
		if part.Flags()&checker.TypeFlagsNullable != 0 {
			continue
		}
		apparent := checker.CheckerGetApparentType(typeChecker, part)
		if len(typeChecker.GetSignaturesOfType(apparent, checker.SignatureKindCall)) > 0 ||
			len(typeChecker.GetSignaturesOfType(apparent, checker.SignatureKindConstruct)) > 0 {
			return true
		}
	}
	return false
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
