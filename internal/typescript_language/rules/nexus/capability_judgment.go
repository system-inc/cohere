package nexus

import (
	"maps"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/adapter_interface"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// How a rule sends a reach into the world through one of nexus's capabilities, the object code calls for the clock, the
// random, the working directory or another capability the run was handed rather than the machine's own.
// nexus/correctness-require-clock, nexus/correctness-require-random, nexus/correctness-require-working-directory,
// nexus/correctness-require-environment-variable and nexus/correctness-require-standard-streams each send their reaches
// to one capability, and share this: which files are judged, whether the program's nexus has the capability, whether a
// name is the global itself, and the fix that calls the capability with its import.
// nexus/correctness-no-raw-json shares the read of what a module exports and whether a name is the
// global, for platform calls that reach nothing of the world but are written in one module of nexus.
// nexus/correctness-require-process-end shares all of it but the fix, since ending through Process makes the caller
// wait on it.
//
// A program is judged on the export alone, whatever members the capability has, so a member nexus renames never quiets
// a rule. A rule asks after a member only to word a message or write a fix (hasMembers), and where the program's
// capability lacks one, the finding stays, names no member and has no fix.

// nexusEnvironmentFolder is the folder of nexus's source where the environments are built, which hand the real clock,
// random and the rest to every run, so it reaches the real world on purpose.
const nexusEnvironmentFolder = "/libraries/nexus/source/environment/"

// isAdapterOrEnvironmentFile says whether the rule's file is one of nexus's that reaches the real world on purpose: one
// in its environment folder, an adapter, a nexus file exporting what fills one of nexus's adapter interfaces
// (adapter_interface.IsNexusAdapterFile), or an adapter's own test, which holds the adapter against the primitive it
// wraps (adapter_interface.IsNexusAdapterTestFile). Both are read through the checker, never by a name alone.
//
// fromRoot is the file's path from the project root, which the environment folder is read from, so a checkout under a
// folder named like it exempts no file of the project's (#cqzwpnc).
func isAdapterOrEnvironmentFile(ruleContext rule.Context, fromRoot string) bool {
	return strings.Contains(fromRoot, nexusEnvironmentFolder) ||
		adapter_interface.IsNexusAdapterFile(ruleContext) || adapter_interface.IsNexusAdapterTestFile(ruleContext)
}

// capabilityJudgment is one file's state for one capability: what the rule read of the program for it, read on the
// first read of a name the capability stands in for, since most files have none.
type capabilityJudgment struct {
	ruleContext rule.Context
	// program is the rule's own, asked whether a type is the default library's.
	program rule.Program
	// module is the capability's module, as a file imports it: the first of homes, and once the program is read, the
	// first that has the capability. name is the object it exports the capability as.
	module string
	name   string
	// homes are the modules the capability may live in, in the order they are asked, one for every capability but
	// Instant.
	homes []capabilityHome
	// modulePaths is where the program's `paths` map every home's name, each without an extension, and empty when they
	// map none.
	modulePaths []string
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
	// programRead is whether the program was read yet, and capabilityType the type of the capability its module
	// exports, nil when it exports none.
	programRead    bool
	capabilityType *checker.Type
	// globals are the global symbols asked about so far.
	globals *globalSymbols
}

// capabilityHome is one module a capability may live in, and the program's files its name maps to, whose exports say
// whether it has the capability.
type capabilityHome struct {
	module string
	files  []*ast.SourceFile
}

// newCapabilityJudgment is a file's judgment for the capability module exports as name, judged wherever it does.
// program is the rule's own, handed in by name so each rule declares what this reads of it: its `paths`, a compiler
// option, the files the module's name maps to, and, for a rewrite, which types the default library declares.
func newCapabilityJudgment(
	ruleContext rule.Context,
	program rule.Program,
	module string,
	name string,
) *capabilityJudgment {
	return newCapabilityJudgmentAmong(ruleContext, program, []string{module}, name)
}

// newCapabilityJudgmentAmong is newCapabilityJudgment for a capability that lives in one of modules, by the program's
// nexus, the first that has it being its home.
func newCapabilityJudgmentAmong(
	ruleContext rule.Context,
	program rule.Program,
	modules []string,
	name string,
) *capabilityJudgment {
	judgment := &capabilityJudgment{
		ruleContext:   ruleContext,
		program:       program,
		module:        modules[0],
		name:          name,
		caseSensitive: program.UseCaseSensitiveFileNames(),
		globals:       newGlobalSymbols(),
	}
	for _, module := range modules {
		modulePaths := mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), module)
		judgment.modulePaths = append(judgment.modulePaths, modulePaths...)
		judgment.homes = append(judgment.homes, capabilityHome{
			module: module,
			files:  mapped_module.Files(program, modulePaths),
		})
	}
	return judgment
}

