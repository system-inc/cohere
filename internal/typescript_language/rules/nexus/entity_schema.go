package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// The names schemaFieldModule exports its entity builders under: the one that makes an entity, and the one that relates
// an entity to another, whose first parameter is a function returning the other.
const (
	entityBuilderName   = "entity"
	entityBelongsToName = "belongsTo"
)

// entityDeclarations are the declarations whose instances are entities, read off nexus's own builders: the classes
// `Schema.entity` returns, EntitySchema and StatusEntitySchema, and the interface a relation's target is typed as,
// EntitySchemaInterface, which an entity of another class declares. Only the builders are found by name, in the module
// every entity is declared through, so what they name can move to another file, take another name or hold other members
// and is still found. Empty when the program's nexus exports neither builder.
func entityDeclarations(program rule.Program, typeChecker *checker.Checker) map[*ast.Symbol]bool {
	declarations := map[*ast.Symbol]bool{}
	if entity := mapped_module.Export(program, typeChecker, schemaFieldModule, entityBuilderName,
		ast.SymbolFlagsFunction); entity != nil {
		for _, class := range classesReturned(typeChecker, entity) {
			declarations[class] = true
		}
	}
	if belongsTo := mapped_module.Export(program, typeChecker, schemaFieldModule, entityBelongsToName,
		ast.SymbolFlagsFunction); belongsTo != nil {
		for _, target := range relationTargets(typeChecker, belongsTo) {
			declarations[target] = true
		}
	}
	return declarations
}

// relationTargets are the classes and interfaces a relation's builder takes its target as, read through the function
// its target parameter is typed as, `() => EntitySchemaInterface`, off each of its signatures.
func relationTargets(typeChecker *checker.Checker, builder *ast.Symbol) []*ast.Symbol {
	builderType := checker.CheckerGetTypeOfSymbol(typeChecker, builder)
	if builderType == nil {
		return nil
	}
	var targets []*ast.Symbol
	for _, signature := range typeChecker.GetSignaturesOfType(builderType, checker.SignatureKindCall) {
		parameters := signature.Parameters()
		if len(parameters) == 0 {
			continue
		}
		parameterType := checker.CheckerGetTypeOfSymbol(typeChecker, parameters[0])
		if parameterType == nil {
			continue
		}
		for _, target := range typeChecker.GetSignaturesOfType(parameterType, checker.SignatureKindCall) {
			returned := typeChecker.GetReturnTypeOfSignature(target)
			if returned == nil {
				continue
			}
			if declaration := schemaClassSymbol(returned); declaration != nil {
				targets = append(targets, declaration)
			}
		}
	}
	return targets
}
