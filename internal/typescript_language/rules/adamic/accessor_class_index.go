package adamic

import (
	"crypto/sha256"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * adamic/no-prototype-member-copy asks, of a data member a copy's source type declares, whether some class the checker
 * can see holds an accessor of that name, its own or one up its base chain, while its instances are assignable to the
 * source type (Adamic's ruling on #bhn8acw, step 2). The classes it can see are every class of the program, its
 * sources and every declaration file it loads, the default library's and installed packages' among them, so the
 * answer is read from every file and made once per program.
 *
 * It is made in two parts. The candidates are read from what is written, with no checker: every class declaration or
 * expression with an instance accessor in its own body (a `get`, a `set`, or an `accessor` field) or an `extends`
 * clause, through which it may inherit one. A class with neither has no accessor its instances could hold, so every
 * class that can matter is a candidate. The checker then reads each candidate's instance type and keeps, under each
 * accessor name the type holds, the classes holding it (accessorClassesOf). A `#` accessor is no name a type can
 * declare, and a static one is the constructor's. Which of them a copy's source admits is gated on flow
 * (flow_admissions.go).
 */
type accessorClassCandidates struct {
	// classes is every candidate class declaration or expression, by its file's path and then its place in the file. A
	// finding names the first one a copy admits, so the order can't be the one the program loaded its files in, which
	// moves with no file's text and is in no key of the rule's.
	classes []*ast.Node
}

// accessorCandidateIndexes holds the candidates for one program. Every file's walk asks for them, and they are read
// from every file the program holds, so they are made once per program.
var accessorCandidateIndexes struct {
	sync.Mutex
	program    rule.ProgramIdentity
	candidates accessorClassCandidates
	made       bool
}

// accessorCandidatesOf is every class of program that may hold an accessor, read from what each file writes.
func accessorCandidatesOf(program rule.Program) accessorClassCandidates {
	cache := &accessorCandidateIndexes
	cache.Lock()
	defer cache.Unlock()
	if cache.made && cache.program == program.Identity() {
		return cache.candidates
	}
	var candidates accessorClassCandidates
	for _, sourceFile := range program.SourceFiles() {
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			if ast.IsClassLike(node) && mayHoldAccessor(node) {
				candidates.classes = append(candidates.classes, node)
			}
			node.ForEachChild(visit)
			return false
		}
		sourceFile.AsNode().ForEachChild(visit)
	}
	slices.SortStableFunc(candidates.classes, func(one *ast.Node, other *ast.Node) int {
		return strings.Compare(
			rule.FingerprintPath(program, ast.GetSourceFileOfNode(one).FileName().AsString()),
			rule.FingerprintPath(program, ast.GetSourceFileOfNode(other).FileName().AsString()))
	})
	cache.program, cache.candidates, cache.made = program.Identity(), candidates, true
	return candidates
}

// mayHoldAccessor is whether a class's instances may hold an accessor: it declares an instance accessor in its own
// body, a `get`, a `set` or an `accessor` field, or extends a base it may inherit one from.
func mayHoldAccessor(class *ast.Node) bool {
	if ast.GetClassExtendsHeritageElement(class) != nil {
		return true
	}
	for _, member := range class.Members() {
		if ast.IsStatic(member) {
			continue
		}
		if ast.IsAccessor(member) || ast.IsAutoAccessorPropertyDeclaration(member) {
			return true
		}
	}
	return false
}

// accessorClassIndexes holds, for one program, each accessor name and the candidate classes whose instances hold an
// accessor of that name. It is read through the checker, so it is made once per program by the first checker that
// asks. What it holds is the classes' declarations, which every checker of the program reads alike.
var accessorClassIndexes struct {
	sync.Mutex
	program rule.ProgramIdentity
	byName  map[string][]*ast.Node
	made    bool
}

// accessorClassesOf is, for each accessor name, the classes of program whose instance type holds an accessor of that
// name, its own or inherited, in the candidates' order.
func accessorClassesOf(program rule.Program, typeChecker *checker.Checker) map[string][]*ast.Node {
	candidates := accessorCandidatesOf(program)
	cache := &accessorClassIndexes
	cache.Lock()
	defer cache.Unlock()
	if cache.made && cache.program == program.Identity() {
		return cache.byName
	}
	byName := map[string][]*ast.Node{}
	for _, class := range candidates.classes {
		instance := classInstanceType(typeChecker, class)
		if instance == nil {
			continue
		}
		for _, property := range typeChecker.GetPropertiesOfType(instance) {
			if property.Flags()&ast.SymbolFlagsAccessor == 0 ||
				slices.ContainsFunc(property.Declarations(), ast.IsPrivateIdentifierClassElementDeclaration) {
				continue
			}
			byName[property.Name()] = append(byName[property.Name()], class)
		}
	}
	cache.program, cache.byName, cache.made = program.Identity(), byName, true
	return byName
}

// classInstanceType is the instance type of a class declaration or expression as declared, with its own type
// parameters still in place, and nil when the checker gives it none.
func classInstanceType(typeChecker *checker.Checker, class *ast.Node) *checker.Type {
	symbol := typeChecker.GetSymbolOfDeclaration(class)
	if symbol == nil {
		return nil
	}
	declared := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, symbol)
	if declared == nil || declared.Flags()&checker.TypeFlagsObject == 0 {
		return nil
	}
	return declared
}

