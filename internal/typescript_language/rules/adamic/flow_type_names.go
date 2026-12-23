package adamic

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// flowTypeDepth is how deep a type's union members, intersection members, constraints and type arguments are read.
const flowTypeDepth = 4

// flowNameDepth is how deep a generic type's arguments are written in its key. It is deeper than what is read into,
// since an argument past it leaves the type open, which joins every instantiation, and an entity's type is a schema's
// output over its fields' own schemas; the bound is for a type that holds an instantiation of itself without end.
const flowNameDepth = 16

// flowNameLength is the longest a generic type's arguments are written out in its key; a longer name is hashed.
const flowNameLength = 128

/*
 * flowTypeNames names types for one checker, in names every checker of the program shares and every run over the same
 * text gives again: a declaration has one name (declarationNames), and a type argument is written with the same rules,
 * so a road one worker reads joins a road another reads. A name is a function of the type alone, never of what was
 * named before it, so the index doesn't depend on which worker read which file first.
 */
type flowTypeNames struct {
	typeChecker  *checker.Checker
	program      rule.Program
	declarations *declarationNames
	keys         map[flowTypeAt]flowKey
	structures   map[flowTypeAt]flowStructure
	outer        map[*ast.Node][]*checker.Type
}

// flowTypeAt is a type read at a depth, since a name stops at flowNameDepth and so differs by where it is read from.
type flowTypeAt struct {
	valueType *checker.Type
	depth     int
}

// newFlowTypeNames is the names of one checker's types, none made yet.
func newFlowTypeNames(typeChecker *checker.Checker, program rule.Program) *flowTypeNames {
	return &flowTypeNames{
		typeChecker:  typeChecker,
		program:      program,
		declarations: declarationNamesOf(program),
		keys:         map[flowTypeAt]flowKey{},
		structures:   map[flowTypeAt]flowStructure{},
		outer:        map[*ast.Node][]*checker.Type{},
	}
}

/*
 * eachObject calls visit with every object type valueType is or holds: each union and intersection member, each
 * constraint, and, through the default library's generic types, each type argument, to flowTypeDepth. container is
 * whether the object is itself one of those (containerArguments), so what it is is read through to them. Any other
 * generic type is visited alone, since a value of `Schema<Instant>` holds no Instant.
 */
func (names *flowTypeNames) eachObject(valueType *checker.Type, visit func(object *checker.Type, container bool)) {
	var walk func(current *checker.Type, depth int)
	walk = func(current *checker.Type, depth int) {
		if current == nil || depth > flowTypeDepth {
			return
		}
		switch {
		case current.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
			for _, member := range current.Types() {
				walk(member, depth+1)
			}
		case current.Flags()&checker.TypeFlagsInstantiable != 0:
			walk(checker.CheckerGetBaseConstraintOfType(names.typeChecker, current), depth+1)
		case current.Flags()&checker.TypeFlagsObject != 0:
			arguments := names.containerArguments(current)
			visit(current, len(arguments) != 0)
			for _, argument := range arguments {
				walk(argument, depth+1)
			}
		}
	}
	walk(valueType, 0)
}

// containerArguments is the type arguments of one of the default library's generic types, an Array, a Promise, a
// Record or an `Omit<Failure, 'type'>`, whose values hold or are made of its type arguments' values, and none for any
// other type. An alias is looked past, so `type Styles = Style[]` is one by what it stands for, and an Omit by the
// mapped type the library makes it with.
func (names *flowTypeNames) containerArguments(object *checker.Type) []*checker.Type {
	symbol := object.Symbol()
	if !names.declaredByLibrary(symbol) {
		return nil
	}
	return names.ownArguments(object)
}

// madeGenericByPackage is whether symbol is one of the default library's interfaces or classes that only a package's
// own declaration makes generic, as `@cloudflare/workers-types` does Request and RequestInit. Its values hold nothing
// of those arguments: named by them alone, a Request would be a RequestInit, and named with them, the RequestInit its
// `fetch` takes would be another type than the RequestInit a program writes.
func (names *flowTypeNames) madeGenericByPackage(symbol *ast.Symbol) bool {
	return names.declaredByLibrary(symbol) &&
		symbol.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) != 0 &&
		!slices.ContainsFunc(symbol.Declarations(), func(declaration *ast.Node) bool {
			return (ast.IsClassLike(declaration) || declaration.Kind == ast.KindInterfaceDeclaration) &&
				len(declaration.TypeParameters()) != 0 &&
				rule.IsSourceFileDefaultLibrary(names.program, ast.GetSourceFileOfNode(declaration))
		})
}

