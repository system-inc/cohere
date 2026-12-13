package nexus

import (
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// currentCapability is what the rule read of one of nexus's `current<Capability>` functions.
type currentCapability struct {
	// function is the function's name, and capability the capability object's, the rest of it.
	function   string
	capability string
	// module is the module that declares the function, as a file imports it, and modulePaths where the program's
	// `paths` map it.
	module      string
	modulePaths []string
	// declaringFile is the module's file, where a call through the function is its own.
	declaringFile *ast.SourceFile
	// ownFolder, for `currentFileSystem`, is the folder of the module, with a closing slash, where every file may call
	// through it. Empty for every other function.
	ownFolder string
	// capabilityType is the type of the capability object the module exports, nil for `currentFileSystem`.
	capabilityType *checker.Type
}

// currentCapabilityJudgment is one file's state: the functions asked about so far, by their symbol, nil for a symbol
// that is no `current<Capability>` function of nexus.
type currentCapabilityJudgment struct {
	ruleContext rule.Context
	fileName    string
	functions   map[*ast.Symbol]*currentCapability
	// options and currentDirectory are the program's compiler options and the directory its `paths` resolve
	// against, which say where `@nexus/*` maps, and caseSensitive whether its host tells file names apart by case.
	options          *core.CompilerOptions
	currentDirectory string
	caseSensitive    bool
}

// newCurrentCapabilityJudgment is a file's judgment. program is the rule's own, handed in by name so the rule
// declares what this reads of it: its compiler options, read here once.
func newCurrentCapabilityJudgment(ruleContext rule.Context, program rule.Program) *currentCapabilityJudgment {
	return &currentCapabilityJudgment{
		ruleContext:      ruleContext,
		fileName:         imports.NormalizedFileName(ruleContext.SourceFile),
		functions:        map[*ast.Symbol]*currentCapability{},
		options:          program.Options(),
		currentDirectory: program.GetCurrentDirectory(),
		caseSensitive:    program.UseCaseSensitiveFileNames(),
	}
}

// checkCall reports a call whose callee reads a member, through any more members, off the result of a call of one of
// nexus's `current<Capability>` functions, outside its own module.
func (judgment *currentCapabilityJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression {
		return
	}
	member := callee
	receiver := ast.SkipParentheses(callee.Expression())
	for receiver.Kind == ast.KindPropertyAccessExpression {
		member = receiver
		receiver = ast.SkipParentheses(receiver.Expression())
	}
	if receiver.Kind != ast.KindCallExpression {
		return
	}
	capability := judgment.currentCapabilityCalled(receiver)
	if capability == nil || judgment.isOwnModule(capability) {
		return
	}
	judgment.report(node, callee, member, receiver, capability)
}

// isOwnModule says whether the file is the function's own module, or for `currentFileSystem` in its folder.
func (judgment *currentCapabilityJudgment) isOwnModule(capability *currentCapability) bool {
	if capability.ownFolder != "" {
		return strings.HasPrefix(judgment.fileName, capability.ownFolder)
	}
	return judgment.ruleContext.SourceFile == capability.declaringFile
}

// currentCapabilityCalled is the function a call calls when it is one of nexus's `current<Capability>` functions, by
// the symbol the checker resolves its callee to, a name or a namespace's member, through any alias. Nil otherwise.
func (judgment *currentCapabilityJudgment) currentCapabilityCalled(call *ast.Node) *currentCapability {
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	var nameNode *ast.Node
	switch callee.Kind {
	case ast.KindIdentifier:
		nameNode = callee
	case ast.KindPropertyAccessExpression:
		nameNode = callee.Name()
	}
	if nameNode == nil || nameNode.Kind != ast.KindIdentifier {
		return nil
	}
	typeChecker := judgment.ruleContext.TypeChecker
	symbol := typeChecker.GetSymbolAtLocation(nameNode)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	if symbol == nil {
		return nil
	}
	capability, asked := judgment.functions[symbol]
	if !asked {
		capability = judgment.readCurrentCapability(symbol)
		judgment.functions[symbol] = capability
	}
	return capability
}

// readCurrentCapability reads a function's symbol as one of nexus's `current<Capability>` functions: named so,
// declared in a module of nexus the program's `paths` map, exported from it, and, but for `currentFileSystem`, beside
// the capability object it answers for. Nil when it is any of those not.
func (judgment *currentCapabilityJudgment) readCurrentCapability(symbol *ast.Symbol) *currentCapability {
	rest, named := strings.CutPrefix(symbol.Name(), currentFunctionPrefix)
	first, _ := utf8.DecodeRuneInString(rest)
	if !named || rest == "" || !unicode.IsUpper(first) || symbol.Flags()&ast.SymbolFlagsFunction == 0 {
		return nil
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil {
		return nil
	}
	declaringFile := ast.GetSourceFileOfNode(declaration)
	module, inNexus := nexusModuleOf(declaringFile)
	if !inNexus {
		return nil
	}
	modulePaths := mapped_module.Paths(judgment.options, judgment.currentDirectory, module)
	if !mapped_module.IsFile(modulePaths, judgment.caseSensitive, declaringFile.FileName().AsString()) {
		// A copy of nexus the program doesn't reach by its alias is no module of the program's nexus.
		return nil
	}
	capability := &currentCapability{
		function:      symbol.Name(),
		capability:    rest,
		module:        module,
		modulePaths:   modulePaths,
		declaringFile: declaringFile,
	}
	if capability.function == clockForWaitFunction {
		capability.capability = clockForWaitCapability
	}
	typeChecker := judgment.ruleContext.TypeChecker
	moduleSymbol := typeChecker.GetSymbolOfDeclaration(declaringFile.AsNode())
	if moduleSymbol == nil {
		return nil
	}
	exported := false
	var capabilityObject *ast.Symbol
	for _, export := range typeChecker.GetExportsOfModule(moduleSymbol) {
		resolved := export
		if export.Flags()&ast.SymbolFlagsAlias != 0 {
			resolved = checker.SkipAlias(export, typeChecker)
		}
		if resolved == nil {
			continue
		}
		if export.Name() == capability.function && resolved == symbol {
			exported = true
		}
		if export.Name() == capability.capability && resolved.Flags()&ast.SymbolFlagsValue != 0 {
			capabilityObject = resolved
		}
	}
	if !exported {
		return nil
	}
	if capability.function == fileSystemFunction {
		capability.ownFolder = path.Dir(imports.NormalizedFileName(declaringFile)) + "/"
		return capability
	}
	if capabilityObject == nil {
		// An older nexus, whose capability was plain functions, offers no other way in.
		return nil
	}
	capability.capabilityType = typeChecker.GetTypeOfSymbol(capabilityObject)
	if capability.capabilityType == nil {
		return nil
	}
	return capability
}

// nexusModuleOf is the module a file of nexus is imported as, `@nexus/` and its path under nexus's folder without its
// extension, and false for a file outside nexus.
func nexusModuleOf(sourceFile *ast.SourceFile) (string, bool) {
	fileName := imports.NormalizedFileName(sourceFile)
	index := strings.LastIndex(fileName, nexusFolder)
	if sourceFile == nil || index < 0 {
		return "", false
	}
	module := fileName[index+len(nexusFolder):]
	for _, extension := range mapped_module.Extensions {
		if trimmed, cut := strings.CutSuffix(module, extension); cut {
			return nexusModulePrefix + trimmed, true
		}
	}
	return "", false
}

// report reports a call through a `current<Capability>` function on the callee, with its fix where it has one. member
// is the member read directly off the function's result, the callee itself when no other sits between them.
func (judgment *currentCapabilityJudgment) report(
	call *ast.Node,
	callee *ast.Node,
	member *ast.Node,
	currentCall *ast.Node,
	capability *currentCapability,
) {
	ruleContext := judgment.ruleContext
	memberName := member.Name().Text()
	id := "callThrough"
	switch {
	case capability.function == fileSystemFunction:
		id = "fileSystem"
	case capability.function == clockForWaitFunction:
		id = "clockForWait"
	case ruleContext.TypeChecker.GetPropertyOfType(capability.capabilityType, memberName) == nil:
		id = "noMember"
	}
	// Each message takes the values it names and no others: the file system's names its capabilities in its text,
	// and the wait's names its function and capability there.
	values := map[string]string{"member": memberName}
	if id != "fileSystem" {
		values["module"] = capability.module
	}
	if id == "callThrough" || id == "noMember" {
		values["function"] = capability.function
		values["capability"] = capability.capability
	}
	message := rule.Message{Id: id, Description: currentCapabilityTexts[id].Render(values)}
	if id == "fileSystem" || id == "noMember" {
		ruleContext.ReportNode(callee, message)
		return
	}
	if member != callee {
		ruleContext.Note("no fix: a call through a member's member")
		ruleContext.ReportNode(callee, message)
		return
	}
	var fix rule.Fix
	var fixable bool
	if id == "clockForWait" {
		fix, fixable = judgment.clockForWaitFix(call, callee, currentCall, capability)
	} else {
		fix, fixable = judgment.capabilityJudgment(capability).fix(callee, capability.capability+"."+memberName)
	}
	if !fixable {
		ruleContext.ReportNode(callee, message)
		return
	}
	ruleContext.ReportNodeWithFixes(callee, message, fix)
}

// clockForWaitFix is `currentClockForWait(holdsProcess).schedule(work, delay)` rewritten as
// `Clock.schedule(work, delay, { holdsProcess })`, the option written after the delay so the arguments and any
// trailing comma stay as written, and false where the rule offers none, each such reason counted under a note.
func (judgment *currentCapabilityJudgment) clockForWaitFix(
	call *ast.Node,
	callee *ast.Node,
	currentCall *ast.Node,
	capability *currentCapability,
) (rule.Fix, bool) {
	ruleContext := judgment.ruleContext
	if callee.Name().Text() != clockSchedule {
		ruleContext.Note("no fix: a clock for a wait read other than by schedule")
		return rule.Fix{}, false
	}
	holdsProcess, single := soleArgument(currentCall)
	scheduleArguments := call.AsCallExpression().Arguments
	if !single || scheduleArguments == nil || len(scheduleArguments.Nodes) != clockScheduleArguments ||
		hasSpreadArgument(scheduleArguments.Nodes) {
		ruleContext.Note("no fix: a schedule not given its work and delay alone")
		return rule.Fix{}, false
	}
	if !judgment.scheduleTakesOptions(capability) {
		ruleContext.Note("no fix: Clock.schedule takes no options")
		return rule.Fix{}, false
	}
	replaced, fixable := judgment.capabilityJudgment(capability).fix(callee, capability.capability+"."+clockSchedule)
	if !fixable {
		return rule.Fix{}, false
	}
	option := ruleContext.InsertAfter(
		scheduleArguments.Nodes[clockScheduleArguments-1],
		", { holdsProcess: "+ruleContext.NodeText(holdsProcess)+" }",
	)
	return ruleContext.MergeFixes([]rule.Fix{replaced, option})
}

// soleArgument is a call's one argument, and false when it is given another number of them or a spread.
func soleArgument(call *ast.Node) (*ast.Node, bool) {
	arguments := call.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) != 1 || hasSpreadArgument(arguments.Nodes) {
		return nil, false
	}
	return arguments.Nodes[0], true
}

// hasSpreadArgument says whether any of a call's arguments is a spread, which stands for any number of them.
func hasSpreadArgument(arguments []*ast.Node) bool {
	for _, argument := range arguments {
		if argument.Kind == ast.KindSpreadElement {
			return true
		}
	}
	return false
}

// scheduleTakesOptions says whether the Clock's `schedule` has a call signature taking a third parameter, the options
// that carry `holdsProcess`.
func (judgment *currentCapabilityJudgment) scheduleTakesOptions(capability *currentCapability) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	schedule := typeChecker.GetPropertyOfType(capability.capabilityType, clockSchedule)
	if schedule == nil {
		return false
	}
	scheduleType := typeChecker.GetTypeOfSymbol(schedule)
	if scheduleType == nil {
		return false
	}
	for _, signature := range typeChecker.GetSignaturesOfType(scheduleType, checker.SignatureKindCall) {
		if len(signature.Parameters()) > clockScheduleArguments {
			return true
		}
	}
	return false
}

// capabilityJudgment is the shared judgment for the capability a function answers for, so the fix writes its import
// as the capability rules write theirs. It is built from what this rule read through the checker, never from the
// program's files, which this rule doesn't read.
func (judgment *currentCapabilityJudgment) capabilityJudgment(capability *currentCapability) *capabilityJudgment {
	return &capabilityJudgment{
		ruleContext:   judgment.ruleContext,
		module:        capability.module,
		name:          capability.capability,
		modulePaths:   capability.modulePaths,
		caseSensitive: judgment.caseSensitive,
		globals:       newGlobalSymbols(),
	}
}
