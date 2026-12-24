package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// A stored or served instruction, an order's `overnightDelivery` or a job's `notifyUser`, is a thing its caller hands
// in that says what to do, so it is an option to nexus/consistency-require-boolean-name and is named plainly, though
// the field that holds it sits beside fields that describe state. Nexus's `Schema.boolean().instruction()` marks it
// (#7aaykyw), and so does `Schema.literal(true).instruction()` for a field that is only ever true (#e1b3m1e). The
// method returns the type it is called on, so no type carries the mark: it is read off the field's written builder
// chain, reached from a key through the checker's declarations.
//
// The method is told by where it is declared, Nexus's BooleanSchema or LiteralSchema module as the program's `paths`
// map it, never by its name alone, so a look-alike marks nothing and a Nexus without the method leaves every verdict as
// it was. A literal of text has the method too, which only a literal of booleans may call, so a schema takes the mark
// where a call of the method on it type-checks.

// instructionMethodName is the method that marks a field.
const instructionMethodName = "instruction"

// instructionSchemaModules are the modules Nexus declares the schemas that may take the mark in, a boolean's and a
// literal's.
var instructionSchemaModules = []string{"@nexus/source/schema/BooleanSchema", "@nexus/source/schema/LiteralSchema"}

// booleanInstruction is what a field's written value says of the key naming it.
type booleanInstruction int

const (
	// booleanInstructionNone is a value with no mark, or one this can't read, which keeps the verdict it had.
	booleanInstructionNone booleanInstruction = iota

	// booleanInstructionMarked is a marked field under a name chosen where it is read.
	booleanInstructionMarked

	// booleanInstructionRepeats is a marked field taken from another of the same name, whose name is judged there.
	booleanInstructionRepeats
)

// booleanInstructionReader follows a file's keys to their fields. program is the rule's own, handed in by name so the
// rule declares what this reads of it: its `paths`, a compiler option, and which declarations are the default
// library's. reading holds the nodes the reader is inside of, so consts naming each other end.
type booleanInstructionReader struct {
	program     rule.Program
	typeChecker *checker.Checker
	reading     map[*ast.Node]bool
}

// newBooleanInstructionReader is a reader for one file.
func newBooleanInstructionReader(program rule.Program, typeChecker *checker.Checker) *booleanInstructionReader {
	return &booleanInstructionReader{program: program, typeChecker: typeChecker, reading: map[*ast.Node]bool{}}
}

// ofValue reads a field's value, named key: a builder chain, back from its last call, through any modifier, since
// every one Nexus's schemas have keeps the mark, to a call of Nexus's instruction; a const, of any file; or another
// field taken by reference, `BillingFields.pause` or `JobEntitySchema.fields.notifyUser`.
func (reader *booleanInstructionReader) ofValue(value *ast.Node, key string) booleanInstruction {
	if value == nil {
		// A const that is only declared holds nothing this can read.
		return booleanInstructionNone
	}
	written := ast.SkipOuterExpressions(value, ast.OEKParentheses|ast.OEKAssertions)
	if reader.reading[written] {
		return booleanInstructionNone
	}
	reader.reading[written] = true
	defer delete(reader.reading, written)
	switch written.Kind {
	case ast.KindIdentifier:
		return reader.ofConst(reader.typeChecker.GetSymbolAtLocation(written), key)
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		name, named := booleanAccessedName(written)
		if !named {
			return booleanInstructionNone
		}
		return reader.ofMember(reader.typeChecker.GetTypeAtLocation(written.Expression()), name, key)
	case ast.KindCallExpression:
		callee := ast.SkipOuterExpressions(
			written.AsCallExpression().Expression,
			ast.OEKParentheses|ast.OEKAssertions,
		)
		method, named := booleanAccessedName(callee)
		// A call on anything but a schema that takes the mark starts the chain, `Schema.boolean()` or a helper's, and
		// one that answers anything but such a schema, `pauseSchema.decode(body)`, holds a value and no field.
		if !named || !reader.isMarkable(callee.Expression()) || !reader.isMarkable(written) {
			return booleanInstructionNone
		}
		receiver := reader.ofValue(callee.Expression(), key)
		if method == instructionMethodName && receiver == booleanInstructionNone {
			return booleanInstructionMarked
		}
		return receiver
	}
	return booleanInstructionNone
}

