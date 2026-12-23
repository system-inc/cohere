package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// A field of a schema, `timeout: Schema.number()`, names a value as a member of an interface does, `timeout: number`,
// but its own type is the schema's, so nexus/consistency-require-time-unit, nexus/consistency-no-duration-at-name and
// nexus/consistency-require-boolean-name ask this reader what the field holds (#ykwha9y).
//
// A schema is told by what its class is declared to be, Nexus's SchemaInterface as the program's `paths` map its
// module, and what it holds is that interface's first type argument. So any schema class counts, through whatever
// modifiers a field's chain ends with, a look-alike doesn't, and no file is looked up to know it.

// schemaFieldReader reads one file's schema fields. program is the rule's own, handed in by name so the rule declares
// what this reads of it: its `paths`, a compiler option.
type schemaFieldReader struct {
	program     rule.Program
	typeChecker *checker.Checker
	// schemaClasses is whether a class or an interface is declared to be a schema, so a file asks it of each once.
	schemaClasses map[*ast.Symbol]bool
}

// newSchemaFieldReader is a reader for one file.
func newSchemaFieldReader(program rule.Program, typeChecker *checker.Checker) *schemaFieldReader {
	return &schemaFieldReader{program: program, typeChecker: typeChecker, schemaClasses: map[*ast.Symbol]bool{}}
}

// holds reports whether node names a schema's field and every type of value it can hold, undefined and null among it
// where its schema admits them, is one isAsked says yes to.
func (reader *schemaFieldReader) holds(node *ast.Node, isAsked func(held *checker.Type) bool) bool {
	member := objectLiteralMember(node)
	if member == nil {
		return false
	}
	held := reader.heldBy(reader.valueType(member))
	if len(held) == 0 || slices.ContainsFunc(held, func(each *checker.Type) bool { return !isAsked(each) }) {
		return false
	}
	return reader.isAmongSchemas(member)
}

// typesHeld is every type of value the field node names can hold, one for each schema it may be, and none where node
// names no field. A rule that judges a union by all its parts together asks this, and one that judges each part alone
// asks holds.
func (reader *schemaFieldReader) typesHeld(node *ast.Node) []*checker.Type {
	member := objectLiteralMember(node)
	if member == nil {
		return nil
	}
	held := reader.heldBy(reader.valueType(member))
	if len(held) == 0 || !reader.isAmongSchemas(member) {
		return nil
	}
	return held
}

// isAmongSchemas reports a key of an object literal whose every key holds a schema, which is what makes one that holds
// a schema a field, so a `schema` beside a case's other columns is none.
func (reader *schemaFieldReader) isAmongSchemas(member *ast.Node) bool {
	for _, sibling := range member.Parent.AsObjectLiteralExpression().Properties.Nodes {
		if sibling.Kind != ast.KindSpreadAssignment && !reader.isSchema(reader.valueType(sibling)) {
			return false
		}
	}
	return true
}

// valueType is the type of what a property of an object literal holds.
func (reader *schemaFieldReader) valueType(property *ast.Node) *checker.Type {
	if property.Kind == ast.KindPropertyAssignment {
		return reader.typeChecker.GetTypeAtLocation(property.Initializer())
	}
	return reader.typeChecker.GetTypeAtLocation(property.Name())
}

// sourceName is the name of the field the one node names is taken from, `timeout` in
// `waitTime: RetryFields.timeout.optional()`, and false for a field built here.
func (reader *schemaFieldReader) sourceName(node *ast.Node) (string, bool) {
	member := objectLiteralMember(node)
	if member == nil || member.Kind != ast.KindPropertyAssignment {
		return "", false
	}
	written := member.Initializer()
	for {
		written = ast.SkipOuterExpressions(written, ast.OEKParentheses|ast.OEKAssertions)
		if written.Kind != ast.KindCallExpression {
			return booleanAccessedName(written)
		}
		// Each call on a schema is a modifier of it, and one on anything else, `Schema.number()`, builds the field.
		callee := ast.SkipOuterExpressions(written.Expression(), ast.OEKParentheses|ast.OEKAssertions)
		if _, isMethod := booleanAccessedName(callee); !isMethod ||
			!reader.isSchema(reader.typeChecker.GetTypeAtLocation(callee.Expression())) {
			return "", false
		}
		written = callee.Expression()
	}
}

