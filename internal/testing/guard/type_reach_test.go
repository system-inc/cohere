package guard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/go_types"
)

// A rule claims TypeReach Shapes only where nothing it can run reads into an imported function's body, and
// this is what makes the claim checked rather than trusted.
//
// A shape-keyed rule's findings on a file replay while the shapes of the files it imports are unchanged:
// all their text but its plain comments and spacing (program.FileShape). A rule that reaches an imported
// declaration through the checker (a symbol's declarations, a signature's declaration) and then reads the text
// under it reads what no shape covers, and keyed on shapes it would replay a finding after the comment it read
// had changed: zero findings, forever, indistinguishable from a clean tree. The scan refuses a rule that descends
// into the declaration at all (a body, its children, its statements), which is more than that: a shape holds
// every node.
//
// So this loads the rule packages with their types, and for each rule file follows every function the
// file refers to, across packages and through helpers, to a fixed point. A rule that can reach both an
// imported-declaration accessor and a descent accessor may not claim Shapes. The scan cannot tell an
// imported declaration from one in the rule's own file, so it refuses more than it must: a refused claim
// costs re-runs, an admitted wrong one costs a stale verdict.
//
// Descent includes reading text. A rule can take a declaration's file and slice its text across the
// declaration's range, body and all, so `.Text()` on any source file but the rule context's own counts,
// and so do the helpers that read a node's text out of its file (@system_cohere_lint found this way in).
//
// A trusted reader (ownFileDeclarationReaders) is where the scan stops following a rule, so a reader is held to
// more than a rule: from its own body, through everything it calls, it may reach no descent accessor and no
// initializer at all. Its declaration reads are what it is trusted for; a body read added to it would
// otherwise reach every rule that calls it unseen. The shapeReaders are not held to this: reading another
// file's nodes is their job, and none reads its text.
//
// A rule that reaches the program's other files directly (rule.Program's ReadsOtherFiles methods) may not
// claim Shapes either: no shape covers a file read whole.
//
// A call through an interface cannot be followed, since its target is not known here. Rather than trust
// that no helper is called that way, any rule that reaches an interface method taking an *ast.Node fails:
// a future visitor-style helper turns this red instead of blind.
//
// It reads the overlay `GOFLAGS` names, if any (guardOverlay), never the one `go test -overlay` names.
func TestRulesClaimShapesOnlyWhereTheScanAllowsIt(test *testing.T) {
	test.Parallel()

	loaded := lintPackages(test, rulesTree, guardOverlay(test))
	requireEveryRulePackage(test, loaded)
	scan := scanTypeReach(test, rulesTree, loaded)
	if len(scan.claims) == 0 && len(scan.mayReadImportedBodies) == 0 {
		test.Fatal("the scan found no rules at all, so this test proved nothing")
	}
	if len(scan.mayReadImportedBodies) == 0 {
		// Dozens of rules reach a declaration and descend today. Zero would mean the scan stopped seeing
		// the accessors, which would admit every claim.
		test.Fatal("no rule reaches both an imported declaration and a body, which is implausible: the scan is blind")
	}
	for _, path := range scan.callsNodeInterfaces {
		test.Errorf("%s reaches a call through an interface that takes an *ast.Node, which this scan cannot follow, "+
			"so what it reads of an imported declaration is unknown; call the helper directly", path)
	}
	for _, name := range scan.missingTrustedReaders {
		test.Errorf("%s is trusted as a declaration reader, and no function of that name was found to read", name)
	}
	for _, name := range scan.trustedReadersReachingBodies {
		test.Errorf("%s is trusted as a declaration reader, yet it or something it calls reaches a descent "+
			"accessor or an initializer, which would carry another file's body into every rule calling it; "+
			"read only files, kinds and identities there, or stop trusting it", name)
	}
	for _, name := range scan.claims {
		if scan.readsOtherFiles[name] != "" {
			test.Errorf("rule %q claims TypeReach Shapes and reaches the program's other files (%s), which no "+
				"shape covers; leave it on Contents", name, scan.readsOtherFiles[name])
		}
		if scan.mayReadImportedBodies[name] {
			test.Errorf("rule %q claims TypeReach Shapes and can reach both an imported declaration and a body "+
				"(%s), so a shape-keyed replay could serve a finding computed against a body that changed; "+
				"leave it on Contents", name, scan.reason[name])
		}
	}
	requireShapesClaimRows(test, scan)
}

