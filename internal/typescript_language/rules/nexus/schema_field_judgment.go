package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// schemaFieldFollowDepth bounds how many consts a form's schema is followed through to its `Schema.object(...)`, so a
// chain of consts naming each other still ends.
const schemaFieldFollowDepth = 8

// schemaFieldJudgment is one file's state: Nexus's builders, the merge of an input and an output, and the class of a
// form's schema, read of the program on the first call or element the rule judges.
type schemaFieldJudgment struct {
	ruleContext rule.Context
	// program is the rule's own, handed in by name so the rule declares what this reads of it: its `paths`, a
	// compiler option, and the files the modules' names map to.
	program rule.Program
	// programRead is whether the program was read yet.
	programRead bool
	// schemaInterface is `SchemaInterface<unknown>`, which every schema is assignable to, and nil when the program's
	// Nexus doesn't export it, which leaves the rule nothing to read a chain by, so it judges nothing.
	schemaInterface *checker.Type
	// builders are the Schema module's builders the rule reads, each declaration's symbol to its exported name.
	builders map[*ast.Symbol]string
	// fieldClasses are the classes `Schema.input` and `Schema.output` return, and mergeDeclarations the declarations
	// of their `merge` member, whichever class declares it.
	fieldClasses      map[*ast.Symbol]bool
	mergeDeclarations map[*ast.Node]bool
	// objectClasses are the classes `Schema.object` returns, Nexus's ObjectSchema: a function whose first parameter
	// takes a `schema` of one is a form.
	objectClasses map[*ast.Symbol]bool
	// judged are the object literals whose fields were judged, so a form's schema two forms take is reported once.
	judged map[*ast.Node]bool
}

// readProgram reads the modules once for the file.
func (judgment *schemaFieldJudgment) readProgram() {
	if judgment.programRead {
		return
	}
	judgment.programRead = true
	typeChecker := judgment.ruleContext.TypeChecker
	if declared := mapped_module.Export(judgment.program, typeChecker, schemaInterfaceModule, schemaInterfaceName,
		ast.SymbolFlagsInterface); declared != nil {
		judgment.schemaInterface = schemaInterfaceOfUnknown(typeChecker, declared)
	}
	judgment.builders = map[*ast.Symbol]string{}
	for _, name := range []string{
		schemaFieldInputName, schemaFieldOutputName, schemaFieldArrayName, schemaFieldRecordName,
		schemaFieldJsonTextName, schemaFieldObjectName, schemaFieldLiteralName, schemaFieldOneOfName,
	} {
		if declared := mapped_module.Export(judgment.program, typeChecker, schemaFieldModule, name,
			ast.SymbolFlagsFunction); declared != nil {
			judgment.builders[declared] = name
		}
	}
	judgment.fieldClasses = map[*ast.Symbol]bool{}
	judgment.mergeDeclarations = map[*ast.Node]bool{}
	judgment.objectClasses = map[*ast.Symbol]bool{}
	for builder, name := range judgment.builders {
		switch name {
		case schemaFieldInputName, schemaFieldOutputName:
			judgment.readFieldClasses(builder)
		case schemaFieldObjectName:
			for _, class := range classesReturned(typeChecker, builder) {
				judgment.objectClasses[class] = true
			}
		}
	}
	judgment.judged = map[*ast.Node]bool{}
}

// readFieldClasses reads the class an input's or an output's builder returns, and the declarations of that class's
// `merge`, its own or one it inherits.
func (judgment *schemaFieldJudgment) readFieldClasses(builder *ast.Symbol) {
	typeChecker := judgment.ruleContext.TypeChecker
	for _, class := range classesReturned(typeChecker, builder) {
		judgment.fieldClasses[class] = true
		declaredType := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, class)
		if declaredType == nil {
			continue
		}
		if merge := checker.CheckerGetPropertyOfType(typeChecker, declaredType, schemaFieldMergeName); merge != nil {
			for _, declaration := range merge.Declarations() {
				judgment.mergeDeclarations[declaration] = true
			}
		}
	}
}