// keysOf names every type valueType is or holds, a default library's container by its type arguments alone, since
// naming the container would join every road through any of them.
func (names *flowTypeNames) keysOf(valueType *checker.Type) []flowKey {
	var keys []flowKey
	names.eachObject(valueType, func(object *checker.Type, container bool) {
		if container {
			return
		}
		if key := names.keyOf(object, 0); !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	})
	return keys
}

/*
 * carriedKeysOf is keysOf with a key for each part of valueType that says nothing of the class it holds, for a road to
 * start or end at: `unknown` and `object` by themselves (flowKey.holdsAnyClass), and a type parameter constrained to no
 * more than those by its own declaration, since the function declaring it reads the value as that parameter. An `any`
 * is left out, since a value goes out of it with no check (holdsAnyType).
 */
func (names *flowTypeNames) carriedKeysOf(valueType *checker.Type) []flowKey {
	keys := names.keysOf(valueType)
	add := func(key flowKey) {
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	names.eachOpaque(valueType, func(opaque *checker.Type) {
		switch {
		case opaque.Flags()&checker.TypeFlagsUnknown != 0:
			add(unknownKey)
		case opaque.Flags()&checker.TypeFlagsNonPrimitive != 0:
			add(objectKey)
		}
	})
	for _, key := range names.parameterKeysOf(valueType) {
		add(key)
	}
	return keys
}

// parameterKeysOf names, by its own declaration, each type parameter valueType is or holds that says nothing of the
// class it stands for (eachOpaque).
func (names *flowTypeNames) parameterKeysOf(valueType *checker.Type) []flowKey {
	var keys []flowKey
	names.eachOpaque(valueType, func(opaque *checker.Type) {
		if opaque.Flags()&checker.TypeFlagsTypeParameter != 0 && !isUndeclared(opaque.Symbol()) {
			keys = append(keys, flowKey{declaration: names.declarations.ofSymbol(names.program, opaque.Symbol())})
		}
	})
	return keys
}

// holdsAnyType is whether valueType is or holds `any`.
func (names *flowTypeNames) holdsAnyType(valueType *checker.Type) bool {
	holds := false
	names.eachOpaque(valueType, func(opaque *checker.Type) {
		holds = holds || opaque.Flags()&checker.TypeFlagsAny != 0
	})
	return holds
}

// eachOpaque calls visit with each part of valueType, read as eachObject reads it, that says nothing of the class it
// holds: `unknown`, `any`, `object`, and a type parameter constrained to none, to `unknown`, `object` or `{}`.
func (names *flowTypeNames) eachOpaque(valueType *checker.Type, visit func(opaque *checker.Type)) {
	const opaque = checker.TypeFlagsAny | checker.TypeFlagsUnknown | checker.TypeFlagsNonPrimitive
	var walk func(current *checker.Type, depth int)
	walk = func(current *checker.Type, depth int) {
		if current == nil || depth > flowTypeDepth {
			return
		}
		switch {
		case current.Flags()&opaque != 0:
			visit(current)
		case current.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
			for _, member := range current.Types() {
				walk(member, depth+1)
			}
		case current.Flags()&checker.TypeFlagsInstantiable != 0:
			constraint := checker.CheckerGetBaseConstraintOfType(names.typeChecker, current)
			if current.Flags()&checker.TypeFlagsTypeParameter != 0 && (constraint == nil ||
				constraint.Flags()&opaque != 0 || slices.Equal(names.keysOf(constraint), []flowKey{emptyKey})) {
				visit(current)
				return
			}
			walk(constraint, depth+1)
		case current.Flags()&checker.TypeFlagsObject != 0:
			for _, argument := range names.containerArguments(current) {
				walk(argument, depth+1)
			}
		}
	}
	walk(valueType, 0)
}

/*
 * constraintKeysOf names each type a value filling one of declared's type parameters is read as in the function that
 * declares it: the constraint of each type parameter, or of a type computed from one, that declared is or holds, a
 * union's and an intersection's members and a default library container's type arguments read through. The rest of
 * declared is what the call's own instantiation names. A parameter constrained to nothing has no key here
 * (parameterKeysOf).
 */
func (names *flowTypeNames) constraintKeysOf(declared *checker.Type) []flowKey {
	var keys []flowKey
	var walk func(current *checker.Type, depth int)
	walk = func(current *checker.Type, depth int) {
		if current == nil || depth > flowTypeDepth {
			return
		}
		switch {
		case current.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
			for _, member := range current.Types() {
				walk(member, depth+1)
			}
		case current.Flags()&checker.TypeFlagsInstantiable != 0:
			keys = append(keys, names.keysOf(current)...)
		case current.Flags()&checker.TypeFlagsObject != 0:
			for _, argument := range names.containerArguments(current) {
				walk(argument, depth+1)
			}
		}
	}
	walk(declared, 0)
	return keys
}

// declarationsOf is every declaration of every type valueType is or holds, a default library's container left out.
func (names *flowTypeNames) declarationsOf(valueType *checker.Type) []*ast.Node {
	var declarations []*ast.Node
	names.eachObject(valueType, func(object *checker.Type, container bool) {
		if symbol := flowTypeSymbol(object); symbol != nil && !container {
			declarations = append(declarations, symbol.Declarations()...)
		}
	})
	return declarations
}

// keyOf names an object type read at depth: by its alias's declaration or its own symbol's with its type arguments,
// and by what it holds when it has neither (structureName).
func (names *flowTypeNames) keyOf(object *checker.Type, depth int) flowKey {
	at := flowTypeAt{valueType: object, depth: depth}
	if key, known := names.keys[at]; known {
		return key
	}
	symbol := flowTypeSymbol(object)
	var key flowKey
	if isUndeclared(symbol) {
		key.text = names.structureName(object, depth).text
	} else {
		key.declaration = names.declarations.ofSymbol(names.program, symbol)
		text, settled := names.argumentNames(names.heldArguments(object), depth)
		key.text, key.open = text, !settled
	}
	names.keys[at] = key
	return key
}

// argumentNames writes type arguments of a type read at depth, and whether each is settled.
func (names *flowTypeNames) argumentNames(arguments []*checker.Type, depth int) (string, bool) {
	written := make([]string, 0, len(arguments))
	for _, argument := range arguments {
		name, settled := names.argumentName(argument, depth+1)
		if !settled {
			return "", false
		}
		written = append(written, name)
	}
	return boundedFlowName(strings.Join(written, ",")), true
}

// argumentName writes a type argument read at depth, and whether it is settled: false for a type parameter, a type
// still computed from one, and anything past flowNameDepth. A union or an intersection an alias names is written by the
// alias, which is all a recursive one, as `JsonType` is, can be written by, and any other by its members in the order
// of their names, since an intersection keeps the order it was written in.
func (names *flowTypeNames) argumentName(argument *checker.Type, depth int) (string, bool) {
	if argument == nil || depth > flowNameDepth {
		return "", false
	}
	switch {
	case argument.Flags()&checker.TypeFlagsSubstitution != 0:
		// A `NoInfer<Item>` is Item, marked for inference alone.
		return names.argumentName(argument.AsSubstitutionType().BaseType(), depth+1)
	case argument.Flags()&checker.TypeFlagsInstantiable != 0:
		return "", false
	case argument.Flags()&checker.TypeFlagsBoolean != 0:
		return "boolean", true
	case argument.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
		if arguments, aliased := names.aliasArguments(argument); aliased {
			text, settled := names.argumentNames(arguments, depth)
			return writtenFlowName(names.declarations.ofSymbol(names.program, argument.Alias().Symbol()), text), settled
		}
		written := make([]string, 0, len(argument.Types()))
		for _, member := range argument.Types() {
			name, settled := names.argumentName(member, depth+1)
			if !settled {
				return "", false
			}
			written = append(written, name)
		}
		slices.Sort(written)
		separator := "|"
		if argument.Flags()&checker.TypeFlagsIntersection != 0 {
			separator = "&"
		}
		return "(" + boundedFlowName(strings.Join(written, separator)) + ")", true
	case argument.Flags()&checker.TypeFlagsObject != 0:
		if isUndeclared(flowTypeSymbol(argument)) {
			structure := names.structureName(argument, depth)
			return structure.text, structure.settled
		}
		key := names.keyOf(argument, depth)
		return writtenFlowName(key.declaration, key.text), !key.open
	}
	return names.unitName(argument), true
}

// isUndeclared is whether an object type of this symbol (flowTypeSymbol) has no declaration to be named by.
func isUndeclared(symbol *ast.Symbol) bool {
	return symbol == nil || len(symbol.Declarations()) == 0
}

// writtenFlowName writes a type by its declaration's name and its arguments.
func writtenFlowName(declaration string, arguments string) string {
	return declaration + "<" + arguments + ">"
}

/*
 * structureName writes an object type no declaration names by what it holds, read at depth, and whether each part of it
 * is settled. A part that isn't is written `_`, so two such types join where they differ in one alone, failing closed.
 *
 * Nothing here is the compiler's own text of a type. It prints a union of types with no name by the order the files
 * declaring them loaded in, which another file's import can change, and cuts a long type short.
 *
 * Besides a tuple, the compiler makes such a type for a call's inference from a mapped type, a binding pattern and a
 * decorator's context, an object of members with no signature, and for the global object, which is known by its name.
 */
func (names *flowTypeNames) structureName(object *checker.Type, depth int) flowStructure {
	at := flowTypeAt{valueType: object, depth: depth}
	if structure, known := names.structures[at]; known {
		return structure
	}
	structure := flowStructure{text: "_"}
	symbol := object.Symbol()
	switch {
	case checker.IsTupleType(object):
		structure = names.tupleName(object, depth)
	case symbol != nil && !strings.HasPrefix(symbol.Name(), ast.InternalSymbolNamePrefix):
		structure = flowStructure{text: "typeof " + symbol.Name(), settled: true}
	case object.ObjectFlags()&checker.ObjectFlagsAnonymous != 0:
		structure = names.membersName(object, depth)
	}
	names.structures[at] = structure
	return structure
}

// tupleName writes a tuple by its elements in their places, each with what makes it optional, a rest or a variadic one,
// and whether the tuple is readonly. An element's label is left out, since the compiler lets a value of one tuple go
// wherever one that differs in its labels alone does.
func (names *flowTypeNames) tupleName(tuple *checker.Type, depth int) flowStructure {
	target := tuple.TargetTupleType()
	arguments := checker.CheckerGetTypeArguments(names.typeChecker, tuple)
	structure := flowStructure{settled: true}
	var elements []string
	for index, flags := range target.ElementFlags() {
		name, settled := names.argumentName(arguments[index], depth+1)
		before, after := "", ""
		switch {
		case flags&checker.ElementFlagsOptional != 0:
			after = "?"
			// Under exactOptionalPropertyTypes a `?` alone lets no `undefined` in, and both are written `undefined`.
			for part := range type_checking.UnionTypePartsSequence(arguments[index]) {
				if part == names.typeChecker.GetUndefinedType() {
					after = "?|undefined"
				}
			}
		case flags&checker.ElementFlagsRest != 0:
			before, after = "...", "[]"
		case flags&checker.ElementFlagsVariadic != 0:
			before = "..."
		}
		elements = structure.add(elements, before, name, settled, after)
	}
	structure.text = "[" + boundedFlowName(strings.Join(elements, ",")) + "]"
	if target.IsReadonly() {
		structure.text = "readonly " + structure.text
	}
	return structure
}

// membersName writes an object by its members and index signatures, in the order of what is written. Their types are
// read no deeper than flowTypeDepth more, since each member of an inferred object is inferred when it is asked for.
func (names *flowTypeNames) membersName(object *checker.Type, depth int) flowStructure {
	memberDepth := max(depth+1, flowNameDepth-flowTypeDepth)
	structure := flowStructure{settled: true}
	var members []string
	for _, property := range names.typeChecker.GetPropertiesOfType(object) {
		before := accessorMemberName(names.program, names.typeChecker, property)
		if property.Flags()&ast.SymbolFlagsOptional != 0 {
			before += "?"
		}
		if checker.CheckerIsReadonlySymbol(names.typeChecker, property) {
			before = "readonly " + before
		}
		name, settled := names.argumentName(
			checker.CheckerGetNonMissingTypeOfSymbol(names.typeChecker, property), memberDepth)
		members = structure.add(members, before+":", name, settled, "")
	}
	for _, index := range names.typeChecker.GetIndexInfosOfType(object) {
		key, keySettled := names.argumentName(index.KeyType(), memberDepth)
		value, valueSettled := names.argumentName(index.ValueType(), memberDepth)
		before := "["
		if index.IsReadonly() {
			before = "readonly ["
		}
		members = structure.add(members, before, key+"]:"+value, keySettled && valueSettled, "")
	}
	slices.Sort(members)
	structure.text = "{" + boundedFlowName(strings.Join(members, ";")) + "}"
	return structure
}

// unitName writes a type that is one value or one primitive: an enum's member and a unique symbol by its declaration,
// and any other as the compiler prints it whole, a keyword or a literal, which holds no other type.
func (names *flowTypeNames) unitName(unit *checker.Type) string {
	if symbol := unit.Symbol(); symbol != nil && len(symbol.Declarations()) != 0 &&
		unit.Flags()&(checker.TypeFlagsEnumLike|checker.TypeFlagsUniqueESSymbol) != 0 {
		return names.declarations.ofSymbol(names.program, symbol)
	}
	return names.typeChecker.TypeToStringEx(unit, nil, checker.TypeFormatFlagsNoTruncation, nil)
}

// boundedFlowName is name, or its hash when it is longer than flowNameLength.
func boundedFlowName(name string) string {
	if len(name) <= flowNameLength {
		return name
	}
	hash := sha256.Sum256([]byte(name))
	return hex.EncodeToString(hash[:16])
}

// aliasArguments is the type arguments of the alias that names a type, and whether the alias settles its name: not
// where there is none, nor where one with no arguments is written in the scope of a type parameter, which its name
// doesn't say.
func (names *flowTypeNames) aliasArguments(valueType *checker.Type) ([]*checker.Type, bool) {
	alias := valueType.Alias()
	if alias == nil || alias.Symbol() == nil || len(alias.Symbol().Declarations()) == 0 {
		return nil, false
	}
	if len(alias.TypeArguments()) == 0 && len(names.scopeParameters(alias.Symbol().Declarations()[0])) != 0 {
		return nil, false
	}
	return alias.TypeArguments(), true
}

// ownArguments is an object type's type arguments with any alias looked past: its reference's, a class's or
// interface's `this` left out, or what the type parameters in scope where it is written stand for in it
// (scopeArguments), as an unaliased `{ [Key in keyof T]: T[Key] }` has. One of the default library's that only a
// package makes generic has none (madeGenericByPackage).
func (names *flowTypeNames) ownArguments(object *checker.Type) []*checker.Type {
	if names.madeGenericByPackage(object.Symbol()) {
		return nil
	}
	if object.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		references := checker.CheckerGetTypeArguments(names.typeChecker, object)
		if target := object.Target(); target != nil && target.ObjectFlags()&checker.ObjectFlagsClassOrInterface != 0 {
			if declared := len(target.AsInterfaceType().TypeParameters()); declared < len(references) {
				references = references[:declared]
			}
		}
		return references
	}
	if object.ObjectFlags()&(checker.ObjectFlagsAnonymous|checker.ObjectFlagsMapped) == 0 {
		return nil
	}
	return names.scopeArguments(object)
}

