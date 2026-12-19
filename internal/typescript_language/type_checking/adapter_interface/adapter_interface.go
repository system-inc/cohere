// Package adapter_interface reads which adapter interfaces a declaration is declared as filling, and from that
// whether a file is one of nexus's adapters.
//
// nexus gives every capability an adapter interface, `<Capability>AdapterInterface`, born where nexus defines the
// capability (`defineCapability<ClockAdapterInterface>('Clock', ...)`), and an adapter is what fills one: a class
// that implements it, or an object typed as it or that satisfies it, or what a factory declared as returning one
// makes. Each is read through the checker, never by a local name, so an import under another name, a namespace
// import's member and a generic instance all count.
//
// An interface is a capability's adapter interface when nexus defines a capability with it, read from how a value its
// own module declares is written (isCapabilityAdapterInterface), never from its name alone.
//
// nexus/consistency-require-adapter-name judges an adapter's name by the interfaces read here, named so, and the
// rules that leave an adapter's platform calls alone, base/consistency-no-console and nexus's capability rules, tell
// an adapter file by IsNexusAdapterFile, which asks for a capability's, and nexus/correctness-no-date by
// IsNexusCapabilityAdapterFile, which asks for the clock's alone. It sits on type_checking's shelf because rule
// packages in two namespaces ask it, and a rule package imports only leaf packages (TestRulePackagesStayLeaves).
package adapter_interface

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// suffix closes the name of every interface an adapter fills, after the capability's name: ClockAdapterInterface is
// what an adapter of nexus's Clock fills.
const suffix = "AdapterInterface"

// Filled is one adapter interface a declaration is declared as filling.
type Filled struct {
	// InterfaceName is the interface's own name, ClockAdapterInterface, and CapabilityName the capability's, the
	// interface's name without its suffix, Clock.
	InterfaceName  string
	CapabilityName string

	// IsNexus is whether the interface is nexus's own: every declaration of it sits in a file of nexus's, one the
	// program imports by nexus's alias (isNexusFile). An interface of the same shape of name declared anywhere else
	// is some other family's adapter interface, MindRuntimeAdapterInterface or FinanceAdapterInterface, and no
	// capability of nexus.
	IsNexus bool

	// symbol is the interface's own symbol, which isCapabilityAdapterInterface asks about.
	symbol *ast.Symbol
}

// OfClass are the adapter interfaces a class declaration's `implements` clauses name, and those of each class its
// `extends` clause resolves to, up the chain. An `extends` names a class to inherit, not a contract, so its own name
// is never read as an interface; only the classes it resolves to are. Each declaration is read once, so a chain the
// checker can't break, a class extending itself through an error, ends. program's `paths` say which interfaces are
// nexus's (Filled.IsNexus), so a caller declares ReadsCompilerOptions.
func OfClass(program rule.Program, typeChecker *checker.Checker, class *ast.Node) []Filled {
	var filled []Filled
	visited := map[*ast.Node]bool{}
	var readClass func(declaration *ast.Node)
	readClass = func(declaration *ast.Node) {
		if visited[declaration] || declaration.Kind != ast.KindClassDeclaration {
			return
		}
		visited[declaration] = true
		heritageClauses := declaration.AsClassDeclaration().HeritageClauses
		if heritageClauses == nil {
			return
		}
		for _, clause := range heritageClauses.Nodes {
			for _, typeNode := range clause.AsHeritageClause().Types.Nodes {
				if clause.AsHeritageClause().Token == ast.KindImplementsKeyword {
					filled = appendNamed(filled, program, typeChecker, typeNode)
					continue
				}
				base := typeChecker.GetSymbolAtLocation(typeNode.AsExpressionWithTypeArguments().Expression)
				if base != nil && base.Flags()&ast.SymbolFlagsAlias != 0 {
					base = checker.SkipAlias(base, typeChecker)
				}
				if base == nil {
					continue
				}
				for _, baseDeclaration := range base.Declarations() {
					readClass(baseDeclaration)
				}
			}
		}
	}
	readClass(class)
	return filled
}