// requireShapesClaimRows requires a row in shapesClaimRows of every rule that claims Shapes and can reach another
// file's declaration (#posgrd1).
//
// This scan sees that such a rule reaches the declaration, and not what it does there: whether it reads where the
// declaration sits, or compares that with a place in its own file, which no shape covers. The rule harness sees that by
// running the rule, and only on a fixture where its verdict rests on another file, which is what a row is.
func requireShapesClaimRows(test *testing.T, scan typeReachScan) {
	test.Helper()
	if len(scan.readsDeclarationsOnShapes) == 0 {
		test.Error("no rule on Shapes reaches another file's declaration, which is implausible: the scan is blind")
	}
	rows := shapesClaimRowNames(test)
	for _, name := range slices.Sorted(maps.Keys(scan.readsDeclarationsOnShapes)) {
		if !rows[name] {
			test.Errorf("rule %q claims TypeReach Shapes and can reach another file's declaration (%s), and has no "+
				"row in shapesClaimRows to hold the claim; write one, or read the declaration with "+
				"rule.DeclarationsIn when only this file's is wanted", name, scan.readsDeclarationsOnShapes[name])
		}
	}
}

// shapesClaimRowNames reads the rules shapesClaimRows names out of its source, since a test file of another package
// can't be imported.
func shapesClaimRowNames(test *testing.T) map[string]bool {
	test.Helper()
	paths, globError := filepath.Glob("../../typescript_language/rules/shapes_claim_rows*_test.go")
	if globError != nil {
		test.Fatal(globError)
	}
	names := map[string]bool{}
	for _, path := range paths {
		file, parseError := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			pair, isPair := node.(*ast.KeyValueExpr)
			if !isPair {
				return true
			}
			key, isIdentifier := pair.Key.(*ast.Ident)
			literal, isLiteral := pair.Value.(*ast.BasicLit)
			if isIdentifier && isLiteral && key.Name == "rule" {
				if name, unquoteError := strconv.Unquote(literal.Value); unquoteError == nil {
					names[name] = true
				}
			}
			return true
		})
	}
	if len(names) == 0 {
		test.Fatal("no row was found in shapesClaimRows, so this checked nothing")
	}
	return names
}

type typeReachScan struct {
	claims                []string
	mayReadImportedBodies map[string]bool
	reason                map[string]string

	// callsNodeInterfaces is every rule file that reaches a call through an interface taking an *ast.Node,
	// which the scan cannot follow.
	callsNodeInterfaces []string

	// readsOtherFiles is each rule that reaches one of rule.Program's ReadsOtherFiles methods, by name, with
	// its rule file.
	readsOtherFiles map[string]string

	// readsDeclarationsOnShapes is each rule that claims Shapes and can reach another file's declaration, by name,
	// with its rule file.
	readsDeclarationsOnShapes map[string]string

	// trustedReadersReachingBodies is every trusted reader whose body reaches a descent accessor or an
	// initializer, and missingTrustedReaders every trusted name the loaded packages declare no function for.
	trustedReadersReachingBodies []string
	missingTrustedReaders        []string
}

