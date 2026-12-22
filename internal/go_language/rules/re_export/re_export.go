// Package re_export tells a name a package declares only to hand on another package's object under that object's own
// name: `type JsDeclarationKind = ast.JsDeclarationKind`, `type Arena[T any] = core.Arena[T]`, `const MaximumSize =
// upstream.MaximumSize`, `var Default = upstream.Default`, `var Parse = upstream.Parse`. A re-export spelled any other
// way re-exports nothing, so its name was chosen where the object is declared, never here.
//
// The naming rules leave such a name unreported where it is re-exported and judge it at the object's own
// declaration, in that package's run, so the finding moves there and is reported once. When that package is
// upstream's, withheld or third party, the name was never ours to choose. consistency_no_uppercase_initialism,
// consistency_no_abbreviated_identifier and consistency_no_screaming_snake_case read it here, so the three cannot
// drift on what a re-export is.
package re_export

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"

	"github.com/system-inc/cohere/internal/go_language/cgo_translation"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// Declares is whether identifier declares a package-level re-export: a type alias, a constant or a variable whose whole
// right side is a qualified identifier, `pkg.Name`, naming an object of another package, or one of C's, spelled exactly
// as the declared name, a type for an alias, a constant for a constant, and a variable or a function for a variable,
// since `var Parse = upstream.Parse` hands the function on as a value. A generic alias re-exports when it hands its own
// type parameters straight through, `type Arena[T any] = core.Arena[T]` (passedThrough).
//
// The right side is read as written, so parentheses, a conversion, a call, any other index or a longer selector chain
// make no re-export: each computes a value or a type of its own, which the package names. A constant or variable with
// a type written beside it converts the value to that type, a conversion by another spelling, so it is no re-export
// either. A name declared inside a function is local to it and re-exports nothing.
func Declares(context *rule.Context, identifier *ast.Ident) bool {
	declared := context.TypeInformation.Defs[identifier]
	// Only a package-level name re-exports, and the scope says so before any syntax is read, so a local, a field, a
	// parameter or a method costs one lookup.
	if declared == nil || declared.Parent() != context.Package.Scope() {
		return false
	}
	right, wanted := rightSideOf(context, identifier)
	if right == nil {
		return false
	}
	// The cgo tool declares C's names in this package, each under a name of its own, so one is told by what it stands
	// for and compared as its author spells it, `const SQLITE_OK = C.SQLITE_OK`.
	if named := cgo_translation.NamedOfC(right); named != nil {
		selected := context.TypeInformation.Uses[named]
		return selected != nil && cgo_translation.AuthorsName(selected.Name()) == identifier.Name && wanted(selected)
	}
	selector, isSelector := right.(*ast.SelectorExpr)
	if !isSelector {
		return false
	}
	qualifier, isIdentifier := selector.X.(*ast.Ident)
	if !isIdentifier {
		return false
	}
	if _, isPackageName := context.TypeInformation.Uses[qualifier].(*types.PkgName); !isPackageName {
		return false
	}
	selected := context.TypeInformation.Uses[selector.Sel]
	if selected == nil || selected.Pkg() == nil || selected.Pkg() == context.Package {
		return false
	}
	return selected.Name() == identifier.Name && wanted(selected)
}

// rightSideOf is the right side of the package-level declaration identifier names, the alias's type, the generic type
// a generic alias passes its parameters through to, or the value at the name's own index, and what the object it
// selects must be, or nil when identifier declares no alias, constant or variable of the shape a re-export takes: a
// type definition, a generic alias whose instance is not its own parameters passed through, a value spec with a type
// or with fewer values than names, a const repeating the group's last values among them.
func rightSideOf(context *rule.Context, identifier *ast.Ident) (ast.Expr, func(types.Object) bool) {
	declaration := packageDeclarationAt(context, identifier.Pos())
	if declaration == nil {
		return nil, nil
	}
	for _, specification := range declaration.Specs {
		switch typed := specification.(type) {
		case *ast.TypeSpec:
			if typed.Name != identifier {
				continue
			}
			if !typed.Assign.IsValid() {
				return nil, nil
			}
			if typed.TypeParams != nil {
				return passedThrough(context, typed), isTypeName
			}
			return typed.Type, isTypeName
		case *ast.ValueSpec:
			for index, name := range typed.Names {
				if name != identifier {
					continue
				}
				if typed.Type != nil || len(typed.Values) != len(typed.Names) {
					return nil, nil
				}
				if declaration.Tok == token.CONST {
					return typed.Values[index], isConstant
				}
				return typed.Values[index], isVariableOrFunction
			}
		}
	}
	return nil, nil
}

// passedThrough is the generic type a generic alias names an instance of, when the instance's type arguments are
// exactly the alias's own type parameters, each a bare name resolving to that parameter, in the order declared and as
// many: `type Pair[K comparable, V any] = core.Pair[K, V]`. Any other instance, `core.Pair[int, V]`, `core.Pair[V, K]`,
// or one with an argument too few or too many, is a type the alias makes of its own, and is nil here.
func passedThrough(context *rule.Context, alias *ast.TypeSpec) ast.Expr {
	var generic ast.Expr
	var arguments []ast.Expr
	switch instance := alias.Type.(type) {
	case *ast.IndexExpr:
		generic, arguments = instance.X, []ast.Expr{instance.Index}
	case *ast.IndexListExpr:
		generic, arguments = instance.X, instance.Indices
	default:
		return nil
	}
	var parameters []*ast.Ident
	for _, field := range alias.TypeParams.List {
		parameters = append(parameters, field.Names...)
	}
	if len(arguments) != len(parameters) {
		return nil
	}
	for index, parameter := range parameters {
		argument, isIdentifier := arguments[index].(*ast.Ident)
		if !isIdentifier || context.TypeInformation.Uses[argument] == nil ||
			context.TypeInformation.Uses[argument] != context.TypeInformation.Defs[parameter] {
			return nil
		}
	}
	return generic
}

// packageDeclarationAt is the general declaration among the package's files' own declarations that holds position,
// or nil when none does, as for a name declared inside a function. A file's declarations are in source order and
// never overlap, so the one holding position is the first that ends after it.
func packageDeclarationAt(context *rule.Context, position token.Pos) *ast.GenDecl {
	for _, file := range context.Files {
		if position < file.FileStart || position >= file.FileEnd {
			continue
		}
		index := sort.Search(len(file.Decls), func(index int) bool { return file.Decls[index].End() > position })
		if index == len(file.Decls) || file.Decls[index].Pos() > position {
			return nil
		}
		declaration, isGeneral := file.Decls[index].(*ast.GenDecl)
		if !isGeneral {
			return nil
		}
		return declaration
	}
	return nil
}

func isTypeName(object types.Object) bool {
	_, isType := object.(*types.TypeName)
	return isType
}

func isConstant(object types.Object) bool {
	_, isConstant := object.(*types.Const)
	return isConstant
}

func isVariableOrFunction(object types.Object) bool {
	switch object.(type) {
	case *types.Var, *types.Func:
		return true
	}
	return false
}
