package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// rawJsonJudgment is one file's state: whether the program has nexus's JSON module and raw JSON's home, which calls
// that module has, and how the file stands to it. All but the home is read of the program on the first finding that
// needs it, since most files have none.
type rawJsonJudgment struct {
	ruleContext rule.Context
	program     rule.Program
	// modulePaths are where the program's `paths` map jsonModule, each without an extension, and empty when they don't.
	modulePaths []string
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
	// homePaths are where the program's `paths` map nativeJsonModule, as modulePaths are.
	homePaths []string
	// hasHome is whether the program has a file there, so it, and not jsonModule's, is the one place for raw JSON.
	hasHome bool
	// programRead and moduleFiles are whether the program was read yet, and its files jsonModule maps to.
	programRead bool
	moduleFiles []*ast.SourceFile
	// membersRead and members are whether the module's calls were read yet, and the ones it has, nil when it has none
	// of rawJsonMemberSets whole.
	membersRead bool
	members     *rawJsonMembers
	// standingRead and standing are whether how the file stands to `Json` was read yet, and how it does.
	standingRead bool
	standing     rawJsonStanding
	// globals are the global symbols asked about so far.
	globals *globalSymbols
}

// rawJsonStanding is how a file stands to nexus's `Json`: whether it can import it, and so what it is told.
type rawJsonStanding uint8

const (
	// rawJsonCanImportJson is a file that loads some module through an alias, so it can load `Json` as well.
	rawJsonCanImportJson rawJsonStanding = iota
	// rawJsonMayRunBeforeLoader is a file that loads nothing through an alias, so Node may run it before the loader
	// that resolves them. Whether Node does isn't in the program.
	rawJsonMayRunBeforeLoader
	// rawJsonIsLoadedByJson is the module's own file, or one it loads before it runs, which would import in a circle.
	rawJsonIsLoadedByJson
)

// newRawJsonJudgment is a file's judgment, with where the program's `paths` map the module's name and the home's.
// Whether the program has the module is read later, on the first finding that needs it.
func newRawJsonJudgment(ruleContext rule.Context, program rule.Program) *rawJsonJudgment {
	homePaths := nativeJsonPaths(program)
	return &rawJsonJudgment{
		ruleContext:   ruleContext,
		program:       program,
		modulePaths:   mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), jsonModule),
		caseSensitive: program.UseCaseSensitiveFileNames(),
		homePaths:     homePaths,
		hasHome:       len(mapped_module.Files(program, homePaths)) > 0,
		globals:       newGlobalSymbols(),
	}
}

// isRawJsonPlace says whether a file is the one place the program calls the platform's `JSON`: raw JSON's home, or the
// JSON module's own file where nexus has no home.
func (judgment *rawJsonJudgment) isRawJsonPlace(fileName string) bool {
	placePaths := judgment.modulePaths
	if judgment.hasHome {
		placePaths = judgment.homePaths
	}
	return mapped_module.IsFile(placePaths, judgment.caseSensitive, fileName)
}

// standingOf is how the file stands to `Json`, read once for the file. hasModule has found the module first.
func (judgment *rawJsonJudgment) standingOf() rawJsonStanding {
	if judgment.standingRead {
		return judgment.standing
	}
	judgment.standingRead = true
	sourceFile := judgment.ruleContext.SourceFile
	switch {
	case loadedBefore(judgment.program, judgment.moduleFiles)[sourceFile]:
		judgment.standing = rawJsonIsLoadedByJson
	case !importsValueThroughAlias(judgment.program, sourceFile):
		judgment.standing = rawJsonMayRunBeforeLoader
	}
	return judgment.standing
}

// homeImports are the file's imports of raw JSON's home that load it: static ones, re-exports, `import()` and
// `require()`. One written for types alone loads nothing, so it isn't among them.
func (judgment *rawJsonJudgment) homeImports() []*ast.Node {
	if !judgment.hasHome {
		return nil
	}
	sourceFile := judgment.ruleContext.SourceFile
	var specifiers []*ast.Node
	for _, specifier := range sourceFile.Imports() {
		if specifier != nil && ast.IsStringLiteralLike(specifier) && imports.SpecifierLoads(specifier) &&
			importsNativeJson(judgment.program, sourceFile, judgment.homePaths, specifier) {
			specifiers = append(specifiers, specifier)
		}
	}
	return specifiers
}

// checkHomeImports reports each import of the home in a file that could import `Json`: any at all in a file that loads
// some module through an alias, and one through the home's own alias in every file, since nothing resolves it before
// the loader is there. A file `Json` loads may import the home either way.
func (judgment *rawJsonJudgment) checkHomeImports(specifiers []*ast.Node) {
	if len(specifiers) == 0 || !judgment.hasModule() || judgment.standingOf() == rawJsonIsLoadedByJson {
		return
	}
	for _, specifier := range specifiers {
		if judgment.standingOf() == rawJsonMayRunBeforeLoader &&
			!isThroughAlias(judgment.program, judgment.ruleContext.SourceFile, specifier) {
			continue
		}
		values, instead := map[string]string{"module": jsonModule}, rawJsonHomeThroughModule
		if members := judgment.moduleMembers(); members != nil {
			values["write"], values["read"], values["readOrThrow"] = members.write, members.read, members.readOrThrow
			instead = rawJsonHomeThroughMembers
		}
		judgment.ruleContext.ReportNode(specifier, rule.Message{
			Id:          rawJsonHomeText.Id,
			Description: rawJsonHomeText.Render(values, instead),
		})
	}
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

// report reports one use of `JSON.parse` or `JSON.stringify` on node, with no fix: see CorrectnessNoRawJson for why. It
// names the module and, where its `Json` has them, the calls to make. Where the program has raw JSON's home, a file
// `Json` loads is sent there instead, and one that may run before our loader is told when it may go there. isJsonGlobal
// has found the module first.
func (judgment *rawJsonJudgment) report(node *ast.Node, property string) {
	isEarly := false
	if judgment.hasHome {
		switch judgment.standingOf() {
		case rawJsonIsLoadedByJson:
			message := rawJsonStringifyUnderJsonText
			if property == rawJsonParse {
				message = rawJsonParseUnderJsonText
			}
			description := message.Render(map[string]string{"module": jsonModule, "home": nativeJsonModule})
			judgment.ruleContext.ReportNode(node, rule.Message{Id: message.Id, Description: description})
			return
		case rawJsonMayRunBeforeLoader:
			isEarly = true
		case rawJsonCanImportJson:
		}
	}
	message, throughMembers, throughModule := rawJsonStringifyText, rawJsonStringifyThroughMembers,
		rawJsonStringifyThroughModule
	early, late := rawJsonStringifyEarly, rawJsonStringifyLate
	if property == rawJsonParse {
		message, throughMembers, throughModule = rawJsonParseText, rawJsonParseThroughMembers, rawJsonParseThroughModule
		early, late = rawJsonParseEarly, rawJsonParseLate
	}
	values, instead := map[string]string{"module": jsonModule}, throughModule
	if members := judgment.moduleMembers(); members != nil {
		values, instead = rawJsonPlaceholders(property, members), throughMembers
	}
	exception := late
	if isEarly {
		exception = early
		values["home"] = nativeJsonModule
	}
	description := message.Render(values, instead, exception)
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