// ownFileDeclarationReaders are functions that read a symbol's declarations and hand back nothing of
// another file's syntax, so reaching one is not reaching an imported declaration, and the scan does not
// follow into them, since the accessor inside each is the point of it (#9bjjk4a). Their own tests prove
// them:
//
//   - rule.DeclarationsIn filters to the file it is handed, and is trusted only when handed the rule's
//     own ctx.SourceFile;
//   - rule.IsDeclaredOnlyInDeclarationFiles, rule.IsDeclaredInASourceFile, rule.IsDeclaredByADependency,
//     rule.IsDependencyDeclaration and rule.IsDeclaredInPackage answer a bool about which files declare a
//     symbol;
//   - rule.IsFirstDeclaredInDeclarationFile answers only the first declaration's file kind, preserving
//     the order-sensitive query used by core.resolvesToAGlobal. Its tests cover mixed files in both orders.
//   - rule.HasDeclarations answers only existence; rule.IsDeclaredInANonDeclarationFile ignores
//     missing files, unlike IsDeclaredInASourceFile. Their tests pin empty and mixed-order inputs.
//   - rule.IsDeclaredInANonDeclarationFileOutside leaves out declarations inside a node, comparing
//     offsets only for declarations in that node's own file and judging any other by its file kind.
//     Its test plants a foreign declaration at offsets inside the node, which must still count.
//   - rule.IsSymbolFromDefaultLibrary and rule.IsDeclaredOnlyInDefaultLibraries preserve the any and
//     vacuous-all default-library queries. Their tests distinguish ordinary declaration files and
//     mixed library/source declarations in both orders.
//   - rule.IsDeclaredByLibrary answers whether any declaration is in a default library or an installed
//     package's file. Its test pins both kinds beside a source declaration in either order.
//   - rule.IsExportOfModuleImplementedElsewhere climbs from the declaration it is handed to the ambient
//     module around it, which no function body can hold, and reads that module's declarations only for
//     whether each is a file and a library's. consistency-require-type-suffix's fixtures hold both answers.
//   - rule.SignatureDeclarationOf answers a signature's declaration as scalars, its kind, whether it has a body or
//     is abstract, and whether its file is the program's own source. TestSignatureDeclarationOfTellsATypePositionFrom
//     ABody edits each declaration it reads and holds the answer moving with it.
var ownFileDeclarationReaders = map[string]bool{
	// Scalar identity comparisons; tests pin own/foreign declarations in both checker orders.
	"rule.HasDeclaration":        true,
	"rule.HasDeclarationInSet":   true,
	"rule.FirstDeclarationInSet": true,
	"rule.IsDeclaredInFile":      true,
	// Scalar provenance/count queries: mixed-order and empty/missing-file tests preserve each contract.
	"rule.IsResolvedSymbol":                       true,
	"rule.HasDeclarations":                        true,
	"rule.IsDeclaredInANonDeclarationFile":        true,
	"rule.IsDeclaredInANonDeclarationFileOutside": true,
	"rule.IsSymbolFromDefaultLibrary":             true,
	"rule.IsDeclaredOnlyInDefaultLibraries":       true,
	"rule.IsDeclaredByLibrary":                    true,
	"rule.IsExportOfModuleImplementedElsewhere":   true,
	"rule.IsFirstDeclaredInDeclarationFile":       true,
	"rule.DeclarationsIn":                         true,
	"rule.IsDeclaredOnlyInDeclarationFiles":       true,
	"rule.IsDeclaredInASourceFile":                true,
	"rule.IsDeclaredByADependency":                true,
	"rule.IsDependencyDeclaration":                true,
	"rule.IsDeclaredInPackage":                    true,
	"rule.SignatureDeclarationOf":                 true,
}

// shapeReaders read other files' declarations, and only what a shape covers, and hand back no syntax at
// all, so the scan does not follow into them either. Each holds that two ways, neither of them this scan's
// trust: TestShapeReadersHandBackNoSyntax checks that no result can carry a node, a symbol or any other
// compiler value a caller could descend from, and none of them reads another file's text or positions, by
// reading it (#9bjjk4a):
//
//   - rule.ExportNameIn follows imports and re-exports through other files' export syntax to the export
//     of a module an expression names, the React compiler lowering's callee origin;
//   - rule.ImportBindingOf reads how a name is bound in its own file, the lowering's global loads;
//   - rule.IsReactPragmaBinding checks that the identifier is in its home file, and reads how each declaration
//     of it takes its binding. The scan also requires ctx.SourceFile as its home argument. Wrong-file and
//     cache-invalidation tests hold both.
var shapeReaders = map[string]bool{
	"rule.IsReactPragmaBinding": true,
	"rule.ExportNameIn":         true,
	"rule.ImportBindingOf":      true,
}

// A shape reader's answer is plain data. A result that could carry a compiler value would let a caller
// take a node from another file and descend into its body, which is the read the scan exists to see, so
// the trust in shapeReaders rests on this.
func TestShapeReadersHandBackNoSyntax(test *testing.T) {
	test.Parallel()

	var rulePackage *go_types.Package
	for _, lintPackage := range lintPackages(test, rulesTree, guardOverlay(test)) {
		if strings.HasSuffix(lintPackage.ImportPath, "/internal/typescript_language/rule") {
			rulePackage = lintPackage
		}
	}
	if rulePackage == nil || rulePackage.Types == nil || len(rulePackage.Errors) > 0 {
		test.Fatalf("loading the rule package: %v", rulePackage)
	}
	scope := rulePackage.Types.Scope()
	for name := range shapeReaders {
		function, ok := scope.Lookup(strings.TrimPrefix(name, "rule.")).(*types.Func)
		if !ok {
			test.Errorf("shapeReaders names %s, which is not a function in the rule package", name)
			continue
		}
		results := function.Signature().Results()
		for index := range results.Len() {
			if carried := carriesCompilerValue(results.At(index).Type(), map[types.Type]bool{}); carried != "" {
				test.Errorf("%s hands back %s, which carries %s: a caller could descend from it into another file",
					name, types.TypeString(results.At(index).Type(), nil), carried)
			}
		}
	}
}

