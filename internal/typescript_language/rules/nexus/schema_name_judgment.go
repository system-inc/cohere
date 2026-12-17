package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// schemaNameJudgment is one file's state: nexus's schema types, read of the program on the first declaration the rule
// judges, since most files have none.
type schemaNameJudgment struct {
	ruleContext rule.Context
	// program is the rule's own, handed in by name so the rule declares what this reads of it: its `paths`, a
	// compiler option, and the files the modules' names map to.
	program rule.Program
	// programRead is whether the program was read yet.
	programRead bool
	// schemaInterface is `SchemaInterface<unknown>`, what every schema is assignable to, and outputType the type alias
	// a schema's value type names, each nil when the program's nexus doesn't export it. entities are the class
	// EntitySchema and the interface EntitySchemaInterface, whichever the program's nexus exports, the declarations
	// an entity's heritage reaches, and empty when it exports neither.
	schemaInterface *checker.Type
	entities        map[*ast.Symbol]bool
	outputType      *ast.Symbol
	// componentPropertiesTypes are the names of the types a component in the file takes as its properties, read
	// on the first output type the rule would report, and componentPropertiesRead whether they were.
	componentPropertiesTypes map[string]bool
	componentPropertiesRead  bool
}

// readProgram reads nexus's schema types once for the file.
func (judgment *schemaNameJudgment) readProgram() {
	if judgment.programRead {
		return
	}
	judgment.programRead = true
	typeChecker := judgment.ruleContext.TypeChecker
	program := judgment.program
	interfaceFiles := mapped_module.Files(
		program,
		mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), schemaInterfaceModule),
	)
	if declared := schemaModuleExport(typeChecker, interfaceFiles, schemaInterfaceName,
		ast.SymbolFlagsInterface); declared != nil {
		judgment.schemaInterface = schemaInterfaceOfUnknown(typeChecker, declared)
	}
	judgment.outputType = schemaModuleExport(typeChecker, interfaceFiles, schemaOutputTypeName,
		ast.SymbolFlagsTypeAlias)
	entityFiles := mapped_module.Files(
		program,
		mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), schemaEntityModule),
	)
	judgment.entities = map[*ast.Symbol]bool{}
	for name, flags := range map[string]ast.SymbolFlags{
		schemaEntityName:          ast.SymbolFlagsClass,
		schemaEntityInterfaceName: ast.SymbolFlagsInterface,
	} {
		if declared := schemaModuleExport(typeChecker, entityFiles, name, flags); declared != nil {
			judgment.entities[declared] = true
		}
	}
}

// schemaModuleExport is the declaration one of a module's files exports under name, through any alias, when it is
// of the kind flags names, and nil when none is.
func schemaModuleExport(
	typeChecker *checker.Checker,
	moduleFiles []*ast.SourceFile,
	name string,
	flags ast.SymbolFlags,
) *ast.Symbol {
	for _, moduleFile := range moduleFiles {
		module := typeChecker.GetSymbolOfDeclaration(moduleFile.AsNode())
		if module == nil {
			// A file that isn't a module exports nothing.
			continue
		}
		for _, exported := range typeChecker.GetExportsOfModule(module) {
			if exported.Name() != name {
				continue
			}
			declared := exported
			if exported.Flags()&ast.SymbolFlagsAlias != 0 {
				declared = checker.SkipAlias(exported, typeChecker)
			}
			if declared != nil && declared.Flags()&flags != 0 {
				return declared
			}
		}
	}
	return nil
}

// schemaInterfaceOfUnknown is the interface instantiated with `unknown` for each of its type parameters,
// `SchemaInterface<unknown>`, which a schema of any output is assignable to, since every member only hands out the
// schema's type. An interface with no type parameters is its own declared type.
func schemaInterfaceOfUnknown(typeChecker *checker.Checker, declared *ast.Symbol) *checker.Type {
	declaredType := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, declared)
	if declaredType == nil || declaredType.ObjectFlags()&checker.ObjectFlagsInterface == 0 {
		return nil
	}
	parameters := declaredType.AsInterfaceType().TypeParameters()
	if len(parameters) == 0 {
		return declaredType
	}
	unknowns := make([]*checker.Type, len(parameters))
	for index := range unknowns {
		unknowns[index] = typeChecker.GetUnknownType()
	}
	return checker.CheckerInstantiateType(typeChecker, declaredType, checker.NewTypeMapper(parameters, unknowns))
}

