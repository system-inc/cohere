package rule

import (
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/bundled"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tsoptions"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
)

// bundledLibraryInterfaceMembers is every global interface the compiler's bundled lib files declare,
// by name, with the member names (libraryMemberName) of all its declarations, merged across every lib
// file that declares it, `lib.dom.d.ts` and `lib.webworker.d.ts` alike.
//
// The files are read from the compiler's embedded copies (bundled.WrapFS answers bundled.LibPath()
// without touching the disk beneath it) and parsed as programs parse them, as scripts. They are
// compiled into the binary and cannot change while it runs, so the table is built once per process,
// on the first global interface that asks. A file that cannot be read adds no names, which errs toward
// reporting.
var bundledLibraryInterfaceMembers = sync.OnceValue(func() map[string]map[string]bool {
	interfaces := map[string]map[string]bool{}
	fileSystem := bundled.WrapFS(osvfs.FS())
	for _, libraryName := range bundled.LibNames {
		fileName := bundled.LibPath().ResolveFile(libraryName)
		text, read := fileSystem.ReadFile(fileName)
		if !read {
			continue
		}
		file := parser.ParseSourceFile(ast.SourceFileParseOptions{
			FileName: fileName,
			PathKey:  tspath.PathKey(fileName.AsString()),
		}, text, core.ScriptKindTS)
		for _, statement := range file.Statements.Nodes {
			if !isGlobalInterface(statement) {
				continue
			}
			name := statement.AsInterfaceDeclaration().Name().Text()
			if interfaces[name] == nil {
				interfaces[name] = map[string]bool{}
			}
			for _, member := range statement.Members() {
				if memberName, named := libraryMemberName(member); named {
					interfaces[name][memberName] = true
				}
			}
		}
	}
	return interfaces
})

// defaultLibraryGlobals remembers DefaultLibraryGlobalsCarrying's answers for each checker of one program.
//
// Merged symbols belong to one checker and a program has several, so the memo is kept per checker and
// cleared when another program asks. The memo holds the old program and its checkers' pointers, so a
// later program cannot reuse either address while the entry exists, and a stale entry is never served.
// It pins the last program until another one asks. A checker is held by one worker at a time (the
// graph's CheckerForFile), so its entry is filled outside the lock.
var defaultLibraryGlobals struct {
	sync.Mutex
	program   ProgramIdentity
	byChecker map[*checker.Checker]*defaultLibraryCheckerGlobals
}

// defaultLibraryCheckerGlobals is one checker's entry in defaultLibraryGlobals: the default library's
// global interfaces and classes once scanned, and which of them carry each member name asked.
type defaultLibraryCheckerGlobals struct {
	scanned          bool
	libraryGlobals   []*ast.Symbol
	carriersByMember map[string][]*ast.Symbol
}

// IsSourceFileDefaultLibrary checks declaration-file kind and the program's exact default-library
// identity, including configured-library path fallback. It reads no source text or declaration syntax.
func IsSourceFileDefaultLibrary(program Program, file *ast.SourceFile) bool {
	if !file.IsDeclarationFile {
		return false
	}

	if program.IsSourceFileDefaultLibrary(file.PathKey()) {
		return true
	}

	options := program.Options()

	if options.NoLib.IsTrue() {
		return false
	}

	// copied from program.go
	var libs []string
	if options.Lib == nil {
		name := tsoptions.GetDefaultLibFileName(options)
		libs = append(libs, tspath.CombinePaths(program.DefaultLibraryPath(), name))
	} else {
		for _, lib := range options.Lib {
			name, ok := tsoptions.GetLibFileName(lib)
			if ok {
				libs = append(libs, tspath.CombinePaths(program.DefaultLibraryPath(), name))
			}
			// !!! error on unknown name
		}
	}

	sensitivity := tspath.CaseInsensitive
	if program.UseCaseSensitiveFileNames() {
		sensitivity = tspath.CaseSensitive
	}
	for _, lib := range libs {
		if tspath.ComparePaths(file.FileName().AsString(), lib, sensitivity) == 0 {
			return true
		}
	}
	return false
}

