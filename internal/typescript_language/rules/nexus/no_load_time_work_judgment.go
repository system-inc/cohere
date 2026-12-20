package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// noLoadTimeWorkSchemaModule is Nexus's Schema module, whose exported functions are Schema's builders.
const noLoadTimeWorkSchemaModule = "@nexus/source/schema/Schema"

// noLoadTimeWorkSchemaFolder opens the name of every module of Nexus's schema folder, where the schema classes whose
// methods answer another schema are declared.
const noLoadTimeWorkSchemaFolder = "@nexus/source/schema/"

// noLoadTimeWorkApiFolder opens the name of each Api function constructor's module: the class ApiReadFunction is
// declared in `@nexus/source/api/ApiReadFunction`, and each sibling in its own.
const noLoadTimeWorkApiFolder = "@nexus/source/api/"

// noLoadTimeWorkApiFunctionClasses are the four Api function constructors, each the class its own module declares.
var noLoadTimeWorkApiFunctionClasses = []string{
	"ApiReadFunction",
	"ApiWriteFunction",
	"ApiReadStreamFunction",
	"ApiWriteStreamFunction",
}

// noLoadTimeWorkPackageDeclaring is one installed package's functions that declare something and do no other work,
// and the packages its declarations are installed as.
type noLoadTimeWorkPackageDeclaring struct {
	packages  []string
	functions []string
}

// noLoadTimeWorkPackagesDeclaring are the packages' declaring functions: React's, which declare a component or a
// context, from its types or from React itself for a version that ships its own, and Next's `dynamic`, which declares
// a component its loader fills on first render.
var noLoadTimeWorkPackagesDeclaring = []noLoadTimeWorkPackageDeclaring{
	{packages: []string{"@types/react", "react"}, functions: []string{"memo", "forwardRef", "createContext"}},
	{packages: []string{"next"}, functions: []string{"dynamic"}},
}

// noLoadTimeWorkCollections are the default library's collections a module may make of literal entries.
var noLoadTimeWorkCollections = []string{"Map", "Set", "WeakMap", "WeakSet"}

// noLoadTimeWorkMarkerDepth bounds the walk up a class's `extends` chain or an interface's, past which no class or
// interface is read as carrying the declaration marker.
const noLoadTimeWorkMarkerDepth = 16

// noLoadTimeWorkGlobalObjects are the names the default library and the platforms' types give the global object.
var noLoadTimeWorkGlobalObjects = []string{"globalThis", "window", "self", "global"}

// noLoadTimeWorkStylesheetExtensions are the extensions of a stylesheet a bare import may load, which a bundler
// takes as the page's styles rather than code that runs.
var noLoadTimeWorkStylesheetExtensions = []string{".css", ".scss", ".sass", ".less"}

// noLoadTimeWorkJudgment is one file's judgment of its top-level statements: what each runs while the module loads.
type noLoadTimeWorkJudgment struct {
	ruleContext rule.Context
	// program is the rule's own, handed in by name so the rule declares what this reads of it: its `paths`, its
	// default library and whether the compiler found a file in node_modules.
	program rule.Program
	// refusedCallId is the message a call the walk refuses reports: a call anywhere at load, a static field's
	// initializer, a computed key.
	refusedCallId string
	// noOperationFunctions holds each function the walk has proven or refused as a no-op, so a helper called a thousand
	// times is read once.
	noOperationFunctions map[*ast.Node]bool
	// markers reads the declaration marker a declared return type carries.
	markers *type_checking.ContractMarkers
}

// newNoLoadTimeWorkJudgment is the judgment of the context's file, reading program.
func newNoLoadTimeWorkJudgment(ruleContext rule.Context, program rule.Program) *noLoadTimeWorkJudgment {
	return &noLoadTimeWorkJudgment{
		ruleContext:          ruleContext,
		program:              program,
		refusedCallId:        noLoadTimeWorkCall,
		noOperationFunctions: map[*ast.Node]bool{},
		markers:              type_checking.NewContractMarkers(ruleContext.TypeChecker),
	}
}

// report reports node under a message id, with the values its text names.
func (judgment *noLoadTimeWorkJudgment) report(node *ast.Node, id string, values map[string]string) {
	judgment.ruleContext.ReportNode(node, rule.Message{
		Id:          id,
		Description: noLoadTimeWorkTexts[id].Render(values),
	})
}