// OfVariable are the adapter interfaces a variable declaration names: the one its annotation names, and the one its
// initializer, inside any parentheses, `satisfies`. It reads program as OfClass does.
func OfVariable(program rule.Program, typeChecker *checker.Checker, declarationNode *ast.Node) []Filled {
	declaration := declarationNode.AsVariableDeclaration()
	filled := appendNamed(nil, program, typeChecker, declaration.Type)
	if declaration.Initializer != nil {
		initializer := ast.SkipParentheses(declaration.Initializer)
		if initializer.Kind == ast.KindSatisfiesExpression {
			filled = appendNamed(filled, program, typeChecker, initializer.AsSatisfiesExpression().Type)
		}
	}
	return filled
}

// appendNamed appends the adapter interface a type node names to filled, and gives filled back as it was when the
// node names none or is nil. The node, inside any parentheses, must name a type, and the checker resolves the name,
// through any import or export alias, to its declaration, an interface or a type alias, whose own name ends in
// `AdapterInterface` after at least one letter. A type alias of another name is a name of its own, so it is not
// followed: `type PosixInterface = PosixAdapterInterface` names what callers of the capability get, and the
// capability object declared with it is no adapter. A union, an array, or any type the node spells by its shape is no
// one interface, so it is not one, and the checker is never asked about it, and neither is `typeof` a value, which
// names the value rather than the interface it fills.
func appendNamed(filled []Filled, program rule.Program, typeChecker *checker.Checker, typeNode *ast.Node) []Filled {
	if _, adapterInterface, isAdapterInterface := named(program, typeChecker, typeNode); isAdapterInterface {
		return append(filled, adapterInterface)
	}
	return filled
}

// named is the adapter interface a type node names, read as appendNamed reads it, with the interface's symbol, and
// false when the node names none or is nil.
func named(program rule.Program, typeChecker *checker.Checker, typeNode *ast.Node) (*ast.Symbol, Filled, bool) {
	if typeNode == nil {
		return nil, Filled{}, false
	}
	symbol := typeNameSymbol(typeChecker, typeNode)
	if symbol == nil {
		return nil, Filled{}, false
	}
	capabilityName, isAdapterInterface := strings.CutSuffix(symbol.Name(), suffix)
	if !isAdapterInterface || capabilityName == "" {
		return nil, Filled{}, false
	}
	return symbol, Filled{
		InterfaceName:  symbol.Name(),
		CapabilityName: capabilityName,
		IsNexus:        isDeclaredInNexus(program, symbol),
		symbol:         symbol,
	}, true
}

// typeNameSymbol is the declaration a type node names, read through the checker through any import or export alias,
// and nil when the node, inside any parentheses, is no reference to a named type or names nothing the checker knows.
func typeNameSymbol(typeChecker *checker.Checker, typeNode *ast.Node) *ast.Symbol {
	if typeNode == nil {
		return nil
	}
	reference := ast.SkipTypeParentheses(typeNode)
	var written *ast.Node
	switch reference.Kind {
	case ast.KindTypeReference:
		written = reference.AsTypeReferenceNode().TypeName
	case ast.KindExpressionWithTypeArguments:
		written = reference.AsExpressionWithTypeArguments().Expression
	default:
		return nil
	}
	return resolvedSymbol(typeChecker, written)
}

// resolvedSymbol is the declaration a name resolves to through the checker, through any import or export alias.
func resolvedSymbol(typeChecker *checker.Checker, name *ast.Node) *ast.Symbol {
	symbol := typeChecker.GetSymbolAtLocation(name)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	return symbol
}