// isGlobal says whether an expression, a name or a property read off `globalThis`, is the global of a name: its symbol
// is the one the name resolves to with no scope around it, declared only in declaration files. The name is compared
// first, so the checker is asked only about a name the capability stands in for, in a program whose nexus has the
// capability.
func (judgment *capabilityJudgment) isGlobal(expression *ast.Node, name string) bool {
	nameNode := globalNameNode(expression, name)
	if nameNode == nil || !judgment.programHasCapability() {
		return false
	}
	return judgment.globals.isGlobal(judgment.ruleContext, nameNode, name)
}

// programHasCapability says whether the program's nexus has the capability, read once for the file: one of the files a
// home's name maps to exports the capability's name as a value, read through the checker by name, whatever its members
// are. A nexus that exports the capability's calls as plain functions alone has no capability object to call.
func (judgment *capabilityJudgment) programHasCapability() bool {
	if judgment.programRead {
		return judgment.capabilityType != nil
	}
	judgment.programRead = true
	for _, home := range judgment.homes {
		judgment.capabilityType = moduleFilesExportType(
			judgment.ruleContext.TypeChecker,
			home.files,
			judgment.name,
			nil,
		)
		if judgment.capabilityType != nil {
			judgment.module = home.module
			return true
		}
	}
	return false
}

// programHasModule says whether the program holds a file one of the homes' names maps to, whatever it exports. With one
// and no capability, the program's nexus has the module in a shape the rule can't read, which a run says, where with
// none the program is one the rule isn't about.
func (judgment *capabilityJudgment) programHasModule() bool {
	for _, home := range judgment.homes {
		if len(home.files) > 0 {
			return true
		}
	}
	return false
}

// capabilityTypeAt is the type of the capability as a fix at a node would call it: what its name already means there,
// where a file imports it from any of its homes, and otherwise the type its home exports, which the fix imports.
func (judgment *capabilityJudgment) capabilityTypeAt(at *ast.Node) *checker.Type {
	if inScope, _, _ := judgment.capabilityNameAt(at); !inScope {
		return judgment.capabilityType
	}
	typeChecker := judgment.ruleContext.TypeChecker
	symbol := typeChecker.ResolveName(judgment.name, at, ast.SymbolFlagsValue, false)
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	return typeChecker.GetTypeOfSymbol(symbol)
}

// hasMembers says whether the program's capability has every one of members, read through the checker by name. It is
// the one lookup by which a message names a member or a fix calls one, and says nothing of whether the program is
// judged.
func (judgment *capabilityJudgment) hasMembers(members ...string) bool {
	if !judgment.programHasCapability() {
		return false
	}
	for _, member := range members {
		if judgment.ruleContext.TypeChecker.GetPropertyOfType(judgment.capabilityType, member) == nil {
			return false
		}
	}
	return true
}

// memberAnswerHas says whether what a member of the program's capability answers has a member of its own, as
// `Clock.now()` answers an instant with `toDate`: the member is a function each of whose signatures returns a type with
// answerMember, itself a function, so it is read off what the call answers and never by its name alone.
func (judgment *capabilityJudgment) memberAnswerHas(member string, answerMember string) bool {
	return judgment.programHasCapability() && len(chainedReturnTypes(judgment.ruleContext.TypeChecker,
		judgment.capabilityType, member, answerMember)) > 0
}

// memberSignatures are the call signatures of a member of the program's capability, none where it has no such member or
// one that can't be called.
func (judgment *capabilityJudgment) memberSignatures(member string) []*checker.Signature {
	if !judgment.hasMembers(member) {
		return nil
	}
	typeChecker := judgment.ruleContext.TypeChecker
	memberType := typeChecker.GetTypeOfSymbol(typeChecker.GetPropertyOfType(judgment.capabilityType, member))
	return typeChecker.GetSignaturesOfType(memberType, checker.SignatureKindCall)
}

