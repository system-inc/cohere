package guard

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/testing/go_types"
)

// keptFunction is code a package-level variable may hold or run once something has written to it: the statement or the
// argument that put it there, read with the type information of the package it is written in.
type keptFunction struct {
	node            ast.Node
	typeInformation *types.Info
}

// keptFunctions is everything written into each package-level variable of loaded: what is assigned to it, to a field
// or an element of it, or by a range; each value holding a function that is handed to one of its methods, or to a
// function that keeps what it is handed there, by itself or through another; and the body of a function handed its
// address. A statement that writes a local variable is read with the whole function around it, which says what the
// local holds.
func keptFunctions(loaded []*go_types.Package) map[types.Object][]keptFunction {
	kept := map[types.Object][]keptFunction{}
	// keepers is each function that writes one of its own parameters into package-level variables.
	keepers := map[types.Object][]types.Object{}
	declarations := map[types.Object]keptFunction{}
	eachDeclaration := func(visit func(declaration ast.Decl, function types.Object, typeInformation *types.Info)) {
		for _, loadedPackage := range loaded {
			for _, file := range loadedPackage.Syntax {
				for _, declaration := range file.Decls {
					var function types.Object
					if declared, isFunction := declaration.(*ast.FuncDecl); isFunction {
						function = loadedPackage.TypeInformation.Defs[declared.Name]
					}
					visit(declaration, function, loadedPackage.TypeInformation)
				}
			}
		}
	}
	keeps := func(function types.Object, variable types.Object) bool {
		if function == nil || slices.Contains(keepers[function], variable) {
			return false
		}
		keepers[function] = append(keepers[function], variable)
		return true
	}
	eachDeclaration(func(declaration ast.Decl, function types.Object, typeInformation *types.Info) {
		if function != nil {
			declarations[function] = keptFunction{declaration, typeInformation}
		}
		written := func(target ast.Expr, statement ast.Node) {
			variable := packageVariableOf(target, typeInformation)
			if variable == nil {
				return
			}
			parameter, local := namesLocals(statement, declaration, typeInformation)
			if parameter {
				keeps(function, variable)
			}
			if local {
				kept[variable] = append(kept[variable], keptFunction{declaration, typeInformation})
				return
			}
			kept[variable] = append(kept[variable], keptFunction{statement, typeInformation})
		}
		ast.Inspect(declaration, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.AssignStmt:
				if typed.Tok != token.DEFINE {
					for _, target := range typed.Lhs {
						written(target, typed)
					}
				}
			case *ast.RangeStmt:
				if typed.Tok == token.ASSIGN {
					written(typed.Key, typed.X)
					written(typed.Value, typed.X)
				}
			}
			return true
		})
	})
	// keptBy is the variables a call puts what it is handed in: its function's, and the one its method is called on.
	keptBy := func(call *ast.CallExpr, typeInformation *types.Info) []types.Object {
		variables := slices.Clone(keepers[calledObject(call, typeInformation)])
		if selector, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr); isSelector {
			if variable := packageVariableOf(selector.X, typeInformation); variable != nil {
				variables = append(variables, variable)
			}
		}
		return variables
	}
	// A function that hands a parameter on to one that keeps it keeps it too, however many calls deep.
	for isChanged := true; isChanged; {
		isChanged = false
		eachDeclaration(func(declaration ast.Decl, function types.Object, typeInformation *types.Info) {
			ast.Inspect(declaration, func(node ast.Node) bool {
				call, isCall := node.(*ast.CallExpr)
				if !isCall || function == nil {
					return true
				}
				for _, argument := range call.Args {
					if parameter, _ := namesLocals(argument, declaration, typeInformation); parameter &&
						holdsFunction(typeInformation.TypeOf(argument), map[types.Type]bool{}) {
						for _, variable := range keptBy(call, typeInformation) {
							isChanged = keeps(function, variable) || isChanged
						}
					}
				}
				return true
			})
		})
	}
	eachDeclaration(func(declaration ast.Decl, _ types.Object, typeInformation *types.Info) {
		ast.Inspect(declaration, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			for _, argument := range call.Args {
				if holdsFunction(typeInformation.TypeOf(argument), map[types.Type]bool{}) {
					for _, variable := range keptBy(call, typeInformation) {
						kept[variable] = append(kept[variable], keptFunction{argument, typeInformation})
					}
				}
				address, isAddress := ast.Unparen(argument).(*ast.UnaryExpr)
				if !isAddress || address.Op != token.AND {
					continue
				}
				variable := packageVariableOf(address.X, typeInformation)
				if body, isKnown := declarations[calledObject(call, typeInformation)]; isKnown && variable != nil {
					kept[variable] = append(kept[variable], body)
				}
			}
			return true
		})
	})
	return kept
}