// OfFactory are the adapter interfaces a function declaration is declared as making: the one its declared return type
// names, read as an annotation is, when that interface is declared in another file than the function. Only what the
// function declares is read, never its body.
//
// The other file is what tells a factory from an accessor, which no name and no return type can, and it is a fact
// the program states: the module that declares a capability's adapter interface is that capability's own module,
// never one of its adapters. Clock.ts declares ClockAdapterInterface beside `currentClock(): ClockAdapterInterface`,
// the accessor that hands back the adapter in effect, while a factory makes an adapter apart from the interface it
// fills, `fileSystemMemoryAdapter(): FileSystemAdapterInterface` in FileSystemMemoryAdapter.ts. So a capability
// module is never read as an adapter by its accessor.
//
// The same fact decides a factory returning an interface it declares itself: it is not counted, since by the program
// its file is that interface's own module. nexus's `fileSystemFaultyAdapter(): FileSystemFaultyAdapterInterface`,
// whose file declares FileSystemFaultyAdapterInterface, is read as no adapter that way, so it would be reported if it
// ever called a primitive.
//
// It reads program as OfClass does.
func OfFactory(program rule.Program, typeChecker *checker.Checker, function *ast.Node) []Filled {
	symbol, adapterInterface, isAdapterInterface := named(program, typeChecker, function.AsFunctionDeclaration().Type)
	if !isAdapterInterface || rule.IsDeclaredInFile(ast.GetSourceFileOfNode(function), symbol) {
		return nil
	}
	return []Filled{adapterInterface}
}

// isDeclaredInNexus says whether a symbol has declarations and every one sits in a file of nexus's (isNexusFile). It
// reads only the name of each declaration's file.
func isDeclaredInNexus(program rule.Program, symbol *ast.Symbol) bool {
	if len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil || !isNexusFile(program, file.FileName().AsString()) {
			return false
		}
	}
	return true
}

// nexusModulePrefix begins the name every file imports one of nexus's modules by, `@nexus/source/time/Clock`.
const nexusModulePrefix = "@nexus/"

// isNexusFile says whether another file of the program is one of nexus's: a file the program's `paths` name under
// nexus's alias (mapped_module.NameOf). So every copy of nexus the program imports by the alias counts, vendored or
// installed, wherever the checkout sits, and a folder merely named libraries/nexus above the root or beside the
// project does not (#cqzwpnc). It reads the compiler options; a nil program, one that could not be built, has no
// nexus.
func isNexusFile(program rule.Program, fileName string) bool {
	if program == nil {
		return false
	}
	_, inNexus := mapped_module.NameOf(program.Options(), program.GetCurrentDirectory(),
		program.UseCaseSensitiveFileNames(), nexusModulePrefix, fileName)
	return inNexus
}

// nexusAdapterFileKey is the file cache's key for IsNexusAdapterFile's answer, which every rule that asks it about one
// file shares.
const nexusAdapterFileKey = "adapter_interface.IsNexusAdapterFile"

// IsNexusAdapterFile says whether the rule's file is one of nexus's adapters, the one place a platform primitive is
// called on purpose, since wrapping it is the adapter's whole job: a file of nexus's source that exports a class
// filling one of nexus's capability adapter interfaces (isCapabilityAdapterInterface), itself or through a class it
// extends, a value typed as one or
// that satisfies one, or a factory, a function whose declared return type is one declared in another file (OfFactory).
//
// The decision is the program's, never the file's name. A nexus file named `FooAdapter.ts` that fills no adapter
// interface is no adapter, `ClockNative.ts` exporting `class ClockNativeAdapter implements ClockAdapterInterface` is
// one, and an interface named like an adapter interface but declared outside nexus, or declared in nexus and defined
// as no capability's, fills no capability of nexus's.
//
// What a file exports is read through the checker, by the declarations each export has in the file itself, so
// `export { clockNativeAdapter }` counts and a re-export of another file's adapter does not. A function is read by
// what it declares it returns, never by its body, and a capability module's accessor, `currentClock():
// ClockAdapterInterface` beside the interface it returns, is no factory, so the capability module is no adapter.
//
// The folder, read from the project root, is the cheap first filter: a file outside nexus is never one of nexus's
// adapters, so its exports are never read. The interfaces it fills are nexus's by the program's `paths`
// (isNexusFile). A nexus file's answer is read once and shared by every rule that asks about the file. Each caller
// declares NeedsTypeChecker and ReadsCompilerOptions; with no checker, a program that failed to build, no file is an
// adapter.
func IsNexusAdapterFile(ruleContext rule.Context) bool {
	if ruleContext.SourceFile == nil || ruleContext.TypeChecker == nil ||
		!source_name.IsNexusFile(ruleContext.FilePathFromRoot()) {
		return false
	}
	return rule.Cached(ruleContext.FileCache, nexusAdapterFileKey, func() bool {
		module := ruleContext.TypeChecker.GetSymbolOfDeclaration(ruleContext.SourceFile.AsNode())
		return exportsNexusAdapter(ruleContext.Program, ruleContext.TypeChecker, module, ruleContext.SourceFile, "")
	})
}

