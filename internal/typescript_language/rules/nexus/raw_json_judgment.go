package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// rawJsonJudgment is one file's state: whether the program has nexus's JSON module, and which calls that module has,
// each read of the program on the first use of a call off a name spelled `JSON`, since most files have none.
type rawJsonJudgment struct {
	ruleContext rule.Context
	program     rule.Program
	// modulePaths are where the program's `paths` map jsonModule, each without an extension, and empty when they don't.
	modulePaths []string
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
	// programRead and moduleFiles are whether the program was read yet, and its files jsonModule maps to.
	programRead bool
	moduleFiles []*ast.SourceFile
	// membersRead and members are whether the module's calls were read yet, and the ones it has, nil when it has none
	// of rawJsonMemberSets whole.
	membersRead bool
	members     *rawJsonMembers
	// globals are the global symbols asked about so far.
	globals *globalSymbols
}

// newRawJsonJudgment is a file's judgment, with where the program's `paths` map the module's name. Whether the program
// has a file there is read later, on the first use that needs it.
func newRawJsonJudgment(ruleContext rule.Context, program rule.Program) *rawJsonJudgment {
	return &rawJsonJudgment{
		ruleContext:   ruleContext,
		program:       program,
		modulePaths:   mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), jsonModule),
		caseSensitive: program.UseCaseSensitiveFileNames(),
		globals:       newGlobalSymbols(),
	}
}

// isModuleFile says whether a file is the module's own, the one place the program's JSON text is written and read
// through `JSON`.
func (judgment *rawJsonJudgment) isModuleFile(fileName string) bool {
	return mapped_module.IsFile(judgment.modulePaths, judgment.caseSensitive, fileName)
}

// hasModule says whether the program's `paths` map the module's name to a file in the program, read once for the file.
// It is the rule's one gate: which calls the module exports names them in the message and never decides whether a file
// is judged.
func (judgment *rawJsonJudgment) hasModule() bool {
	if !judgment.programRead {
		judgment.programRead = true
		judgment.moduleFiles = mapped_module.Files(judgment.program, judgment.modulePaths)
	}
	return len(judgment.moduleFiles) > 0
}

// moduleMembers are the calls of the program's `Json` the message names, read once for the file: the first of
// rawJsonMemberSets it has whole, read through the checker by name, so the newer spelling wins where it has both. Nil
// when it has none whole.
func (judgment *rawJsonJudgment) moduleMembers() *rawJsonMembers {
	if judgment.membersRead {
		return judgment.members
	}
	judgment.membersRead = true
	for index := range rawJsonMemberSets {
		members := &rawJsonMemberSets[index]
		if moduleFilesExport(judgment.ruleContext.TypeChecker, judgment.moduleFiles, jsonDoor,
			[]string{members.write, members.read, members.readOrThrow}) {
			judgment.members = members
			break
		}
	}
	return judgment.members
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

// isJsonGlobal says whether an expression, through parentheses, is the global `JSON` in a program that has nexus's
// JSON module. The name is compared before the checker is asked anything.
func (judgment *rawJsonJudgment) isJsonGlobal(expression *ast.Node) bool {
	nameNode := globalNameNode(ast.SkipParentheses(expression), rawJsonGlobal)
	if nameNode == nil || !judgment.hasModule() {
		return false
	}
	return judgment.globals.isGlobal(judgment.ruleContext, nameNode, rawJsonGlobal)
}

// report reports one use of `JSON.parse` or `JSON.stringify` on node, naming the module and, where its `Json` has them,
// the calls to make, with no fix: see CorrectnessNoRawJson for why. isJsonGlobal has found the module first.
func (judgment *rawJsonJudgment) report(node *ast.Node, property string) {
	message, throughMembers, throughModule := rawJsonStringifyText, rawJsonStringifyThroughMembers,
		rawJsonStringifyThroughModule
	if property == rawJsonParse {
		message, throughMembers, throughModule = rawJsonParseText, rawJsonParseThroughMembers, rawJsonParseThroughModule
	}
	description := ""
	if members := judgment.moduleMembers(); members != nil {
		description = message.Render(rawJsonPlaceholders(property, members), throughMembers)
	} else {
		description = message.Render(map[string]string{"module": jsonModule}, throughModule)
	}
	judgment.ruleContext.ReportNode(node, rule.Message{Id: message.Id, Description: description})
}

// rawJsonPlaceholders are what a message naming the module's calls is filled with: a parse's two readers, or a
// stringify's writer.
func rawJsonPlaceholders(property string, members *rawJsonMembers) map[string]string {
	if property == rawJsonParse {
		return map[string]string{
			"module":      jsonModule,
			"read":        members.read,
			"readOrThrow": members.readOrThrow,
		}
	}
	return map[string]string{"module": jsonModule, "write": members.write}
}
