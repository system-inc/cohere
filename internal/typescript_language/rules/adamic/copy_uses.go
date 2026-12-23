package adamic

import (
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * What a function is used for is every file's to say, since any file may call it, so each file says how it uses each
 * function and const of the project (usesIn), and what the files say is joined by name (copyUses). A use is resolved
 * from the identifier itself by the checker that owns its file, so a rename, a default import, a namespace's member and
 * an alias of an alias are all followed.
 *
 * A const is listed because a component may be handed on to it, `const Memo = memo(Card)`, after which the const's uses
 * are the component's too. Most consts hold no function, and only the file that declares one writes its value, so a
 * file lists its own const only when a function reaches it there.
 */

// reactWrappers are the functions whose argument is a component React alone renders and whose result is another, by the
// package that declares them, which a props origin's uses may pass through (Adamic's second ruling on #bhn8acw,
// origin 1). Motion's `motion.create` is typed as its createMotionComponent.
var reactWrappers = map[string][]string{
	"react":         reactOwnWrappers,
	"@types/react":  reactOwnWrappers,
	"framer-motion": {"createMotionComponent"},
}

// reactOwnWrappers are React's own, each declared by itself or in its `React` namespace.
var reactOwnWrappers = []string{"memo", "forwardRef", "lazy"}

// reactWrapper is whether a call is to one of reactWrappers, by its resolved declaration.
func reactWrapper(typeChecker *checker.Checker, program rule.Program, call *ast.Node) bool {
	declared, found := rule.PackageDeclarationOf(program, typeChecker.GetResolvedSignature(call))
	return found && slices.Contains(reactWrappers[declared.Package], strings.TrimPrefix(declared.Name, "React."))
}

// wrappedValue is the argument of a call that a React wrapper takes for its component, its first, and nil for a call
// with none. A later one is something else to the wrapper: `memo`'s second compares props, and React calls it.
func wrappedValue(call *ast.Node) *ast.Node {
	arguments := call.Arguments()
	if len(arguments) == 0 {
		return nil
	}
	return arguments[0]
}

// writtenUse is one way an expression is used where it is written, into being the const it is handed on to.
type writtenUse struct {
	way  copyUseWay
	into *ast.Node
}

/*
 * writtenUsesOf is every way an expression holding a function is used where it stands: rendered as a JSX tag name,
 * rendered as the component a React wrapper takes and then used as the wrapper's result is, or handed on to the const it
 * initializes. Anything else is a use of another kind. A default export is none, since it only names the value.
 */
func writtenUsesOf(typeChecker *checker.Checker, program rule.Program, value *ast.Node) []writtenUse {
	var uses []writtenUse
	for {
		for value.Parent != nil && ast.IsOuterExpression(value.Parent, ast.OEKAll) {
			value = value.Parent
		}
		parent := value.Parent
		switch {
		case parent == nil:
			return append(uses, writtenUse{way: copyUseOther})
		case parent.Kind == ast.KindExportAssignment:
			return uses
		case ast.IsJsxOpeningLikeElement(parent) || parent.Kind == ast.KindJsxClosingElement:
			if parent.TagName() == value {
				return append(uses, writtenUse{way: copyUseRendered})
			}
		case parent.Kind == ast.KindCallExpression:
			if wrappedValue(parent) == value && reactWrapper(typeChecker, program, parent) {
				uses = append(uses, writtenUse{way: copyUseRendered})
				value = parent
				continue
			}
		case namedConst(parent) && parent.Initializer() == value:
			return append(uses, writtenUse{way: copyUseHandedOn, into: parent})
		}
		return append(uses, writtenUse{way: copyUseOther})
	}
}

// namedConst is whether a declaration is a const of a plain name with a value.
func namedConst(declaration *ast.Node) bool {
	return declaration.Kind == ast.KindVariableDeclaration && ast.IsVarConst(declaration) &&
		declaration.Name().Kind == ast.KindIdentifier && declaration.Initializer() != nil
}

/*
 * usesIn is each way sourceFile uses a function or a const of the project, by the file's own checker, in no order of
 * its own (copyPart.settle gives it one). A name in a type, an import or an export is no use, and neither is a
 * declaration's own name. A call's or a JSX element's signature is resolved before anything in its arguments is asked
 * about, as sitesOf does.
 */
func (reading *flowReading) usesIn(sourceFile *ast.SourceFile) []copyUse {
	written := map[*ast.Node][]writtenUse{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindCallExpression, ast.KindNewExpression, ast.KindJsxOpeningElement,
			ast.KindJsxSelfClosingElement, ast.KindTaggedTemplateExpression, ast.KindDecorator:
			reading.typeChecker.GetResolvedSignature(node)
		case ast.KindIdentifier:
			if typeOnlyReference(node) || bindingPlumbing(node) {
				return false
			}
			for _, declaration := range declarationsNamed(reading.typeChecker, node) {
				if declaration.Name() != node && reading.mayHoldComponent(declaration) {
					written[declaration] = append(written[declaration],
						writtenUsesOf(reading.typeChecker, reading.program, referencedExpression(node))...)
				}
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)

	var uses []copyUse
	names := declarationNamesOf(reading.program)
	listed := map[*ast.Node]bool{}
	var list func(declaration *ast.Node)
	list = func(declaration *ast.Node) {
		if listed[declaration] {
			return
		}
		listed[declaration] = true
		for _, each := range written[declaration] {
			use := copyUse{of: names.of(reading.program, declaration), way: each.way}
			if each.into != nil {
				use.into = names.of(reading.program, each.into)
				list(each.into)
			}
			uses = append(uses, use)
		}
	}
	for declaration := range written {
		if declaration.Kind != ast.KindVariableDeclaration || ast.GetSourceFileOfNode(declaration) != sourceFile ||
			reading.startsWithFunction(declaration.Initializer()) {
			list(declaration)
		}
	}
	return uses
}

// mayHoldComponent is whether a declaration is a function of the project's own, or a const of it whose value may be a
// function's, by its syntax alone, since another file may declare it.
func (reading *flowReading) mayHoldComponent(declaration *ast.Node) bool {
	switch declaration.Kind {
	case ast.KindFunctionDeclaration, ast.KindFunctionExpression:
	case ast.KindVariableDeclaration:
		if !namedConst(declaration) || !mayPassFunctionOn(declaration.Initializer()) {
			return false
		}
	default:
		return false
	}
	sourceFile := ast.GetSourceFileOfNode(declaration)
	return !rule.IsSourceFileDefaultLibrary(reading.program, sourceFile) &&
		!reading.program.IsSourceFileFromExternalLibrary(sourceFile)
}

// mayPassFunctionOn is whether a const's value is written as one a function may reach it by: a function, a name, a
// namespace's member, or a call given one of these first, which may be a React wrapper's.
func mayPassFunctionOn(value *ast.Node) bool {
	value = ast.SkipOuterExpressions(value, ast.OEKAll)
	switch value.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression, ast.KindIdentifier, ast.KindPropertyAccessExpression:
		return true
	case ast.KindCallExpression:
		wrapped := wrappedValue(value)
		return wrapped != nil && mayPassFunctionOn(wrapped)
	}
	return false
}

// startsWithFunction is whether a const's value is a function written in place, or a React wrapper of one.
func (reading *flowReading) startsWithFunction(value *ast.Node) bool {
	value = ast.SkipOuterExpressions(value, ast.OEKAll)
	switch value.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		return true
	case ast.KindCallExpression:
		wrapped := wrappedValue(value)
		return wrapped != nil && reading.startsWithFunction(wrapped) &&
			reactWrapper(reading.typeChecker, reading.program, value)
	}
	return false
}