// IsNexusCapabilityAdapterFile says whether the rule's file is one of nexus's adapters of one capability, named as its
// adapter interface names it, `Clock` for ClockAdapterInterface: IsNexusAdapterFile's reading, kept to the interfaces
// of that capability. nexus/correctness-no-date asks it for Clock's, since the clock's adapter is where the
// platform's wall clock is read, and a file filling another capability's interface, Random's or FileSystem's, is
// judged. Each caller declares what IsNexusAdapterFile's callers declare.
func IsNexusCapabilityAdapterFile(ruleContext rule.Context, capabilityName string) bool {
	if ruleContext.SourceFile == nil || ruleContext.TypeChecker == nil ||
		!source_name.IsNexusFile(ruleContext.FilePathFromRoot()) {
		return false
	}
	return rule.Cached(ruleContext.FileCache, nexusAdapterFileKey+"."+capabilityName, func() bool {
		module := ruleContext.TypeChecker.GetSymbolOfDeclaration(ruleContext.SourceFile.AsNode())
		return exportsNexusAdapter(ruleContext.Program, ruleContext.TypeChecker, module, ruleContext.SourceFile,
			capabilityName)
	})
}

// nexusAdapterTestFileKey is the file cache's key for IsNexusAdapterTestFile's answer, which every rule that asks it
// about one file shares.
const nexusAdapterTestFileKey = "adapter_interface.IsNexusAdapterTestFile"

// IsNexusAdapterTestFile says whether the rule's file is the test of one of nexus's adapters, which holds the adapter
// against the very primitive it wraps, `Assert.near(ClockNativeAdapter.nowInMilliseconds(), Date.now(), 1000)`, so
// a rule that sends that primitive to a capability has nothing to ask of it.
//
// It is a nexus test file named for its subject (test_material.TestFileStems, which reads a test as the house's one
// notion, test_material.IsTestFile, its `.test` marker right before its extension), so
// `ClockNativeAdapter.test.helpers.ts`, support for a test rather than a test, is never one. One of its imports
// resolves, through the checker, to that subject:
// a nexus module whose file has one of the test's stems (test_material.SubjectFileStem), so
// `ClockNativeAdapter.Test.ts` importing `ClockNativeAdapter`. And that module is an adapter, judged as
// IsNexusAdapterFile judges a file, by what it exports. A test importing another adapter as a stand-in while it tests
// something else, `ClockManualAdapter` in `Stopwatch.Test.ts`, is judged, since a stand-in reaching past itself to the
// machine is what the capability rules exist to find; so is a test named for an adapter that never imports it, and
// the test of a file named like an adapter that fills no adapter interface. The test need not sit beside its subject
// here: nexus/consistency-require-test-beside-subject reports a test kept apart.
//
// It reads nothing of another file but what the test's own imports bring into the type graph: the module an import
// resolves to, its exports, and the declarations of those that fill an interface, each in the shape a declaration
// file would carry. The stem is compared first, so only the import of the test's own subject is judged, and the
// subject is nexus's when the program imports it by nexus's alias (isNexusFile). Each caller declares
// NeedsTypeChecker and ReadsCompilerOptions; with no checker, no file is an adapter's test.
func IsNexusAdapterTestFile(ruleContext rule.Context) bool {
	if ruleContext.SourceFile == nil || ruleContext.TypeChecker == nil {
		return false
	}
	fileName := ruleContext.SourceFile.FileName().AsString()
	stems, isTest := test_material.TestFileStems(fileName)
	if !isTest || !source_name.IsNexusFile(ruleContext.FilePathFromRoot()) {
		return false
	}
	return rule.Cached(ruleContext.FileCache, nexusAdapterTestFileKey, func() bool {
		for _, specifier := range ruleContext.SourceFile.Imports() {
			if importsNexusAdapterSubject(ruleContext.Program, ruleContext.TypeChecker, specifier, stems) {
				return true
			}
		}
		return false
	})
}