// packageVariableOf is the package-level variable an expression names, or sits in as a field, an element or what a
// pointer points to, and nil for any other.
func packageVariableOf(expression ast.Expr, typeInformation *types.Info) types.Object {
	switch typed := ast.Unparen(expression).(type) {
	case *ast.Ident:
		return packageVariable(typeInformation.Uses[typed])
	case *ast.SelectorExpr:
		if variable := packageVariable(typeInformation.Uses[typed.Sel]); variable != nil {
			return variable
		}
		return packageVariableOf(typed.X, typeInformation)
	case *ast.IndexExpr:
		return packageVariableOf(typed.X, typeInformation)
	case *ast.SliceExpr:
		return packageVariableOf(typed.X, typeInformation)
	case *ast.StarExpr:
		return packageVariableOf(typed.X, typeInformation)
	}
	return nil
}

// packageVariable is object when it is a variable declared at the top of a package, and nil for anything else.
func packageVariable(object types.Object) types.Object {
	variable, isVariable := object.(*types.Var)
	if !isVariable || variable.IsField() || variable.Pkg() == nil || variable.Parent() != variable.Pkg().Scope() {
		return nil
	}
	return variable
}

// namesLocals reports whether code within a declaration names a parameter of its function, and whether it names any
// other variable of that function's, where either holds a function.
func namesLocals(code ast.Node, within ast.Decl, typeInformation *types.Info) (parameter bool, local bool) {
	declared, isFunction := within.(*ast.FuncDecl)
	if !isFunction {
		return false, false
	}
	ast.Inspect(code, func(node ast.Node) bool {
		name, isIdentifier := node.(*ast.Ident)
		if !isIdentifier {
			return true
		}
		variable, isVariable := typeInformation.Uses[name].(*types.Var)
		if !isVariable || variable.IsField() || variable.Pos() < declared.Pos() || variable.Pos() >= declared.End() ||
			!holdsFunction(variable.Type(), map[types.Type]bool{}) {
			return true
		}
		if variable.Pos() < declared.Type.End() {
			parameter = true
		} else {
			local = true
		}
		return true
	})
	return parameter, local
}

// holdsFunction reports a type that is a function, or points to, lists, maps or has a field of one. A type of the
// compiler's holds functions of its own and none of ours, so a table of files isn't a table of functions.
//
// Mutates: seen the caller's set of types already walked, shared down the recursion so a cycle ends
func holdsFunction(subject types.Type, seen map[types.Type]bool) bool {
	if subject == nil || seen[types.Unalias(subject)] {
		return false
	}
	seen[types.Unalias(subject)] = true
	if named, isNamed := types.Unalias(subject).(*types.Named); isNamed && named.Obj().Pkg() != nil &&
		strings.Contains(named.Obj().Pkg().Path(), "TypeScript/tsc") {
		return false
	}
	switch typed := subject.Underlying().(type) {
	case *types.Signature:
		return true
	case *types.Pointer:
		return holdsFunction(typed.Elem(), seen)
	case *types.Slice:
		return holdsFunction(typed.Elem(), seen)
	case *types.Array:
		return holdsFunction(typed.Elem(), seen)
	case *types.Map:
		return holdsFunction(typed.Elem(), seen)
	case *types.Struct:
		for index := range typed.NumFields() {
			if holdsFunction(typed.Field(index).Type(), seen) {
				return true
			}
		}
	}
	return false
}
