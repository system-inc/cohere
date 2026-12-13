package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// jsonDecodeCapabilityJudgment is one file's state: which of nexus's JSON modules the program has, read of the program
// on the first use of a `parse` off a name spelled `JSON`, since most files have none.
type jsonDecodeCapabilityJudgment struct {
	ruleContext rule.Context
	program     rule.Program
	// modulePaths are where the program's `paths` map each of jsonDecodeModules' names, by the same index, each
	// without an extension, and empty for a name they don't map.
	modulePaths [][]string
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
	// programRead and module are whether the program was read yet, and the module it has, nil when it has none.
	programRead bool
	module      *jsonDecodeModule
	// globals are the global symbols asked about so far.
	globals *globalSymbols
}

// newJsonDecodeCapabilityJudgment is a file's judgment, with where the program's `paths` map each module's name. Which
// module the program has is read later, on the first use that needs it.
func newJsonDecodeCapabilityJudgment(ruleContext rule.Context, program rule.Program) *jsonDecodeCapabilityJudgment {
	modulePaths := make([][]string, len(jsonDecodeModules))
	for index, module := range jsonDecodeModules {
		modulePaths[index] = mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), module.name)
	}
	return &jsonDecodeCapabilityJudgment{
		ruleContext:   ruleContext,
		program:       program,
		modulePaths:   modulePaths,
		caseSensitive: program.UseCaseSensitiveFileNames(),
		globals:       newGlobalSymbols(),
	}
}

// isProgramsModuleFile says whether a file is the file of the module the program has, the one place its JSON text
// enters through `JSON.parse`. The program is read only for a file one of the modules' names maps to.
func (judgment *jsonDecodeCapabilityJudgment) isProgramsModuleFile(fileName string) bool {
	for index := range jsonDecodeModules {
		if mapped_module.IsFile(judgment.modulePaths[index], judgment.caseSensitive, fileName) {
			return judgment.programsModule() == &jsonDecodeModules[index]
		}
	}
	return false
}

// programsModule is the module the program has, read once for the file: the first of jsonDecodeModules whose files
// export both its calls as values, read through the checker by name, so the newer wins where a program has both. Nil
// when it has neither.
func (judgment *jsonDecodeCapabilityJudgment) programsModule() *jsonDecodeModule {
	if judgment.programRead {
		return judgment.module
	}
	judgment.programRead = true
	typeChecker := judgment.ruleContext.TypeChecker
	for index := range jsonDecodeModules {
		module := &jsonDecodeModules[index]
		moduleFiles := mapped_module.Files(judgment.program, judgment.modulePaths[index])
		if moduleFilesExport(typeChecker, moduleFiles, module.decode, nil) &&
			moduleFilesExport(typeChecker, moduleFiles, module.decodeOrThrow, nil) {
			judgment.module = module
			return module
		}
	}
	return nil
}

// checkPropertyAccess reports `JSON.parse`, `JSON?.parse` and `globalThis.JSON.parse`.
func (judgment *jsonDecodeCapabilityJudgment) checkPropertyAccess(node *ast.Node) {
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier || name.Text() != jsonParseProperty {
		return
	}
	if judgment.isJsonGlobal(node.AsPropertyAccessExpression().Expression) {
		judgment.report(node)
	}
}

// checkElementAccess reports `JSON['parse']`, a key written as a string. A computed key names no property the rule
// can read.
func (judgment *jsonDecodeCapabilityJudgment) checkElementAccess(node *ast.Node) {
	access := node.AsElementAccessExpression()
	if access.ArgumentExpression == nil || !ast.IsStringLiteralLike(access.ArgumentExpression) ||
		access.ArgumentExpression.Text() != jsonParseProperty {
		return
	}
	if judgment.isJsonGlobal(access.Expression) {
		judgment.report(node)
	}
}

// checkBindingPattern reports each element of a declared pattern that takes `parse` from `JSON`: the pattern of a
// variable, a parameter or a nested element whose initializer is the global.
func (judgment *jsonDecodeCapabilityJudgment) checkBindingPattern(node *ast.Node) {
	parent := node.Parent
	if parent == nil || parent.Name() != node {
		return
	}
	switch parent.Kind {
	case ast.KindVariableDeclaration, ast.KindParameter, ast.KindBindingElement:
	default:
		return
	}
	initializer := parent.Initializer()
	if initializer == nil {
		return
	}
	for _, element := range node.AsBindingPattern().Elements.Nodes {
		binding := element.AsBindingElement()
		if binding.DotDotDotToken != nil {
			// A rest element takes every property but none by name, and `parse` lands in an object, not a call.
			continue
		}
		key := binding.PropertyName
		if key == nil {
			key = binding.Name()
		}
		if jsonPatternKeyIsParse(key) && judgment.isJsonGlobal(initializer) {
			judgment.report(element)
		}
	}
}

// checkAssignmentPattern reports each member of an assigned pattern, `({ parse } = JSON)`, that takes `parse`. The
// parser reads an assignment's pattern as an object literal, so only one on the left of an `=` is a pattern.
func (judgment *jsonDecodeCapabilityJudgment) checkAssignmentPattern(node *ast.Node) {
	parent := node.Parent
	if parent == nil || !ast.IsAssignmentExpression(parent, true) {
		return
	}
	assignment := parent.AsBinaryExpression()
	if assignment.Left != node {
		return
	}
	for _, member := range node.AsObjectLiteralExpression().Properties.Nodes {
		var key *ast.Node
		switch member.Kind {
		case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
			key = member.Name()
		default:
			continue
		}
		if jsonPatternKeyIsParse(key) && judgment.isJsonGlobal(assignment.Right) {
			judgment.report(member)
		}
	}
}

// jsonPatternKeyIsParse says whether a pattern's key names `parse`: written as a name, a string, or a computed string.
func jsonPatternKeyIsParse(key *ast.Node) bool {
	if key == nil {
		return false
	}
	written := key
	if key.Kind == ast.KindComputedPropertyName {
		written = key.AsComputedPropertyName().Expression
	}
	if written.Kind != ast.KindIdentifier && !ast.IsStringLiteralLike(written) {
		return false
	}
	return written.Text() == jsonParseProperty
}

// isJsonGlobal says whether an expression, through parentheses, is the global `JSON` in a program that has one of
// nexus's JSON modules. The name is compared before the checker is asked anything.
func (judgment *jsonDecodeCapabilityJudgment) isJsonGlobal(expression *ast.Node) bool {
	nameNode := globalNameNode(ast.SkipParentheses(expression), jsonParseGlobal)
	if nameNode == nil || judgment.programsModule() == nil {
		return false
	}
	return judgment.globals.isGlobal(judgment.ruleContext, nameNode, jsonParseGlobal)
}

// report reports one use of `JSON.parse` on node, naming the calls of the module the program has, with no fix: see
// CorrectnessRequireJsonDecode for why neither call is the same.
func (judgment *jsonDecodeCapabilityJudgment) report(node *ast.Node) {
	module := judgment.programsModule()
	judgment.ruleContext.ReportNode(node, rule.Message{
		Id: jsonParseText.Id,
		Description: jsonParseText.Render(map[string]string{
			"module":        module.name,
			"decode":        module.decode,
			"decodeOrThrow": module.decodeOrThrow,
		}),
	})
}