// importsNexusAdapterSubject says whether a module specifier resolves, through the checker, to a nexus module whose
// file has one of stems and which exports what fills one of nexus's adapter interfaces. The module is nexus's when
// the program imports its file by nexus's alias (isNexusFile).
func importsNexusAdapterSubject(
	program rule.Program,
	typeChecker *checker.Checker,
	specifier *ast.Node,
	stems []string,
) bool {
	if specifier == nil || !ast.IsStringLiteralLike(specifier) {
		return false
	}
	module := typeChecker.GetSymbolAtLocation(specifier)
	if module == nil || module.ValueDeclaration() == nil || module.ValueDeclaration().Kind != ast.KindSourceFile {
		// A specifier that resolves to no file of the program, a package's ambient module among them, names no
		// subject.
		return false
	}
	subject := module.ValueDeclaration().AsSourceFile()
	subjectName := subject.FileName().AsString()
	if !slices.Contains(stems, test_material.SubjectFileStem(subjectName)) || !isNexusFile(program, subjectName) {
		return false
	}
	return exportsNexusAdapter(program, typeChecker, module, subject, "")
}

// exportsNexusAdapter says whether one of a module's exports, through any alias, is declared in the module's own file
// as a class or a variable filling one of nexus's capability adapter interfaces (isCapabilityAdapterInterface), or a
// function declared as making one (OfFactory). A capabilityName keeps it to that capability's interfaces, and empty
// takes any capability's.
func exportsNexusAdapter(
	program rule.Program,
	typeChecker *checker.Checker,
	module *ast.Symbol,
	file *ast.SourceFile,
	capabilityName string,
) bool {
	if module == nil {
		// A script exports nothing.
		return false
	}
	for _, exported := range typeChecker.GetExportsOfModule(module) {
		declared := exported
		if exported.Flags()&ast.SymbolFlagsAlias != 0 {
			declared = checker.SkipAlias(exported, typeChecker)
		}
		for _, declaration := range rule.DeclarationsIn(file, declared) {
			var filled []Filled
			switch declaration.Kind {
			case ast.KindClassDeclaration:
				filled = OfClass(program, typeChecker, declaration)
			case ast.KindVariableDeclaration:
				filled = OfVariable(program, typeChecker, declaration)
			case ast.KindFunctionDeclaration:
				filled = OfFactory(program, typeChecker, declaration)
			}
			for _, adapterInterface := range filled {
				if adapterInterface.IsNexus &&
					(capabilityName == "" || adapterInterface.CapabilityName == capabilityName) &&
					isCapabilityAdapterInterface(program, typeChecker, adapterInterface.symbol) {
					return true
				}
			}
		}
	}
	return false
}

// capabilityDefinitionName is the name nexus declares a capability's definition type under, in
// capabilities/Capability.ts: `CapabilityDefinitionInterface<AdapterInterface>`, what `defineCapability` answers.
const capabilityDefinitionName = "CapabilityDefinitionInterface"

// defineCapabilityName is the name nexus declares the function that defines a capability under, beside
// capabilityDefinitionName.
const defineCapabilityName = "defineCapability"