// IsSymbolFromDefaultLibrary reports whether any declaration belongs to a default library.
// It exposes only provenance, never syntax.
func IsSymbolFromDefaultLibrary(
	program Program,
	symbol *ast.Symbol,
) bool {
	if symbol == nil {
		return false
	}

	for _, declaration := range symbol.Declarations() {
		sourceFile := ast.GetSourceFileOfNode(declaration)
		if IsSourceFileDefaultLibrary(program, sourceFile) {
			return true
		}
	}

	return false
}

// MergesWithLibrary reports whether a named declaration merges with one a library declares rather
// than this program: a default library file, or a file the compiler found by searching node_modules,
// an installed package such as @types/node. That is an interface at a script's top level or inside
// `declare global` under a name a lib file also gives an interface, like `ArrayConstructor` or
// `JSON`, or under a name a package declares globally, like `NodeJS.Process`. The checker's symbol
// for the name is the merged one, so its declarations hold the library's beside this file's, while a
// module's own interface of the same name is a separate symbol and answers false.
//
// A rule rewriting such a declaration into a spelling that cannot merge turns a program that compiles
// into one that does not: a function property beside the library's method of the same name is TS2717
// or TS2300, by the order the compiler merges in, and a type alias beside its interface is TS2300. A
// rename stops the merge, so the members it adds go missing. The library is not ours to rewrite to
// match, so the finding could never be fixed honestly.
//
// Both answers are the program's own, never a path test: IsSourceFileDefaultLibrary for lib, and for
// a package the compiler's record of the files it reached through a resolution into node_modules
// (Program.IsSourceFileFromExternalLibrary). A declaration file the tsconfig names is the program's,
// so two of its own interfaces merging still answer false: both are ours, and can be renamed together.
//
// The rule declares NeedsTypeChecker and ReadsCompilerOptions | ReadsDefaultLibrary |
// ReadsModuleResolution. With no checker or program, which happens only when the program could not be
// built and is reported as such, it answers false and the rule judges the declaration as its syntax
// alone would.
func MergesWithLibrary(ruleContext Context, declaration *ast.Node) bool {
	if ruleContext.TypeChecker == nil || ruleContext.Program == nil || declaration.Name() == nil {
		return false
	}
	return IsDeclaredByLibrary(ruleContext.Program,
		ruleContext.TypeChecker.GetSymbolAtLocation(declaration.Name()))
}

