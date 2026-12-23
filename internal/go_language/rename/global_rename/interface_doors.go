package global_rename

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/go_language/bounded"
	"github.com/system-inc/cohere/internal/go_language/intermediate_representation"

	"golang.org/x/tools/go/packages"
)

// interfaceDoors answers whether anything running could read a field's or a type's name. Everything that reads one
// (json, gob, a template, reflect, %T) is handed an interface, or a type argument it makes one from, so a name no type
// that ever goes through either door holds is read by nothing. It asks nothing of where a value goes from there: a
// channel, a map of functions, a dependency. A name behind a door may be read, and the plan refuses it.
//
// A type an assertion or a type switch names is behind a door too: one that fails prints the name, and one spelled
// with an unnamed struct matches only while the value's own struct, which is behind its door, spells its fields alike.
//
// The doors are read from cohere-go's own intermediate representation, which writes each conversion of a concrete value
// to an interface, spelled or implied, as one MakeInterface, and from the instances go/types records.
//
// Not seen: a function's own name, which runtime.FuncForPC, a stack trace, slog's AddSource and a nil pointer's panic
// spell with its receiver's type, as they spell any function a rename moves; and what a command built as a plugin
// exports.
type interfaceDoors struct {
	renaming *renaming
	// mutex guards doors and unbuilt, which every package's reading adds to.
	mutex sync.Mutex
	doors []interfaceDoor
	// unbuilt is why each package no representation could be built of, by path: nothing says what it reads.
	unbuilt map[string]string
	// behind is the first door each field and type is behind, by key, and each method of an interface with no name of
	// its own, which the text of a type that holds the interface spells.
	behind map[Key]interfaceDoor
	// listed is the first door each method of a named interface is behind, by key: reflect lists an interface type's
	// methods, unexported ones and those it embeds among them.
	listed map[Key]interfaceDoor
	// importers is a file no load holds that imports each package one does, by the package's path, and seers the files
	// no load holds of each package one does, by the package's folder and its name.
	importers map[string]string
	seers     map[string]string
}

// readInterfaceDoors reads every door of the workspace and what is behind it.
func readInterfaceDoors(renaming *renaming) *interfaceDoors {
	doors := &interfaceDoors{
		renaming: renaming, unbuilt: map[string]string{}, behind: map[Key]interfaceDoor{},
		listed: map[Key]interfaceDoor{},
	}
	if renaming.outside != nil {
		doors.importers, doors.seers = importersOutside(renaming.outside), seersOutside(renaming.outside)
	}
	var group sync.WaitGroup
	running := make(chan struct{}, runtime.GOMAXPROCS(0))
	for _, analyzedPackage := range renaming.workspace.Analyzed {
		running <- struct{}{}
		group.Go(func() {
			defer func() { <-running }()
			doors.readPackage(analyzedPackage)
		})
	}
	group.Wait()
	// Each type is spelled once, rather than at every comparison: a package and its test variant hold the same doors.
	bounded.ForEach(len(doors.doors), false, func(index int) {
		doors.doors[index].spelled = types.TypeString(doors.doors[index].goType, nil)
	})
	// In source order, so the door a reason names is the same one every run.
	slices.SortFunc(doors.doors, func(left, right interfaceDoor) int {
		return cmp.Or(cmp.Compare(left.where, right.where), cmp.Compare(left.how, right.how),
			cmp.Compare(left.spelled, right.spelled))
	})
	visited := map[types.Type]bool{}
	for _, door := range doors.doors {
		doors.hold(door, visited)
	}
	return doors
}

// add records a door at position.
func (doors *interfaceDoors) add(goPackage *packages.Package, goType types.Type, position token.Pos, how string) {
	where := goPackage.PkgPath
	if position.IsValid() {
		where = doors.renaming.relativePosition(positionString(goPackage.Fset.PositionFor(position, false)))
	}
	doors.mutex.Lock()
	defer doors.mutex.Unlock()
	doors.doors = append(doors.doors, interfaceDoor{goType: goType, where: where, how: how})
}

