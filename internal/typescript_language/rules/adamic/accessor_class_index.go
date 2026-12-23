package adamic

import (
	"crypto/sha256"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * adamic/no-prototype-member-copy asks, of a data member a copy's source type declares, whether some class the checker
 * can see holds an accessor of that name, its own or one up its base chain, while its instances are assignable to the
 * source type (Adamic's ruling on #bhn8acw, step 2), and of a callable member whether one holds a method or an accessor
 * of that name. A class is held for its methods as for its accessors, and all that is said of an accessor here is said
 * of a method, held under methodMemberName. The classes it can see are every class of the program, its
 * sources and every declaration file it loads, the default library's and installed packages' among them, so the
 * answer is joined from every file's part (copyPart.classes, copyJoin).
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

// methodMemberName is the name a class's method is held under beside its accessors, `next()` for `next`, so that a
// copy's data member, which no method is asked for, still finds the accessors of its name alone.
func methodMemberName(name string) string {
	return name + "()"
}

// isClassMethod is whether a member of a class's instance type is written as a method, which the class's prototype
// holds, by whichever declaration writes it: a body, a base's, or an interface merged with the class, as @types/node
// declares the methods of fs's Stats. A property holding a function is each instance's own.
func isClassMethod(property *ast.Symbol) bool {
	return property.Flags()&ast.SymbolFlagsMethod != 0
}

// mayHoldAccessor is whether a class's instances may hold an accessor or a method: it declares an instance one in its
// own body, a `get`, a `set`, an `accessor` field or a method, extends a base it may inherit one from, or is merged
// with an interface beside it, which may declare one. An interface only another file merges with it is no reason here,
// since a file's part follows from the file.
func mayHoldAccessor(class *ast.Node) bool {
	if ast.GetClassExtendsHeritageElement(class) != nil ||
		(class.Symbol() != nil && class.Symbol().Flags()&ast.SymbolFlagsInterface != 0) {
		return true
	}
	for _, member := range class.Members() {
		if ast.IsStatic(member) {
			continue
		}
		if ast.IsAccessor(member) || ast.IsAutoAccessorPropertyDeclaration(member) || ast.IsMethodDeclaration(member) {
			return true
		}
	}
	return false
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
 * that neither its file's import closure nor its questions hold: the package.json of each installed package the program
 * loads a file from, by its directory and text, which says whether a package can name a type (packageReach). What the
 * rest of the program says, which classes hold an accessor, where their values are carried and how a function is used,
 * a judged file asks of the index, and its findings replay while the answers are the same (copyQuestions). The rule
 * takes no options, so none reach it.
 */
func prototypeMemberCopyFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return rule.InstalledPackageManifestsFingerprint(program)
}