// checkCall judges the fields a call hands an input, an output, an input's or output's merge, or a form.
func (judgment *schemaFieldJudgment) checkCall(node *ast.Node) {
	judgment.readProgram()
	if judgment.schemaInterface == nil {
		return
	}
	call := node.AsCallExpression()
	if call.Arguments == nil || len(call.Arguments.Nodes) == 0 {
		return
	}
	first := call.Arguments.Nodes[0]
	switch builder := judgment.builderOf(node); {
	case builder == schemaFieldInputName || builder == schemaFieldOutputName:
		judgment.judgeFieldsOf(first)
	case judgment.isFieldMerge(node):
		judgment.judgeFieldsOf(first)
	default:
		literal := ast.SkipOuterExpressions(first, ast.OEKParentheses|ast.OEKAssertions)
		if literal.Kind != ast.KindObjectLiteralExpression {
			return
		}
		for _, property := range literal.AsObjectLiteralExpression().Properties.Nodes {
			if schema := judgment.formSchemaOf(property); schema != nil && judgment.isForm(node, call.Expression) {
				judgment.judgeFormSchema(schema)
			}
		}
	}
}

// checkJsxElement judges the form schema a JSX element hands a form.
func (judgment *schemaFieldJudgment) checkJsxElement(node *ast.Node) {
	judgment.readProgram()
	if judgment.schemaInterface == nil {
		return
	}
	attributes := node.Attributes()
	if attributes == nil {
		return
	}
	for _, property := range attributes.AsJsxAttributes().Properties.Nodes {
		if property.Kind != ast.KindJsxAttribute {
			continue
		}
		name := property.AsJsxAttribute().Name()
		initializer := property.AsJsxAttribute().Initializer
		if name == nil || name.Kind != ast.KindIdentifier || name.Text() != schemaFieldFormProperty ||
			initializer == nil || initializer.Kind != ast.KindJsxExpression {
			continue
		}
		if expression := initializer.AsJsxExpression().Expression; expression != nil &&
			judgment.isForm(node, node.TagName()) {
			judgment.judgeFormSchema(expression)
		}
	}
}

// isForm says whether the function a call or a JSX element reaches is a form: the `schema` of its first parameter is
// Nexus's ObjectSchema. The signature is read off the callee as it is declared, since the one the checker resolves has
// each type parameter filled in from what it was handed, by which a function that takes any schema would look like a
// form wherever it is handed an object.
func (judgment *schemaFieldJudgment) isForm(node *ast.Node, callee *ast.Node) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	resolved := typeChecker.GetResolvedSignature(node)
	calleeType := typeChecker.GetTypeAtLocation(callee)
	if resolved == nil || resolved.Declaration() == nil || calleeType == nil {
		return false
	}
	for _, signature := range typeChecker.GetSignaturesOfType(
		typeChecker.GetNonNullableType(calleeType), checker.SignatureKindCall) {
		if signature.Declaration() == resolved.Declaration() && judgment.takesFormSchema(signature) {
			return true
		}
	}
	return false
}

// takesFormSchema says whether a signature's first parameter has a `schema` that is Nexus's ObjectSchema, with
// undefined and null taken away and a type parameter read by what it extends.
func (judgment *schemaFieldJudgment) takesFormSchema(signature *checker.Signature) bool {
	parameters := signature.Parameters()
	if len(parameters) == 0 {
		return false
	}
	typeChecker := judgment.ruleContext.TypeChecker
	options := typeChecker.GetNonNullableType(checker.CheckerGetTypeOfSymbol(typeChecker, parameters[0]))
	property := checker.CheckerGetPropertyOfType(typeChecker, options, schemaFieldFormProperty)
	if property == nil {
		return false
	}
	schema := checker.CheckerGetApparentType(typeChecker,
		typeChecker.GetNonNullableType(checker.CheckerGetTypeOfSymbol(typeChecker, property)))
	return judgment.objectClasses[schemaClassSymbol(schema)]
}

// formSchemaOf is what one property of an argument holds when it is the form's `schema`, written out or as a shorthand
// for a const of this file, and nil for any other.
func (judgment *schemaFieldJudgment) formSchemaOf(property *ast.Node) *ast.Node {
	switch property.Kind {
	case ast.KindPropertyAssignment:
		if ast.GetPropertyNameForPropertyNameNode(property.Name()) == schemaFieldFormProperty {
			return property.AsPropertyAssignment().Initializer
		}
	case ast.KindShorthandPropertyAssignment:
		if property.Name().Text() == schemaFieldFormProperty {
			return constInitializerInFile(
				judgment.ruleContext,
				judgment.ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(property))
		}
	}
	return nil
}