// isCapabilityAdapterInterface says whether an interface is a capability's adapter interface, by what nexus says
// rather than by its name: the interface's own module declares, at its top level, a value written as defining a
// capability with it, as `const clocks = defineCapability<ClockAdapterInterface>('Clock', ...)` does beside
// ClockAdapterInterface in Clock.ts. An interface whose name ends in `AdapterInterface` that no capability defines,
// FileSystemFaultyAdapterInterface or DatabaseSqliteConnectionAdapterInterface, is no capability's, and what fills it
// is no adapter of nexus's. nexus/consistency-require-adapter-name keeps its own reading, every interface named so,
// since it judges the names of other families' adapters too, which no nexus capability defines.
//
// The suffix and the nexus folder stay as a cheap first filter, so only an interface that passes both is asked
// about, but neither decides.
func isCapabilityAdapterInterface(
	program rule.Program,
	typeChecker *checker.Checker,
	adapterInterface *ast.Symbol,
) bool {
	if adapterInterface == nil {
		return false
	}
	for _, declaration := range adapterInterface.Declarations() {
		module := ast.GetSourceFileOfNode(declaration)
		if module == nil {
			continue
		}
		// A file that declares nothing at its top level has no table, which reads as empty.
		locals := module.AsNode().Locals()
		for index := range locals.Len() {
			declared := typeChecker.GetExportSymbolOfSymbol(locals.SymbolAt(index))
			if declared == nil || declared.Flags()&ast.SymbolFlagsVariable == 0 {
				continue
			}
			for _, variable := range rule.DeclarationsIn(module, declared) {
				if variable.Kind == ast.KindVariableDeclaration &&
					writesCapabilityDefinition(program, typeChecker, variable, adapterInterface) {
					return true
				}
			}
		}
	}
	return false
}

// writesCapabilityDefinition says whether a variable declaration is written as defining a capability with an adapter
// interface, in one of the two forms whose types sit outside any body:
//
//	const clocks: CapabilityDefinitionInterface<ClockAdapterInterface> = ...
//	const clocks = defineCapability<ClockAdapterInterface>('Clock', ...)
//
// An annotation decides alone when there is one: it names nexus's CapabilityDefinitionInterface with the interface as
// its one argument. Without one, the initializer, inside any parentheses, is a call to nexus's defineCapability whose
// first written type argument is the interface. Each name is resolved by symbol through the checker, never compared
// as text: nexus's own declaration under its name, and the interface's own symbol.
//
// A definition whose type is only inferred counts for nothing, `defineCapability('Clock', function() { ... })`: its
// type comes from a function body, which the shape a shape-keyed rule's findings are keyed on cuts out, so a body
// edit could change the verdict while the key stayed put and a stale finding replayed. What implements an interface
// defined only that way reports. Every capability nexus defines writes its type argument.
func writesCapabilityDefinition(
	program rule.Program,
	typeChecker *checker.Checker,
	variable *ast.Node,
	adapterInterface *ast.Symbol,
) bool {
	declaration := variable.AsVariableDeclaration()
	if declaration.Type != nil {
		reference := ast.SkipTypeParentheses(declaration.Type)
		if reference.Kind != ast.KindTypeReference ||
			!isNexusDeclarationNamed(program, typeNameSymbol(typeChecker, reference), capabilityDefinitionName) {
			return false
		}
		return isOnlyTypeArgument(typeChecker, reference.AsTypeReferenceNode().TypeArguments, adapterInterface)
	}
	if declaration.Initializer == nil {
		return false
	}
	initializer := ast.SkipParentheses(declaration.Initializer)
	if initializer.Kind != ast.KindCallExpression {
		return false
	}
	call := initializer.AsCallExpression()
	if !isNexusDeclarationNamed(program, resolvedSymbol(typeChecker, call.Expression), defineCapabilityName) ||
		call.TypeArguments == nil || len(call.TypeArguments.Nodes) == 0 {
		return false
	}
	return typeNameSymbol(typeChecker, call.TypeArguments.Nodes[0]) == adapterInterface
}

// isOnlyTypeArgument says whether a written list of type arguments holds one, naming the adapter interface.
func isOnlyTypeArgument(typeChecker *checker.Checker, arguments *ast.NodeList, adapterInterface *ast.Symbol) bool {
	return arguments != nil && len(arguments.Nodes) == 1 &&
		typeNameSymbol(typeChecker, arguments.Nodes[0]) == adapterInterface
}

// isNexusDeclarationNamed says whether a symbol is nexus's own declaration under a name: declared in nexus, and
// named so where it is declared, which an import under another local name doesn't change.
func isNexusDeclarationNamed(program rule.Program, symbol *ast.Symbol, name string) bool {
	return symbol != nil && symbol.Name() == name && isDeclaredInNexus(program, symbol)
}
