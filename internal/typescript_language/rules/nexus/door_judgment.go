package nexus

import (
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// How a rule sends a reach into the world through one of nexus's doors, the module whose functions answer the clock,
// the random, the working directory or another capability the run was handed rather than the machine's own.
// nexus/correctness-require-clock-door, nexus/correctness-require-random-door and
// nexus/correctness-require-working-directory-door each keep one door, and share this: which files are judged, whether
// the program's nexus has the door, whether a name is the global itself, and the fix that calls the door with its
// import.

// doorEnvironmentFolder is the folder of nexus's source where the environments are built, which hand the real clock,
// random and the rest to every run, so it reaches the real world on purpose.
const doorEnvironmentFolder = "/libraries/nexus/source/environment/"

// doorNativePrefix opens the name of a nexus file that reaches the real world on purpose, NativeClock.ts,
// NativeRandom.ts, the way nexus names the one file behind each door.
const doorNativePrefix = "Native"

// isDoorExemptFile says whether a file is one of nexus's that reaches the real world on purpose: a native file, or one
// in its environment folder.
func isDoorExemptFile(sourceFile *ast.SourceFile) bool {
	if !isNexusSourceFile(sourceFile) {
		return false
	}
	fileName := imports.NormalizedFileName(sourceFile)
	if strings.Contains(fileName, doorEnvironmentFolder) {
		return true
	}
	baseName := path.Base(fileName)
	if len(baseName) <= len(doorNativePrefix) || baseName[:len(doorNativePrefix)] != doorNativePrefix {
		return false
	}
	next, _ := utf8.DecodeRuneInString(baseName[len(doorNativePrefix):])
	return unicode.IsUpper(next)
}

// doorJudgment is one file's state for one door: what the rule read of the program for it, read on the first read of
// a name the door stands in for, since most files have none.
type doorJudgment struct {
	ruleContext rule.Context
	// module is the door's module, as every file imports it, and exports the names it must export for the program to
	// be judged, since every fix calls one of them.
	module  string
	exports []string
	// modulePaths is where the program's `paths` map the module's name, each without an extension, and empty when
	// they don't map it.
	modulePaths []string
	// moduleFiles are the program's files the module's name maps to, whose exports say whether it has the door.
	moduleFiles []*ast.SourceFile
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
	// doorRead and hasDoor are whether the program was read yet, and whether its module exports the door.
	doorRead bool
	hasDoor  bool
	// globals are the global symbols asked about so far, by name, nil for a name no global has.
	globals map[string]*ast.Symbol
}

// newDoorJudgment is a file's judgment for the door at module, judged only where the module exports every name in
// exports. program is the rule's own, handed in by name so each rule declares what this reads of it: its `paths`, a
// compiler option, and the files the module's name maps to.
func newDoorJudgment(ruleContext rule.Context, program rule.Program, module string, exports []string) *doorJudgment {
	modulePaths := mappedModulePaths(program.Options(), program.GetCurrentDirectory(), module)
	return &doorJudgment{
		ruleContext:   ruleContext,
		module:        module,
		exports:       exports,
		modulePaths:   modulePaths,
		moduleFiles:   mappedModuleFiles(program, modulePaths),
		caseSensitive: program.UseCaseSensitiveFileNames(),
		globals:       map[string]*ast.Symbol{},
	}
}

// isGlobal says whether an expression, a name or a property read off `globalThis`, is the global of a name: its
// symbol is the one the name resolves to with no scope around it, declared only in declaration files. The name is
// compared first, so the checker is asked only about a name the door stands in for, in a program whose nexus has the
// door.
func (judgment *doorJudgment) isGlobal(expression *ast.Node, name string) bool {
	var nameNode *ast.Node
	switch expression.Kind {
	case ast.KindIdentifier:
		nameNode = expression
	case ast.KindPropertyAccessExpression:
		nameNode = expression.Name()
	}
	if nameNode == nil || nameNode.Kind != ast.KindIdentifier || nameNode.Text() != name || !judgment.programHasDoor() {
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

// programHasDoor says whether the program's nexus has the door, read once for the file: one of the files the module's
// name maps to exports every name the door must, read through the checker by name.
func (judgment *doorJudgment) programHasDoor() bool {
	if judgment.doorRead {
		return judgment.hasDoor
	}
	judgment.doorRead = true
	typeChecker := judgment.ruleContext.TypeChecker
	for _, moduleFile := range judgment.moduleFiles {
		module := typeChecker.GetSymbolOfDeclaration(moduleFile.AsNode())
		if module == nil {
			// A file that isn't a module exports nothing.
			continue
		}
		exported := map[string]bool{}
		for _, symbol := range typeChecker.GetExportsOfModule(module) {
			exported[symbol.Name()] = true
		}
		hasEvery := true
		for _, name := range judgment.exports {
			hasEvery = hasEvery && exported[name]
		}
		if hasEvery {
			judgment.hasDoor = true
			break
		}
	}
	return judgment.hasDoor
}

// fix is node rewritten as replacement, a call of importName from the door, joined with the import that call needs,
// and false where the rule offers none, each such reason counted under a note.
func (judgment *doorJudgment) fix(node *ast.Node, replacement string, importName string) (rule.Fix, bool) {
	ruleContext := judgment.ruleContext
	fileName := ruleContext.SourceFile.FileName().AsString()
	if isMappedModuleFile(judgment.modulePaths, judgment.caseSensitive, fileName) {
		ruleContext.Note("no fix: the door's own module")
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
	inScope, usable := judgment.doorNameAt(importName, node)
	if !usable {
		ruleContext.Note("no fix: " + importName + " names something else here")
		return rule.Fix{}, false
	}
	if inScope {
		return replaced, true
	}
	importEdit, writable := namedImportEdit(ruleContext, judgment.module, importName)
	if !writable {
		ruleContext.Note("no fix: a script, which an import would make a module")
		return rule.Fix{}, false
	}
	return ruleContext.MergeFixes([]rule.Fix{importEdit, replaced})
}

// doorNameAt says what a name of the door means at a node: in scope already when it resolves, through any import
// alias, to the module's own declaration, and usable when it is that or resolves to nothing, so an import can bring
// it in. A name that resolves to anything else, a local function of the same name, can't be called as the door.
func (judgment *doorJudgment) doorNameAt(name string, at *ast.Node) (bool, bool) {
	typeChecker := judgment.ruleContext.TypeChecker
	symbol := typeChecker.ResolveName(name, at, ast.SymbolFlagsValue, false)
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