// RestatesBundledLibraryInterface reports whether declaration is a global interface restating one of
// TypeScript's own lib interfaces ahead of the lib that will declare it: a program whose lib setting
// stops at es2024 declaring `interface ReadonlySetLike<T> { readonly size: number; ... }` so its own
// additions to `Set` can name it, when only a newer collection lib declares that interface. Nothing
// merges, so MergesWithLibrary answers false, yet the name is still TypeScript's and not the program's.
// Renaming it would end the merge on the day the program's lib catches up, and whatever the program
// declared under lib's name would stop meeting lib's.
//
// Placement comes first, the one MergesWithLibrary describes: an interface at a script's top level or
// directly inside `declare global`. A module's own interface, or one inside a namespace, is no global
// name and answers false, since nothing of lib's could ever merge with it.
//
// Then two guards, which together tell a restatement from a program's own global that only shares a
// name:
//
//   - The name guard: a bundled lib file, loaded by this program or not, declares a global interface of
//     the same name. The names come from the compiler's embedded lib files, parsed once per process
//     (bundledLibraryInterfaceMembers), never from a list, so `Order` and every other name of the
//     program's own still answer false.
//   - The member guard: the declaration declares at least one member, extends nothing, and lib's
//     interface, merged across every lib file that declares it, names every one of its members. It is
//     what keeps a global `Request` with a member of the program's own, or a `ReadonlySetLike` that adds
//     `extra`, reported: those say something lib does not. A heritage clause would bring members its body
//     does not name, so a declaration with one answers false. Members are compared by name, never type:
//     a property, method or accessor by its property name (`size`, `'size'` and `['size']` are one
//     name) or by a computed name's dotted entity name (`[Symbol.iterator]`). A nameless signature
//     matches lib's of the same form: a call signature when lib's interface declares a call signature,
//     a construct signature likewise, and an index signature when lib's has one keyed by the same
//     `string`, `number` or `symbol`. A member with any other name or key matches nothing.
//
// It reads nothing of the program or the checker: the declaration's syntax and its file's module
// indicator, which the parse set under the program's options, and the embedded libs, which are fixed
// by the binary, the same binary the findings cache keys on. So it takes no context and adds no
// ProgramReads.
func RestatesBundledLibraryInterface(declaration *ast.Node) bool {
	if !isGlobalInterface(declaration) {
		return false
	}
	interfaceDeclaration := declaration.AsInterfaceDeclaration()
	if interfaceDeclaration.Name() == nil ||
		interfaceDeclaration.HeritageClauses != nil && len(interfaceDeclaration.HeritageClauses.Nodes) != 0 {
		return false
	}
	libraryMembers, declared := bundledLibraryInterfaceMembers()[interfaceDeclaration.Name().Text()]
	members := declaration.Members()
	if !declared || len(members) == 0 {
		return false
	}
	for _, member := range members {
		memberName, named := libraryMemberName(member)
		if !named || !libraryMembers[memberName] {
			return false
		}
	}
	return true
}

// isGlobalInterface reports whether declaration is an interface whose name is global: at the top level
// of a file that is not a module, or directly inside `declare global`.
func isGlobalInterface(declaration *ast.Node) bool {
	if declaration.Kind != ast.KindInterfaceDeclaration || declaration.Parent == nil {
		return false
	}
	switch declaration.Parent.Kind {
	case ast.KindSourceFile:
		return !ast.IsExternalOrCommonJSModule(declaration.Parent.AsSourceFile())
	case ast.KindModuleBlock:
		return declaration.Parent.Parent != nil && ast.IsGlobalScopeAugmentation(declaration.Parent.Parent)
	}
	return false
}

// libraryMemberName is the name RestatesBundledLibraryInterface matches an interface member by, and
// false for a member it cannot name. Each form has its own prefix, so a property spelled
// `'[Symbol.iterator]'` never matches the computed `[Symbol.iterator]`.
func libraryMemberName(member *ast.Node) (string, bool) {
	switch member.Kind {
	case ast.KindPropertySignature, ast.KindMethodSignature, ast.KindGetAccessor, ast.KindSetAccessor:
		if text, named := ast.TryGetTextOfPropertyName(member.Name()); named {
			return "property " + text, true
		}
		if member.Name().Kind == ast.KindComputedPropertyName {
			if text, named := dottedEntityName(member.Name().Expression()); named {
				return "computed " + text, true
			}
		}
	case ast.KindCallSignature:
		return "call signature", true
	case ast.KindConstructSignature:
		return "construct signature", true
	case ast.KindIndexSignature:
		parameters := member.Parameters()
		if len(parameters) != 1 || parameters[0].Type() == nil {
			return "", false
		}
		switch parameters[0].Type().Kind {
		case ast.KindStringKeyword:
			return "index signature string", true
		case ast.KindNumberKeyword:
			return "index signature number", true
		case ast.KindSymbolKeyword:
			return "index signature symbol", true
		}
	}
	return "", false
}

// dottedEntityName spells an identifier or a chain of property accesses on one, `Symbol.iterator`, and
// answers false for any other expression.
func dottedEntityName(expression *ast.Node) (string, bool) {
	switch expression.Kind {
	case ast.KindIdentifier:
		return expression.Text(), true
	case ast.KindPropertyAccessExpression:
		access := expression.AsPropertyAccessExpression()
		if access.Name().Kind != ast.KindIdentifier {
			return "", false
		}
		left, named := dottedEntityName(access.Expression)
		if !named {
			return "", false
		}
		return left + "." + access.Name().Text(), true
	}
	return "", false
}