// judgeStatements judges each statement at a module's top level, or in a namespace's body, which runs when the
// module does.
func (judgment *noLoadTimeWorkJudgment) judgeStatements(statements []*ast.Node) {
	for _, statement := range statements {
		judgment.judgeStatement(statement)
	}
}

// judgeStatement judges one top-level statement: a declaration by what its initializers and its class run, any other
// statement by its shape.
func (judgment *noLoadTimeWorkJudgment) judgeStatement(statement *ast.Node) {
	// An ambient declaration emits nothing, so it runs nothing.
	if ast.HasSyntacticModifier(statement, ast.ModifierFlagsAmbient) {
		return
	}
	switch statement.Kind {
	case ast.KindFunctionDeclaration, ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration,
		ast.KindExportDeclaration, ast.KindImportEqualsDeclaration, ast.KindEmptyStatement,
		ast.KindMissingDeclaration, ast.KindNotEmittedStatement:
		return
	case ast.KindImportDeclaration:
		judgment.judgeImport(statement)
	case ast.KindVariableStatement:
		judgment.judgeRunning(statement.AsVariableStatement().DeclarationList)
	case ast.KindClassDeclaration:
		judgment.judgeClass(statement)
	case ast.KindEnumDeclaration:
		for _, member := range statement.Members() {
			judgment.judgeRunning(member.Initializer())
		}
	case ast.KindModuleDeclaration:
		judgment.judgeNamespace(statement)
	case ast.KindExportAssignment:
		judgment.judgeExportAssignment(statement)
	case ast.KindExpressionStatement:
		judgment.judgeExpressionStatement(statement)
	case ast.KindForStatement, ast.KindForInStatement, ast.KindForOfStatement, ast.KindWhileStatement,
		ast.KindDoStatement:
		judgment.report(statement, noLoadTimeWorkLoop, nil)
	case ast.KindIfStatement, ast.KindSwitchStatement:
		judgment.report(statement, noLoadTimeWorkBranch, nil)
	case ast.KindTryStatement:
		judgment.report(statement, noLoadTimeWorkTry, nil)
	default:
		// A block, a throw, a labeled statement, a with: each runs when the module loads.
		judgment.report(statement, noLoadTimeWorkStatement, nil)
	}
}

// judgeImport refuses a bare import of code, which is written only for what the other module runs as it loads. A
// stylesheet's is the page's styles, and an import naming bindings is a declaration.
func (judgment *noLoadTimeWorkJudgment) judgeImport(statement *ast.Node) {
	declaration := statement.AsImportDeclaration()
	if declaration.ImportClause != nil || !ast.IsStringLiteralLike(declaration.ModuleSpecifier) {
		return
	}
	specifier := declaration.ModuleSpecifier.Text()
	if slices.ContainsFunc(noLoadTimeWorkStylesheetExtensions, func(extension string) bool {
		return strings.HasSuffix(specifier, extension)
	}) {
		return
	}
	judgment.report(statement, noLoadTimeWorkSideEffectImport, map[string]string{"specifier": specifier})
}

// judgeNamespace judges a namespace's body as top-level statements, since its body runs when the module loads.
func (judgment *noLoadTimeWorkJudgment) judgeNamespace(statement *ast.Node) {
	body := statement.Body()
	for body != nil && body.Kind == ast.KindModuleDeclaration {
		body = body.Body()
	}
	if body == nil || body.Kind != ast.KindModuleBlock {
		return
	}
	judgment.judgeStatements(body.Statements())
}

// judgeExportAssignment refuses `export default` of a call the walk does not admit, and judges any other value it
// exports as an initializer.
func (judgment *noLoadTimeWorkJudgment) judgeExportAssignment(statement *ast.Node) {
	expression := statement.AsExportAssignment().Expression
	exported := ast.SkipOuterExpressions(expression, ast.OEKAll)
	switch exported.Kind {
	case ast.KindCallExpression:
		if !judgment.isAdmittedCall(exported) {
			judgment.report(exported, noLoadTimeWorkExportDefaultCall, nil)
			return
		}
	case ast.KindNewExpression:
		if !judgment.isApiFunctionConstruction(exported) && judgment.collectionOf(exported) == "" {
			judgment.report(exported, noLoadTimeWorkExportDefaultCall, nil)
			return
		}
	case ast.KindTaggedTemplateExpression:
		judgment.report(exported, noLoadTimeWorkExportDefaultCall, nil)
		return
	}
	judgment.judgeRunning(expression)
}