// heldArguments is an object type's type arguments, its alias's or, with none, its own.
func (names *flowTypeNames) heldArguments(object *checker.Type) []*checker.Type {
	if arguments, aliased := names.aliasArguments(object); aliased {
		return arguments
	}
	return names.ownArguments(object)
}

// scopeArguments is what each type parameter an anonymous or mapped type is written in the scope of stands for in it,
// the parameter itself where the type is still generic, which leaves it open. A function's or a class's own type is
// named by its declaration alone, since no value of an accessor class is one.
func (names *flowTypeNames) scopeArguments(object *checker.Type) []*checker.Type {
	symbol := object.Symbol()
	if symbol == nil || len(symbol.Declarations()) == 0 ||
		symbol.Flags()&(ast.SymbolFlagsTypeLiteral|ast.SymbolFlagsObjectLiteral) == 0 {
		return nil
	}
	parameters := names.scopeParameters(symbol.Declarations()[0])
	mapper := object.Mapper()
	if len(parameters) == 0 || mapper == nil {
		return parameters
	}
	arguments := make([]*checker.Type, len(parameters))
	for index, parameter := range parameters {
		arguments[index] = checker.CheckerInstantiateType(names.typeChecker, parameter, mapper)
	}
	return arguments
}

/*
 * scopeParameters is the type parameters in scope where declaration is written: those of each generic declaration
 * around it, the key of each mapped type and each `infer` of a conditional type. A type literal and a mapped type keep
 * only those whose name they write, as the checker's own instantiation does, since the rest stand for nothing in it;
 * one that queries a value with `typeof` keeps them all, as does an object literal, whose type its expressions give.
 */