// InsideMemberMergingWithLibrary reports whether node is, or sits in the signature of, a declaration
// that merges under its own name with one a library declares: a member of an interface whose merged
// symbol (`isArray` in `ArrayConstructor`, `cwd` in `NodeJS.Process`) also has a declaration in a
// library file, or a global function that is also a library's (`parseInt` inside `declare global`).
// The library is the one MergesWithLibrary means, a default library file or an installed package.
//
// The question is per member, where MergesWithLibrary's is per interface, and it is asked by name: any
// overload the program adds under lib's name answers true. That is right for a rule whose finding
// would defeat the overload's reason for being, as no-type-predicate's would on an `isArray` overload,
// which has to be a predicate because lib's is. A rule judging what the overload itself says asks
// InsideMemberRestatingLibrary instead. A member the program adds under a name the library does not
// declare (`extra` in a merging `Set<T>`) is ours alone and answers false, as does a module's own
// interface or function, which merges with nothing.
//
// The rule declares what MergesWithLibrary's does: NeedsTypeChecker and ReadsCompilerOptions |
// ReadsDefaultLibrary | ReadsModuleResolution. With no checker or program it answers false.
func InsideMemberMergingWithLibrary(ruleContext Context, node *ast.Node) bool {
	member, _ := memberMergingWithLibrary(ruleContext, node)
	return member != nil
}

// InsideMemberRestatingLibrary reports whether node is, or sits in the signature of, a member whose
// shape the library sets, so a rule judging that shape has nothing of ours to judge.
//
// A property or index signature under a name the library also declares answers true: TypeScript
// requires its type to match the library's exactly (TS2717), so it can only restate it. A method, call
// or construct signature, or a global function, answers true only when it restates one of the
// library's own overloads, a declaration the merged symbol has in a library file whose signature is
// identical to this one. An overload the program adds under lib's name, `JSON.parse<T>(text: string):
// T` beside lib's `parse`, says something lib does not, so it answers false and is judged like any
// other code.
//
// Identical is the checker's question, never text: the same count of parameters, required parameters
// and rest, the same count of type parameters with this one's mapped onto the library's, and then the
// same constraint and default for each, the same `this` type, the same type at every parameter
// position, and the same type predicate or, without one, the same return type, each compared by type
// identity. It is compareSignaturesIdentical's recipe, built from what the shim exposes, since that
// function itself is not exposed.
//
// The rule declares what MergesWithLibrary's does. With no checker or program it answers false.
func InsideMemberRestatingLibrary(ruleContext Context, node *ast.Node) bool {
	member, symbol := memberMergingWithLibrary(ruleContext, node)
	if member == nil {
		return false
	}
	if member.Kind == ast.KindPropertySignature || member.Kind == ast.KindIndexSignature {
		return true
	}
	signature := ruleContext.TypeChecker.GetSignatureFromDeclaration(member)
	if signature == nil {
		return false
	}
	for _, merged := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(merged)
		if file == nil || !isLibraryFile(ruleContext.Program, file) || !ast.IsFunctionLike(merged) {
			continue
		}
		library := ruleContext.TypeChecker.GetSignatureFromDeclaration(merged)
		if library != nil && isSignatureIdenticalTo(ruleContext.TypeChecker, signature, library) {
			return true
		}
	}
	return false
}