// carriesCompilerValue names the first compiler type subject can hold, through pointers, slices, arrays,
// maps, channels, struct fields, functions and interfaces, or "" when it holds none.
//
// Mutates: seen the caller's set of types already walked, shared down the recursion so a cycle ends
func carriesCompilerValue(subject types.Type, seen map[types.Type]bool) string {
	// The shim's types are aliases of the compiler's, which only name their package once unaliased.
	unaliased := types.Unalias(subject)
	if seen[unaliased] {
		return ""
	}
	seen[unaliased] = true
	if named, ok := unaliased.(*types.Named); ok && named.Obj().Pkg() != nil &&
		strings.Contains(named.Obj().Pkg().Path(), "TypeScript/tsc") {
		return types.TypeString(unaliased, nil)
	}
	switch typed := unaliased.Underlying().(type) {
	case *types.Pointer:
		return carriesCompilerValue(typed.Elem(), seen)
	case *types.Slice:
		return carriesCompilerValue(typed.Elem(), seen)
	case *types.Array:
		return carriesCompilerValue(typed.Elem(), seen)
	case *types.Chan:
		return carriesCompilerValue(typed.Elem(), seen)
	case *types.Map:
		if carried := carriesCompilerValue(typed.Key(), seen); carried != "" {
			return carried
		}
		return carriesCompilerValue(typed.Elem(), seen)
	case *types.Struct:
		for index := range typed.NumFields() {
			if carried := carriesCompilerValue(typed.Field(index).Type(), seen); carried != "" {
				return carried
			}
		}
	case *types.Signature, *types.Interface:
		// A function or an interface value can close over anything.
		return types.TypeString(unaliased, nil)
	}
	return ""
}

// isImportedDeclarationField reports a symbol's own declaration fields, the nodes a symbol carries from
// whichever file declared it. Matched on the receiver rather than the name: VariableDeclarationList and
// VariableStatement also have a field called Declarations, and that is the rule's own file's syntax.
func isImportedDeclarationField(selection *types.Selection) bool {
	if selection.Kind() != types.FieldVal {
		return false
	}
	name := selection.Obj().Name()
	return (name == "Declarations" || name == "ValueDeclaration") && isCompilerType(selection.Recv(), "ast", "Symbol")
}

// isImportedDeclarationAccessor reports a compiler function or method that takes a symbol or a signature
// and hands back nodes, or any checker method that hands back nodes: Signature.Declaration,
// Checker.GetTypeOnlyAliasDeclaration and GetIndexSignaturesAtLocation, and the compiler's own helpers,
// like ast.GetDeclarationOfKind, that read a symbol's declarations where this scan does not follow.
// Matched by shape rather than by a list of names, so a helper nobody listed still counts.
func isImportedDeclarationAccessor(object types.Object) bool {
	signature, ok := calledFunction(object)
	if !ok {
		return false
	}
	takes := signature.Recv() != nil && (isDeclarationSource(signature.Recv().Type()) ||
		isCompilerType(signature.Recv().Type(), "checker", "Checker"))
	for index := range signature.Params().Len() {
		takes = takes || isDeclarationSource(signature.Params().At(index).Type())
	}
	if !takes {
		return false
	}
	for index := range signature.Results().Len() {
		if isCompilerType(signature.Results().At(index).Type(), "ast", "Node") {
			return true
		}
	}
	return false
}

// isDeclarationSource reports the types a declaration can be read off: a symbol, a signature, or an index
// signature's info.
func isDeclarationSource(subject types.Type) bool {
	return isCompilerType(subject, "ast", "Symbol") || isCompilerType(subject, "checker", "Signature") ||
		isCompilerType(subject, "checker", "IndexInfo")
}