// repeatsSource reports a field taken from another of the same name, whose name is judged there.
func (reader *schemaFieldReader) repeatsSource(node *ast.Node) bool {
	source, isTaken := reader.sourceName(node)
	return isTaken && source == declaredNameText(node)
}

// isSchema reports whether a type is a schema.
func (reader *schemaFieldReader) isSchema(candidate *checker.Type) bool {
	return len(reader.heldBy(candidate)) > 0
}

// heldBy is the types of value a schema can hold, each the first type argument of the SchemaInterface its class is
// declared to implement, and none for a type that is no schema. A union is a schema where every part is one, and holds
// what each does; an intersection, a schema narrowed by `is` or `in`, what its first schema does; and a type parameter
// what its constraint does.
func (reader *schemaFieldReader) heldBy(candidate *checker.Type) []*checker.Type {
	switch {
	case candidate == nil:
		return nil
	case type_checking.IsUnionType(candidate):
		var held []*checker.Type
		for _, part := range type_checking.UnionTypeParts(candidate) {
			heldByPart := reader.heldBy(part)
			if len(heldByPart) == 0 {
				return nil
			}
			held = append(held, heldByPart...)
		}
		return held
	case type_checking.IsIntersectionType(candidate):
		for _, part := range candidate.Types() {
			if held := reader.heldBy(part); len(held) > 0 {
				return held
			}
		}
		return nil
	case candidate.Flags()&checker.TypeFlagsTypeParameter != 0:
		return reader.heldBy(checker.CheckerGetBaseConstraintOfType(reader.typeChecker, candidate))
	case candidate.Flags()&checker.TypeFlagsObject == 0:
		return nil
	}
	class := schemaClassSymbol(candidate)
	if class == nil || class.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) == 0 {
		return nil
	}
	if isSchema, isRead := reader.schemaClasses[class]; isRead && !isSchema {
		return nil
	}
	// Until the heritage below says otherwise the class is none, which also ends a chain that comes back to itself.
	reader.schemaClasses[class] = false
	held := reader.heldByClass(candidate, class)
	reader.schemaClasses[class] = held != nil
	if held == nil {
		return nil
	}
	return []*checker.Type{held}
}

// heldByClass reads heldBy off a type's own declaration, or off what that extends and implements, each with the
// type's own arguments in place of the class's parameters.
func (reader *schemaFieldReader) heldByClass(candidate *checker.Type, class *ast.Symbol) *checker.Type {
	var arguments []*checker.Type
	if candidate.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		arguments = checker.CheckerGetTypeArguments(reader.typeChecker, candidate)
	}
	if class.Name() == schemaInterfaceName {
		for _, declaration := range class.Declarations() {
			if len(arguments) > 0 && mapped_module.IsDeclaredIn(reader.program, schemaInterfaceModule, declaration) {
				return arguments[0]
			}
		}
	}
	declared := checker.CheckerGetDeclaredTypeOfSymbol(reader.typeChecker, class)
	if declared == nil || declared.ObjectFlags()&(checker.ObjectFlagsClass|checker.ObjectFlagsInterface) == 0 {
		return nil
	}
	parameters := declared.AsInterfaceType().TypeParameters()
	bases := append(implementedTypes(reader.typeChecker, class),
		checker.CheckerGetBaseTypes(reader.typeChecker, declared)...)
	for _, base := range bases {
		if len(parameters) > 0 && len(arguments) >= len(parameters) {
			mapper := checker.NewTypeMapper(parameters, arguments[:len(parameters)])
			base = checker.CheckerInstantiateType(reader.typeChecker, base, mapper)
		}
		if held := reader.heldBy(base); len(held) > 0 {
			return held[0]
		}
	}
	return nil
}