// isMarkable reports whether an expression is a schema of Nexus's that takes the instruction mark.
func (reader *booleanInstructionReader) isMarkable(expression *ast.Node) bool {
	return reader.takesInstruction(reader.typeChecker.GetTypeAtLocation(expression))
}

// ofConst reads the field a const holds, a const of any file, followed through its import. A parameter, a `let` and a
// destructured name hold a value this can't read.
func (reader *booleanInstructionReader) ofConst(symbol *ast.Symbol, key string) booleanInstruction {
	declared := reader.unaliased(symbol)
	if declared == nil {
		return booleanInstructionNone
	}
	declaration := declared.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) {
		return booleanInstructionNone
	}
	return reader.ofValue(declaration.Initializer(), key)
}

// ofMember reads the member name of owner, taken under key: a marked member of the same name is judged at that member.
func (reader *booleanInstructionReader) ofMember(owner *checker.Type, name string, key string) booleanInstruction {
	switch {
	case owner == nil || !reader.marksProperty(reader.typeChecker.GetPropertyOfType(owner, name)):
		return booleanInstructionNone
	case name == key:
		return booleanInstructionRepeats
	}
	return booleanInstructionMarked
}

// marksProperty reads a property's declarations, a field's in its Fields object or a member's typed from a field. The
// checker keeps a field's own declaration on the key ObjectSchemaOutputType maps it to, whose `as` clause only filters
// keys, and through a spread, a merge, a Pick, an Omit and a Partial. A property with several declarations, a union's,
// is marked where every one is, and one with none, a key a mapped type renames, can't be read.
func (reader *booleanInstructionReader) marksProperty(property *ast.Symbol) bool {
	if property == nil || len(property.Declarations()) == 0 || !reader.carriesItsField(property) {
		return false
	}
	for _, declaration := range property.Declarations() {
		declared := booleanInstructionNone
		switch declaration.Kind {
		case ast.KindPropertyAssignment:
			declared = reader.ofValue(declaration.Initializer(), property.Name())
		case ast.KindShorthandPropertyAssignment:
			value := reader.typeChecker.GetShorthandAssignmentValueSymbol(declaration)
			declared = reader.ofConst(value, property.Name())
		case ast.KindPropertySignature, ast.KindPropertyDeclaration, ast.KindGetAccessor:
			declared = reader.ofAnnotation(declaration.Type(), property.Name())
		}
		if declared == booleanInstructionNone {
			return false
		}
	}
	return true
}

// carriesItsField reports whether a property's value is read from the field its declaration is. A mapped type over a
// Fields object that gives every key one type, `{ [Key in keyof Fields]: boolean }`, keeps each field's declaration
// too, but its booleans say something of the field, whether it was refused, and are no instruction.
func (reader *booleanInstructionReader) carriesItsField(property *ast.Symbol) bool {
	if property.CheckFlags()&ast.CheckFlagsMapped == 0 {
		return true
	}
	mapped := reader.typeChecker.GetMappedTypeSymbolOfProperty(property)
	if mapped == nil {
		return false
	}
	for _, declaration := range mapped.Declarations() {
		if declaration.Kind != ast.KindMappedType {
			continue
		}
		mappedType := declaration.AsMappedTypeNode()
		if mappedType.Type == nil || !reader.names(mappedType.Type, mappedType.TypeParameter.Symbol()) {
			return false
		}
	}
	return true
}

// names reports whether a type's syntax names a type parameter anywhere in it.
func (reader *booleanInstructionReader) names(typeNode *ast.Node, parameter *ast.Symbol) bool {
	if typeNode.Kind == ast.KindIdentifier {
		return reader.typeChecker.GetSymbolAtLocation(typeNode) == parameter
	}
	return typeNode.ForEachChild(func(child *ast.Node) bool { return reader.names(child, parameter) })
}

