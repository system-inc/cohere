package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// rawJsonJudgment is one file's state: which of nexus's JSON modules the program has, and which calls that module has,
// each read of the program on the first use of a call off a name spelled `JSON`, since most files have none.
type rawJsonJudgment struct {
	ruleContext rule.Context
	program     rule.Program
	// modulePaths are where the program's `paths` map each of rawJsonModules' names, by the same index, each without
	// an extension, and empty for a name they don't map.
	modulePaths [][]string
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
	// programRead, module and moduleFiles are whether the program was read yet, the module it has, nil when it has
	// none, and the program's files that module's name maps to.
	programRead bool
	module      *rawJsonModule
	moduleFiles []*ast.SourceFile
	// membersRead and members are whether the module's calls were read yet, and the ones it has, nil when it has none
	// of its memberSets whole.
	membersRead bool
	members     *rawJsonMembers
	// globals are the global symbols asked about so far.
	globals *globalSymbols
}

// newRawJsonJudgment is a file's judgment, with where the program's `paths` map each module's name. Which module the
// program has is read later, on the first use that needs it.
func newRawJsonJudgment(ruleContext rule.Context, program rule.Program) *rawJsonJudgment {
	modulePaths := make([][]string, len(rawJsonModules))
	for index, module := range rawJsonModules {
		modulePaths[index] = mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), module.name)
	}
	return &rawJsonJudgment{
		ruleContext:   ruleContext,
		program:       program,
		modulePaths:   modulePaths,
		caseSensitive: program.UseCaseSensitiveFileNames(),
		globals:       newGlobalSymbols(),
	}
}

// isModuleFile says whether a file is the file of the program's module, the one place its JSON text is written and
// read through `JSON`. The program is read only for a file one of the modules' names maps to, and where it has both,
// the older module's file is not the program's.
func (judgment *rawJsonJudgment) isModuleFile(fileName string) bool {
	for index := range rawJsonModules {
		if mapped_module.IsFile(judgment.modulePaths[index], judgment.caseSensitive, fileName) {
			return judgment.programsModule() == &rawJsonModules[index]
		}
	}
	return false
}

// programsModule is the module the program has, read once for the file: the first of rawJsonModules whose name the
// program's `paths` map to a file in the program, so the newer wins where a program has both. It is the rule's one
// gate: which calls the module exports names them in the message and never decides whether a file is judged. Nil when
// the program has neither.
func (judgment *rawJsonJudgment) programsModule() *rawJsonModule {
	if judgment.programRead {
		return judgment.module
	}
	judgment.programRead = true
	for index := range rawJsonModules {
		moduleFiles := mapped_module.Files(judgment.program, judgment.modulePaths[index])
		if len(moduleFiles) > 0 {
			judgment.module = &rawJsonModules[index]
			judgment.moduleFiles = moduleFiles
			return judgment.module
		}
	}
	return nil
}

// programsMembers are the calls of the program's module the message names, read once for the file: the first of its
// memberSets it has whole, read through the checker by name, so the newer spelling wins where it has both. A module
// with a door has them as members of the value its files export by the door's name, and one without exports each as a
// value of its own. Nil when it has none whole, or the program has no module.
func (judgment *rawJsonJudgment) programsMembers() *rawJsonMembers {
	if judgment.membersRead {
		return judgment.members
	}
	judgment.membersRead = true
	module := judgment.programsModule()
	if module == nil {
		return nil
	}
	typeChecker := judgment.ruleContext.TypeChecker
	for index := range module.memberSets {
		members := &module.memberSets[index]
		has := false
		if module.door != "" {
			has = moduleFilesExport(typeChecker, judgment.moduleFiles, module.door,
				[]string{members.write, members.read, members.readOrThrow})
		} else {
			has = moduleFilesExport(typeChecker, judgment.moduleFiles, members.read, nil) &&
				moduleFilesExport(typeChecker, judgment.moduleFiles, members.readOrThrow, nil)
		}
		if has {
			judgment.members = members
			return members
		}
	}
	return nil
}

// checkPropertyAccess reports `JSON.parse` and `JSON.stringify`, read with `?.` or off `globalThis` as well.
func (judgment *rawJsonJudgment) checkPropertyAccess(node *ast.Node) {
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier || !isRawJsonCall(name.Text()) {
		return
	}
	if judgment.isJsonGlobal(node.AsPropertyAccessExpression().Expression) {
		judgment.report(node, name.Text())
	}
}

