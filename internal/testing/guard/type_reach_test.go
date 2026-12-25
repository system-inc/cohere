package guard

import (
	"fmt"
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
	_ "github.com/system-inc/cohere/internal/typescript_language/every_rule"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A rule claims TypeReach Shapes only where nothing it can run reads an imported declaration's text, and this is
// what makes the claim checked rather than trusted.
//
// A shape-keyed rule's findings on a file replay while the shapes of the files it imports are unchanged:
// all their text but its plain comments and spacing (program.FileShape). A rule that reaches an imported
// declaration through the checker (a symbol's declarations, a signature's declaration) and then reads the text
// under it reads what no shape covers, and keyed on shapes it would replay a finding after the comment it read
// had changed: zero findings, forever, indistinguishable from a clean tree. Reading the declaration's nodes, a body
// among them, is safe: a shape holds every node.
//
// So this loads the rule packages with their types, and for each rule file follows every function the
// file refers to, across packages and through helpers, to a fixed point. A rule that can reach both another file, by
// an imported-declaration accessor or one of rule.Program's, and a text accessor may not claim Shapes. The scan cannot
// tell an imported declaration from one in the rule's own file, so it refuses more than it must: a refused claim costs
// re-runs, an admitted wrong one costs a stale verdict.
//
// A rule can take a declaration's file and slice its text across the declaration's range, so `.Text()` on any
// source file but the rule context's own counts, and so do the helpers that read a node's text out of its file
// (@system_cohere_lint found this way in). A node's own Text, an identifier's name or a literal's value, is syntax.
// What a rule's ProgramFingerprint reads is left out: a hash of a file's text moves whenever the file does, so text
// read there can only judge again.
//
// A trusted reader (ownFileDeclarationReaders) is where the scan stops following a rule, so a reader is held to
// more than a rule: from its own body, through everything it calls, it may reach no descent accessor and no
// initializer at all. Its declaration reads are what it is trusted for; a body read added to it would
// otherwise reach every rule that calls it unseen. The shapeReaders are not held to this: reading another
// file's nodes is their job, and none reads its text.
//
// A rule that reaches the program's other files directly (rule.Program's ReadsOtherFiles methods) may not
// claim Shapes either, unless it has a program fingerprint: its file's key covers what the file imports, and only the
// fingerprint covers the rest. That one holds a file by its shape for a rule claiming Shapes (Program.FileShape), so
// the claim is the same one for the files read that way, and the text refusal and the rows below hold it for them too.
//
// A call through an interface cannot be followed, since its target is not known here. Rather than trust
// that no helper is called that way, any rule that reaches an interface method taking an *ast.Node fails:
// a future visitor-style helper turns this red instead of blind.
//
// It goes by what a call hands back rather than by the names of the ones known to be unsafe, so a function nobody has
// seen is refused the first time a rule on shapes reaches it. A read of the compiler that could hand over a file's
// text, another file, or a node with no node given is answered for in compilerReads. A function the scan holds no body
// of is refused unless unreadPackages answers for its package, and none of those is handed a file or a node but the
// ones that only hold it. A function held in a package-level variable is read as everything written into it, a field
// or an element of it, or handed to a function or a method of its that keeps it there (keptFunctions). A value of ours
// handed to code the scan can't read is followed into every method that code may call, and so is a call through an
// interface (declaredTypes). A question asked of the disk is refused by itself, since no shape answers one
// (shapesDiskReaders).
//
// What it can't see:
//
//   - a file held as an `any` and then handed on, since its type no longer says what it is;
//   - a function put in a table through a local variable, one that holds the table or the function, or through what a
//     function hands back of the table;
//   - the context of an earlier file, kept past its judging, which is taken for the rule's own;
//   - what a ProgramFingerprint leaves behind in a variable for the rule to read;
//   - a method of ours the compiler calls by an interface of its own, as its JSON writer does;
//   - a comparison of places, in this file and another: compilerReads names the calls that give one (readsPlace), and
//     the rows below and the harness hold them;
//   - a part a rule keeps (rule.KeptParts) made of the judged file's own text, or of a place in a file. The file's text
//     is in the key of its findings, so the scan leaves it out of every question, and it is not in the key of its part.
//     The rule's own fixtures hold that, each part read twice, the second time with comments added: expectSteadyParts
//     does for adamic/no-prototype-member-copy;
//   - a part made from the nodes of a file other than the one it is kept for, whose key may not hold that file. The
//     scan refuses such a file's text and not its nodes, and the store can't tell where a part came from.
//     adamic/no-prototype-member-copy reads each file for its own part.
//
// It reads the overlay `GOFLAGS` names, if any (guardOverlay), never the one `go test -overlay` names.
func TestRulesClaimShapesOnlyWhereTheScanAllowsIt(test *testing.T) {
	test.Parallel()

	loaded := lintPackages(test, rulesTree, guardOverlay(test))
	requireEveryRulePackage(test, loaded)
	scan := scanTypeReach(test, rulesTree, loaded)
	if len(scan.claims) == 0 && len(scan.mayReadImportedText) == 0 {
		test.Fatal("the scan found no rules at all, so this test proved nothing")
	}
	if len(scan.mayReadImportedText) == 0 {
		// Several rules reach a declaration and a file's text today. Zero would mean the scan stopped seeing
		// the accessors, which would admit every claim.
		test.Fatal("no rule reaches both an imported declaration and text, which is implausible: the scan is blind")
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
	for _, claim := range scan.unwrittenClaims {
		test.Error(claim)
	}
	if entries := registry.All(); len(entries) == 0 {
		test.Error("the registry holds no rule, so no claim was compared with the one the rule runs by")
	} else {
		for _, difference := range claimsUnlikeTheRegistry(scan, entries) {
			test.Error(difference)
		}
	}
	for _, name := range scan.claims {
		if scan.readsOutsideTheKey[name] != "" {
			test.Errorf("rule %q claims TypeReach Shapes and reads text its program fingerprint doesn't hold (%s), so "+
				"a replay could serve a finding computed against text that changed; hold it in the fingerprint too",
				name, scan.readsOutsideTheKey[name])
		}
		if scan.readsDisk[name] != "" {
			test.Errorf("rule %q claims TypeReach Shapes and reads the disk while judging (%s), and no key holds what "+
				"it finds there, so a replay could serve a finding computed against a file that changed; read it in "+
				"the program fingerprint, or leave the rule on Contents", name, scan.readsDisk[name])
		}
		if scan.unread[name] != "" {
			test.Errorf("rule %q claims TypeReach Shapes and reaches a function this scan can't read (%s), so what it "+
				"reads of another file is unknown; call one whose package the scan loads, or leave it on Contents",
				name, scan.unread[name])
		}
		for _, read := range slices.Sorted(maps.Keys(scan.unanswered[name])) {
			test.Errorf("rule %q claims TypeReach Shapes and reads %s of the compiler (%s), which could hand it "+
				"another file's text; read what it does, and answer for it in compilerReads, or leave the rule on "+
				"Contents", name, read, scan.unanswered[name][read])
		}
		if scan.readsOtherFiles[name] != "" && !scan.fingerprinted[name] {
			test.Errorf("rule %q claims TypeReach Shapes and reaches the program's other files (%s), which no "+
				"shape of what its file imports covers; leave it on Contents, or give it a ProgramFingerprint of them",
				name, scan.readsOtherFiles[name])
		}
		if scan.mayReadImportedText[name] {
			test.Errorf("rule %q claims TypeReach Shapes and can reach both another file and a file's text (%s), so a "+
				"shape-keyed replay could serve a finding computed against a comment that changed; read the other "+
				"file's nodes in place of its text, or leave it on Contents", name, scan.reason[name])
		}
	}
	for _, read := range slices.Sorted(maps.Keys(compilerReads)) {
		if !scan.answered[read] {
			test.Errorf("compilerReads answers for %s, and no rule on Shapes makes that read; take it out", read)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(unreadPackages)) {
		if !scan.called[path] {
			test.Errorf("unreadPackages answers for %s, and no rule calls into it; take it out", path)
		}
	}
	requireKeptPartsAnswers(test, loaded, scan.askedKept)
	requireShapesClaimRows(test, scan)
}

// requireShapesClaimRows requires a row in shapesClaimRows of every rule that claims Shapes and can reach another
// file, by a declaration of it or by the program (#posgrd1).
//
// This scan sees that such a rule reaches the file, and not what it does there: whether it reads where a declaration
// sits, or compares that with a place in its own file, which no shape covers. The rule harness sees that by
// running the rule, and only on a fixture where its verdict rests on another file, which is what a row is.
func requireShapesClaimRows(test *testing.T, scan typeReachScan) {
	test.Helper()
	if len(scan.readsDeclarationsOnShapes) == 0 {
		test.Error("no rule on Shapes reaches another file's declaration, which is implausible: the scan is blind")
	}
	rows := shapesClaimRowNames(test)
	for _, name := range slices.Sorted(maps.Keys(scan.readsDeclarationsOnShapes)) {
		if !rows[name] {
			test.Errorf("rule %q claims TypeReach Shapes and can reach another file (%s), and has no "+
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

// claimsUnlikeTheRegistry says each rule whose claim the scan read otherwise than the registry holds it: what a rule
// runs by is the registry's, and a claim the scan never saw is one it never judged.
func claimsUnlikeTheRegistry(scan typeReachScan, entries []rule.Entry) []string {
	var differences []string
	registered := map[string]bool{}
	for _, entry := range entries {
		registered[entry.Name] = true
		claims := entry.TypeReach == rule.TypeReachShapes
		if claims != slices.Contains(scan.claims, entry.Name) {
			differences = append(differences, fmt.Sprintf("rule %q is registered with TypeReach %q, and the scan read "+
				"its claim to Shapes as %v; write its TypeReach in the rule's own literal, and nowhere else",
				entry.Name, entry.TypeReach, !claims))
		}
		if entry.HasProgramFingerprint != scan.fingerprinted[entry.Name] {
			differences = append(differences, fmt.Sprintf("rule %q is registered with a ProgramFingerprint: %v, and "+
				"the scan read %v; write it in the rule's own literal, and nowhere else",
				entry.Name, entry.HasProgramFingerprint, !entry.HasProgramFingerprint))
		}
	}
	for _, name := range scan.claims {
		if !registered[name] {
			differences = append(differences, fmt.Sprintf("rule %q claims TypeReach Shapes and isn't registered", name))
		}
	}
	return differences
}

type typeReachScan struct {
	claims              []string
	mayReadImportedText map[string]bool
	reason              map[string]string

	// unread is each rule that reaches a function the scan can't answer for, one it holds no body of in a package
	// unreadPackages doesn't name, or hands one a file or a node, by name, with its rule file and the way there.
	unread map[string]string

	// unanswered is each rule that makes a read of the compiler needsAnswer asks about and compilerReads doesn't
	// answer, by name: each such read with the way there.
	unanswered map[string]map[string]string

	// answered is every entry of compilerReads some rule that claims Shapes makes, called every package of
	// unreadPackages some rule calls into, and askedKept every method of rule.KeptParts some rule asks.
	answered  map[string]bool
	called    map[string]bool
	askedKept map[string]bool

	// readsOutsideTheKey is each rule that asks one of keyedReaders while judging, and whose program fingerprint
	// doesn't hold what it reads, by name, with its rule file and the way there.
	readsOutsideTheKey map[string]string

	// readsDisk is each rule that reads the disk while judging, past what shapesDiskReaders answers for, by name, with
	// its rule file and the way there.
	readsDisk map[string]string

	// unwrittenClaims says each rule literal whose claim the scan can't read off it: a Name or a TypeReach that isn't
	// written out, or a claim to Shapes by a file's second rule, since a file is judged for its first.
	unwrittenClaims []string

	// fingerprinted is each rule that has a program fingerprint, by name.
	fingerprinted map[string]bool

	// callsNodeInterfaces is every rule file that reaches a call through an interface taking an *ast.Node,
	// which the scan cannot follow.
	callsNodeInterfaces []string

	// readsOtherFiles is each rule that reaches one of rule.Program's ReadsOtherFiles methods, by name, with
	// its rule file.
	readsOtherFiles map[string]string

	// readsDeclarationsOnShapes is each rule that claims Shapes and can reach another file, by a declaration of it or
	// by the program, by name, with its rule file and the way there.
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
//   - rule.IsLanguageLibraryComputation answers whether every declaration of a called name is the language's own,
//     by its file, its kind and the name it is written under. Its test pins a program's overload beside a library's.
//     rule.IsDeclaredByTheLanguage answers the first of those alone, for any symbol, and
//     rule.IsLanguageTypeRunningOtherCode the first and the last.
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
	"rule.IsLanguageLibraryComputation":           true,
	"rule.IsDeclaredByTheLanguage":                true,
	"rule.IsLanguageTypeRunningOtherCode":         true,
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

// ownFileTextReaders read the text of the file they are handed first, or of the file of the rule context they are
// handed, so a call handing one the rule's own file or its context reads no other file's, and the scan does not follow
// it. Handed any other file, the call is a read of that file's text. A context is taken for the rule's own, since
// giving one another file is refused (setsContextFile):
//
//   - doc_tags.InFile finds the tags of one name in a file's doc comments, and hands them back;
//   - comments.ForFile and comments.LeadingRunFor hand back a file's comments;
//   - type_checking.HasCommentsInRange says whether a stretch of a file holds one;
//   - high_level_intermediate_representation.CompilationOfRoot, UnwrapPreservesMemoization and WrapPreservesMemoization
//     ask the React Compiler's model about a function, which panics on one outside the file its context is on
//     (requireOwnFile). It asks ten rules of ours too, each of which rests on shapes itself
//     (TestEveryCompilationValidatorRestsOnShapes).
var ownFileTextReaders = map[string]bool{
	"comments.ForFile":                 true,
	"comments.LeadingRunFor":           true,
	"doc_tags.InFile":                  true,
	"type_checking.HasCommentsInRange": true,

	"high_level_intermediate_representation.CompilationOfRoot":          true,
	"high_level_intermediate_representation.UnwrapPreservesMemoization": true,
	"high_level_intermediate_representation.WrapPreservesMemoization":   true,
}

// keyedReaders read text no shape covers, each with the function that puts what it reads in a program fingerprint. A
// rule keyed on shapes may ask one while judging only when its own fingerprint reaches that function, so what the
// reader says is in the rule's key, and the scan does not follow into it. That both ask about the same package is for
// the rule's fingerprint rows to hold:
//
//   - rule.InstalledPackageVersion reads an installed package's version from its package.json, which is no file of the
//     program;
//   - rule.InstalledPackageDependencies reads the packages a package.json depends on, and
//     rule.InstalledPackageManifestsFingerprint hashes the package.json of every installed package the program loaded a
//     file of;
//   - module_roots.PackageEntries reads the files a package.json starts, whose names a fingerprint holds;
//   - mapped_module.CanImport asks whether a file is where the program's `paths` map a module's name, in the program or
//     on disk, and mapped_module.CanImportFingerprint holds the answer;
//   - next_configuration.ReactCompilerFor and ReactCompilerOf read next.config and the files it spreads, whose whole
//     text ReactCompilerFingerprint hashes.
var keyedReaders = map[string]string{
	"next_configuration.ReactCompilerFor": "next_configuration.ReactCompilerFingerprint",
	"next_configuration.ReactCompilerOf":  "next_configuration.ReactCompilerFingerprint",

	"mapped_module.CanImport": "mapped_module.CanImportFingerprint",

	"rule.InstalledPackageVersion":      "rule.InstalledPackageVersion",
	"rule.InstalledPackageDependencies": "rule.InstalledPackageManifestsFingerprint",
	"module_roots.PackageEntries":       "module_roots.PackageEntries",
}

// shapesDiskReaders read files off the disk whose bytes a key holds already, each with where. Nothing else a rule on
// shapes judges by may read the disk (isDiskRead): a file read there is another file, whether or not the rule reached
// it by a declaration, and what it says is in no shape.
var shapesDiskReaders = map[string]string{
	"tailwind.DesignSystemForProgramAt": "every path the design system read is recorded, and its findings replay " +
		"only while each still holds (program.DesignSystemKey)",
	"boundaries.rootSpellings": "the root's own link, and a cached run has none: the driver makes the root its real " +
		"path before it finds the settings file the root is taken from",
	"rule.bundledLibraryInterfaceMembers": "the libraries built into cohere, which the key holds as the binary",
}

// isDiskRead reports a function that reads a file, a folder or a link off the disk, or says whether one is there or how
// large or how old it is. The compiler's file system asks all of these, whichever of its packages it is asked by, and
// the shim hands on some of its functions as variables.
func isDiskRead(object types.Object) bool {
	if _, isFunction := object.Type().Underlying().(*types.Signature); !isFunction || object.Pkg() == nil {
		return false
	}
	path := object.Pkg().Path()
	switch {
	case path == "os":
		return true
	case path == "path/filepath" || path == "io/fs":
		switch object.Name() {
		case "EvalSymlinks", "Glob", "ReadDir", "ReadFile", "Stat", "Walk", "WalkDir":
			return qualifiedName(object) != ""
		}
	case strings.Contains(path, "TypeScript/tsc") && strings.Contains(path, "/vfs"):
		switch object.Name() {
		case "DirectoryExists", "FileExists", "GetAccessibleEntries", "ReadFile", "Realpath", "Stat", "WalkDir":
			return true
		}
	}
	return false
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
//   - rule.FileNamesIdentifierHolding answers whether a file's code spells a name that holds a word. Its text only
//     rules out a file no token of which could, which its test holds.
//   - program_facts.DeclaresBeyondItsImports answers whether a file declares something for everyone. Its text only
//     rules out a file with no such declaration below its top level, or one whose word has an escape, an error in
//     itself, which its tests hold.
//   - rule.TokenSpelling hands back a node's tokens with no comment and no spacing between them, which its test holds;
//   - rule.TestsRoutesOf looks at the names of the program's files for the `tests` folders Next serves, and every key
//     holds its answer (source_name.TestsRoutes.KeyFact);
//   - rule.IsReactPragmaBinding checks that the identifier is in its home file, and reads how each declaration
//     of it takes its binding. The scan also requires ctx.SourceFile as its home argument. Wrong-file and
//     cache-invalidation tests hold both.
var shapeReaders = map[string]bool{
	"rule.IsReactPragmaBinding":              true,
	"rule.ExportNameIn":                      true,
	"rule.FileNamesIdentifierHolding":        true,
	"program_facts.DeclaresBeyondItsImports": true,
	"program_facts.nestsAnAmbientModule":     true,
	"rule.TokenSpelling":                     true,
	"rule.ImportBindingOf":                   true,
	"rule.TestsRoutesOf":                     true,
}

// valueCopiers copy a value by reflection, which the scan can't follow, and read nothing of what they carry:
//
//   - high_level_intermediate_representation.deepCopy copies the React compiler lowering's own structs, deciding by
//     their package what to descend into, and carries a node across as the pointer it is.
var valueCopiers = map[string]bool{
	"high_level_intermediate_representation.deepCopy": true,
}

// A shape reader's answer is plain data. A result that could carry a compiler value would let a caller
// take a node from another file and descend into its body, which is the read the scan exists to see, so
// the trust in shapeReaders rests on this.
func TestShapeReadersHandBackNoSyntax(test *testing.T) {
	test.Parallel()

	// The packages that hold them, by the name each is listed under.
	scopes := map[string]*types.Scope{"rule": nil, "program_facts": nil}
	for _, lintPackage := range lintPackages(test, rulesTree, guardOverlay(test)) {
		if lintPackage.Types == nil {
			continue
		}
		name := lintPackage.Types.Name()
		if _, isHolding := scopes[name]; !isHolding ||
			!strings.Contains(lintPackage.ImportPath, "/internal/typescript_language/") {
			continue
		}
		if len(lintPackage.Errors) > 0 {
			test.Fatalf("loading %s: %v", lintPackage.ImportPath, lintPackage.Errors)
		}
		scopes[name] = lintPackage.Types.Scope()
	}
	for name := range shapeReaders {
		packageName, functionName, _ := strings.Cut(name, ".")
		scope := scopes[packageName]
		if scope == nil {
			test.Errorf("shapeReaders names %s, and no package of that name was loaded", name)
			continue
		}
		function, ok := scope.Lookup(functionName).(*types.Func)
		if !ok {
			test.Errorf("shapeReaders names %s, which is not a function in the %s package", name, packageName)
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
// Matched by shape rather than by a list of names, so a helper of that shape nobody listed still counts. One that hands
// back a source file, or takes another type, doesn't.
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
// program read it from: each needs ReadsOtherFiles. Moved is rule.KeptParts', and hands over files of the project.
var otherFileProgramMethods = map[string]bool{
	"GetSourceFileForResolvedModule": true,
	"SourceFiles":                    true,
	"GetSourceFile":                  true,
	"FileSystem":                     true,
	"Augmentations":                  true,
	"Moved":                          true,
}

// isOtherFileProgramRead reports a call of one of otherFileProgramMethods on rule.Program, or on any type
// of the rule package that implements it under the same name.
func isOtherFileProgramRead(selection *types.Selection) bool {
	if selection.Kind() == types.FieldVal || !otherFileProgramMethods[selection.Obj().Name()] {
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

// isRuleName reports a read of a rule's own Name off the variable that holds the rule.
func isRuleName(selector *ast.SelectorExpr, selection *types.Selection, typeInformation *types.Info) bool {
	held := selector.X
	if qualified, isQualified := held.(*ast.SelectorExpr); isQualified {
		held = qualified.Sel
	}
	name, isIdentifier := held.(*ast.Ident)
	if !isIdentifier || selection.Obj().Name() != "Name" {
		return false
	}
	if variable, isVariable := typeInformation.Uses[name].(*types.Var); !isVariable || variable.IsField() ||
		variable.Pkg() == nil || variable.Parent() != variable.Pkg().Scope() {
		return false
	}
	named, ok := types.Unalias(selection.Recv()).(*types.Named)
	return ok && named.Obj().Name() == "Rule" && named.Obj().Pkg() != nil &&
		strings.HasSuffix(named.Obj().Pkg().Path(), "/internal/typescript_language/rule")
}

// isTextAccessor reports the ways a rule reads a node's text out of its file, or a file's text or size off the disk,
// comments and all. A scanner told not to skip trivia hands back each comment as a token.
func isTextAccessor(name string) bool {
	return name == "ReadFile" ||
		name == "SetSkipTrivia" ||
		name == "Stat" ||
		name == "GetTextOfNode" ||
		name == "GetSourceTextOfNodeFromSourceFile" ||
		name == "GetTextOfNodeFromSourceText"
}

// isDescentAccessor reports the ways a trusted reader could read below a node it was handed: its body, its children,
// its statements, or its text.
func isDescentAccessor(name string) bool {
	return name == "Body" ||
		name == "FunctionBody" ||
		name == "GetFunctionBody" ||
		name == "Statements" ||
		name == "Children" ||
		name == "IterChildren" ||
		name == "VisitEachChild" ||
		strings.HasPrefix(name, "ForEachChild") ||
		isTextAccessor(name)
}

// isOwnSourceFile reports whether an expression is the rule context's own file, `<context>.SourceFile`,
// whose text a rule may read in full: its own bytes are in every key it has.
func isOwnSourceFile(expression ast.Expr, typeInformation *types.Info) bool {
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "SourceFile" {
		return false
	}
	selection := typeInformation.Selections[selector]
	return selection != nil && isRuleContext(selection.Recv())
}

// isRuleContext reports the rule package's Context, or a pointer to one.
func isRuleContext(subject types.Type) bool {
	pointed := types.Unalias(subject)
	if pointer, ok := pointed.(*types.Pointer); ok {
		pointed = types.Unalias(pointer.Elem())
	}
	named, ok := pointed.(*types.Named)
	return ok && named.Obj().Name() == "Context" && named.Obj().Pkg() != nil &&
		strings.HasSuffix(named.Obj().Pkg().Path(), "/internal/typescript_language/rule")
}

// isContextFileField reports the rule context's own SourceFile field, however it is reached: through a struct that
// embeds the context, as much as off the context itself.
func isContextFileField(object types.Object) bool {
	if object == nil || object.Name() != "SourceFile" || object.Pkg() == nil ||
		!strings.HasSuffix(object.Pkg().Path(), "/internal/typescript_language/rule") {
		return false
	}
	context, isType := object.Pkg().Scope().Lookup("Context").(*types.TypeName)
	if !isType {
		return false
	}
	structure, isStruct := context.Type().Underlying().(*types.Struct)
	field, isField := object.(*types.Var)
	return isStruct && isField && slices.Contains(slices.Collect(structure.Fields()), field)
}

// declaredObject is the function or variable object was declared as. A method of a generic type is a new object at each
// type the type is used at, and only the declared one has a body to read.
func declaredObject(object types.Object) types.Object {
	switch typed := object.(type) {
	case *types.Func:
		return typed.Origin()
	case *types.Var:
		return typed.Origin()
	}
	return object
}

// isInterfaceMethod reports a method an interface declares, which has no body of its own.
func isInterfaceMethod(object types.Object) bool {
	function, isFunction := object.(*types.Func)
	return isFunction && function.Signature().Recv() != nil && types.IsInterface(function.Signature().Recv().Type())
}

// isProgramMethod reports a method of rule.Program.
func isProgramMethod(function *types.Func) bool {
	receiver := function.Signature().Recv()
	if receiver == nil {
		return false
	}
	named, isNamed := types.Unalias(receiver.Type()).(*types.Named)
	return isNamed && named.Obj().Name() == "Program" && named.Obj().Pkg() != nil &&
		strings.HasSuffix(named.Obj().Pkg().Path(), "/internal/typescript_language/rule")
}

// setsContextFile reports a rule context given a file: by an assignment or a range that writes its SourceFile, by the
// address of it, by a literal that sets one, or by a conversion from another type. What isOwnSourceFile takes for the
// rule's own file may be any other from there on.
func setsContextFile(node ast.Node, typeInformation *types.Info) bool {
	isContextFile := func(target ast.Expr) bool {
		selector, isSelector := ast.Unparen(target).(*ast.SelectorExpr)
		return isSelector && isContextFileField(typeInformation.Uses[selector.Sel])
	}
	switch typed := node.(type) {
	case *ast.AssignStmt:
		return slices.ContainsFunc(typed.Lhs, isContextFile)
	case *ast.RangeStmt:
		return typed.Key != nil && isContextFile(typed.Key) || typed.Value != nil && isContextFile(typed.Value)
	case *ast.UnaryExpr:
		return typed.Op == token.AND && isContextFile(typed.X)
	case *ast.CallExpr:
		converted := typeInformation.Types[typed.Fun]
		return converted.IsType() && len(typed.Args) == 1 && isRuleContext(converted.Type) &&
			!isRuleContext(typeInformation.TypeOf(typed.Args[0]))
	case *ast.CompositeLit:
		if !isRuleContext(typeInformation.TypeOf(typed)) {
			return false
		}
		return slices.ContainsFunc(typed.Elts, func(element ast.Expr) bool {
			pair, isPair := element.(*ast.KeyValueExpr)
			if !isPair {
				return true
			}
			key, isIdentifier := pair.Key.(*ast.Ident)
			return isIdentifier && key.Name == "SourceFile"
		})
	}
	return false
}

// nodeText names what the scan matched, for a refusal to say: a call by its callee, an assignment by its target.
func nodeText(node ast.Node) string {
	switch typed := node.(type) {
	case *ast.CallExpr:
		return types.ExprString(typed.Fun)
	case *ast.AssignStmt:
		return types.ExprString(typed.Lhs[0])
	case *ast.RangeStmt:
		return "a range over " + types.ExprString(typed.X)
	case ast.Expr:
		return types.ExprString(typed)
	}
	return "a statement"
}

// qualifiedName is a function or variable's name after its package's, `rule.DeclarationsIn`, and "" for one of no
// package, and for a method, which may share a function's name and is never trusted by it.
func qualifiedName(object types.Object) string {
	if function, isFunction := object.(*types.Func); isFunction && function.Signature().Recv() != nil {
		return ""
	}
	if object.Pkg() == nil {
		return ""
	}
	return object.Pkg().Name() + "." + object.Name()
}

// isTrustedReader reports a function the scan does not follow into, since what it reads is answered for where its name
// is listed.
func isTrustedReader(object types.Object) bool {
	name := qualifiedName(object)
	return ownFileDeclarationReaders[name] || shapeReaders[name] || valueCopiers[name] || keyedReaders[name] != ""
}

// callsOwnFileTextReader reports a call of one of ownFileTextReaders, and whether it hands over the rule context or its
// own file.
func callsOwnFileTextReader(call *ast.CallExpr, typeInformation *types.Info) (isReader bool, isOwnFile bool) {
	var called *ast.Ident
	switch function := call.Fun.(type) {
	case *ast.SelectorExpr:
		called = function.Sel
	case *ast.Ident:
		// A reader's own package calls it by its bare name.
		called = function
	default:
		return false, false
	}
	object := typeInformation.Uses[called]
	if object == nil || !ownFileTextReaders[qualifiedName(object)] {
		return false, false
	}
	return true, len(call.Args) != 0 &&
		(isOwnSourceFile(call.Args[0], typeInformation) || isRuleContext(typeInformation.TypeOf(call.Args[0])))
}

// scanTypeReach reads the rule files of loaded, the packages lintPackages read of tree with an overlay in place of
// the files it names, a rule file being one below tree's rules directory.
func scanTypeReach(test *testing.T, tree lintTree, loaded []*go_types.Package) typeReachScan {
	test.Helper()

	type body struct {
		node            ast.Node
		typeInformation *types.Info
	}
	// bodies is what each function and package-level variable is read as: a function's declaration, and a variable's
	// with everything written into it (keptFunctions).
	bodies := map[types.Object][]body{}
	trustedBodies := map[string]body{}
	declared := declaredTypesOf(loaded)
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
						bodies[object] = append(bodies[object], body{typed, loadedPackage.TypeInformation})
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
									bodies[object] = append(bodies[object], body{value, loadedPackage.TypeInformation})
								}
							}
						}
					}
				}
			}
		}
	}

	for variable, written := range keptFunctions(loaded) {
		for _, function := range written {
			bodies[variable] = append(bodies[variable], body(function))
		}
	}

	compiler := func(object types.Object) bool {
		return object != nil && object.Pkg() != nil && strings.Contains(object.Pkg().Path(), "TypeScript/tsc")
	}
	// ofCompiler is matches asked only of the compiler's own functions, methods and fields.
	ofCompiler := func(matches func(types.Object) bool) func(types.Object) bool {
		return func(object types.Object) bool { return compiler(object) && matches(object) }
	}
	nothing := func(types.Object) bool { return false }
	fileTypes := compilerFileTypes(loaded)
	// isUnread is a function, or a variable that holds one, the scan holds no body of and the compiler doesn't declare.
	isUnread := func(object types.Object) bool {
		if object == nil || object.Pkg() == nil || compiler(object) || len(bodies[object]) != 0 ||
			isTrustedReader(object) {
			return false
		}
		switch typed := object.(type) {
		case *types.Func:
			// One of rule.KeptParts' with no answer is said by requireKeptPartsAnswers, whether or not a rule asks it.
			return keptPartsMethodOf(typed) == "" && !isProgramMethod(typed) &&
				(!isInterfaceMethod(typed) || len(declared.answersTo(typed)) == 0)
		case *types.Var:
			_, isFunction := typed.Type().Underlying().(*types.Signature)
			return isFunction && !typed.IsField() && typed.Parent() == typed.Pkg().Scope()
		}
		return false
	}
	// reaches answers, for one predicate, how a node or anything it refers to touches a matching accessor: the
	// functions on the way and the accessor, or "" when nothing does. matchesSelector, when set, decides a selector on
	// its own, for a match that depends on the receiver as well as the accessor.
	//
	// What each function touches and refers to is read once and kept. What it reaches is not: two functions that call
	// each other each reach what the other does, and an answer kept for one while the other was half walked would say
	// it reaches nothing, to every rule asked after.
	//
	// It never follows a rule literal's ProgramFingerprint, since what the rule judges by is what the scan is after,
	// nor a rule another names, `NominalClass.Name` in its Guards, since reading a name runs nothing. What is read of
	// the rule context's own file is left out of every question, since the file's own text is in every key.
	//
	// visited, when set, is told every read of the compiler on the way, by the functions leading to it. stopsAt, when
	// set, names functions this one question is answered for already, and isn't followed into.
	reaches := func(
		matches func(types.Object) bool,
		matchesSelector func(*ast.SelectorExpr, *types.Selection, *types.Info) bool,
		matchesNode func(ast.Node, *types.Info) bool,
		visited func(read types.Object, route string),
		stopsAt map[string]string,
	) func(ast.Node, *types.Info) string {
		type touching struct {
			accessor string
			refersTo []types.Object
			compiler []types.Object
		}
		read := func(node ast.Node, typeInformation *types.Info) touching {
			touches := touching{}
			// runs is told the methods a call could run. One the compiler declares, got by embedding a type of its,
			// is a read of the compiler as if it were written here.
			runs := func(methods []types.Object, by string) {
				for _, method := range methods {
					if !compiler(method) {
						touches.refersTo = append(touches.refersTo, method)
						continue
					}
					touches.compiler = append(touches.compiler, method)
					if matches(method) {
						touches.accessor = by
					}
				}
			}
			var visit func(child ast.Node) bool
			visit = func(child ast.Node) bool {
				if touches.accessor != "" {
					return false
				}
				if matchesNode != nil && child != nil && matchesNode(child, typeInformation) {
					touches.accessor = nodeText(child)
					return false
				}
				switch typed := child.(type) {
				case *ast.CompositeLit:
					if _, isRule := ruleLiteralSelector(typed.Type); isRule {
						for _, element := range typed.Elts {
							if pair, isPair := element.(*ast.KeyValueExpr); isPair {
								if key, isKey := pair.Key.(*ast.Ident); isKey && key.Name == "ProgramFingerprint" {
									continue
								}
							}
							ast.Inspect(element, visit)
						}
						return false
					}
				case *ast.CallExpr:
					isReader, isOwnFile := callsOwnFileTextReader(typed, typeInformation)
					if isReader && isOwnFile || handsOwnFile(typed, typeInformation) {
						if selector, isSelector := ast.Unparen(typed.Fun).(*ast.SelectorExpr); isSelector {
							ast.Inspect(selector.X, visit)
						}
						for _, argument := range typed.Args {
							ast.Inspect(argument, visit)
						}
						return false
					}
					// Code the scan can't read may call any method of a value it is handed, as fmt does String.
					if isUnread(calledObject(typed, typeInformation)) {
						for _, argument := range typed.Args {
							runs(declared.methodsHanded(typeInformation.TypeOf(argument)), types.ExprString(argument))
						}
					}
				case *ast.SelectorExpr:
					selection := typeInformation.Selections[typed]
					if selection == nil {
						return true
					}
					if isRuleName(typed, selection, typeInformation) {
						return false
					}
					if compiler(selection.Obj()) && isOwnSourceFile(typed.X, typeInformation) {
						ast.Inspect(typed.X, visit)
						return false
					}
					// A file handed on as an interface is still that file, read by the interface's method.
					for _, read := range fileMethodsOf(selection, fileTypes) {
						if matches(read) {
							touches.accessor = types.ExprString(typed)
						}
						touches.compiler = append(touches.compiler, read)
					}
					if matchesSelector != nil && matchesSelector(typed, selection, typeInformation) ||
						matches(selection.Obj()) {
						touches.accessor = types.ExprString(typed)
					}
				case *ast.Ident:
					object := typeInformation.Uses[typed]
					if object != nil && matches(object) {
						touches.accessor = object.Name()
					} else if object != nil {
						used := declaredObject(object)
						touches.refersTo = append(touches.refersTo, used)
						if isInterfaceMethod(used) && !compiler(used) {
							runs(declared.answersTo(used), used.Name())
						}
						if compiler(used) {
							touches.compiler = append(touches.compiler, used)
						}
					}
				}
				return touches.accessor == ""
			}
			ast.Inspect(node, visit)
			return touches
		}
		kept := map[types.Object][]touching{}
		return func(node ast.Node, typeInformation *types.Info) string {
			seen := map[types.Object]bool{}
			var routeFrom func(touches touching, way string) string
			routeFrom = func(touches touching, way string) string {
				if touches.accessor != "" {
					return touches.accessor
				}
				if visited != nil {
					for _, read := range touches.compiler {
						visited(read, way)
					}
				}
				for _, object := range touches.refersTo {
					if seen[object] || isTrustedReader(object) || stopsAt[qualifiedName(object)] != "" {
						continue
					}
					seen[object] = true
					target, known := bodies[object]
					if !known {
						continue
					}
					if _, isRead := kept[object]; !isRead {
						for _, written := range target {
							kept[object] = append(kept[object], read(written.node, written.typeInformation))
						}
					}
					for _, touched := range kept[object] {
						if route := routeFrom(touched, way+object.Name()+", "); route != "" {
							return object.Name() + ", " + route
						}
					}
				}
				return ""
			}
			return routeFrom(read(node, typeInformation), "")
		}
	}
	answeredAs := func(kind readKind) func(types.Object) bool {
		return func(object types.Object) bool { return compilerReads[compilerReadName(object)].kind == kind }
	}
	reachesDeclaration := reaches(ofCompiler(func(object types.Object) bool {
		return isImportedDeclarationAccessor(object) || answeredAs(readsFile)(object)
	}),
		func(_ *ast.SelectorExpr, selection *types.Selection, _ *types.Info) bool {
			// rule.Program.FileResolutions hands back the files its own file's imports resolve to.
			return isImportedDeclarationField(selection) || selection.Kind() != types.FieldVal &&
				selection.Obj().Name() == "FileResolutions" && isRulePackage(selection.Obj().Pkg())
		},
		// The trusted reader is trusted only when handed the rule's own file.
		func(node ast.Node, typeInformation *types.Info) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return false
			}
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
		}, nil, nil)
	readsForeignText := func(selector *ast.SelectorExpr, selection *types.Selection, typeInformation *types.Info) bool {
		if types.IsInterface(selection.Recv()) {
			// A file handed on as an interface with a Text method is still that file.
			return selector.Sel.Name == "Text" && selection.Kind() == types.MethodVal
		}
		if !compiler(selection.Obj()) || isOwnSourceFile(selector.X, typeInformation) {
			return false
		}
		// The method's own receiver, since a struct that embeds a file reads it by the same name.
		method, isMethod := selection.Obj().(*types.Func)
		if !isMethod {
			return selector.Sel.Name == "Hash"
		}
		receiver := types.TypeString(method.Signature().Recv().Type(), nil)
		return selector.Sel.Name == "Text" &&
			(strings.Contains(receiver, "SourceFile") || strings.HasSuffix(receiver, ".Scanner"))
	}
	reachesText := reaches(ofCompiler(func(object types.Object) bool {
		return isTextAccessor(object.Name()) || answeredAs(readsText)(object)
	}),
		readsForeignText,
		func(node ast.Node, typeInformation *types.Info) bool {
			switch typed := node.(type) {
			case *ast.CallExpr:
				if isReader, isOwnFile := callsOwnFileTextReader(typed, typeInformation); isReader && !isOwnFile {
					return true
				}
			case *ast.Ident:
				// The disk read past the program's file system.
				_, isFunction := typeInformation.Uses[typed].(*types.Func)
				return isFunction && typeInformation.Uses[typed].Pkg() != nil &&
					typeInformation.Uses[typed].Pkg().Path() == "os"
			}
			return setsContextFile(node, typeInformation)
		}, nil, nil)
	// A trusted reader is held to descent and to initializers too: the declarations it reads may be another
	// file's, and an initializer can hold a function body.
	reachesReaderDescent := reaches(
		ofCompiler(func(object types.Object) bool {
			return isDescentAccessor(object.Name()) || object.Name() == "Initializer"
		}),
		readsForeignText, nil, nil, nil)
	reachesDisk := reaches(isDiskRead, nil, nil, nil, shapesDiskReaders)
	reachesOtherFiles := reaches(nothing,
		func(_ *ast.SelectorExpr, selection *types.Selection, _ *types.Info) bool {
			return isOtherFileProgramRead(selection)
		}, nil, nil, nil)
	// A function the scan holds no body of is one it can't answer for, so reaching one is refused rather than taken
	// for reaching nothing, unless unreadPackages answers for its package. One of those may be handed words, and a file
	// or a node only where all the package does is hold it. An interface's method is read as every method that could
	// answer it, and is one of these only when none is declared. rule.Program's are admitted by hand:
	// otherFileProgramMethods are looked for by name, FileResolutions is another way to reach a file, and FileShape is
	// the shape. rule.KeptParts' are answered for one by one (keptPartsMethods).
	called, askedKept := map[string]bool{}, map[string]bool{}
	reachesUnread := reaches(func(object types.Object) bool {
		declared := declaredObject(object)
		if method := keptPartsMethodOf(declared); method != "" {
			askedKept[method] = true
		}
		if !isUnread(declared) {
			return false
		}
		_, isAnswered := unreadPackageOf(declared)
		called[declared.Pkg().Path()] = isAnswered
		return !isAnswered
	}, nil, func(node ast.Node, typeInformation *types.Info) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return false
		}
		called := calledObject(call, typeInformation)
		if !isUnread(called) {
			return false
		}
		answer, _ := unreadPackageOf(called)
		return !answer.holdsWhatItIsHanded && slices.ContainsFunc(call.Args, func(argument ast.Expr) bool {
			return carriesSyntax(typeInformation.TypeOf(argument), fileTypes, map[types.Type]bool{})
		})
	}, nil, nil)
	// visiting is told every read of the compiler a rule on shapes makes, while that rule is read.
	var visiting func(read types.Object, route string)
	visitsReads := reaches(nothing, nil, nil, func(read types.Object, route string) { visiting(read, route) }, nil)
	reachesFunction := map[string]func(ast.Node, *types.Info) string{}
	for reader, holder := range keyedReaders {
		for _, name := range []string{reader, holder} {
			reachesFunction[name] = reaches(func(object types.Object) bool { return qualifiedName(object) == name },
				nil, nil, nil, nil)
		}
	}
	reachesNodeInterface := reaches(nothing,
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
		nil,
		nil,
	)

	scan := typeReachScan{
		mayReadImportedText: map[string]bool{},
		reason:              map[string]string{},
		fingerprinted:       map[string]bool{},
		readsOtherFiles:     map[string]string{},
		unread:              map[string]string{},
		unanswered:          map[string]map[string]string{},
		readsOutsideTheKey:  map[string]string{},
		readsDisk:           map[string]string{},
		answered:            map[string]bool{},
		called:              called,
		askedKept:           askedKept,

		readsDeclarationsOnShapes: map[string]string{},
	}
	for name := range ownFileDeclarationReaders {
		reader, found := trustedBodies[name]
		switch {
		case !found:
			scan.missingTrustedReaders = append(scan.missingTrustedReaders, name)
		case reachesReaderDescent(reader.node, reader.typeInformation) != "":
			scan.trustedReadersReachingBodies = append(scan.trustedReadersReachingBodies, name)
		}
	}
	sort.Strings(scan.missingTrustedReaders)
	sort.Strings(scan.trustedReadersReachingBodies)
	for _, entry := range ruleFiles {
		for _, unwritten := range unwrittenClaims(entry.file) {
			scan.unwrittenClaims = append(scan.unwrittenClaims, entry.path+": "+unwritten)
		}
		literal := readRuleLiteral(entry.file)
		name := literal.name
		if name == "" {
			continue
		}
		scan.fingerprinted[name] = literal.fingerprint != nil
		// A fingerprint's own functions can sit in the rule's file, so a rule that has one is read from its literal,
		// which names everything it judges by.
		var judging ast.Node = entry.file
		if literal.fingerprint != nil {
			judging = literal.node
		}
		path := filepath.Base(filepath.Dir(entry.path)) + "/" + filepath.Base(entry.path)
		// The way the rule reaches another file: a declaration the checker hands it, or a file the program does.
		otherFileRoute := reachesDeclaration(judging, entry.typeInformation)
		if route := reachesOtherFiles(entry.file, entry.typeInformation); route != "" {
			scan.readsOtherFiles[name] = path + ", by " + route
			if otherFileRoute == "" {
				otherFileRoute = reachesOtherFiles(judging, entry.typeInformation)
			}
		}
		if literal.claimsShapes {
			unanswered := map[string]string{}
			visiting = func(read types.Object, route string) {
				if !needsAnswer(read) {
					return
				}
				readName := compilerReadName(read)
				if _, isAnswered := compilerReads[readName]; isAnswered {
					scan.answered[readName] = true
				} else if _, isKnown := unanswered[readName]; !isKnown {
					unanswered[readName] = path + ", by " + route + read.Name()
				}
			}
			visitsReads(judging, entry.typeInformation)
			scan.unanswered[name] = unanswered
			scan.claims = append(scan.claims, name)
			if otherFileRoute != "" {
				scan.readsDeclarationsOnShapes[name] = path + ", by " + otherFileRoute
			}
		}
		if textRoute := reachesText(judging, entry.typeInformation); textRoute != "" && otherFileRoute != "" {
			scan.mayReadImportedText[name] = true
			scan.reason[name] = path + ", the other file by " + otherFileRoute + " and the text by " + textRoute
		}
		for _, reader := range slices.Sorted(maps.Keys(keyedReaders)) {
			route := reachesFunction[reader](judging, entry.typeInformation)
			if route != "" && (literal.fingerprint == nil ||
				reachesFunction[keyedReaders[reader]](literal.fingerprint, entry.typeInformation) == "") {
				scan.readsOutsideTheKey[name] = path + ", by " + route
			}
		}
		if route := reachesDisk(judging, entry.typeInformation); route != "" {
			scan.readsDisk[name] = path + ", by " + route
		}
		if route := reachesUnread(judging, entry.typeInformation); route != "" {
			scan.unread[name] = path + ", by " + route
		}
		if reachesNodeInterface(entry.file, entry.typeInformation) != "" {
			scan.callsNodeInterfaces = append(scan.callsNodeInterfaces, path)
		}
	}
	sort.Strings(scan.claims)
	return scan
}

// ruleLiteral is a rule.Rule literal as readRuleLiterals reads it: its Name, empty when it isn't a string written
// there, whether it sets TypeReach to rule.TypeReachShapes, whether that is written as one of the rule package's two
// values, and its ProgramFingerprint, or nil.
type ruleLiteral struct {
	node           *ast.CompositeLit
	name           string
	claimsShapes   bool
	isReachWritten bool
	fingerprint    ast.Expr
}

// readRuleLiteral is a file's first rule.Rule literal that writes its Name, or the zero ruleLiteral.
func readRuleLiteral(file *ast.File) ruleLiteral {
	for _, literal := range readRuleLiterals(file) {
		if literal.name != "" {
			return literal
		}
	}
	return ruleLiteral{}
}

// unwrittenClaims says what of a file's rule literals the scan can't judge a claim by.
func unwrittenClaims(file *ast.File) []string {
	var unwritten []string
	for index, literal := range readRuleLiterals(file) {
		if literal.name == "" {
			unwritten = append(unwritten, "a rule whose Name isn't a string written in its literal is one no guard "+
				"here judges; write the name out")
		}
		if !literal.isReachWritten {
			unwritten = append(unwritten, fmt.Sprintf("rule %q sets a TypeReach that isn't written as "+
				"rule.TypeReachShapes or rule.TypeReachContents, so its claim is never judged; write it out",
				literal.name))
		}
		if index != 0 && literal.claimsShapes {
			unwritten = append(unwritten, fmt.Sprintf("rule %q claims TypeReach Shapes in a file that holds another "+
				"rule before it, and a file is judged for its first; give it a file of its own", literal.name))
		}
	}
	return unwritten
}

// readRuleLiterals reads a file's rule.Rule literals. Only a key in a literal counts, never a comment.
func readRuleLiterals(file *ast.File) []ruleLiteral {
	var literals []ruleLiteral
	ast.Inspect(file, func(node ast.Node) bool {
		literal, isLiteral := node.(*ast.CompositeLit)
		if !isLiteral {
			return true
		}
		if _, isRule := ruleLiteralSelector(literal.Type); !isRule {
			return true
		}
		read := ruleLiteral{node: literal, isReachWritten: true}
		for _, element := range literal.Elts {
			pair, isPair := element.(*ast.KeyValueExpr)
			if !isPair {
				continue
			}
			key, isIdentifier := pair.Key.(*ast.Ident)
			if !isIdentifier {
				continue
			}
			switch key.Name {
			case "Name":
				if nameLiteral, isWritten := pair.Value.(*ast.BasicLit); isWritten {
					if unquoted, unquoteError := strconv.Unquote(nameLiteral.Value); unquoteError == nil {
						read.name = unquoted
					}
				}
			case "TypeReach":
				value, isSelector := pair.Value.(*ast.SelectorExpr)
				read.claimsShapes = isSelector && value.Sel.Name == "TypeReachShapes"
				read.isReachWritten = read.claimsShapes || isSelector && value.Sel.Name == "TypeReachContents"
			case "ProgramFingerprint":
				read.fingerprint = pair.Value
			}
		}
		literals = append(literals, read)
		return false
	})
	return literals
}
