package global_rename

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/packages"
)

// reflectNameMembers are the members of reflect's types that read a Go name: a field's, method's or type's
// name (StructField.Name, Method.Name, Type.Name), a description that spells the type (Type.String, and
// Value.String on anything but a string), and a lookup by name. A package path is no name a rename changes.
var reflectNameMembers = map[string]bool{
	"Name": true, "String": true,
	"FieldByName": true, "FieldByNameFunc": true, "MethodByName": true,
}

// readsNamesThroughReflect reports whether a package variant reads a Go name through reflect: it uses one of
// reflectNameMembers, or a value of one of reflect's types leaves it, as an argument to a function of another
// package or as a result of a function another package can call, so the reading could happen out of sight.
func (renaming *renaming) readsNamesThroughReflect(goPackage *packages.Package) bool {
	if reads, known := renaming.reflectNameReaders[goPackage]; known {
		return reads
	}
	reads := false
	for _, object := range goPackage.TypesInfo.Uses {
		if object != nil &&
			object.Pkg() != nil &&
			object.Pkg().Path() == "reflect" &&
			reflectNameMembers[object.Name()] {
			if _, isTypeName := object.(*types.TypeName); !isTypeName {
				reads = true
				break
			}
		}
	}
	for _, file := range goPackage.Syntax {
		if reads {
			break
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if reads {
				return false
			}
			switch typed := node.(type) {
			case *ast.CallExpr:
				callee, isFunction := referencedObject(goPackage, ast.Unparen(typed.Fun)).(*types.Func)
				if !isFunction ||
					callee.Pkg() == nil ||
					callee.Pkg() == goPackage.Types ||
					callee.Pkg().Path() == "reflect" {
					return true
				}
				for _, argument := range typed.Args {
					if mentionsReflect(goPackage.TypesInfo.TypeOf(argument), map[types.Type]bool{}) {
						reads = true
						return false
					}
				}
			case *ast.FuncDecl:
				declared, isFunction := goPackage.TypesInfo.Defs[typed.Name].(*types.Func)
				if !isFunction || (!declared.Exported() && declared.Signature().Recv() == nil) {
					return true
				}
				results := declared.Signature().Results()
				for index := range results.Len() {
					if mentionsReflect(results.At(index).Type(), map[types.Type]bool{}) {
						reads = true
						return false
					}
				}
			}
			return true
		})
	}
	renaming.reflectNameReaders[goPackage] = reads
	return reads
}

// mentionsReflect reports whether a type is or holds one of reflect's named types, through pointers,
// containers, struct fields and function signatures.
//
// Mutates: seen the types this walk has entered, shared down the recursion so a recursive type ends it
func mentionsReflect(goType types.Type, seen map[types.Type]bool) bool {
	if goType == nil || seen[goType] {
		return false
	}
	seen[goType] = true
	switch typed := types.Unalias(goType).(type) {
	case *types.Named:
		if typed.Obj().Pkg() != nil && typed.Obj().Pkg().Path() == "reflect" {
			return true
		}
		return mentionsReflect(typed.Underlying(), seen)
	case *types.Pointer:
		return mentionsReflect(typed.Elem(), seen)
	case *types.Slice:
		return mentionsReflect(typed.Elem(), seen)
	case *types.Array:
		return mentionsReflect(typed.Elem(), seen)
	case *types.Map:
		return mentionsReflect(typed.Key(), seen) || mentionsReflect(typed.Elem(), seen)
	case *types.Chan:
		return mentionsReflect(typed.Elem(), seen)
	case *types.Struct:
		for index := range typed.NumFields() {
			if mentionsReflect(typed.Field(index).Type(), seen) {
				return true
			}
		}
	case *types.Signature:
		for _, tuple := range []*types.Tuple{typed.Params(), typed.Results()} {
			for index := range tuple.Len() {
				if mentionsReflect(tuple.At(index).Type(), seen) {
					return true
				}
			}
		}
	case *types.Tuple:
		for index := range typed.Len() {
			if mentionsReflect(typed.At(index).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// referencedObject is what an identifier or selector names.
func referencedObject(goPackage *packages.Package, expression ast.Expr) types.Object {
	switch typed := expression.(type) {
	case *ast.Ident:
		if object := goPackage.TypesInfo.Uses[typed]; object != nil {
			return object
		}
		return goPackage.TypesInfo.Defs[typed]
	case *ast.SelectorExpr:
		if selection, found := goPackage.TypesInfo.Selections[typed]; found {
			return selection.Obj()
		}
		return goPackage.TypesInfo.Uses[typed.Sel]
	}
	return nil
}

// runsTemplates reports whether a package variant uses text/template or html/template, which select a field or
// call a method by the name a template's text spells.
func (renaming *renaming) runsTemplates(goPackage *packages.Package) bool {
	if runs, known := renaming.templateRunners[goPackage]; known {
		return runs
	}
	runs := false
	for _, object := range goPackage.TypesInfo.Uses {
		if object != nil &&
			object.Pkg() != nil &&
			(object.Pkg().Path() == "text/template" || object.Pkg().Path() == "html/template") {
			runs = true
			break
		}
	}
	renaming.templateRunners[goPackage] = runs
	return runs
}