// memberMergingWithLibrary is the member node is or sits in the signature of, with its merged symbol,
// when that symbol has a declaration in a library file, and nil otherwise.
//
// The walk goes up from node to the first interface member or function declaration and asks the
// checker about that one. It stops at a body, whose contents are the program's, and for a member of a
// type literal it keeps going, since a type literal merges with nothing and its member is part of the
// enclosing member's shape. A call, construct or index signature has no name, so its symbol is the
// interface's `__call`, `__new` or `__index` member, which merges with the library's the same way.
func memberMergingWithLibrary(ruleContext Context, node *ast.Node) (*ast.Node, *ast.Symbol) {
	if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
		return nil, nil
	}
	for current := node; current != nil; current = current.Parent {
		switch current.Kind {
		case ast.KindPropertySignature, ast.KindMethodSignature, ast.KindCallSignature,
			ast.KindConstructSignature, ast.KindIndexSignature:
			if current.Parent == nil || current.Parent.Kind != ast.KindInterfaceDeclaration {
				continue
			}
		case ast.KindFunctionDeclaration:
		case ast.KindBlock:
			return nil, nil
		default:
			continue
		}
		symbol := ruleContext.TypeChecker.GetSymbolOfDeclaration(current)
		if !IsDeclaredByLibrary(ruleContext.Program, symbol) {
			return nil, nil
		}
		return current, symbol
	}
	return nil, nil
}

// isSignatureIdenticalTo reports whether source restates target exactly; see InsideMemberRestatingLibrary.
func isSignatureIdenticalTo(typeChecker *checker.Checker, source *checker.Signature, target *checker.Signature) bool {
	if len(source.Parameters()) != len(target.Parameters()) ||
		source.MinArgumentCount() != target.MinArgumentCount() ||
		typeChecker.HasEffectiveRestParameter(source) != typeChecker.HasEffectiveRestParameter(target) ||
		len(source.TypeParameters()) != len(target.TypeParameters()) {
		return false
	}
	// Each type of source's is read with its type parameters standing for target's, so `<U>(value: U)`
	// restates `<V>(value: V)`.
	var mapper *checker.TypeMapper
	if len(target.TypeParameters()) != 0 {
		mapper = checker.NewTypeMapper(source.TypeParameters(), target.TypeParameters())
	}
	identical := func(sourceType *checker.Type, targetType *checker.Type) bool {
		if sourceType == nil || targetType == nil {
			return sourceType == nil && targetType == nil
		}
		if mapper == nil {
			return checker.CheckerIsTypeIdenticalTo(typeChecker, sourceType, targetType)
		}
		return checker.CheckerIsTypeIdenticalTo(typeChecker,
			checker.CheckerInstantiateType(typeChecker, sourceType, mapper), targetType)
	}
	for index, targetParameter := range target.TypeParameters() {
		sourceParameter := source.TypeParameters()[index]
		if !identical(typeChecker.GetConstraintOfTypeParameter(sourceParameter),
			typeChecker.GetConstraintOfTypeParameter(targetParameter)) ||
			!identical(typeChecker.GetDefaultFromTypeParameter(sourceParameter),
				typeChecker.GetDefaultFromTypeParameter(targetParameter)) {
			return false
		}
	}
	if (source.ThisParameter() == nil) != (target.ThisParameter() == nil) ||
		source.ThisParameter() != nil && !identical(typeChecker.GetTypeOfSymbol(source.ThisParameter()),
			typeChecker.GetTypeOfSymbol(target.ThisParameter())) {
		return false
	}
	for index := range target.Parameters() {
		if !identical(typeChecker.GetTypeAtPosition(source, index), typeChecker.GetTypeAtPosition(target, index)) {
			return false
		}
	}
	sourcePredicate := typeChecker.GetTypePredicateOfSignature(source)
	targetPredicate := typeChecker.GetTypePredicateOfSignature(target)
	if sourcePredicate != nil || targetPredicate != nil {
		return sourcePredicate != nil && targetPredicate != nil &&
			sourcePredicate.Kind() == targetPredicate.Kind() &&
			sourcePredicate.ParameterIndex() == targetPredicate.ParameterIndex() &&
			identical(sourcePredicate.Type(), targetPredicate.Type())
	}
	return identical(typeChecker.GetReturnTypeOfSignature(source), typeChecker.GetReturnTypeOfSignature(target))
}