// ofAnnotation reads a member's declared type, alone or beside undefined or null, for the field it is typed from.
func (reader *booleanInstructionReader) ofAnnotation(annotation *ast.Node, key string) booleanInstruction {
	source := reader.typeSourceOf(annotation)
	if source.node == nil || reader.reading[source.node] {
		return booleanInstructionNone
	}
	reader.reading[source.node] = true
	defer delete(reader.reading, source.node)
	if source.name == "" {
		return reader.ofConst(source.constant, key)
	}
	return reader.ofMember(source.owner, source.name, key)
}

// booleanTypeSource is what a member's declared type is taken from: the member name of owner, or the const constant.
// node is the syntax that names it, nil when the type is taken from neither.
type booleanTypeSource struct {
	node     *ast.Node
	owner    *checker.Type
	name     string
	constant *ast.Symbol
}

// typeSourceOf reads a declared type for the member or const it is taken from: `Source['key']`, Nexus's
// `SchemaOutputType<typeof Fields.key>` or `SchemaOutputType<typeof keySchema>`, or an alias of any of these,
// `type NotifyUserType = JobType['notifyUser']`, each alone, beside undefined or null, or in a NonNullable (typeAlone).
func (reader *booleanInstructionReader) typeSourceOf(annotation *ast.Node) booleanTypeSource {
	followed := map[*ast.Node]bool{}
	for current := typeAlone(reader.program, reader.typeChecker, annotation); current != nil && !followed[current]; {
		followed[current] = true
		if current.Kind == ast.KindIndexedAccessType {
			name, named := indexedAccessName(current)
			if !named {
				return booleanTypeSource{}
			}
			objectType := current.AsIndexedAccessTypeNode().ObjectType
			owner := checker.CheckerGetTypeFromTypeNode(reader.typeChecker, objectType)
			return booleanTypeSource{node: current, owner: owner, name: name}
		}
		if current.Kind != ast.KindTypeReference {
			return booleanTypeSource{}
		}
		declaration := reader.aliasDeclaration(current)
		if declaration == nil {
			return booleanTypeSource{}
		}
		if declaration.Name().Text() == schemaOutputTypeName &&
			mapped_module.IsDeclaredIn(reader.program, schemaInterfaceModule, declaration) {
			return reader.queriedSource(current)
		}
		current = typeAlone(reader.program, reader.typeChecker, declaration.AsTypeAliasDeclaration().Type)
	}
	return booleanTypeSource{}
}

// aliasDeclaration is the declaration of the type alias a type reference names, through its import, and nil for
// a reference to any other type.
func (reader *booleanInstructionReader) aliasDeclaration(reference *ast.Node) *ast.Node {
	alias := reader.unaliased(reader.typeChecker.GetSymbolAtLocation(reference.AsTypeReferenceNode().TypeName))
	if alias == nil {
		return nil
	}
	for _, declaration := range alias.Declarations() {
		if declaration.Kind == ast.KindTypeAliasDeclaration {
			return declaration
		}
	}
	return nil
}

// queriedSource reads the `typeof Fields.pause` or `typeof pauseSchema` a SchemaOutputType is handed.
func (reader *booleanInstructionReader) queriedSource(reference *ast.Node) booleanTypeSource {
	typeArguments := reference.TypeArguments()
	if len(typeArguments) != 1 {
		return booleanTypeSource{}
	}
	query := ast.SkipTypeParentheses(typeArguments[0])
	if query.Kind != ast.KindTypeQuery {
		return booleanTypeSource{}
	}
	queried := query.AsTypeQueryNode().ExprName
	switch queried.Kind {
	case ast.KindIdentifier:
		return booleanTypeSource{node: queried, constant: reader.typeChecker.GetSymbolAtLocation(queried)}
	case ast.KindQualifiedName:
		qualified := queried.AsQualifiedName()
		return booleanTypeSource{
			node:  queried,
			owner: reader.typeChecker.GetTypeAtLocation(qualified.Left),
			name:  qualified.Right.Text(),
		}
	}
	return booleanTypeSource{}
}

