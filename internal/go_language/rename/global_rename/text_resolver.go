package global_rename

import (
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"

	"golang.org/x/tools/go/packages"
)

// textResolver answers what a file no load holds can hand a value to that reads a name, from what it spells and the
// types the host's load gives those names. The encoding analysis knows two kinds of reader: a function of an encoder's
// package, and a declaration of the workspace that leads to one. A file reaches the first by importing the package or
// by a method of a value whose type is from it, `encoder.Encode` where encoder is declared elsewhere, and the second by
// name. So the resolver follows each name the file spells to its type, and from there only the fields and methods the
// file selects, and a method that shares a reader's name on a value of another type is no reader.
type textResolver struct {
	renaming *renaming
	// packages holds every package in the host's import graph by path, a root's variants with tests among them.
	packages map[string][]*types.Package
	// leading holds what each function, field and variable of the workspace leads to, by key.
	leading map[Key]encoder
}

func newTextResolver(renaming *renaming) *textResolver {
	resolver := &textResolver{
		renaming: renaming,
		packages: map[string][]*types.Package{},
		leading:  map[Key]encoder{},
	}
	seen := map[*types.Package]bool{}
	for _, rootsPackage := range renaming.roots {
		for _, visible := range importClosure(rootsPackage.Types) {
			if !seen[visible] {
				seen[visible] = true
				resolver.packages[visible.Path()] = append(resolver.packages[visible.Path()], visible)
			}
		}
		resolver.indexLeading(rootsPackage)
	}
	return resolver
}

// indexLeading records the declarations of one package through which a value reaches what reads names, as the host's
// encoding analysis found: a function handing a parameter there, one whose result goes there, and a field or package
// variable of an interface type whose value does.
func (resolver *textResolver) indexLeading(rootsPackage *packages.Package) {
	renaming := resolver.renaming
	for _, object := range rootsPackage.TypesInfo.Defs {
		switch typed := object.(type) {
		case *types.Func:
			key := renaming.keyer.key(typed)
			signature := typed.Signature()
			for index := range signature.Params().Len() {
				parameter := renaming.keyer.key(signature.Params().At(index))
				resolver.leading[key] |= renaming.encoded.parameters[parameter]
			}
			for index := range signature.TypeParams().Len() {
				parameter := renaming.keyer.key(signature.TypeParams().At(index).Obj())
				resolver.leading[key] |= renaming.encoded.typeParameters[parameter]
			}
			for index := range signature.Results().Len() {
				if holdsUnseenValues(signature.Results().At(index).Type()) {
					resolver.leading[key] |= renaming.encoded.visitedKeys[valueKey{key: key, result: index}]
				}
			}
		case *types.Var:
			if (typed.IsField() || typed.Parent() == rootsPackage.Types.Scope()) && holdsUnseenValues(typed.Type()) {
				key := renaming.keyer.key(typed)
				resolver.leading[key] |= renaming.encoded.visitedKeys[valueKey{key: key}]
			}
		}
	}
}