// copyUsed is every use of one function or const: whether one renders it, whether one is of another kind, and the
// names of the consts it is handed on to.
type copyUsed struct {
	rendered bool
	other    bool
	into     []string
}

// add adds one use, a repeated one changing nothing.
func (used *copyUsed) add(way copyUseWay, into string) {
	switch way {
	case copyUseRendered:
		used.rendered = true
	case copyUseHandedOn:
		if !slices.Contains(used.into, into) {
			used.into = append(used.into, into)
		}
	default:
		used.other = true
	}
}

// copyUses is every file's uses joined, by the name (declarationNames) of the function or const used. Its answers follow
// from the files' lists alone, in whatever order they are added, and nothing writes it once the last is.
type copyUses map[string]copyUsed

// add adds one file's list.
func (uses copyUses) add(file []copyUse) {
	for _, use := range file {
		used := uses[use.of]
		used.add(use.way, use.into)
		uses[use.of] = used
	}
}

// usesOf is how the program uses the function or const of this name, the consts it is handed on to followed: whether
// none of its uses is of another kind, and whether one renders it. One that no file uses is allowed and not rendered.
func (uses copyUses) usesOf(name string) (allowed bool, rendering bool) {
	return uses.followed(name, map[string]bool{})
}

// followed is usesOf inside the names being followed further out. A const has one value, so a ring of consts, each
// the next one's value, has no function in it. One is ended all the same, as not allowed, so that no lists can run the
// process out of stack.
func (uses copyUses) followed(name string, following map[string]bool) (allowed bool, rendering bool) {
	used := uses[name]
	if used.other || following[name] {
		return false, false
	}
	following[name] = true
	defer delete(following, name)
	rendering = used.rendered
	for _, into := range used.into {
		intoAllowed, intoRendering := uses.followed(into, following)
		if !intoAllowed {
			return false, false
		}
		rendering = rendering || intoRendering
	}
	return true, rendering
}