// judgeFormSchema judges the fields of the `Schema.object({...})` a form's schema is, written where the form takes it
// or held by a const of this file the value names, followed through consts that name each other.
func (judgment *schemaFieldJudgment) judgeFormSchema(value *ast.Node) {
	followed := value
	for range schemaFieldFollowDepth {
		root := judgment.rootOf(followed)
		switch root.Kind {
		case ast.KindCallExpression:
			arguments := root.AsCallExpression().Arguments
			if judgment.builderOf(root) == schemaFieldObjectName && arguments != nil && len(arguments.Nodes) > 0 {
				judgment.judgeFieldsOf(arguments.Nodes[0])
			}
			return
		case ast.KindIdentifier:
			followed = constInitializerInFile(
				judgment.ruleContext,
				judgment.ruleContext.TypeChecker.GetSymbolAtLocation(root),
			)
			if followed == nil {
				return
			}
		default:
			return
		}
	}
}

// constInitializerInFile is what a const of the judged file holds, and nil for any other binding: an import, whose
// value is written in a file the rule reports nothing in, a parameter, a `let`, a destructured name.
func constInitializerInFile(ruleContext rule.Context, symbol *ast.Symbol) *ast.Node {
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		return nil
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration ||
		ast.GetSourceFileOfNode(declaration) != ruleContext.SourceFile ||
		declaration.Parent == nil || declaration.Parent.Flags&ast.NodeFlagsBlockScoped != ast.NodeFlagsConst {
		return nil
	}
	variable := declaration.AsVariableDeclaration()
	if variable.Name() == nil || variable.Name().Kind != ast.KindIdentifier {
		return nil
	}
	return variable.Initializer
}

// judgeFieldsOf judges each field of the object literal an input, an output, a merge or a form is handed. Anything
// else it is handed, `Schema.input(SignInFields)`, takes its fields by reference.
func (judgment *schemaFieldJudgment) judgeFieldsOf(argument *ast.Node) {
	literal := ast.SkipOuterExpressions(argument, ast.OEKParentheses|ast.OEKAssertions)
	if literal.Kind != ast.KindObjectLiteralExpression || judgment.judged[literal] {
		return
	}
	judgment.judged[literal] = true
	for _, property := range literal.AsObjectLiteralExpression().Properties.Nodes {
		// A spread and a shorthand take what a name holds, which is a reference, and a method or an accessor holds
		// no schema a field is read from.
		if property.Kind != ast.KindPropertyAssignment {
			continue
		}
		if rule.IsExternalContractMember(property) {
			// An External schema is the home of the fields it declares, another system's spelling of them, at any
			// depth (#m38k0rn).
			continue
		}
		field := ast.GetPropertyNameForPropertyNameNode(property.Name())
		if field == "" {
			field = judgment.ruleContext.NodeText(property.Name())
		}
		judgment.judgeField(property.AsPropertyAssignment().Initializer, field)
	}
}

// judgeField reports a field's value whose root builds the field in place, and reads through the shapes that pass
// when what they hold does.
func (judgment *schemaFieldJudgment) judgeField(value *ast.Node, field string) {
	root := judgment.rootOf(value)
	switch root.Kind {
	case ast.KindIdentifier, ast.KindPropertyAccessExpression, ast.KindElementAccessExpression, ast.KindThisKeyword:
		return
	case ast.KindCallExpression:
	default:
		judgment.report(root, schemaFieldInPlaceId, field)
		return
	}
	var arguments []*ast.Node
	if list := root.AsCallExpression().Arguments; list != nil {
		arguments = list.Nodes
	}
	switch judgment.builderOf(root) {
	case schemaFieldArrayName, schemaFieldRecordName, schemaFieldJsonTextName:
		// A list or a map of a reference composes what is born elsewhere, so each argument is a field of its own.
		for _, argument := range arguments {
			judgment.judgeField(argument, field)
		}
	case schemaFieldObjectName:
		// A nested shape is read through: its fields are judged where they sit, and a reference it is handed passes.
		for _, argument := range arguments {
			if literal := ast.SkipOuterExpressions(argument, ast.OEKParentheses|ast.OEKAssertions); literal.Kind ==
				ast.KindObjectLiteralExpression {
				judgment.judgeFieldsOf(literal)
				continue
			}
			judgment.judgeField(argument, field)
		}
	case schemaFieldLiteralName:
		if !judgment.isLiteralOfOneValue(arguments) {
			judgment.report(root, schemaFieldInPlaceId, field)
		}
	case schemaFieldOneOfName:
		judgment.report(root, schemaFieldOneOfId, field)
	default:
		judgment.report(root, schemaFieldInPlaceId, field)
	}
}