// otherFileProgramMethods are rule.Program's methods that hand a rule another file, or the file system the
// program read it from: each needs ReadsOtherFiles.
var otherFileProgramMethods = map[string]bool{
	"GetSourceFileForResolvedModule": true,
	"SourceFiles":                    true,
	"GetSourceFile":                  true,
	"FileSystem":                     true,
}

// isOtherFileProgramRead reports a call of one of otherFileProgramMethods on rule.Program, or on any type
// of the rule package that implements it under the same name.
func isOtherFileProgramRead(selection *types.Selection) bool {
	if selection.Kind() != types.MethodVal || !otherFileProgramMethods[selection.Obj().Name()] {
		return false
	}
	return selection.Obj().Pkg() != nil &&
		strings.HasSuffix(selection.Obj().Pkg().Path(), "/internal/typescript_language/rule")
}

// isCompilerType reports whether subject is the compiler's packageName.typeName, through pointers,
// slices and aliases. The shim spells every compiler type as an alias (`type Symbol = ast.Symbol`), so a
// rule's variable can carry the alias rather than the named type, and a check that missed it went blind
// to every such read.
func isCompilerType(subject types.Type, packageName string, typeName string) bool {
	current := subject
	for {
		current = types.Unalias(current)
		if pointer, ok := current.(*types.Pointer); ok {
			current = pointer.Elem()
			continue
		}
		if slice, ok := current.(*types.Slice); ok {
			current = slice.Elem()
			continue
		}
		break
	}
	named, ok := current.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	return strings.Contains(named.Obj().Pkg().Path(), "TypeScript/tsc") && named.Obj().Pkg().Name() == packageName &&
		named.Obj().Name() == typeName
}

// isDescentAccessor reports the ways a rule reads below a node it was handed: its body, its children, its
// statements, or its text.
func isDescentAccessor(name string) bool {
	return name == "Body" ||
		name == "FunctionBody" ||
		name == "GetFunctionBody" ||
		name == "Statements" ||
		name == "Children" ||
		name == "IterChildren" ||
		name == "VisitEachChild" ||
		strings.HasPrefix(name, "ForEachChild") ||
		name == "GetTextOfNode" ||
		name == "GetSourceTextOfNodeFromSourceFile" ||
		name == "GetTextOfNodeFromSourceText"
}

// isOwnSourceFile reports whether an expression is the rule context's own file, `<context>.SourceFile`,
// whose text a rule may read in full: its own bytes are in every key it has.
func isOwnSourceFile(expression ast.Expr, typeInformation *types.Info) bool {
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "SourceFile" {
		return false
	}
	selection := typeInformation.Selections[selector]
	if selection == nil {
		return false
	}
	receiver := selection.Recv()
	if pointer, ok := receiver.(*types.Pointer); ok {
		receiver = pointer.Elem()
	}
	named, ok := receiver.(*types.Named)
	return ok && named.Obj().Name() == "Context" && named.Obj().Pkg() != nil &&
		strings.HasSuffix(named.Obj().Pkg().Path(), "/internal/typescript_language/rule")
}