// copyUseIndexes holds the joined uses for one program, made when the first function is asked about.
var copyUseIndexes struct {
	sync.Mutex
	program rule.ProgramIdentity
	build   *copyUseBuild
}

// copyUseBuild is the uses being joined for one program, and the reads that fill them.
type copyUseBuild struct {
	reads  rule.FileReads
	adding sync.Mutex
	uses   copyUses
}

// copyUsesOf is the program's joined uses, every file read by readEachFile, the asking file's
// rule.Context.ReadEachFile.
func copyUsesOf(program rule.Program, readEachFile func(reads *rule.FileReads)) copyUses {
	cache := &copyUseIndexes
	cache.Lock()
	if cache.build == nil || cache.program != program.Identity() {
		build := &copyUseBuild{uses: copyUses{}}
		build.reads.Files = projectSourceFiles(program)
		build.reads.NewReader = func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
			reading := &flowReading{typeChecker: typeChecker, program: program}
			return func(sourceFile *ast.SourceFile) {
				uses := reading.usesIn(sourceFile)
				build.adding.Lock()
				defer build.adding.Unlock()
				build.uses.add(uses)
			}
		}
		cache.program, cache.build = program.Identity(), build
	}
	build := cache.build
	// Let go of before asking, since ReadEachFile waits on workers that may want this lock (flowAdmissionsOf).
	cache.Unlock()
	readEachFile(&build.reads)
	return build.uses
}

// projectSourceFiles is each file of the project's own that holds code: no declaration file, and none of the default
// library's or an installed package's.
func projectSourceFiles(program rule.Program) []*ast.SourceFile {
	var files []*ast.SourceFile
	for _, sourceFile := range program.SourceFiles() {
		if !sourceFile.IsDeclarationFile && !rule.IsSourceFileDefaultLibrary(program, sourceFile) &&
			!program.IsSourceFileFromExternalLibrary(sourceFile) {
			files = append(files, sourceFile)
		}
	}
	return files
}