// readPackage reads one package's doors. A package whose representation can't be built, or that came without its syntax
// or its types, is kept in unbuilt.
func (doors *interfaceDoors) readPackage(goPackage *packages.Package) {
	leaveUnbuilt := func(reason string) {
		doors.mutex.Lock()
		defer doors.mutex.Unlock()
		doors.unbuilt[goPackage.PkgPath] = reason
	}
	defer func() {
		// Recovered because a package the builder gives up on has doors nobody saw, which refuses a rename (unbuilt)
		// and need not end the run that would have made it. One large enough to be built by several workers panics on
		// theirs, which nothing here can recover, and does end it.
		if failure := recover(); failure != nil {
			leaveUnbuilt(fmt.Sprint(failure))
		}
	}()
	if goPackage.TypesInfo == nil || goPackage.TypesInfo.Instances == nil ||
		len(goPackage.Syntax) < len(goPackage.CompiledGoFiles) {
		leaveUnbuilt("it was loaded without its syntax or its types")
		return
	}
	program := intermediate_representation.NewProgram(goPackage.Fset)
	for _, imported := range goPackage.Types.Imports() {
		program.CreatePackage(imported, nil, nil, true)
	}
	built := program.CreatePackage(goPackage.Types, goPackage.Syntax, goPackage.TypesInfo, false)
	built.Build()
	seen := map[*intermediate_representation.Function]bool{}
	pending := slices.Clone(built.Functions)
	for len(pending) > 0 {
		function := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if function == nil || seen[function] {
			continue
		}
		seen[function] = true
		pending = append(pending, function.AnonymousFunctions...)
		for _, block := range function.Blocks {
			for _, instruction := range block.Instructions {
				doors.readInstruction(goPackage, function, instruction)
			}
		}
	}
	for identifier, instance := range goPackage.TypesInfo.Instances {
		for argument := range instance.TypeArgs.Types() {
			doors.add(goPackage, argument, identifier.Pos(), "is given to "+identifier.Name+" as a type argument")
		}
	}
	doors.readDeclarations(goPackage)
}

// readInstruction records the door an instruction is, if it is one.
func (doors *interfaceDoors) readInstruction(
	goPackage *packages.Package,
	function *intermediate_representation.Function,
	instruction intermediate_representation.Instruction,
) {
	position := instruction.Pos()
	if made, isMade := instruction.(*intermediate_representation.MakeInterface); isMade && !position.IsValid() {
		// The initializer of a package-level variable has no position of its own, and where one call initializes
		// several, neither has the value taken from its results.
		position = made.X.Pos()
		if extracted, isExtracted := made.X.(*intermediate_representation.Extract); isExtracted && !position.IsValid() {
			position = extracted.Tuple.Pos()
		}
	}
	if !position.IsValid() {
		position = function.Pos()
	}
	if made, isMade := instruction.(*intermediate_representation.MakeInterface); isMade {
		doors.add(goPackage, made.X.Type(), position, "becomes an interface")
	}
	if converted, isConverted := instruction.(*intermediate_representation.Convert); isConverted {
		basic, isBasic := converted.Type().Underlying().(*types.Basic)
		if isBasic && basic.Kind() == types.UnsafePointer {
			doors.add(goPackage, converted.X.Type(), position, "becomes an unsafe.Pointer")
		}
	}
	if asserted, isAsserted := instruction.(*intermediate_representation.TypeAssert); isAsserted {
		doors.add(goPackage, asserted.AssertedType, position, "is asserted of an interface")
	}
	if switched, isSwitched := instruction.(*intermediate_representation.TypeSwitch); isSwitched {
		for _, condition := range switched.Conditions {
			doors.add(goPackage, condition, position, "is a case of a type switch")
		}
	}
}