// checkVariables judges each const a module's top-level statement declares by a plain name.
func (judgment *schemaNameJudgment) checkVariables(node *ast.Node) {
	if node.Parent == nil || node.Parent.Kind != ast.KindSourceFile {
		// A variable inside a function or a block holds a schema for the code around it, and names none.
		return
	}
	declarationList := node.AsVariableStatement().DeclarationList
	if declarationList == nil || declarationList.Flags&ast.NodeFlagsBlockScoped != ast.NodeFlagsConst {
		// A `let`, a `var` or a `using` is no declaration of a schema.
		return
	}
	for _, declarationNode := range declarationList.AsVariableDeclarationList().Declarations.Nodes {
		name := declarationNode.AsVariableDeclaration().Name()
		if name == nil || name.Kind != ast.KindIdentifier {
			// A destructured binding takes parts of a value, and declares none.
			continue
		}
		judgment.judgeConst(name)
	}
}

// judgeConst reports a const's name where it doesn't end in what its type says it is.
func (judgment *schemaNameJudgment) judgeConst(name *ast.Node) {
	judgment.readProgram()
	if judgment.schemaInterface == nil && len(judgment.entities) == 0 {
		return
	}
	typeChecker := judgment.ruleContext.TypeChecker
	constType := typeChecker.GetTypeAtLocation(name)
	if constType == nil ||
		constType.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown|checker.TypeFlagsNever) != 0 {
		// A type the checker can't name says nothing of what the const holds.
		return
	}
	declared := name.Text()
	if len(judgment.entities) > 0 && isEntitySchemaType(typeChecker, constType, judgment.entities) {
		if !hasSchemaNameSuffix(declared, schemaEntityNameSuffix) {
			judgment.report(name, schemaNameEntityId)
		}
		return
	}
	if judgment.schemaInterface == nil {
		return
	}
	isSchema := checker.CheckerIsTypeAssignableTo(typeChecker, constType, judgment.schemaInterface)
	switch {
	case isSchema && len(judgment.entities) > 0 && hasSchemaNameSuffix(declared, schemaEntityNameSuffix):
		judgment.report(name, schemaNameNotEntityId)
	case isSchema && !hasSchemaNameSuffix(declared, schemaNameSuffix):
		judgment.report(name, schemaNameSchemaId)
	case !isSchema && hasSchemaNameSuffix(declared, schemaNameSuffix) &&
		!judgment.makesSchema(typeChecker, constType):
		judgment.report(name, schemaNameNotSchemaId)
	}
}

// makesSchema says whether a const's type is a function whose every call answers a schema, or none: its name says
// what it makes, `createSurveyValidationSchema`, as a function declaration's does, and the suffix still tells the
// truth. A function that may not be there, `(() => StringSchema) | undefined`, is read without the nullish part.
func (judgment *schemaNameJudgment) makesSchema(typeChecker *checker.Checker, constType *checker.Type) bool {
	signatures := typeChecker.GetSignaturesOfType(typeChecker.GetNonNullableType(constType), checker.SignatureKindCall)
	if len(signatures) == 0 {
		return false
	}
	for _, signature := range signatures {
		answer := typeChecker.GetNonNullableType(typeChecker.GetReturnTypeOfSignature(signature))
		if answer == nil || !checker.CheckerIsTypeAssignableTo(typeChecker, answer, judgment.schemaInterface) {
			return false
		}
	}
	return true
}

// isEntitySchemaType says whether a type is an instance of a class or interface whose declared heritage reaches one of
// entities, by each declaration's symbol: the bases the checker reads of a class's `extends` and an interface's, and
// the interfaces a class's `implements` clauses name, transitively. Members are never compared, so only what a class
// declares makes it an entity. Each class or interface is read once, so a chain the checker can't break ends.
func isEntitySchemaType(typeChecker *checker.Checker, candidate *checker.Type, entities map[*ast.Symbol]bool) bool {
	visited := map[*ast.Symbol]bool{}
	pending := []*checker.Type{candidate}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		declaration := schemaClassSymbol(current)
		if declaration == nil || visited[declaration] {
			continue
		}
		if entities[declaration] {
			return true
		}
		visited[declaration] = true
		if declaration.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) == 0 {
			continue
		}
		declaredType := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, declaration)
		if declaredType == nil ||
			declaredType.ObjectFlags()&(checker.ObjectFlagsClass|checker.ObjectFlagsInterface) == 0 {
			continue
		}
		pending = append(pending, checker.CheckerGetBaseTypes(typeChecker, declaredType)...)
		pending = append(pending, implementedTypes(typeChecker, declaration)...)
	}
	return false
}