func (names *flowTypeNames) scopeParameters(declaration *ast.Node) []*checker.Type {
	if parameters, known := names.outer[declaration]; known {
		return parameters
	}
	var declared []*ast.Symbol
	inScope := func(parameter *ast.Node) {
		if symbol := names.typeChecker.GetSymbolOfDeclaration(parameter); symbol != nil {
			declared = append(declared, symbol)
		}
	}
	for holder := declaration.Parent; holder != nil; holder = holder.Parent {
		switch holder.Kind {
		case ast.KindMappedType:
			inScope(holder.AsMappedTypeNode().TypeParameter)
		case ast.KindConditionalType:
			// Locals are a map, so its `infer` names are put in order for the arguments to be.
			var inferred []*ast.Symbol
			for _, local := range holder.Locals().All() {
				if local.Flags()&ast.SymbolFlagsTypeParameter != 0 {
					inferred = append(inferred, local)
				}
			}
			slices.SortFunc(inferred, func(one *ast.Symbol, other *ast.Symbol) int {
				return strings.Compare(one.Name(), other.Name())
			})
			declared = append(declared, inferred...)
		case ast.KindClassDeclaration, ast.KindClassExpression, ast.KindInterfaceDeclaration,
			ast.KindTypeAliasDeclaration, ast.KindJSTypeAliasDeclaration, ast.KindCallSignature,
			ast.KindConstructSignature, ast.KindMethodSignature, ast.KindFunctionType, ast.KindConstructorType,
			ast.KindFunctionDeclaration, ast.KindMethodDeclaration, ast.KindFunctionExpression,
			ast.KindArrowFunction:
			for _, parameter := range holder.TypeParameters() {
				inScope(parameter)
			}
		}
	}
	var parameters []*checker.Type
	if len(declared) != 0 {
		written, all := map[string]bool{}, !ast.IsTypeNode(declaration)
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			switch node.Kind {
			case ast.KindIdentifier:
				written[node.Text()] = true
			case ast.KindTypeQuery:
				all = true
			}
			node.ForEachChild(visit)
			return false
		}
		if !all {
			declaration.ForEachChild(visit)
		}
		for _, symbol := range declared {
			if all || written[symbol.Name()] {
				parameters = append(parameters, checker.CheckerGetDeclaredTypeOfSymbol(names.typeChecker, symbol))
			}
		}
	}
	names.outer[declaration] = parameters
	return parameters
}