// report reports a finding on node, worded with the members its message names where the program's capability has every
// one, and otherwise naming none, with no fix, so no fix calls a member the capability lacks. The rewrite is a fix
// where the checker proves the value's type stays or the reach is an assignment nothing reads the value of, and a
// suggestion everywhere else (reportReplacement).
func (judgment *capabilityJudgment) report(node *ast.Node, finding capabilityFinding) {
	if !judgment.hasMembers(finding.message.members...) {
		if finding.replaced != nil {
			judgment.ruleContext.Note("no fix: " + judgment.name + " lacks the member the fix calls")
		}
		message := finding.message.render(capabilityMessageNone, judgment.module, finding.values)
		judgment.ruleContext.ReportNode(node, message)
		return
	}
	values := map[string]string{}
	maps.Copy(values, finding.values)
	maps.Copy(values, finding.memberValues)
	message := finding.message.render(capabilityMessageMember, judgment.module, values)
	if finding.replaced == nil {
		judgment.ruleContext.ReportNode(node, message)
		return
	}
	fix, fixable := judgment.fix(finding.replaced, finding.replacement)
	if !fixable {
		judgment.ruleContext.ReportNode(node, message)
		return
	}
	if isAssignmentStatement(node) {
		judgment.ruleContext.ReportNodeWithFixes(node, message, fix)
		return
	}
	reportReplacement(judgment.ruleContext, judgment.program, node, message, fix, judgment.name+"."+finding.called,
		memberReturnTypes(judgment.ruleContext.TypeChecker, judgment.capabilityType, finding.called), finding.texts)
}

// isAssignmentStatement says whether a node is an assignment written as a statement, `process.env.MODE = 'quiet';`. Its
// value is the one assigned, which nothing reads, so the setter that stands in for it needs no such type. A call
// written as a statement is no such case: one that answers a promise in place of nothing would no longer be waited for.
func isAssignmentStatement(node *ast.Node) bool {
	return node.Kind == ast.KindBinaryExpression &&
		ast.WalkUpParenthesizedExpressions(node.Parent).Kind == ast.KindExpressionStatement
}

// moduleFilesExport says whether one of a module's files exports name as a value whose type has every one of members,
// read through the checker by name.
func moduleFilesExport(
	typeChecker *checker.Checker,
	moduleFiles []*ast.SourceFile,
	name string,
	members []string,
) bool {
	return moduleFilesExportType(typeChecker, moduleFiles, name, members) != nil
}

// moduleFilesExportType is the type of the value one of a module's files exports as name, when that type has every one
// of members, read through the checker by name, and nil when none does.
func moduleFilesExportType(
	typeChecker *checker.Checker,
	moduleFiles []*ast.SourceFile,
	name string,
	members []string,
) *checker.Type {
	for _, moduleFile := range moduleFiles {
		module := typeChecker.GetSymbolOfDeclaration(moduleFile.AsNode())
		if module == nil {
			// A file that isn't a module exports nothing.
			continue
		}
		for _, symbol := range typeChecker.GetExportsOfModule(module) {
			if symbol.Name() != name {
				continue
			}
			if exportType := exportTypeWithEveryMember(typeChecker, symbol, members); exportType != nil {
				return exportType
			}
		}
	}
	return nil
}

// exportTypeWithEveryMember is the type of an exported symbol, through any alias, when it is a value whose type has
// every one of members, and nil otherwise.
func exportTypeWithEveryMember(typeChecker *checker.Checker, exported *ast.Symbol, members []string) *checker.Type {
	declared := exported
	if exported.Flags()&ast.SymbolFlagsAlias != 0 {
		declared = checker.SkipAlias(exported, typeChecker)
	}
	if declared == nil || declared.Flags()&ast.SymbolFlagsValue == 0 {
		return nil
	}
	exportType := typeChecker.GetTypeOfSymbol(declared)
	if exportType == nil {
		return nil
	}
	for _, member := range members {
		if typeChecker.GetPropertyOfType(exportType, member) == nil {
			return nil
		}
	}
	return exportType
}

// commonJsExtensions are the extensions that make a file CommonJS whatever its package says, JavaScript's and
// TypeScript's. Its author chose CommonJS by the name, and a `.cjs` file fails to load with an ES `import` in it.
var commonJsExtensions = []string{tspath.ExtensionCjs, tspath.ExtensionCts}

