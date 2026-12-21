package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// rawJsonJudgment is one file's state: whether the program has nexus's JSON module, and which members its `Json`
// has, each read of the program on the first use of a call off a name spelled `JSON`, since most files have none.
type rawJsonJudgment struct {
	ruleContext rule.Context
	program     rule.Program
	// modulePaths are where the program's `paths` map rawJsonModule, each without an extension, and empty when they
	// don't map it.
	modulePaths []string
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
	// programRead and hasModule are whether the program was read yet, and whether its `paths` map the module to a file
	// in it.
	programRead bool
	hasModule   bool
	// membersRead and members are whether the module's `Json` was read yet, and the members it has, nil when it has
	// none of rawJsonMemberSets whole.
	membersRead bool
	members     *rawJsonMembers
	// globals are the global symbols asked about so far.
	globals *globalSymbols
}

// newRawJsonJudgment is a file's judgment, with where the program's `paths` map the module's name. Whether the program
// has the module is read later, on the first use that needs it.
func newRawJsonJudgment(ruleContext rule.Context, program rule.Program) *rawJsonJudgment {
	return &rawJsonJudgment{
		ruleContext:   ruleContext,
		program:       program,
		modulePaths:   mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), rawJsonModule),
		caseSensitive: program.UseCaseSensitiveFileNames(),
		globals:       newGlobalSymbols(),
	}
}

// isModuleFile says whether a file is the one the module's name maps to, the one place the program's JSON text is
// written and read through `JSON`.
func (judgment *rawJsonJudgment) isModuleFile(fileName string) bool {
	return mapped_module.IsFile(judgment.modulePaths, judgment.caseSensitive, fileName)
}

// programHasModule says whether the program's `paths` map the module's name to a file in the program, read once for
// the file. It is the rule's one gate: what the module exports names the calls in the message and never decides
// whether a file is judged.
func (judgment *rawJsonJudgment) programHasModule() bool {
	if !judgment.programRead {
		judgment.programRead = true
		judgment.hasModule = len(mapped_module.Files(judgment.program, judgment.modulePaths)) > 0
	}
	return judgment.hasModule
}

// programsMembers are the members of the module's `Json` the message names, read once for the file: the first of
// rawJsonMemberSets the value its files export as `Json` has whole, read through the checker by name, so the newer
// spelling wins where a `Json` has both. Nil when it has neither.
func (judgment *rawJsonJudgment) programsMembers() *rawJsonMembers {
	if judgment.membersRead {
		return judgment.members
	}
	judgment.membersRead = true
	moduleFiles := mapped_module.Files(judgment.program, judgment.modulePaths)
	for index := range rawJsonMemberSets {
		members := &rawJsonMemberSets[index]
		if moduleFilesExport(judgment.ruleContext.TypeChecker, moduleFiles, rawJsonDoorName,
			[]string{members.write, members.read, members.readOrThrow}) {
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

// isJsonGlobal says whether an expression, through parentheses, is the global `JSON` in a program that has nexus's
// JSON module. The name is compared before the checker is asked anything.
func (judgment *rawJsonJudgment) isJsonGlobal(expression *ast.Node) bool {
	nameNode := globalNameNode(ast.SkipParentheses(expression), rawJsonGlobal)
	if nameNode == nil || !judgment.programHasModule() {
		return false
	}
	return judgment.globals.isGlobal(judgment.ruleContext, nameNode, rawJsonGlobal)
}

// report reports one use of `JSON.parse` or `JSON.stringify` on node, naming the module and, where its `Json` has
// them, the members to call, with no fix: see CorrectnessNoRawJson for why.
func (judgment *rawJsonJudgment) report(node *ast.Node, property string) {
	members := judgment.programsMembers()
	if property == rawJsonParse {
		description := rawJsonParseText.Render(map[string]string{"module": rawJsonModule}, rawJsonParseThroughModule)
		if members != nil {
			description = rawJsonParseText.Render(map[string]string{
				"module":      rawJsonModule,
				"read":        members.read,
				"readOrThrow": members.readOrThrow,
			}, rawJsonParseThroughMembers)
		}
		judgment.ruleContext.ReportNode(node, rule.Message{Id: rawJsonParseText.Id, Description: description})
		return
	}
	description := rawJsonStringifyText.Render(map[string]string{"module": rawJsonModule},
		rawJsonStringifyThroughModule)
	if members != nil {
		description = rawJsonStringifyText.Render(map[string]string{
			"module": rawJsonModule,
			"write":  members.write,
		}, rawJsonStringifyThroughMembers)
	}
	judgment.ruleContext.ReportNode(node, rule.Message{Id: rawJsonStringifyText.Id, Description: description})
}