// readDeclarations records what a package hands to code no load holds: the receiver and signature of a function with no
// Go body, and, from a library other modules can import or a package a file no load holds imports, the type of each
// exported declaration, whose importers may do anything with it. That import need only be direct: what another
// package's type reaches it by is held with the declaration that gives it. A file of the package's own that no load
// holds sees all it declares.
func (doors *interfaceDoors) readDeclarations(goPackage *packages.Package) {
	for _, file := range goPackage.Syntax {
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Body != nil {
				continue
			}
			if object, isDefined := goPackage.TypesInfo.Defs[function.Name].(*types.Func); isDefined {
				const how = "is taken by a function with no Go body"
				doors.add(goPackage, object.Type(), function.Pos(), how)
				if receiver := object.Signature().Recv(); receiver != nil {
					doors.add(goPackage, receiver.Type(), function.Pos(), how)
				}
			}
		}
	}
	if seer := doors.seerOf(goPackage); seer != "" {
		doors.openWhole(goPackage, seer)
		return
	}
	if goPackage.Name == "main" || strings.HasSuffix(goPackage.Name, "_test") {
		return
	}
	how := "leaves the workspace through "
	if importer := doors.importers[goPackage.PkgPath]; importer != "" {
		how = "reaches " + importer + ", which no load holds, through "
	} else if _, pinned := doors.renaming.options.PinnedLibraries[goPackage.PkgPath]; pinned || isInternal(goPackage) {
		return
	}
	scope := goPackage.Types.Scope()
	for _, name := range scope.Names() {
		object := scope.Lookup(name)
		filename := goPackage.Fset.PositionFor(object.Pos(), false).Filename
		if token.IsExported(name) && !strings.HasSuffix(filename, "_test.go") {
			doors.add(goPackage, object.Type(), object.Pos(), how+name)
		}
	}
}

// seerOf is a file no load holds that is one of goPackage's own, or may be, as a clause, or "".
func (doors *interfaceDoors) seerOf(goPackage *packages.Package) string {
	for _, filename := range goPackage.GoFiles {
		directory := filepath.Dir(filename)
		return cmp.Or(doors.seers[seerKey(directory, goPackage.Name)], doors.seers[seerKey(directory, "")])
	}
	return ""
}

// openWhole records everything goPackage declares as seen by seer, a file of the package's own, which names what is
// unexported too: each declaration's type, and what each method takes and gives.
func (doors *interfaceDoors) openWhole(goPackage *packages.Package, seer string) {
	scope := goPackage.Types.Scope()
	for _, name := range scope.Names() {
		object := scope.Lookup(name)
		how := "is seen by " + seer + ", through " + name
		doors.add(goPackage, object.Type(), object.Pos(), how)
		named, isNamed := object.Type().(*types.Named)
		if _, isType := object.(*types.TypeName); !isType || !isNamed {
			continue
		}
		for index := range named.NumMethods() {
			doors.add(goPackage, named.Method(index).Type(), named.Method(index).Pos(), how)
		}
	}
}

// hold marks every field and named type door's type holds, or that a value of it can be asked for as the program runs:
// through its fields, elements and keys, what a function of it takes and gives, and the same of every exported method.
// What is already behind a door keeps it.
//
// Mutates: visited gains each type entered, so a recursive one ends
func (doors *interfaceDoors) hold(door interfaceDoor, visited map[types.Type]bool) {
	pending := []types.Type{door.goType}
	markIn := func(marked map[Key]interfaceDoor, object types.Object) {
		key := doors.renaming.keyer.key(object)
		if _, known := marked[key]; !known {
			marked[key] = door
		}
	}
	mark := func(object types.Object) { markIn(doors.behind, object) }
	signature := func(signature *types.Signature) {
		for _, tuple := range []*types.Tuple{signature.Params(), signature.Results()} {
			for index := range tuple.Len() {
				pending = append(pending, tuple.At(index).Type())
			}
		}
	}
	for len(pending) > 0 {
		current := types.Unalias(pending[len(pending)-1])
		pending = pending[:len(pending)-1]
		if visited[current] {
			continue
		}
		visited[current] = true
		switch typed := current.(type) {
		case *types.Named:
			// The generic declaration once, whatever its arguments, since an instance may hold a larger one of itself.
			// Each argument is a door of its own, where it is given.
			if typed.Origin() != typed {
				pending = append(pending, typed.Origin())
				continue
			}
			mark(typed.Obj())
			if named, isInterface := typed.Underlying().(*types.Interface); isInterface {
				for index := range named.NumMethods() {
					markIn(doors.listed, named.Method(index))
					signature(named.Method(index).Signature())
				}
				continue
			}
			pending = append(pending, typed.Underlying())
			for index := range typed.NumMethods() {
				if method := typed.Method(index); method.Exported() {
					signature(method.Signature())
				}
			}
		case *types.Struct:
			for index := range typed.NumFields() {
				mark(typed.Field(index))
				pending = append(pending, typed.Field(index).Type())
			}
		case *types.Interface:
			// It has no name of its own, so its methods are part of the type's spelling, unexported ones among them.
			for index := range typed.NumMethods() {
				mark(typed.Method(index))
				signature(typed.Method(index).Signature())
			}
		case *types.Signature:
			signature(typed)
		case *types.Pointer:
			pending = append(pending, typed.Elem())
		case *types.Slice:
			pending = append(pending, typed.Elem())
		case *types.Array:
			pending = append(pending, typed.Elem())
		case *types.Chan:
			pending = append(pending, typed.Elem())
		case *types.Map:
			pending = append(pending, typed.Key(), typed.Elem())
		}
	}
}

