package adamic

import (
	"crypto/sha256"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/import_closure"
)

/*
 * adamic/no-prototype-member-copy asks, of a data member a copy's source type declares, whether some class the checker
 * can see holds an accessor of that name, its own or one up its base chain, while its instances are assignable to the
 * source type (Adamic's ruling on #bhn8acw, step 2). The classes it can see are every class of the program, its
 * sources and every declaration file it loads, the default library's and installed packages' among them, so the
 * answer is joined from every file's part (copyPart.classes, joinCopyParts).
 *
 * A file's classes are read in two steps. The candidates are read from what is written, with no checker: every class
 * declaration or expression with an instance accessor in its own body (a `get`, a `set`, or an `accessor` field) or an
 * `extends` clause, through which it may inherit one. A class with neither has no accessor its instances could hold, so
 * every class that can matter is a candidate. The checker then reads each candidate's instance type and keeps those
 * that hold an accessor, with the names of theirs (flowReading.accessorClassesIn). A `#` accessor is no name a type can
 * declare, and a static one is the constructor's. Which of them a copy's source admits is gated on flow
 * (flow_admissions.go).
 */

// accessorClass is a class whose instances hold an accessor, by the name the index knows it by, which holds between
// runs (declarationNames), and the path of the file that declares it. classDeclarations finds its declaration.
type accessorClass struct {
	name string
	file string
}