// checkElementAccess reports `JSON['parse']` and `JSON['stringify']`, a key written as a string. A computed key names
// no property the rule can read.
func (judgment *rawJsonJudgment) checkElementAccess(node *ast.Node) {
	access := node.AsElementAccessExpression()
	if access.ArgumentExpression == nil || !ast.IsStringLiteralLike(access.ArgumentExpression) ||
		!isRawJsonCall(access.ArgumentExpression.Text()) {
		return
	}
	if judgment.isJsonGlobal(access.Expression) {
		judgment.report(node, access.ArgumentExpression.Text())
	}
}

// checkBindingPattern reports each element of a declared pattern that takes `parse` or `stringify` from `JSON`: the
// pattern of a variable, a parameter or a nested element whose initializer is the global.
func (judgment *rawJsonJudgment) checkBindingPattern(node *ast.Node) {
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
			// A rest element takes every property but none by name, and each lands in an object, not a call.
			continue
		}
		key := binding.PropertyName
		if key == nil {
			key = binding.Name()
		}
		if property := rawJsonPatternKey(key); property != "" && judgment.isJsonGlobal(initializer) {
			judgment.report(element, property)
		}
	}
}

// checkAssignmentPattern reports each member of an assigned pattern, `({ parse } = JSON)`, that takes `parse` or
// `stringify`. The parser reads an assignment's pattern as an object literal, so only one on the left of an `=` is a
// pattern.
func (judgment *rawJsonJudgment) checkAssignmentPattern(node *ast.Node) {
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
		if property := rawJsonPatternKey(key); property != "" && judgment.isJsonGlobal(assignment.Right) {
			judgment.report(member, property)
		}
	}
}

// isRawJsonCall says whether a property of `JSON` is one of the two calls the rule reports.
func isRawJsonCall(property string) bool {
	return property == rawJsonParse || property == rawJsonStringify
}

// rawJsonPatternKey is the call a pattern's key names, `parse` or `stringify`, written as a name, a string, or a
// computed string, and empty for any other key.
func rawJsonPatternKey(key *ast.Node) string {
	if key == nil {
		return ""
	}
	written := key
	if key.Kind == ast.KindComputedPropertyName {
		written = key.AsComputedPropertyName().Expression
	}
	if written.Kind != ast.KindIdentifier && !ast.IsStringLiteralLike(written) {
		return ""
	}
	if !isRawJsonCall(written.Text()) {
		return ""
	}
	return written.Text()
}

// isJsonGlobal says whether an expression, through parentheses, is the global `JSON` in a program that has one of
// nexus's JSON modules. The name is compared before the checker is asked anything.
func (judgment *rawJsonJudgment) isJsonGlobal(expression *ast.Node) bool {
	nameNode := globalNameNode(ast.SkipParentheses(expression), rawJsonGlobal)
	if nameNode == nil || judgment.programsModule() == nil {
		return false
	}
	return judgment.globals.isGlobal(judgment.ruleContext, nameNode, rawJsonGlobal)
}

// report reports one use of `JSON.parse` or `JSON.stringify` on node, naming the program's module and, where it has
// them, the calls to make, with no fix: see CorrectnessNoRawJson for why. isJsonGlobal has found the module first.
func (judgment *rawJsonJudgment) report(node *ast.Node, property string) {
	module := judgment.programsModule()
	members := judgment.programsMembers()
	if property == rawJsonParse {
		judgment.ruleContext.ReportNode(node, rule.Message{
			Id:          rawJsonParseText.Id,
			Description: rawJsonParseDescription(module, members),
		})
		return
	}
	description := rawJsonStringifyText.Render(map[string]string{"module": module.name},
		rawJsonStringifyThroughModule)
	if members != nil && members.write != "" {
		description = rawJsonStringifyText.Render(map[string]string{
			"module": module.name,
			"write":  members.write,
		}, rawJsonStringifyThroughMembers)
	}
	judgment.ruleContext.ReportNode(node, rule.Message{Id: rawJsonStringifyText.Id, Description: description})
}

// rawJsonParseDescription is a parse's message in a program on module: its door's members, its functions, or the
// module alone where it has neither whole.
func rawJsonParseDescription(module *rawJsonModule, members *rawJsonMembers) string {
	if members == nil {
		return rawJsonParseText.Render(map[string]string{"module": module.name}, rawJsonParseThroughModule)
	}
	through := rawJsonParseThroughMembers
	if module.door == "" {
		through = rawJsonParseThroughFunctions
	}
	return rawJsonParseText.Render(map[string]string{
		"module":      module.name,
		"read":        members.read,
		"readOrThrow": members.readOrThrow,
	}, through)
}