// judgeExpressionStatement refuses an expression statement, naming an assignment, a write to the global object and an
// `await` by their own shapes. A directive, `'use client'` or `'use strict'`, is the module's declaration of how it
// is read.
func (judgment *noLoadTimeWorkJudgment) judgeExpressionStatement(statement *ast.Node) {
	if ast.IsPrologueDirective(statement) {
		return
	}
	expression := ast.SkipParentheses(statement.Expression())
	switch {
	case expression.Kind == ast.KindBinaryExpression &&
		ast.IsAssignmentOperator(expression.AsBinaryExpression().OperatorToken.Kind):
		judgment.report(statement, judgment.assignmentIdOf(expression.AsBinaryExpression().Left), nil)
	case noLoadTimeWorkUpdated(expression) != nil:
		judgment.report(statement, judgment.assignmentIdOf(noLoadTimeWorkUpdated(expression)), nil)
	case expression.Kind == ast.KindAwaitExpression:
		judgment.report(statement, noLoadTimeWorkAwait, nil)
	default:
		judgment.report(statement, noLoadTimeWorkExpression, nil)
	}
}

// noLoadTimeWorkUpdated is the value an expression changes, for `++`, `--` and `delete`, and nil for any other.
func noLoadTimeWorkUpdated(expression *ast.Node) *ast.Node {
	switch expression.Kind {
	case ast.KindPrefixUnaryExpression:
		prefix := expression.AsPrefixUnaryExpression()
		if prefix.Operator == ast.KindPlusPlusToken || prefix.Operator == ast.KindMinusMinusToken {
			return prefix.Operand
		}
	case ast.KindPostfixUnaryExpression:
		postfix := expression.AsPostfixUnaryExpression()
		if postfix.Operator == ast.KindPlusPlusToken || postfix.Operator == ast.KindMinusMinusToken {
			return postfix.Operand
		}
	case ast.KindDeleteExpression:
		return expression.Expression()
	}
	return nil
}

// assignmentIdOf is the message for a write to target: a write to the global object where the target is reached
// from it, an assignment anywhere else.
func (judgment *noLoadTimeWorkJudgment) assignmentIdOf(target *ast.Node) string {
	root := ast.SkipOuterExpressions(target, ast.OEKAll)
	for root.Kind == ast.KindPropertyAccessExpression || root.Kind == ast.KindElementAccessExpression {
		root = ast.SkipOuterExpressions(root.Expression(), ast.OEKAll)
	}
	if root.Kind != ast.KindIdentifier || !slices.Contains(noLoadTimeWorkGlobalObjects, root.Text()) {
		return noLoadTimeWorkAssignment
	}
	symbol := judgment.ruleContext.TypeChecker.GetSymbolAtLocation(root)
	// The checker's globalThis is a symbol of its own with no declaration; the platforms' names for the global
	// object are declared in their types alone. A binding the program declares under one of the names is its own.
	if symbol != nil && (!rule.HasDeclarations(symbol) || rule.IsDeclaredOnlyInDeclarationFiles(symbol)) {
		return noLoadTimeWorkGlobalWrite
	}
	return noLoadTimeWorkAssignment
}

// judgeClass judges what a class runs when it is defined: its decorators, the expression it extends, each static
// block, each static field's initializer and each computed member name. A member's body and an instance field's
// initializer run later, when they are called or the class is constructed.
func (judgment *noLoadTimeWorkJudgment) judgeClass(class *ast.Node) {
	if ast.HasSyntacticModifier(class, ast.ModifierFlagsAmbient) {
		return
	}
	for _, decorator := range class.Decorators() {
		judgment.report(decorator, noLoadTimeWorkDecorator, nil)
	}
	if extended := ast.GetClassExtendsHeritageElement(class); extended != nil {
		judgment.judgeRunning(extended.AsExpressionWithTypeArguments().Expression)
	}
	for _, member := range class.Members() {
		judgment.judgeClassMember(member)
	}
}

