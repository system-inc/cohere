// Package re_export tells a name a package declares only to hand on another package's object under that object's own
// name: `type JsDeclarationKind = ast.JsDeclarationKind`, `const MaximumSize = upstream.MaximumSize`, `var Default =
// upstream.Default`. A re-export spelled any other way re-exports nothing, so its name was chosen where the object is
// declared, never here.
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

	"github.com/system-inc/cohere/internal/go_language/rule"
)

// Declares is whether identifier declares a package-level re-export: a type alias, a constant or a variable whose
// whole right side is a qualified identifier, `pkg.Name`, naming an object of another package spelled exactly as the
// declared name, a type for an alias, a constant for a constant and a variable for a variable.
//
// The right side is read as written, so parentheses, a conversion, a call, an index or a longer selector chain make no
// re-export: each computes a value of its own, which the package names. A constant or variable with a type written
// beside it converts the value to that type, a conversion by another spelling, so it is no re-export either. A name
// declared inside a function is local to it and re-exports nothing.
func Declares(context *rule.Context, identifier *ast.Ident) bool {
	declared := context.TypesInfo.Defs[identifier]
	// Only a package-level name re-exports, and the scope says so before any syntax is read, so a local, a field, a
	// parameter or a method costs one lookup.
	if declared == nil || declared.Parent() != context.Package.Scope() {
		return false
	}
	right, wanted := rightSideOf(context, identifier)
	if right == nil {
		return false
	}
	selector, isSelector := right.(*ast.SelectorExpr)
	if !isSelector {
		return false
	}
	qualifier, isIdentifier := selector.X.(*ast.Ident)
	if !isIdentifier {
		return false
	}
	if _, isPackageName := context.TypesInfo.Uses[qualifier].(*types.PkgName); !isPackageName {
		return false
	}
	selected := context.TypesInfo.Uses[selector.Sel]
	if selected == nil || selected.Pkg() == nil || selected.Pkg() == context.Package {
		return false
	}
	return selected.Name() == identifier.Name && wanted(selected)
}

// rightSideOf is the right side of the package-level declaration identifier names, the alias's type or the value at
// the name's own index, and what the object it selects must be, or nil when identifier declares no alias, constant
// or variable of the shape a re-export takes: a type definition, a generic alias, a value spec with a type or with
// fewer values than names, a const repeating the group's last values among them.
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
			if !typed.Assign.IsValid() || typed.TypeParams != nil {
				return nil, nil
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
				return typed.Values[index], isVariable
			}
		}
	}
	return nil, nil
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

func isVariable(object types.Object) bool {
	_, isVariable := object.(*types.Var)
	return isVariable
}