// isLiteralOfOneValue is whether what `Schema.literal` is handed is one value, a union's tag: it names the member it
// sits in and has no domain to be born in. Nexus takes several as an array or as arguments one after another, so an
// array is several by its type, `Object.values(PostStatusKind)` as much as one written out, unless it's written with
// one value.
func (judgment *schemaFieldJudgment) isLiteralOfOneValue(arguments []*ast.Node) bool {
	if len(arguments) != 1 {
		return false
	}
	value := ast.SkipOuterExpressions(arguments[0], ast.OEKParentheses|ast.OEKAssertions)
	if value.Kind == ast.KindArrayLiteralExpression {
		values := value.Elements()
		return len(values) == 1 && values[0].Kind != ast.KindSpreadElement
	}
	if value.Kind == ast.KindSpreadElement {
		return false
	}
	typeChecker := judgment.ruleContext.TypeChecker
	valueType := typeChecker.GetTypeAtLocation(value)
	// The compiler takes an `any` for an array too, and nothing says it holds several.
	return type_checking.IsTypeAnyType(valueType) || !typeChecker.IsArrayLikeType(valueType)
}

// rootOf is where a field's value starts: its method chain with each call on a schema that answers a schema stripped,
// by the checker's types, and parentheses, `as`, `satisfies` and `!` around any link.
func (judgment *schemaFieldJudgment) rootOf(value *ast.Node) *ast.Node {
	current := value
	for {
		current = ast.SkipOuterExpressions(current, ast.OEKParentheses|ast.OEKAssertions)
		if current.Kind != ast.KindCallExpression {
			return current
		}
		callee := ast.SkipOuterExpressions(current.AsCallExpression().Expression, ast.OEKParentheses|ast.OEKAssertions)
		if callee.Kind != ast.KindPropertyAccessExpression && callee.Kind != ast.KindElementAccessExpression {
			return current
		}
		receiver := callee.Expression()
		if !judgment.isSchema(receiver) || !judgment.isSchema(current) {
			return current
		}
		current = receiver
	}
}

// isSchema says whether an expression's type is assignable to `SchemaInterface<unknown>`.
func (judgment *schemaFieldJudgment) isSchema(expression *ast.Node) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	expressionType := typeChecker.GetTypeAtLocation(expression)
	return expressionType != nil &&
		checker.CheckerIsTypeAssignableTo(typeChecker, expressionType, judgment.schemaInterface)
}

// builderOf is the name of the Schema builder a call calls, by its callee's symbol, and empty for any other call.
func (judgment *schemaFieldJudgment) builderOf(call *ast.Node) string {
	return judgment.builders[schemaCalleeSymbol(judgment.ruleContext.TypeChecker, call.AsCallExpression().Expression)]
}

// schemaCalleeSymbol is the declaration a callee names, followed through any import alias: the property's symbol for
// `Schema.input`, and the name's own for `input`.
func schemaCalleeSymbol(typeChecker *checker.Checker, callee *ast.Node) *ast.Symbol {
	if callee == nil {
		return nil
	}
	named := ast.SkipOuterExpressions(callee, ast.OEKParentheses|ast.OEKAssertions)
	if named.Kind == ast.KindPropertyAccessExpression {
		named = named.AsPropertyAccessExpression().Name()
	}
	symbol := typeChecker.GetSymbolAtLocation(named)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	return symbol
}

// isFieldMerge says whether a call is an input's or an output's `merge`: its resolved signature is declared as that
// member of either class, and its receiver is an instance of one, so a plain object's merge, which the classes may
// inherit, is no field site. isEntitySchemaType walks any class's declared heritage to a set of classes, here the two
// field classes.
func (judgment *schemaFieldJudgment) isFieldMerge(node *ast.Node) bool {
	if len(judgment.mergeDeclarations) == 0 {
		return false
	}
	callee := ast.SkipOuterExpressions(node.AsCallExpression().Expression, ast.OEKParentheses|ast.OEKAssertions)
	if callee.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	typeChecker := judgment.ruleContext.TypeChecker
	signature := typeChecker.GetResolvedSignature(node)
	if signature == nil || !judgment.mergeDeclarations[signature.Declaration()] {
		return false
	}
	receiverType := typeChecker.GetTypeAtLocation(callee.Expression())
	return receiverType != nil && isEntitySchemaType(typeChecker, receiverType, judgment.fieldClasses)
}

// report reports a field's root under one of the rule's messages, naming the field.
func (judgment *schemaFieldJudgment) report(root *ast.Node, id string, field string) {
	judgment.ruleContext.ReportNode(root, rule.Message{
		Id:          id,
		Description: schemaFieldTexts[id].Render(map[string]string{"field": field}),
	})
}