// judgeClassMember judges what one member of a class runs when the class is defined.
func (judgment *noLoadTimeWorkJudgment) judgeClassMember(member *ast.Node) {
	if member.Kind == ast.KindClassStaticBlockDeclaration {
		judgment.report(member, noLoadTimeWorkStaticBlock, nil)
		return
	}
	for _, decorator := range member.Decorators() {
		judgment.report(decorator, noLoadTimeWorkDecorator, nil)
	}
	if ast.IsFunctionLike(member) {
		for _, parameter := range member.Parameters() {
			for _, decorator := range parameter.Decorators() {
				judgment.report(decorator, noLoadTimeWorkDecorator, nil)
			}
		}
	}
	judgment.judgeComputedName(member.Name())
	if member.Kind == ast.KindPropertyDeclaration && ast.HasStaticModifier(member) {
		judgment.judgeWith(noLoadTimeWorkStaticField, member.Initializer())
	}
}

// judgeComputedName judges a computed name's expression, which runs when its object or class is made.
func (judgment *noLoadTimeWorkJudgment) judgeComputedName(name *ast.Node) {
	if name == nil || name.Kind != ast.KindComputedPropertyName {
		return
	}
	judgment.judgeWith(noLoadTimeWorkComputedKey, name.Expression())
}

// judgeWith judges node with each call it refuses reported under id.
func (judgment *noLoadTimeWorkJudgment) judgeWith(id string, node *ast.Node) {
	outer := judgment.refusedCallId
	judgment.refusedCallId = id
	judgment.judgeRunning(node)
	judgment.refusedCallId = outer
}

// judgeRunning judges an expression, or a declaration list, that runs when the module loads: every call and `new` in
// it but those the rule admits, every write, `await`, tagged template and element, and each class it defines. A
// function's body and its parameters run only when it is called, and a type runs never.
func (judgment *noLoadTimeWorkJudgment) judgeRunning(node *ast.Node) {
	if node == nil || ast.IsTypeNode(node) {
		return
	}
	switch node.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		return
	case ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
		judgment.judgeComputedName(node.Name())
		return
	case ast.KindClassExpression:
		judgment.judgeClass(node)
		return
	case ast.KindComputedPropertyName:
		judgment.judgeComputedName(node)
		return
	case ast.KindCallExpression:
		if !judgment.isAdmittedCall(node) {
			judgment.report(node, judgment.refusedCallId, nil)
			return
		}
	case ast.KindNewExpression:
		judgment.judgeNew(node)
		return
	case ast.KindTaggedTemplateExpression, ast.KindJsxElement, ast.KindJsxSelfClosingElement, ast.KindJsxFragment:
		// A tagged template calls its tag, and an element calls the JSX factory.
		judgment.report(node, judgment.refusedCallId, nil)
		return
	case ast.KindAwaitExpression:
		judgment.report(node, noLoadTimeWorkAwait, nil)
		return
	case ast.KindBinaryExpression:
		if ast.IsAssignmentOperator(node.AsBinaryExpression().OperatorToken.Kind) {
			judgment.report(node, judgment.assignmentIdOf(node.AsBinaryExpression().Left), nil)
			return
		}
	case ast.KindPrefixUnaryExpression, ast.KindPostfixUnaryExpression, ast.KindDeleteExpression:
		if updated := noLoadTimeWorkUpdated(node); updated != nil {
			judgment.report(node, judgment.assignmentIdOf(updated), nil)
			return
		}
	}
	node.ForEachChild(func(child *ast.Node) bool {
		judgment.judgeRunning(child)
		return false
	})
}

// judgeNew admits an Api function constructor and a Map, Set, WeakMap or WeakSet of literal entries, judging what
// their arguments run, and refuses every other `new`.
func (judgment *noLoadTimeWorkJudgment) judgeNew(construction *ast.Node) {
	if judgment.isApiFunctionConstruction(construction) {
		for _, argument := range construction.Arguments() {
			judgment.judgeRunning(argument)
		}
		return
	}
	collection := judgment.collectionOf(construction)
	if collection == "" {
		judgment.report(construction, judgment.refusedCallId, nil)
		return
	}
	arguments := construction.Arguments()
	if len(arguments) == 0 {
		return
	}
	entries := ast.SkipOuterExpressions(arguments[0], ast.OEKAll)
	if len(arguments) == 1 && entries.Kind == ast.KindArrayLiteralExpression &&
		!slices.ContainsFunc(entries.Elements(), func(element *ast.Node) bool {
			return element.Kind == ast.KindSpreadElement
		}) {
		judgment.judgeRunning(entries)
		return
	}
	judgment.report(construction, noLoadTimeWorkFilledCollection, map[string]string{"collection": collection})
}