// classInstanceAtConstraints is a class's instance type with each of its type parameters at its constraint, `unknown`
// for one with none (Adamic's ruling on #bhn8acw: a generic class is judged at its constraints), and nil when the
// checker gives the class no instance type.
func classInstanceAtConstraints(typeChecker *checker.Checker, class *ast.Node) *checker.Type {
	declared := classInstanceType(typeChecker, class)
	if declared == nil || declared.ObjectFlags()&checker.ObjectFlagsClassOrInterface == 0 {
		return declared
	}
	parameters := declared.AsInterfaceType().TypeParameters()
	if len(parameters) == 0 {
		return declared
	}
	constraints := make([]*checker.Type, len(parameters))
	for index, parameter := range parameters {
		constraints[index] = predicateConstraint(typeChecker, parameter)
	}
	return checker.CheckerInstantiateType(typeChecker, declared, checker.NewTypeMapper(parameters, constraints))
}

/*
 * prototypeMemberCopyFingerprint is adamic/no-prototype-member-copy's program fingerprint, what a copy's verdict reads
 * beyond its file's import closure. Which classes hold an accessor is read from every declaration file and source
 * file; whether a value of one reaches a type, from every site in every source file of the program's own
 * (flowAdmissionsOf); whether a function's parameter or a record is plain, from every reference to it, in any file
 * (referencesTo); and whether a package can name a type, from the package.json of each installed package the program
 * loads a file from (packageReach). So it holds every file but the default library's, each by name and text, and
 * each installed package's manifest by its directory and text: any edit to a file, a site in a file no copy imports
 * among them, moves it, and an unchanged program replays. The default library is in every findings key already. The
 * rule takes no options, so none reach it.
 */
func prototypeMemberCopyFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	names := []string{}
	texts := map[string]string{}
	directories := map[string]bool{}
	for _, file := range program.SourceFiles() {
		if rule.IsSourceFileDefaultLibrary(program, file) {
			continue
		}
		name := rule.FingerprintPath(program, file.FileName().AsString())
		if _, seen := texts[name]; !seen {
			names = append(names, name)
			texts[name] = file.Text()
		}
		if _, directory, installed := rule.InstalledPackageOf(program, file); installed {
			directories[directory] = true
		}
	}
	for directory := range directories {
		name := rule.FingerprintPath(program, tspath.CombinePaths(directory, "package.json"))
		path, rooted := tspath.TryRootedFilePathFromAbsolute(tspath.CombinePaths(directory, "package.json"))
		contents := ""
		if rooted {
			contents, _ = program.FileSystem().ReadFile(path)
		}
		if _, seen := texts[name]; !seen {
			names = append(names, name)
			texts[name] = contents
		}
	}
	slices.Sort(names)
	hash := sha256.New()
	for _, name := range names {
		hash.Write([]byte(name))
		hash.Write([]byte{0})
		hash.Write([]byte(texts[name]))
		hash.Write([]byte{1})
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