// fix is node rewritten as replacement, a call through the capability's name, joined with the import that name needs,
// and false where the rule offers none, each such reason counted under a note.
//
// A fix that needs the import is never offered in a file whose extension makes it CommonJS (commonJsExtensions), so
// a fixed `.cjs` file is never handed an `import` it can't load. It is told by the file's name alone, which the
// findings cache keys on. A `.js` or `.ts` file its package.json makes CommonJS keeps its fix: that answer comes from
// a file outside this one, which no read the rule declares covers.
func (judgment *capabilityJudgment) fix(node *ast.Node, replacement string) (rule.Fix, bool) {
	ruleContext := judgment.ruleContext
	fileName := ruleContext.SourceFile.FileName().AsString()
	if mapped_module.IsFile(judgment.modulePaths, judgment.caseSensitive, fileName) {
		ruleContext.Note("no fix: the capability's own module")
		return rule.Fix{}, false
	}
	if node.Kind == ast.KindCallExpression && node.AsCallExpression().Arguments != nil &&
		len(node.AsCallExpression().Arguments.Nodes) > 0 {
		ruleContext.Note("no fix: a read given arguments")
		return rule.Fix{}, false
	}
	readRange := rule.TokenRange(ruleContext.SourceFile, node)
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.Range.Pos() >= readRange.Pos() && comment.Range.End() <= readRange.End() {
			ruleContext.Note("no fix: a comment inside the read")
			return rule.Fix{}, false
		}
	}
	replaced := ruleContext.ReplaceNode(node, replacement)
	inScope, usable, typeOnly := judgment.capabilityNameAt(node)
	if !usable {
		ruleContext.Note("no fix: " + judgment.name + " names something else here")
		return rule.Fix{}, false
	}
	if inScope {
		return replaced, true
	}
	if tspath.FileExtensionIsOneOf(fileName, commonJsExtensions) {
		ruleContext.Note("no fix: a CommonJS file by its extension")
		return rule.Fix{}, false
	}
	if typeOnly != nil {
		valueEdit, madeValue := typeOnlyImportMadeValue(ruleContext, typeOnly, judgment.module, judgment.name)
		if !madeValue {
			ruleContext.Note("no fix: " + judgment.name + " is imported type-only where the fix can't make it a value")
			return rule.Fix{}, false
		}
		return ruleContext.MergeFixes([]rule.Fix{valueEdit, replaced})
	}
	importEdit, writable := namedImportEdit(ruleContext, judgment.module, judgment.name)
	if !writable {
		ruleContext.Note("no fix: a script, which an import would make a module")
		return rule.Fix{}, false
	}
	return ruleContext.MergeFixes([]rule.Fix{importEdit, replaced})
}

// capabilityNameAt says what the capability's name means at a node: in scope already when it resolves, through any
// import alias, to the module's own declaration, and usable when it is that or resolves to nothing, so an import can
// bring it in. A name that resolves to anything else, a local of the same name, can't be called as the capability.
// Nor can a name the file binds as a type alone, an interface or a type-only import of one, which resolves to nothing
// as a value and which an import of the same name would collide with.
//
// A name that resolves to the module's declaration through a type-only import, `import type { Clock }` or
// `import { type Clock }`, or a re-export written `export type`, is usable but not in scope, since a type-only name
// can't be used as a value (TS1361), and typeOnly is the declaration that makes it type-only, which the fix makes a
// value import.
func (judgment *capabilityJudgment) capabilityNameAt(at *ast.Node) (bool, bool, *ast.Node) {
	typeChecker := judgment.ruleContext.TypeChecker
	symbol := typeChecker.ResolveName(judgment.name, at, ast.SymbolFlagsValue, false)
	if symbol == nil {
		// A file that declares nothing at its top level has no table, which reads as empty.
		boundAsType := judgment.ruleContext.SourceFile.AsNode().Locals().Get(judgment.name) != nil
		return false, !boundAsType, nil
	}
	var typeOnly *ast.Node
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		typeOnly = typeChecker.GetTypeOnlyAliasDeclaration(symbol)
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false, false, nil
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil ||
			!mapped_module.IsFile(judgment.modulePaths, judgment.caseSensitive, file.FileName().AsString()) {
			return false, false, nil
		}
	}
	return typeOnly == nil, true, typeOnly
}