// isAdmittedCall says whether a call only declares: one of Nexus's Schema builders, one of React's or Next's declaring
// functions, a call whose declared return type is a declaration, a symbol or a frozen literal of the default
// library's, or a call of a function proven to do nothing but answer its parameter or undefined.
func (judgment *noLoadTimeWorkJudgment) isAdmittedCall(call *ast.Node) bool {
	if call.Expression().Kind == ast.KindImportKeyword {
		return false
	}
	return judgment.isSchemaBuilder(call) || judgment.isPackageDeclaring(call) || judgment.answersDeclaration(call) ||
		judgment.isLibraryDeclaring(call) ||
		judgment.noOperationFunctionOf(ast.SkipOuterExpressions(call.Expression(), ast.OEKAll)) != nil
}

// answersDeclaration says whether a call's resolved signature declares, in a return type written on its declaration
// and never one inferred from a body, a declaration: a class carrying the declaration marker on its own `implements`
// list or up its `extends` chain, or an interface extending the marker, read by symbol through the identity
// nexus/consistency-require-constant-casing reads it by (type_checking.DeclarationMarker). The type is trusted, as
// every contract marker is, and the helper's own module is judged by this rule like any other.
func (judgment *noLoadTimeWorkJudgment) answersDeclaration(call *ast.Node) bool {
	signature := judgment.ruleContext.TypeChecker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || !ast.IsFunctionLike(signature.Declaration()) {
		return false
	}
	declared := signature.Declaration().Type()
	if declared == nil {
		return false
	}
	answered := judgment.ruleContext.TypeChecker.GetTypeFromTypeNode(declared)
	if answered == nil || answered.Symbol() == nil {
		return false
	}
	return slices.ContainsFunc(answered.Symbol().Declarations(), func(declaration *ast.Node) bool {
		return judgment.carriesDeclarationMarker(declaration, 0)
	})
}

// carriesDeclarationMarker says whether a class or an interface carries the declaration marker: a class whose own
// `implements` list names it, or whose base class carries it, and an interface whose `extends` list names it, or names
// an interface that carries it, each found by symbol, within noLoadTimeWorkMarkerDepth steps.
func (judgment *noLoadTimeWorkJudgment) carriesDeclarationMarker(declaration *ast.Node, depth int) bool {
	if depth >= noLoadTimeWorkMarkerDepth {
		return false
	}
	switch declaration.Kind {
	case ast.KindClassDeclaration, ast.KindClassExpression:
		if judgment.markers.Implements(declaration, type_checking.DeclarationMarker) {
			return true
		}
		extended := ast.GetClassExtendsHeritageElement(declaration)
		if extended == nil {
			return false
		}
		return judgment.namesMarkedDeclaration(extended.AsExpressionWithTypeArguments().Expression, depth)
	case ast.KindInterfaceDeclaration:
		clauses := declaration.AsInterfaceDeclaration().HeritageClauses
		if clauses == nil {
			return false
		}
		for _, clause := range clauses.Nodes {
			if clause.AsHeritageClause().Types == nil {
				continue
			}
			for _, extended := range clause.AsHeritageClause().Types.Nodes {
				name := noLoadTimeWorkHeritageName(extended)
				if name == nil {
					continue
				}
				if judgment.markers.Names(name, type_checking.DeclarationMarker) ||
					judgment.namesMarkedDeclaration(name, depth) {
					return true
				}
			}
		}
	}
	return false
}

// noLoadTimeWorkHeritageName is the name one entry of a heritage clause is written with, which the parser keeps as a
// type reference or as an expression with type arguments, or nil.
func noLoadTimeWorkHeritageName(entry *ast.Node) *ast.Node {
	switch entry.Kind {
	case ast.KindTypeReference:
		return entry.AsTypeReferenceNode().TypeName
	case ast.KindExpressionWithTypeArguments:
		return entry.Expression()
	}
	return nil
}

// namesMarkedDeclaration says whether a name in a heritage clause resolves to a class or interface carrying the
// declaration marker, one step further up.
func (judgment *noLoadTimeWorkJudgment) namesMarkedDeclaration(name *ast.Node, depth int) bool {
	symbol := judgment.symbolOf(ast.SkipOuterExpressions(name, ast.OEKAll))
	if symbol == nil {
		return false
	}
	return slices.ContainsFunc(symbol.Declarations(), func(declaration *ast.Node) bool {
		return judgment.carriesDeclarationMarker(declaration, depth+1)
	})
}