// IsDeclaredByLibrary reports whether a merged symbol has a declaration in a library's file rather than
// the program's. It answers about files and hands back no node, which the type-reach guard trusts.
func IsDeclaredByLibrary(program Program, symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	for _, merged := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(merged)
		if file != nil && isLibraryFile(program, file) {
			return true
		}
	}
	return false
}

// IsExportOfModuleImplementedElsewhere reports whether a declaration is exported from an ambient module
// declaration, `declare module 'shop/http' { export interface HttpRequest {} }`, whose module no source
// file of this program implements: a runtime, a host or a package provides it. Programs import its
// exports by that module's name, so their spelling is the module's API, and a house convention for the
// repository's own types does not reach it.
//
// It is the third case of one question, whether a name is someone else's surface. A lib file declares
// it, or an installed package does (MergesWithLibrary), or a module the program declares but does not
// implement exports it (this). The first two ask where the name's declarations live; this asks where the
// module's do.
//
// Both halves are the compiler's answers, never a name pattern. Exported is the binder's: the declaration's
// symbol has the module for its parent, which also holds a declaration with no `export` in a module
// body with no export list, since TypeScript exports every declaration there. Implemented is the
// checker's: its symbol for the module name is the one every import of that name binds to, and when the
// declaration augments a module the program resolves (`declare module './Store'` inside a module, or a
// package's name), that symbol is merged with the module's file. A file of the program among its
// declarations means the program implements the module, so its exports are judged like any other; a lib
// or node_modules file there is the package's, which leaves the exports someone else's.
//
// A name the program would also reach through a path alias still answers true: the checker binds every
// import of a name a global `declare module` declares to that declaration, ahead of resolution, and the
// program never resolves the declaration's own name, so no answer here reaches the aliased file. That
// errs toward silence. Only a direct member of the module's body is asked about.
//
// It hands back no node, which the type-reach guard trusts: it climbs from the declaration it is handed to
// its module, and reads the module's declarations only for whether each is a file, and a library's.
//
// The rule declares NeedsTypeChecker and ReadsCompilerOptions | ReadsDefaultLibrary |
// ReadsModuleResolution, as for MergesWithLibrary, and with no checker or program it answers false.
func IsExportOfModuleImplementedElsewhere(ruleContext Context, declaration *ast.Node) bool {
	if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
		return false
	}
	body := declaration.Parent
	if body == nil || body.Kind != ast.KindModuleBlock {
		return false
	}
	moduleDeclaration := body.Parent
	if !ast.IsModuleDeclaration(moduleDeclaration) ||
		moduleDeclaration.AsModuleDeclaration().Name().Kind != ast.KindStringLiteral {
		return false
	}
	if declaration.Symbol() == nil || declaration.Symbol().Parent() == nil {
		return false
	}
	module := ruleContext.TypeChecker.GetSymbolAtLocation(moduleDeclaration.Name())
	if module == nil {
		return false
	}
	for _, implementation := range module.Declarations() {
		if ast.IsSourceFile(implementation) &&
			!isLibraryFile(ruleContext.Program, implementation.AsSourceFile()) {
			return false
		}
	}
	return true
}

// InsideExportOfModuleImplementedElsewhere reports whether node is, or sits inside, a declaration
// IsExportOfModuleImplementedElsewhere answers true for: a function, an interface or a class a module the
// program does not implement exports, with everything in its signature and its members. A rule judging a
// declaration's shape asks this, since that shape is the module's contract with its callers, as its
// names are: `declare module 'shop/json' { export function decodeJson<T>(text: string): T; }` is an
// intrinsic its runtime lowers by the `T` each caller passes, which the program cannot rewrite.
//
// The walk goes up from node to the first member of a module body and asks about that one, so a
// declaration inside a namespace inside the module, whose body is the namespace's, answers false, as
// IsExportOfModuleImplementedElsewhere does for anything but a direct member. A variable statement has
// no symbol of its own and answers false too.
//
// The rule declares what IsExportOfModuleImplementedElsewhere's does, and with no checker or program it
// answers false.
func InsideExportOfModuleImplementedElsewhere(ruleContext Context, node *ast.Node) bool {
	for current := node; current != nil && current.Parent != nil; current = current.Parent {
		if current.Parent.Kind == ast.KindModuleBlock {
			return IsExportOfModuleImplementedElsewhere(ruleContext, current)
		}
	}
	return false
}