// readers is what the file can hand a value to that reads a name, and, for each family no import of its own says, the
// name in it that leads there, for a reason to give.
func (resolver *textResolver) readers(file *outsideFile) (encoder, map[encoder]string) {
	set := file.readers
	through := map[encoder]string{}
	found := func(object types.Object, reads encoder) {
		for _, entry := range encoderNames {
			if reads&^set&entry.encoder != 0 {
				through[entry.encoder] = path.Base(object.Pkg().Path()) + "'s " + object.Name()
			}
		}
		set |= reads
	}
	selected, keyed := map[string]bool{}, map[string]bool{}
	var pending []types.Type
	for _, spelled := range resolver.unit(file) {
		maps.Copy(selected, spelled.selected)
		maps.Copy(keyed, spelled.keyed)
		set |= spelled.readers
		for _, object := range resolver.spelledObjects(spelled) {
			found(object, resolver.readsOf(object))
			pending = append(pending, givenBy(object)...)
		}
	}
	names := slices.Sorted(maps.Keys(selected))
	for name := range keyed {
		if !selected[name] {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	visited := map[types.Type]bool{}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if current == nil || visited[current] {
			continue
		}
		visited[current] = true
		pending = append(pending, heldTypes(current)...)
		for _, name := range names {
			member := memberNamed(current, name, resolver.packages[file.packagePath])
			if _, isMethod := member.(*types.Func); member == nil || (isMethod && !selected[name]) {
				continue
			}
			found(member, resolver.readsOf(member))
			pending = append(pending, givenBy(member)...)
		}
	}
	return set, through
}

// unit is a file and every other the host leaves out of its package that declares a name it spells, or that one of
// those does: what such a declaration is, no host type says, so its own spellings are read with the file's.
func (resolver *textResolver) unit(file *outsideFile) []*outsideFile {
	files := resolver.renaming.outside.files
	unit := []*outsideFile{file}
	inUnit := map[*outsideFile]bool{file: true}
	for index := 0; index < len(unit); index++ {
		for _, relative := range slices.Sorted(maps.Keys(files)) {
			other := files[relative]
			if inUnit[other] || other.directory != file.directory || other.packageName != file.packageName {
				continue
			}
			for name := range other.declarations {
				if unit[index].spellings[name] > 0 {
					inUnit[other] = true
					unit = append(unit, other)
					break
				}
			}
		}
	}
	return unit
}

// spelledObjects are the package-level declarations a file's names can mean: of its own package, and exported ones of
// each package it imports.
func (resolver *textResolver) spelledObjects(file *outsideFile) []types.Object {
	var objects []types.Object
	for _, name := range slices.Sorted(maps.Keys(file.names)) {
		for _, own := range resolver.packages[file.packagePath] {
			if object := own.Scope().Lookup(name); object != nil {
				objects = append(objects, object)
			}
		}
		if !token.IsExported(name) {
			continue
		}
		for _, imported := range slices.Sorted(maps.Keys(file.imports)) {
			for _, visible := range resolver.packages[imported] {
				if object := visible.Scope().Lookup(name); object != nil {
					objects = append(objects, object)
				}
			}
		}
	}
	return objects
}

// readsOf is what a declaration reads of a value handed to it: the family of an encoder's package, for one of its
// functions or methods, and for the workspace's own what the host's analysis found it leads to. A method of an
// interface leads where any method of its name does, as that analysis has it.
func (resolver *textResolver) readsOf(object types.Object) encoder {
	reads := resolver.leading[resolver.renaming.keyer.key(object)]
	function, isFunction := object.(*types.Func)
	if !isFunction || function.Pkg() == nil {
		// error's own method is of no package, and takes nothing.
		return reads
	}
	signature := function.Signature()
	library := !resolver.renaming.workspacePaths[function.Pkg().Path()]
	if library && signature.TypeParams().Len() > 0 {
		reads |= encoderOf(function)
	}
	asked := signature.Recv() != nil && types.IsInterface(signature.Recv().Type())
	for index := range signature.Params().Len() {
		parameter := signature.Params().At(index).Type()
		if slice, isSlice := parameter.(*types.Slice); isSlice && signature.Variadic() {
			parameter = slice.Elem()
		}
		if library && isEmptyInterface(parameter) {
			reads |= encoderOf(function)
		}
		if asked && holdsUnseenValues(parameter) {
			reads |= resolver.renaming.encoded.methodSinks[function.Name()][index]
		}
	}
	return reads
}

// givenBy are the types of the values a declaration gives code that names it: a variable's or type's own, and for a
// function what it returns, and what it hands to a function given to it.
func givenBy(object types.Object) []types.Type {
	function, isFunction := object.(*types.Func)
	if !isFunction {
		return []types.Type{object.Type()}
	}
	var given []types.Type
	signature := function.Signature()
	for index := range signature.Results().Len() {
		given = append(given, signature.Results().At(index).Type())
	}
	for index := range signature.Params().Len() {
		if _, takesFunction := signature.Params().At(index).Type().Underlying().(*types.Signature); takesFunction {
			given = append(given, signature.Params().At(index).Type())
		}
	}
	return given
}

// memberNamed is the field or method a value of a type has by name, or nil: an unexported one is looked for as each of
// own, the file's package as each variant loads it.
func memberNamed(goType types.Type, name string, own []*types.Package) types.Object {
	if token.IsExported(name) {
		own = own[:0:0]
		own = append(own, nil)
	}
	for _, from := range own {
		if member, _, _ := types.LookupFieldOrMethod(goType, true, from, name); member != nil {
			return member
		}
	}
	return nil
}

// heldTypes are the types of the values one of goType yields without a selector: what it points to, its elements and
// keys, and what calling it gives, or gives a function handed to it.
func heldTypes(goType types.Type) []types.Type {
	switch typed := types.Unalias(goType).(type) {
	case *types.Named:
		held := []types.Type{}
		if _, isStruct := typed.Underlying().(*types.Struct); !isStruct && !types.IsInterface(typed) {
			held = append(held, typed.Underlying())
		}
		for argument := range typed.TypeArgs().Types() {
			held = append(held, argument)
		}
		return held
	case *types.Pointer:
		return []types.Type{typed.Elem()}
	case *types.Slice:
		return []types.Type{typed.Elem()}
	case *types.Array:
		return []types.Type{typed.Elem()}
	case *types.Chan:
		return []types.Type{typed.Elem()}
	case *types.Map:
		return []types.Type{typed.Key(), typed.Elem()}
	case *types.Signature:
		var held []types.Type
		for _, tuple := range []*types.Tuple{typed.Params(), typed.Results()} {
			for index := range tuple.Len() {
				held = append(held, tuple.At(index).Type())
			}
		}
		return held
	}
	return nil
}