// accessorCandidatesIn is every class of sourceFile that may hold an accessor, in the order they are written.
func accessorCandidatesIn(sourceFile *ast.SourceFile) []*ast.Node {
	var candidates []*ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsClassLike(node) && mayHoldAccessor(node) {
			candidates = append(candidates, node)
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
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

/*
 * classDeclarations finds a class's declaration in this program from its name and its file's path, which is all a part
 * holds of it. A judged file needs the declaration of each class that reaches its copy's type, to ask its checker
 * whether the class fits. A file's candidates are named once, when the first of its classes is asked for, so a program
 * reads as many files here as declare a class that reaches some copy.
 */
type classDeclarations struct {
	// files is each file of the program by its path (rule.FingerprintPath).
	files map[string]*ast.SourceFile

	mutex sync.Mutex
	// named is, for each file read so far, by its path, each candidate class by its name.
	named map[string]map[string]*ast.Node
}

// newClassDeclarations is the program's, with no file's candidates named yet.
func newClassDeclarations(program rule.Program) *classDeclarations {
	declarations := &classDeclarations{
		files: map[string]*ast.SourceFile{},
		named: map[string]map[string]*ast.Node{},
	}
	names := declarationNamesOf(program)
	for _, sourceFile := range program.SourceFiles() {
		declarations.files[names.of(program, sourceFile.AsNode())] = sourceFile
	}
	return declarations
}

// of is class's declaration in program, the one declarations was made for.
func (declarations *classDeclarations) of(program rule.Program, class accessorClass) *ast.Node {
	declarations.mutex.Lock()
	defer declarations.mutex.Unlock()
	named, read := declarations.named[class.file]
	if !read {
		named = map[string]*ast.Node{}
		if sourceFile := declarations.files[class.file]; sourceFile != nil {
			names := declarationNamesOf(program)
			for _, candidate := range accessorCandidatesIn(sourceFile) {
				named[names.of(program, candidate)] = candidate
			}
		}
		declarations.named[class.file] = named
	}
	declaration := named[class.name]
	if declaration == nil {
		// Invariant: a class in the index was read from the file it names, so a part of another text was joined.
		panic("the copy index holds a class its file doesn't declare: " + class.name)
	}
	return declaration
}

// accessorMemberName names a property so that the name holds between runs. The compiler names one keyed by a unique
// symbol, `[Symbol.toStringTag]` among them, by the symbol's name and id, `\xFE@toStringTag@<id>`, and the id is the
// order the process met the symbol in. So it is named by the symbol's declaration, which tells two symbols of one name
// apart as the id does. Any other property keeps its own name.
func accessorMemberName(program rule.Program, typeChecker *checker.Checker, property *ast.Symbol) string {
	key := typeChecker.GetNameTypeOfSymbol(property)
	if key == nil || key.Flags()&checker.TypeFlagsUniqueESSymbol == 0 {
		return property.Name()
	}
	return ast.InternalSymbolNamePrefix + "@" + declarationNamesOf(program).ofSymbol(program, key.Symbol())
}

// accessorClassesIn is each class of sourceFile whose instance type holds an accessor, its own or inherited, in the
// order they are written, each with its accessors' names sorted, since the checker lists the members of a class that an
// interface in another file declares more of by the order the two files loaded in.
func (reading *flowReading) accessorClassesIn(sourceFile *ast.SourceFile) []copyClass {
	names, program := reading.names.declarations, reading.program
	var classes []copyClass
	for _, declaration := range accessorCandidatesIn(sourceFile) {
		instance := classInstanceType(reading.typeChecker, declaration)
		if instance == nil {
			continue
		}
		var accessors []string
		for _, property := range reading.typeChecker.GetPropertiesOfType(instance) {
			if property.Flags()&ast.SymbolFlagsAccessor == 0 ||
				slices.ContainsFunc(property.Declarations(), ast.IsPrivateIdentifierClassElementDeclaration) {
				continue
			}
			accessors = append(accessors, accessorMemberName(program, reading.typeChecker, property))
		}
		if len(accessors) == 0 {
			continue
		}
		slices.Sort(accessors)
		classes = append(classes, copyClass{
			file: names.of(program, sourceFile.AsNode()), name: names.of(program, declaration), accessors: accessors,
		})
	}
	return classes
}

// isOutsideProject is whether a file isn't the project's own source: a declaration file, an installed package's or the
// default library's.
func isOutsideProject(program rule.Program, sourceFile *ast.SourceFile) bool {
	return sourceFile.IsDeclarationFile || rule.IsSourceFileDefaultLibrary(program, sourceFile) ||
		program.IsSourceFileFromExternalLibrary(sourceFile)
}

// outsidePart is the one part of every file outside the project, from the classes read in each, whichever was read
// first. Which accessors those hold is declared, so any checker reads them alike, and the program carries no value in
// such a file, so the part holds no road.
func outsidePart(classes []copyClass) copyPart {
	sortByPath(classes)
	return copyPart{classes: classes}
}

// sortByPath orders classes by their files' paths, those of one file kept in the order they are written. A finding
// names the first class a copy admits, so the order can't be the one the program loaded its files in, which moves with
// no file's text and is in no key of the rule's.
func sortByPath(classes []copyClass) {
	slices.SortStableFunc(classes, func(one copyClass, other copyClass) int {
		return strings.Compare(one.file, other.file)
	})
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
 * loads a file from (packageReach). So it holds every file but the default library's, each by name, text and what its
 * imports resolved to (import_closure.Fingerprint), and each installed package's manifest by its directory and text
 * (rule.InstalledPackageManifestsFingerprint): any edit to a file, a site in a file no copy imports among them, moves
 * it, and so does an import that starts to resolve elsewhere with no file's text changed. An unchanged program replays.
 * The closure's hash holds the order the files load in too, which no verdict follows (sortByPath). The
 * default library is in every findings key already. The rule takes no options, so none reach it.
 */
func prototypeMemberCopyFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	files := []*ast.SourceFile{}
	for _, file := range program.SourceFiles() {
		if !rule.IsSourceFileDefaultLibrary(program, file) {
			files = append(files, file)
		}
	}
	hash := sha256.New()
	closure := import_closure.Fingerprint(program, files)
	hash.Write(closure[:])
	manifests := rule.InstalledPackageManifestsFingerprint(program)
	hash.Write(manifests[:])
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