// isLibraryDeclaring says whether a call is one of the default library's that only declares a value: `Symbol(...)`
// or `Symbol.for(...)` given a string literal, which make an identity, and `Object.freeze(...)` of an object or array
// literal, which touches nothing but the fresh value, whose contents the walk judges. Each is known by the symbols
// its callee resolves to in the default library.
func (judgment *noLoadTimeWorkJudgment) isLibraryDeclaring(call *ast.Node) bool {
	callee := ast.SkipOuterExpressions(call.Expression(), ast.OEKAll)
	arguments := call.Arguments()
	switch {
	case judgment.isLibraryGlobal(callee, "Symbol", ""), judgment.isLibraryGlobal(callee, "Symbol", "for"):
		return len(arguments) == 1 && ast.IsStringLiteralLike(ast.SkipOuterExpressions(arguments[0], ast.OEKAll))
	case judgment.isLibraryGlobal(callee, "Object", "freeze"):
		if len(arguments) != 1 {
			return false
		}
		frozen := ast.SkipOuterExpressions(arguments[0], ast.OEKAll)
		return frozen.Kind == ast.KindObjectLiteralExpression || frozen.Kind == ast.KindArrayLiteralExpression
	}
	return false
}

// isLibraryGlobal says whether callee is the default library's global of that name, or its member of that name when
// member is given, each by the symbol it resolves to.
func (judgment *noLoadTimeWorkJudgment) isLibraryGlobal(callee *ast.Node, global string, member string) bool {
	named := callee
	if member != "" {
		if callee.Kind != ast.KindPropertyAccessExpression ||
			callee.AsPropertyAccessExpression().Name().Text() != member ||
			!rule.IsSymbolFromDefaultLibrary(judgment.program, judgment.symbolOf(callee)) {
			return false
		}
		named = ast.SkipOuterExpressions(callee.Expression(), ast.OEKAll)
	}
	return named.Kind == ast.KindIdentifier && named.Text() == global &&
		rule.IsSymbolFromDefaultLibrary(judgment.program, judgment.symbolOf(named))
}

// isSchemaBuilder says whether a call is one of Nexus's Schema builders, by the declaration the checker resolves it
// to: a function Nexus's Schema module declares, `Schema.object(...)`, or a member a schema class or interface of
// Nexus's schema folder declares, a method or a function-typed property, whose call answers a schema (isSchemaType):
// `.optional()`, `.merge(...)`, `.in([...])`. A member answering anything else, `.parse(value)` or
// `.validate(value)`, does the schema's work, and is refused.
func (judgment *noLoadTimeWorkJudgment) isSchemaBuilder(call *ast.Node) bool {
	signature := judgment.ruleContext.TypeChecker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return false
	}
	declaration := signature.Declaration()
	if declaration.Kind == ast.KindFunctionDeclaration &&
		mapped_module.IsDeclaredIn(judgment.program, noLoadTimeWorkSchemaModule, declaration) {
		return true
	}
	if !judgment.isInSchemaFolder(declaration) {
		return false
	}
	return judgment.isSchemaType(judgment.ruleContext.TypeChecker.GetTypeAtLocation(call))
}

// isSchemaType says whether a type is a schema: a class or interface Nexus's schema folder declares, or an
// intersection of them, `this & BaseSchema<...>`. A union is refused, since a value that may be something else is
// no schema a declaration made.
func (judgment *noLoadTimeWorkJudgment) isSchemaType(answered *checker.Type) bool {
	if answered == nil {
		return false
	}
	if answered.Flags()&checker.TypeFlagsIntersection != 0 {
		constituents := answered.Types()
		return len(constituents) > 0 && !slices.ContainsFunc(constituents, func(constituent *checker.Type) bool {
			return !judgment.isSchemaType(constituent)
		})
	}
	if answered.Symbol() == nil {
		return false
	}
	return slices.ContainsFunc(answered.Symbol().Declarations(), func(answeredDeclaration *ast.Node) bool {
		return (answeredDeclaration.Kind == ast.KindClassDeclaration ||
			answeredDeclaration.Kind == ast.KindInterfaceDeclaration) && judgment.isInSchemaFolder(answeredDeclaration)
	})
}