// filledIn is valueType with each free type parameter in its type arguments at `any`, and whether that settles it: a
// type argument still computed from one, or past flowNameDepth, leaves an open type open.
func (names *flowTypeNames) filledIn(valueType *checker.Type) (*checker.Type, bool) {
	var parameters []*checker.Type
	var walk func(current *checker.Type, depth int)
	walk = func(current *checker.Type, depth int) {
		if current == nil || depth > flowNameDepth {
			return
		}
		switch {
		case current.Flags()&checker.TypeFlagsTypeParameter != 0:
			if !slices.Contains(parameters, current) {
				parameters = append(parameters, current)
			}
		case current.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
			if arguments, aliased := names.aliasArguments(current); aliased {
				for _, argument := range arguments {
					walk(argument, depth+1)
				}
				return
			}
			for _, member := range current.Types() {
				walk(member, depth+1)
			}
		case current.Flags()&checker.TypeFlagsObject != 0:
			for _, argument := range names.heldArguments(current) {
				walk(argument, depth+1)
			}
		}
	}
	walk(valueType, 0)
	filled := valueType
	if len(parameters) != 0 {
		filling := make([]*checker.Type, len(parameters))
		for index := range parameters {
			filling[index] = names.typeChecker.GetAnyType()
		}
		filled = checker.CheckerInstantiateType(names.typeChecker, valueType,
			checker.NewTypeMapper(parameters, filling))
	}
	return filled, !slices.ContainsFunc(names.keysOf(filled), func(key flowKey) bool { return key.open })
}

// flowTypeSymbol is the symbol an object type is named by, its alias's or its own, and nil when it has neither.
func flowTypeSymbol(object *checker.Type) *ast.Symbol {
	if alias := object.Alias(); alias != nil && alias.Symbol() != nil {
		return alias.Symbol()
	}
	return object.Symbol()
}

// declaredByLibrary is whether the default library declares symbol, by its first declaration.
func (names *flowTypeNames) declaredByLibrary(symbol *ast.Symbol) bool {
	return symbol != nil && len(symbol.Declarations()) != 0 &&
		rule.IsSourceFileDefaultLibrary(names.program, ast.GetSourceFileOfNode(symbol.Declarations()[0]))
}