// refusal is why something running may read a candidate's name, or "" when nothing can.
func (doors *interfaceDoors) refusal(candidate *candidate) string {
	held := "a value that holds this field"
	if candidate.Kind == KindType {
		held = "a value of this type, or of one that holds it,"
	}
	const byHand = "cohere can't tell that nothing reads the name there: rename it by hand"
	if door, behind := doors.behind[candidate.Key]; behind {
		return fmt.Sprintf("%s %s at %s, and %s", held, door.how, door.where, byHand)
	}
	return doors.unreadRefusal(candidate)
}

// methodRefusal is why something may read a method's name, or "". A type's text spells a method of an interface with no
// name of its own, so such a one behind a door is refused whatever the program holds. Any other is read only by what
// looks a method up: a named interface's, exported or not, and a concrete type's exported one, of a value of its
// receiver.
func (doors *interfaceDoors) methodRefusal(candidate *candidate, lookups func() *methodLookups) string {
	const byHand = "cohere can't tell that nothing reads the name there: rename it by hand"
	if door, spelled := doors.behind[candidate.Key]; spelled {
		return fmt.Sprintf("a type that spells this method %s at %s, and %s", door.how, door.where, byHand)
	}
	door, reached := doors.listed[candidate.Key]
	if receiver := namedReceiver(candidate.object); !reached && receiver != nil && token.IsExported(candidate.OldName) {
		door, reached = doors.behind[doors.renaming.keyer.key(receiver.Origin().Obj())]
	}
	if !reached {
		return doors.unreadRefusal(candidate)
	}
	lookup := lookups().of(candidate)
	if lookup == "" {
		return doors.unreadRefusal(candidate)
	}
	return fmt.Sprintf("%s, a type with this one %s at %s, and %s", lookup, door.how, door.where, byHand)
}

// namedReceiver is the named type object is a method of, or nil for a method of an interface with no name.
func namedReceiver(object types.Object) *types.Named {
	function, isFunction := object.(*types.Func)
	if !isFunction || function.Signature().Recv() == nil {
		return nil
	}
	receiverType, _ := dereference(function.Signature().Recv().Type())
	named, isNamed := types.Unalias(receiverType).(*types.Named)
	if !isNamed {
		return nil
	}
	return named
}

// unreadRefusal is why a package nobody read may read a candidate's name, or "" when none that can reach it is one.
func (doors *interfaceDoors) unreadRefusal(candidate *candidate) string {
	for _, analyzedPackage := range doors.renaming.workspace.Analyzed {
		reason, isUnbuilt := doors.unbuilt[analyzedPackage.PkgPath]
		if !isUnbuilt {
			continue
		}
		for _, visible := range importClosure(analyzedPackage.Types) {
			if visible.Path() == candidate.Key.PackagePath {
				return fmt.Sprintf("package %s can reach it, and cohere could not read what that package does with it "+
					"(%s), so cohere can't tell that nothing reads the name there: rename it by hand",
					analyzedPackage.PkgPath, reason)
			}
		}
	}
	return ""
}