// fieldCanBeMarked reports whether a member's declared type is taken from a field that takes the instruction mark, so a
// message asking for a question can name the mark too.
func (reader *booleanInstructionReader) fieldCanBeMarked(annotation *ast.Node) bool {
	source := reader.typeSourceOf(annotation)
	if source.owner == nil {
		return false
	}
	property := reader.typeChecker.GetPropertyOfType(source.owner, source.name)
	if property == nil || !reader.carriesItsField(property) {
		return false
	}
	for _, declaration := range property.Declarations() {
		if reader.takesInstruction(reader.typeChecker.GetTypeAtLocation(declaration.Name())) {
			return true
		}
	}
	return false
}

// takesInstruction reports whether a schema takes the instruction mark: it has the method, declared in one of Nexus's
// instructionSchemaModules, and a call of it on the schema type-checks. A schema that is one of several takes it where
// each does. No other type has the method, and neither does a schema of a Nexus without it.
func (reader *booleanInstructionReader) takesInstruction(schema *checker.Type) bool {
	if schema == nil {
		return false
	}
	if type_checking.IsUnionType(schema) {
		return !slices.ContainsFunc(type_checking.UnionTypeParts(schema), func(part *checker.Type) bool {
			return !reader.takesInstruction(part)
		})
	}
	method := reader.typeChecker.GetPropertyOfType(schema, instructionMethodName)
	if method == nil {
		return false
	}
	for _, declaration := range method.Declarations() {
		for _, module := range instructionSchemaModules {
			if mapped_module.IsDeclaredIn(reader.program, module, declaration) {
				return reader.isCallableOn(method, schema)
			}
		}
	}
	return false
}

// isCallableOn reports whether a call of a schema's method on the schema itself type-checks: one of the method's
// signatures declares no `this`, or one the schema fits. A `this` written with type parameters of the signature's own,
// `instruction<Value extends boolean>(this: LiteralSchema<Value>)`, is read with each at its constraint, the widest the
// call could take, since a schema that doesn't fit that fits none of them.
func (reader *booleanInstructionReader) isCallableOn(method *ast.Symbol, schema *checker.Type) bool {
	methodType := reader.typeChecker.GetTypeOfSymbol(method)
	for _, signature := range checker.CheckerGetSignaturesOfType(
		reader.typeChecker, methodType, checker.SignatureKindCall) {
		if signature.ThisParameter() == nil {
			return true
		}
		expected := reader.typeChecker.GetTypeOfSymbol(signature.ThisParameter())
		if parameters := signature.TypeParameters(); len(parameters) > 0 {
			constraints := make([]*checker.Type, len(parameters))
			for index, parameter := range parameters {
				constraints[index] = reader.typeChecker.GetConstraintOfTypeParameter(parameter)
				if constraints[index] == nil {
					constraints[index] = reader.typeChecker.GetUnknownType()
				}
			}
			mapper := checker.NewTypeMapper(parameters, constraints)
			expected = checker.CheckerInstantiateType(reader.typeChecker, expected, mapper)
		}
		if checker.CheckerIsTypeAssignableTo(reader.typeChecker, schema, expected) {
			return true
		}
	}
	return false
}

// booleanAccessedName is the member `owner.name` or `owner['name']` reads, and false for any other expression.
func booleanAccessedName(access *ast.Node) (string, bool) {
	switch access.Kind {
	case ast.KindPropertyAccessExpression:
		return access.Name().Text(), true
	case ast.KindElementAccessExpression:
		argument := access.AsElementAccessExpression().ArgumentExpression
		if argument != nil && ast.IsStringLiteralLike(argument) {
			return argument.Text(), true
		}
	}
	return "", false
}

// unaliased is the symbol an import names, or symbol itself.
func (reader *booleanInstructionReader) unaliased(symbol *ast.Symbol) *ast.Symbol {
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		return checker.SkipAlias(symbol, reader.typeChecker)
	}
	return symbol
}