// isInSchemaFolder says whether a declaration sits in a module of Nexus's schema folder, by the name the program's
// `paths` import its file as.
func (judgment *noLoadTimeWorkJudgment) isInSchemaFolder(declaration *ast.Node) bool {
	file := ast.GetSourceFileOfNode(declaration)
	if file == nil {
		return false
	}
	_, mapped := mapped_module.NameOf(judgment.program.Options(), judgment.program.GetCurrentDirectory(),
		judgment.program.UseCaseSensitiveFileNames(), noLoadTimeWorkSchemaFolder, file.FileName().AsString())
	return mapped
}

// isPackageDeclaring says whether a call is one of noLoadTimeWorkPackagesDeclaring, React's `memo`, `forwardRef` or
// `createContext` or Next's `dynamic`, by the function declaration the checker resolves it to, named so in a file of
// that package's installed types.
func (judgment *noLoadTimeWorkJudgment) isPackageDeclaring(call *ast.Node) bool {
	signature := judgment.ruleContext.TypeChecker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return false
	}
	declaration := signature.Declaration()
	name := declaration.Name()
	if declaration.Kind != ast.KindFunctionDeclaration || name == nil {
		return false
	}
	file := ast.GetSourceFileOfNode(declaration)
	return slices.ContainsFunc(noLoadTimeWorkPackagesDeclaring, func(declaring noLoadTimeWorkPackageDeclaring) bool {
		return slices.Contains(declaring.functions, name.Text()) &&
			slices.ContainsFunc(declaring.packages, func(packageName string) bool {
				return rule.IsFileOfPackage(judgment.program, file, packageName)
			})
	})
}

// isApiFunctionConstruction says whether a `new` makes one of Nexus's four Api functions: the class it names, by
// symbol through any alias, is the class of that name declared in its own module of Nexus's api folder.
func (judgment *noLoadTimeWorkJudgment) isApiFunctionConstruction(construction *ast.Node) bool {
	symbol := judgment.symbolOf(ast.SkipOuterExpressions(construction.Expression(), ast.OEKAll))
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		name := declaration.Name()
		if declaration.Kind != ast.KindClassDeclaration || name == nil ||
			!slices.Contains(noLoadTimeWorkApiFunctionClasses, name.Text()) {
			continue
		}
		if mapped_module.IsDeclaredIn(judgment.program, noLoadTimeWorkApiFolder+name.Text(), declaration) {
			return true
		}
	}
	return false
}

// collectionOf is the name of the default library's Map, Set, WeakMap or WeakSet a `new` makes, by symbol, and empty
// for any other.
func (judgment *noLoadTimeWorkJudgment) collectionOf(construction *ast.Node) string {
	constructed := ast.SkipOuterExpressions(construction.Expression(), ast.OEKAll)
	if constructed.Kind != ast.KindIdentifier || !slices.Contains(noLoadTimeWorkCollections, constructed.Text()) {
		return ""
	}
	if !rule.IsSymbolFromDefaultLibrary(judgment.program, judgment.symbolOf(constructed)) {
		return ""
	}
	return constructed.Text()
}

// symbolOf is the symbol a name or a member read names, followed through any alias.
func (judgment *noLoadTimeWorkJudgment) symbolOf(expression *ast.Node) *ast.Symbol {
	named := expression
	switch expression.Kind {
	case ast.KindPropertyAccessExpression:
		named = expression.AsPropertyAccessExpression().Name()
	case ast.KindQualifiedName:
		named = expression.AsQualifiedName().Right
	}
	if named.Kind != ast.KindIdentifier {
		return nil
	}
	typeChecker := judgment.ruleContext.TypeChecker
	symbol := typeChecker.GetSymbolAtLocation(named)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	return symbol
}

// noOperationFunctionOf is the function callee evaluates to when that function is proven a no-op
// (isNoOperationFunction), and nil otherwise. A name or a member read is the function its symbol declares, read through
// the checker; a call is the function a proven no-op answers, so `objectKeyList<T>()([...])` calls the function
// objectKeyList returns.
func (judgment *noLoadTimeWorkJudgment) noOperationFunctionOf(callee *ast.Node) *ast.Node {
	if callee.Kind == ast.KindCallExpression {
		called := judgment.noOperationFunctionOf(ast.SkipOuterExpressions(callee.Expression(), ast.OEKAll))
		if called == nil {
			return nil
		}
		answered := noLoadTimeWorkAnswered(called)
		if answered == nil || !ast.IsFunctionExpressionOrArrowFunction(answered) {
			return nil
		}
		return answered
	}
	if callee.Kind != ast.KindIdentifier && callee.Kind != ast.KindPropertyAccessExpression {
		return nil
	}
	symbol := judgment.symbolOf(callee)
	if symbol == nil {
		return nil
	}
	for _, declaration := range symbol.Declarations() {
		function := noLoadTimeWorkImplementation(declaration)
		if function != nil && judgment.isNoOperationFunction(function) {
			return function
		}
	}
	return nil
}