// scanTypeReach reads the rule files of loaded, the packages lintPackages read of tree with an overlay in place of
// the files it names, a rule file being one below tree's rules directory.
func scanTypeReach(test *testing.T, tree lintTree, loaded []*go_types.Package) typeReachScan {
	test.Helper()

	type body struct {
		node            ast.Node
		typeInformation *types.Info
	}
	bodies := map[types.Object]body{}
	trustedBodies := map[string]body{}
	type ruleFile struct {
		path            string
		file            *ast.File
		typeInformation *types.Info
	}
	var ruleFiles []ruleFile
	for _, loadedPackage := range loaded {
		for _, file := range loadedPackage.Syntax {
			path := loadedPackage.FileSet.Position(file.Pos()).Filename
			if strings.Contains(path, tree.rulesDirectory) && !strings.HasSuffix(path, "_test.go") {
				ruleFiles = append(ruleFiles, ruleFile{path, file, loadedPackage.TypeInformation})
			}
			for _, declaration := range file.Decls {
				switch typed := declaration.(type) {
				case *ast.FuncDecl:
					if object := loadedPackage.TypeInformation.Defs[typed.Name]; object != nil && typed.Body != nil {
						bodies[object] = body{typed, loadedPackage.TypeInformation}
						if typed.Recv == nil && ownFileDeclarationReaders[object.Pkg().Name()+"."+object.Name()] {
							trustedBodies[object.Pkg().Name()+
								"."+
								object.Name()] = body{typed, loadedPackage.TypeInformation}
						}
					}
				case *ast.GenDecl:
					for _, spec := range typed.Specs {
						if value, ok := spec.(*ast.ValueSpec); ok {
							for _, name := range value.Names {
								if object := loadedPackage.TypeInformation.Defs[name]; object != nil {
									bodies[object] = body{value, loadedPackage.TypeInformation}
								}
							}
						}
					}
				}
			}
		}
	}

	compiler := func(object types.Object) bool {
		return object != nil && object.Pkg() != nil && strings.Contains(object.Pkg().Path(), "TypeScript/tsc")
	}
	// reaches answers, for one predicate, whether a node or anything it refers to touches a matching
	// compiler accessor, memoized per object and safe on recursion. matchesSelector, when set, decides a
	// selector on its own, for a match that depends on the receiver as well as the accessor.
	reaches := func(
		matches func(types.Object) bool,
		matchesSelector func(*ast.SelectorExpr, *types.Selection, *types.Info) bool,
		matchesCall func(*ast.CallExpr, *types.Info) bool,
	) func(ast.Node, *types.Info) bool {
		memo := map[types.Object]int{} // 1 visiting, 2 no, 3 yes
		var walk func(ast.Node, *types.Info) bool
		follow := func(object types.Object) bool {
			switch memo[object] {
			case 1, 2:
				return false
			case 3:
				return true
			}
			if object.Pkg() != nil && (ownFileDeclarationReaders[object.Pkg().Name()+"."+object.Name()] ||
				shapeReaders[object.Pkg().Name()+"."+object.Name()]) {
				return false
			}
			target, known := bodies[object]
			if !known {
				return false
			}
			memo[object] = 1
			found := walk(target.node, target.typeInformation)
			memo[object] = 2
			if found {
				memo[object] = 3
			}
			return found
		}
		walk = func(node ast.Node, typeInformation *types.Info) bool {
			found := false
			ast.Inspect(node, func(child ast.Node) bool {
				if found {
					return false
				}
				switch typed := child.(type) {
				case *ast.CallExpr:
					if matchesCall != nil && matchesCall(typed, typeInformation) {
						found = true
					}
				case *ast.SelectorExpr:
					selection := typeInformation.Selections[typed]
					if selection != nil &&
						matchesSelector != nil &&
						matchesSelector(typed, selection, typeInformation) {
						found = true
					} else if selection != nil && compiler(selection.Obj()) && matches(selection.Obj()) {
						found = true
					}
				case *ast.Ident:
					object := typeInformation.Uses[typed]
					if compiler(object) && matches(object) {
						found = true
					} else if object != nil && follow(object) {
						found = true
					}
				}
				return !found
			})
			return found
		}
		return walk
	}
	reachesDeclaration := reaches(isImportedDeclarationAccessor,
		func(_ *ast.SelectorExpr, selection *types.Selection, _ *types.Info) bool {
			return isImportedDeclarationField(selection)
		},
		// The trusted reader is trusted only when handed the rule's own file.
		func(call *ast.CallExpr, typeInformation *types.Info) bool {
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return false
			}
			object := typeInformation.Uses[selector.Sel]
			if object == nil ||
				object.Pkg() == nil ||
				(object.Pkg().Name()+"."+object.Name() != "rule.DeclarationsIn" &&
					object.Pkg().Name()+"."+object.Name() != "rule.IsReactPragmaBinding") {
				return false
			}
			return len(call.Args) == 0 || !isOwnSourceFile(call.Args[0], typeInformation)
		})
	readsForeignText := func(selector *ast.SelectorExpr, selection *types.Selection, typeInformation *types.Info) bool {
		return selector.Sel.Name == "Text" &&
			compiler(selection.Obj()) &&
			selection.Kind() == types.MethodVal &&
			strings.Contains(types.TypeString(selection.Recv(), nil), "SourceFile") &&
			!isOwnSourceFile(selector.X, typeInformation)
	}
	reachesDescent := reaches(func(object types.Object) bool { return isDescentAccessor(object.Name()) },
		readsForeignText, nil)
	// A trusted reader is held to descent and to initializers too: the declarations it reads may be another
	// file's, and an initializer can hold a function body.
	reachesReaderDescent := reaches(
		func(object types.Object) bool {
			return isDescentAccessor(object.Name()) || object.Name() == "Initializer"
		},
		readsForeignText, nil)
	reachesOtherFiles := reaches(func(types.Object) bool { return false },
		func(_ *ast.SelectorExpr, selection *types.Selection, _ *types.Info) bool {
			return isOtherFileProgramRead(selection)
		}, nil)
	reachesNodeInterface := reaches(func(types.Object) bool { return false },
		func(selector *ast.SelectorExpr, selection *types.Selection, typeInformation *types.Info) bool {
			if selection.Kind() != types.MethodVal || !types.IsInterface(selection.Recv()) {
				return false
			}
			signature, ok := selection.Type().(*types.Signature)
			if !ok {
				return false
			}
			for index := range signature.Params().Len() {
				if strings.HasSuffix(types.TypeString(signature.Params().At(index).Type(), nil), "/ast.Node") {
					return true
				}
			}
			return false
		},
		nil,
	)

	scan := typeReachScan{
		mayReadImportedBodies: map[string]bool{},
		reason:                map[string]string{},
		readsOtherFiles:       map[string]string{},

		readsDeclarationsOnShapes: map[string]string{},
	}
	for name := range ownFileDeclarationReaders {
		reader, found := trustedBodies[name]
		switch {
		case !found:
			scan.missingTrustedReaders = append(scan.missingTrustedReaders, name)
		case reachesReaderDescent(reader.node, reader.typeInformation):
			scan.trustedReadersReachingBodies = append(scan.trustedReadersReachingBodies, name)
		}
	}
	sort.Strings(scan.missingTrustedReaders)
	sort.Strings(scan.trustedReadersReachingBodies)
	for _, entry := range ruleFiles {
		name, claimsShapes := ruleLiteralTypeReach(entry.file)
		if name == "" {
			continue
		}
		if claimsShapes {
			scan.claims = append(scan.claims, name)
			if reachesDeclaration(entry.file, entry.typeInformation) {
				scan.readsDeclarationsOnShapes[name] = filepath.Base(filepath.Dir(entry.path)) + "/" +
					filepath.Base(entry.path)
			}
		}
		if reachesDeclaration(entry.file, entry.typeInformation) && reachesDescent(entry.file, entry.typeInformation) {
			scan.mayReadImportedBodies[name] = true
			scan.reason[name] = filepath.Base(filepath.Dir(entry.path)) + "/" + filepath.Base(entry.path)
		}
		if reachesOtherFiles(entry.file, entry.typeInformation) {
			scan.readsOtherFiles[name] = filepath.Base(filepath.Dir(entry.path)) + "/" + filepath.Base(entry.path)
		}
		if reachesNodeInterface(entry.file, entry.typeInformation) {
			scan.callsNodeInterfaces = append(
				scan.callsNodeInterfaces,
				filepath.Base(filepath.Dir(entry.path))+"/"+filepath.Base(entry.path),
			)
		}
	}
	sort.Strings(scan.claims)
	return scan
}

// ruleLiteralTypeReach returns the Name of the first rule.Rule literal in a file, and whether it sets
// TypeReach to rule.TypeReachShapes. Only a key in the literal counts, never a comment.
func ruleLiteralTypeReach(file *ast.File) (string, bool) {
	name, shapes := "", false
	ast.Inspect(file, func(node ast.Node) bool {
		if name != "" {
			return false
		}
		literal, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if _, isRule := ruleLiteralSelector(literal.Type); !isRule {
			return true
		}
		for _, element := range literal.Elts {
			pair, ok := element.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := pair.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch key.Name {
			case "Name":
				// A Name that is not a string literal names nothing, and the scan goes on as if it were unset.
				if nameLiteral, ok := pair.Value.(*ast.BasicLit); ok {
					if unquoted, unquoteError := strconv.Unquote(nameLiteral.Value); unquoteError == nil {
						name = unquoted
					}
				}
			case "TypeReach":
				if value, ok := pair.Value.(*ast.SelectorExpr); ok && value.Sel.Name == "TypeReachShapes" {
					shapes = true
				}
			}
		}
		return false
	})
	return name, shapes
}
