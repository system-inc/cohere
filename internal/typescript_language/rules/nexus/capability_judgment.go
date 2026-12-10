package nexus

import (
	"path"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// How a rule sends a reach into the world through one of nexus's capabilities, the object code calls for the clock, the
// random, the working directory or another capability the run was handed rather than the machine's own.
// nexus/correctness-require-clock, nexus/correctness-require-random, nexus/correctness-require-working-directory,
// nexus/correctness-require-environment-variable and nexus/correctness-require-standard-streams each send their reaches
// to one capability, and share this: which files are judged, whether the program's nexus has the capability, whether a
// name is the global itself, and the fix that calls the capability with its import.
// nexus/correctness-require-json-decode shares whether the program's nexus has its module and whether a name is the
// global, for a platform call that reaches nothing of the world but answers `any`.

// nexusEnvironmentFolder is the folder of nexus's source where the environments are built, which hand the real clock,
// random and the rest to every run, so it reaches the real world on purpose.
const nexusEnvironmentFolder = "/libraries/nexus/source/environment/"

// adapterSuffix closes the stem of a nexus file that makes platform calls on purpose, the way nexus names every adapter
// `<Capability><Variant>Adapter`: ClockNativeAdapter.ts, FileSystemMemoryAdapter.ts, StandardOutputConsoleAdapter.ts.
const adapterSuffix = "Adapter"

// isAdapterOrEnvironmentFile says whether a file is one of nexus's that reaches the real world on purpose: an adapter,
// a file whose stem, its name up to the first dot, ends in `Adapter` after a capability, or one in its environment
// folder. A file named `Adapter` alone names no capability, so it is judged.
func isAdapterOrEnvironmentFile(sourceFile *ast.SourceFile) bool {
	if !isNexusSourceFile(sourceFile) {
		return false
	}
	fileName := imports.NormalizedFileName(sourceFile)
	if strings.Contains(fileName, nexusEnvironmentFolder) {
		return true
	}
	stem, _, _ := strings.Cut(path.Base(fileName), ".")
	return len(stem) > len(adapterSuffix) && strings.HasSuffix(stem, adapterSuffix)
}

// capabilityJudgment is one file's state for one capability: what the rule read of the program for it, read on the
// first read of a name the capability stands in for, since most files have none.
type capabilityJudgment struct {
	ruleContext rule.Context
	// module is the capability's module, as every file imports it, name the object it exports the capability as, and
	// members the members that object must have for the program to be judged, since every fix calls one of them.
	module  string
	name    string
	members []string
	// modulePaths is where the program's `paths` map the module's name, each without an extension, and empty when
	// they don't map it.
	modulePaths []string
	// moduleFiles are the program's files the module's name maps to, whose exports say whether it has the capability.
	moduleFiles []*ast.SourceFile
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
	// programRead and hasCapability are whether the program was read yet, and whether its module exports the capability
	// with every member.
	programRead   bool
	hasCapability bool
	// globals are the global symbols asked about so far, by name, nil for a name no global has.
	globals map[string]*ast.Symbol
}

// newCapabilityJudgment is a file's judgment for the capability module exports as name, judged only where that export
// has every one of members. program is the rule's own, handed in by name so each rule declares what this reads of it:
// its `paths`, a compiler option, and the files the module's name maps to.
func newCapabilityJudgment(
	ruleContext rule.Context,
	program rule.Program,
	module string,
	name string,
	members []string,
) *capabilityJudgment {
	modulePaths := mappedModulePaths(program.Options(), program.GetCurrentDirectory(), module)
	return &capabilityJudgment{
		ruleContext:   ruleContext,
		module:        module,
		name:          name,
		members:       members,
		modulePaths:   modulePaths,
		moduleFiles:   mappedModuleFiles(program, modulePaths),
		caseSensitive: program.UseCaseSensitiveFileNames(),
		globals:       map[string]*ast.Symbol{},
	}
}

// isGlobal says whether an expression, a name or a property read off `globalThis`, is the global of a name: its symbol
// is the one the name resolves to with no scope around it, declared only in declaration files. The name is compared
// first, so the checker is asked only about a name the capability stands in for, in a program whose nexus has the
// capability.
func (judgment *capabilityJudgment) isGlobal(expression *ast.Node, name string) bool {
	var nameNode *ast.Node
	switch expression.Kind {
	case ast.KindIdentifier:
		nameNode = expression
	case ast.KindPropertyAccessExpression:
		nameNode = expression.Name()
	}
	if nameNode == nil || nameNode.Kind != ast.KindIdentifier || nameNode.Text() != name ||
		!judgment.programHasCapability() {
		return false
	}
	global, asked := judgment.globals[name]
	if !asked {
		global = judgment.ruleContext.TypeChecker.ResolveName(name, nil, ast.SymbolFlagsValue, false)
		if !rule.IsDeclaredOnlyInDeclarationFiles(global) {
			// A global the program's own source declares is the program's, not the machine's.
			global = nil
		}
		judgment.globals[name] = global
	}
	return global != nil && judgment.ruleContext.TypeChecker.GetSymbolAtLocation(nameNode) == global
}

// programHasCapability says whether the program's nexus has the capability, read once for the file: one of the files
// the module's name maps to exports the capability's name as a value whose type has every member a fix calls, read
// through the checker by name. A nexus that exports the capability's calls as plain functions alone has no capability
// object to call.
func (judgment *capabilityJudgment) programHasCapability() bool {
	if judgment.programRead {
		return judgment.hasCapability
	}
	judgment.programRead = true
	typeChecker := judgment.ruleContext.TypeChecker
	for _, moduleFile := range judgment.moduleFiles {
		module := typeChecker.GetSymbolOfDeclaration(moduleFile.AsNode())
		if module == nil {
			// A file that isn't a module exports nothing.
			continue
		}
		for _, symbol := range typeChecker.GetExportsOfModule(module) {
			if symbol.Name() == judgment.name && judgment.hasEveryMember(symbol) {
				judgment.hasCapability = true
				return true
			}
		}
	}
	return false
}

// hasEveryMember says whether an exported symbol, through any alias, is a value whose type has every member of the
// capability.
func (judgment *capabilityJudgment) hasEveryMember(exported *ast.Symbol) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	declared := exported
	if exported.Flags()&ast.SymbolFlagsAlias != 0 {
		declared = checker.SkipAlias(exported, typeChecker)
	}
	if declared == nil || declared.Flags()&ast.SymbolFlagsValue == 0 {
		return false
	}
	exportType := typeChecker.GetTypeOfSymbol(declared)
	if exportType == nil {
		return false
	}
	for _, member := range judgment.members {
		if typeChecker.GetPropertyOfType(exportType, member) == nil {
			return false
		}
	}
	return true
}

// fix is node rewritten as replacement, a call through the capability's name, joined with the import that name needs,
// and false where the rule offers none, each such reason counted under a note.
func (judgment *capabilityJudgment) fix(node *ast.Node, replacement string) (rule.Fix, bool) {
	ruleContext := judgment.ruleContext
	fileName := ruleContext.SourceFile.FileName().AsString()
	if isMappedModuleFile(judgment.modulePaths, judgment.caseSensitive, fileName) {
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
	inScope, usable := judgment.capabilityNameAt(node)
	if !usable {
		ruleContext.Note("no fix: " + judgment.name + " names something else here")
		return rule.Fix{}, false
	}
	if inScope {
		return replaced, true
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
func (judgment *capabilityJudgment) capabilityNameAt(at *ast.Node) (bool, bool) {
	typeChecker := judgment.ruleContext.TypeChecker
	symbol := typeChecker.ResolveName(judgment.name, at, ast.SymbolFlagsValue, false)
	if symbol == nil {
		return false, true
	}
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false, false
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil ||
			!isMappedModuleFile(judgment.modulePaths, judgment.caseSensitive, file.FileName().AsString()) {
			return false, false
		}
	}
	return true, true
}