// noLoadTimeWorkImplementation is the function a declaration gives its name, with the body that runs: a function or
// method declared with one, or a const, property or member holding a function expression or an arrow. An overload's
// signature and a declaration file's function have no body to read, and are nil.
func noLoadTimeWorkImplementation(declaration *ast.Node) *ast.Node {
	switch declaration.Kind {
	case ast.KindFunctionDeclaration, ast.KindMethodDeclaration:
		if declaration.Body() == nil {
			return nil
		}
		return declaration
	case ast.KindVariableDeclaration, ast.KindPropertyAssignment, ast.KindPropertyDeclaration:
		initializer := declaration.Initializer()
		if initializer == nil {
			return nil
		}
		initializer = ast.SkipOuterExpressions(initializer, ast.OEKAll)
		if !ast.IsFunctionExpressionOrArrowFunction(initializer) {
			return nil
		}
		return initializer
	}
	return nil
}

// isNoOperationFunction says whether calling a function does no work: neither async nor a generator, its parameters
// plain names with no default, and its body nothing but one answer that is one of its parameters, `undefined`,
// `void 0`, or another function proven the same way, or no statement at all.
func (judgment *noLoadTimeWorkJudgment) isNoOperationFunction(function *ast.Node) bool {
	if proven, read := judgment.noOperationFunctions[function]; read {
		return proven
	}
	// Refused while it is read, so a function answering itself ends the proof rather than the stack.
	judgment.noOperationFunctions[function] = false
	proven := judgment.provesNoOperation(function)
	judgment.noOperationFunctions[function] = proven
	return proven
}

// provesNoOperation is isNoOperationFunction's proof, read once per function.
func (judgment *noLoadTimeWorkJudgment) provesNoOperation(function *ast.Node) bool {
	if ast.GetFunctionFlags(function)&(ast.FunctionFlagsAsync|ast.FunctionFlagsGenerator) != 0 {
		return false
	}
	for _, parameter := range function.Parameters() {
		if parameter.Name().Kind != ast.KindIdentifier || parameter.Initializer() != nil {
			return false
		}
	}
	body := function.Body()
	if body == nil {
		return false
	}
	if body.Kind == ast.KindBlock && len(body.Statements()) == 0 {
		return true
	}
	if body.Kind == ast.KindBlock && (len(body.Statements()) != 1 ||
		body.Statements()[0].Kind != ast.KindReturnStatement) {
		return false
	}
	answered := noLoadTimeWorkAnswered(function)
	if answered == nil {
		return true
	}
	switch answered.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		return judgment.isNoOperationFunction(answered)
	case ast.KindVoidExpression:
		return ast.SkipParentheses(answered.Expression()).Kind == ast.KindNumericLiteral
	case ast.KindIdentifier:
		typeChecker := judgment.ruleContext.TypeChecker
		symbol := typeChecker.GetSymbolAtLocation(answered)
		if symbol == nil {
			return false
		}
		if typeChecker.IsUndefinedSymbol(symbol) {
			return true
		}
		return slices.ContainsFunc(function.Parameters(), func(parameter *ast.Node) bool {
			return typeChecker.GetSymbolOfDeclaration(parameter) == symbol
		})
	}
	return false
}

// noLoadTimeWorkAnswered is what a function's body answers with its outer parentheses and assertions read through:
// an arrow's expression, or the expression of a block's one return, and nil for a body that answers nothing.
func noLoadTimeWorkAnswered(function *ast.Node) *ast.Node {
	body := function.Body()
	if body == nil {
		return nil
	}
	if body.Kind != ast.KindBlock {
		return ast.SkipOuterExpressions(body, ast.OEKAll)
	}
	statements := body.Statements()
	if len(statements) != 1 || statements[0].Kind != ast.KindReturnStatement {
		return nil
	}
	answered := statements[0].Expression()
	if answered == nil {
		return nil
	}
	return ast.SkipOuterExpressions(answered, ast.OEKAll)
}