// isLibraryFile reports whether file is a library's rather than the program's: a default library file,
// or a file the compiler found by searching node_modules. Both answers are the program's own, never a
// path test (see MergesWithLibrary).
func isLibraryFile(program Program, file *ast.SourceFile) bool {
	return IsSourceFileDefaultLibrary(program, file) || program.IsSourceFileFromExternalLibrary(file)
}

// DefaultLibraryGlobalsCarrying returns the global interfaces and classes a default library declares
// whose declared type has a member of the given name, as the checker names it: a well-known symbol's
// member late-binds to a checker-made name, so `[Symbol.replace]` is asked by its symbol's Name() rather
// than by its text. The member is asked of the declared type, since a symbol's own member table holds a
// computed key as `__computed` and cannot prefilter. A lib interface merged with the program's own
// declarations is asked as merged.
//
// The scan over the checker's globals is done once per checker, and each name once more, remembered
// until another program asks (defaultLibraryGlobals). It reads lib and whatever merges into lib's
// globals, all of which the type fingerprint's global component hashes.
//
// The rule declares NeedsTypeChecker and ReadsCompilerOptions | ReadsDefaultLibrary. With no checker or
// program it answers nil.
func DefaultLibraryGlobalsCarrying(ruleContext Context, memberName string) []*ast.Symbol {
	typeChecker := ruleContext.TypeChecker
	if typeChecker == nil || ruleContext.Program == nil {
		return nil
	}

	defaultLibraryGlobals.Lock()
	if defaultLibraryGlobals.byChecker == nil || defaultLibraryGlobals.program != ruleContext.Program.Identity() {
		defaultLibraryGlobals.program = ruleContext.Program.Identity()
		defaultLibraryGlobals.byChecker = map[*checker.Checker]*defaultLibraryCheckerGlobals{}
	}
	entry := defaultLibraryGlobals.byChecker[typeChecker]
	if entry == nil {
		entry = &defaultLibraryCheckerGlobals{carriersByMember: map[string][]*ast.Symbol{}}
		defaultLibraryGlobals.byChecker[typeChecker] = entry
	}
	defaultLibraryGlobals.Unlock()

	if carriers, found := entry.carriersByMember[memberName]; found {
		return carriers
	}
	if !entry.scanned {
		for global := range checker.GlobalsOfChecker(typeChecker).Values() {
			if global.Flags()&(ast.SymbolFlagsInterface|ast.SymbolFlagsClass) != 0 &&
				IsSymbolFromDefaultLibrary(ruleContext.Program, global) {
				entry.libraryGlobals = append(entry.libraryGlobals, global)
			}
		}
		entry.scanned = true
	}
	var carriers []*ast.Symbol
	for _, global := range entry.libraryGlobals {
		declaredType := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, global)
		if checker.CheckerGetPropertyOfType(typeChecker, declaredType, memberName) != nil {
			carriers = append(carriers, global)
		}
	}
	entry.carriersByMember[memberName] = carriers
	return carriers
}

// IsDeclaredOnlyInDefaultLibraries reports whether every declaration with a source file is in a
// default library. Missing files, an empty symbol, and nil are accepted, preserving the built-in-array
// exemption's vacuous-all query rather than the any query above. It hands back no syntax.
func IsDeclaredOnlyInDefaultLibraries(program Program, symbol *ast.Symbol) bool {
	if symbol == nil {
		return true
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file != nil && !IsSourceFileDefaultLibrary(program, file) {
			return false
		}
	}
	return true
}