// implementedTypes are the types a class's `implements` clauses name, over each of its declarations, which the
// checker's bases leave out, since a class inherits from what it extends and only promises what it implements.
func implementedTypes(typeChecker *checker.Checker, class *ast.Symbol) []*checker.Type {
	var implemented []*checker.Type
	for _, declaration := range class.Declarations() {
		if declaration.Kind != ast.KindClassDeclaration && declaration.Kind != ast.KindClassExpression {
			continue
		}
		heritageClauses := declaration.ClassLikeData().HeritageClauses
		if heritageClauses == nil {
			continue
		}
		for _, clause := range heritageClauses.Nodes {
			if clause.AsHeritageClause().Token != ast.KindImplementsKeyword {
				continue
			}
			for _, typeNode := range clause.AsHeritageClause().Types.Nodes {
				if named := checker.CheckerGetTypeFromTypeNode(typeChecker, typeNode); named != nil {
					implemented = append(implemented, named)
				}
			}
		}
	}
	return implemented
}

// schemaClassSymbol is the class or interface an object type is an instance of: a generic instance's target's
// symbol, or the type's own.
func schemaClassSymbol(instance *checker.Type) *ast.Symbol {
	if instance.Flags()&checker.TypeFlagsObject == 0 {
		return nil
	}
	if instance.ObjectFlags()&checker.ObjectFlagsReference != 0 && instance.Target() != nil {
		return instance.Target().Symbol()
	}
	return instance.Symbol()
}

// checkTypeAlias reports a type alias whose target is nexus's SchemaOutputType where its name doesn't end in `Type`.
func (judgment *schemaNameJudgment) checkTypeAlias(node *ast.Node) {
	alias := node.AsTypeAliasDeclaration()
	name := alias.Name()
	if name == nil || alias.Type == nil || hasSchemaNameSuffix(name.Text(), schemaOutputNameSuffix) {
		return
	}
	target := ast.SkipTypeParentheses(alias.Type)
	if target.Kind != ast.KindTypeReference {
		return
	}
	judgment.readProgram()
	if judgment.outputType == nil {
		return
	}
	typeChecker := judgment.ruleContext.TypeChecker
	referenced := typeChecker.GetSymbolAtLocation(target.AsTypeReferenceNode().TypeName)
	if referenced != nil && referenced.Flags()&ast.SymbolFlagsAlias != 0 {
		referenced = checker.SkipAlias(referenced, typeChecker)
	}
	if referenced == judgment.outputType && !judgment.isComponentPropertiesType(name.Text()) {
		judgment.report(name, schemaNameOutputTypeId)
	}
}

// isComponentPropertiesType says whether a type's name is one a component in the file takes as its properties,
// which structure/react-component-require-properties-type-suffix names `...Properties` and so owns (#4b337jk).
// The reading is the React rule's own, from the react shelf, and by name, as that rule judges a declaration:
// a file that can't hold a component has none.
func (judgment *schemaNameJudgment) isComponentPropertiesType(typeName string) bool {
	if !judgment.componentPropertiesRead {
		judgment.componentPropertiesRead = true
		judgment.componentPropertiesTypes = map[string]bool{}
		if react.IsComponentFileName(judgment.ruleContext.SourceFile.FileName().AsString()) {
			react.ForEachComponentPropertiesType(judgment.ruleContext, func(name string, _ *ast.Node) {
				judgment.componentPropertiesTypes[name] = true
			})
		}
	}
	return judgment.componentPropertiesTypes[typeName]
}

// hasSchemaNameSuffix says whether a name ends in a suffix after at least one character of its own.
func hasSchemaNameSuffix(name string, suffix string) bool {
	return len(name) > len(suffix) && strings.HasSuffix(name, suffix)
}

// report reports a name under one of the rule's messages.
func (judgment *schemaNameJudgment) report(name *ast.Node, id string) {
	judgment.ruleContext.ReportNode(name, rule.Message{
		Id:          id,
		Description: schemaNameTexts[id].Render(map[string]string{"name": name.Text()}),
	})
}
