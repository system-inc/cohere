package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// libraryPlaces tells which of the places voidPlaces finds are a library's.
type libraryPlaces struct {
	voidPlaces
}

// isLibrarysPlace is whether value, a function isReported may be asked about, stands where only a library calls it: a
// timer, a server, a listener, a DOM or a React handler. Nobody there could have waited for a promise, however it was
// written. A place of the project's own could, and that its type says `() => void` may be the very mistake, so it is
// never one: a function, a component or a variable of ours, whoever's type it has.
func (places libraryPlaces) isLibrarysPlace(value *ast.Node) bool {
	place := value.Parent
	switch place.Kind {
	case ast.KindCallExpression, ast.KindNewExpression:
		return places.isTakenByLibrary(place, slices.Index(place.Arguments(), value))
	case ast.KindJsxExpression:
		return places.isLibrarysProperty(place.Parent.Parent, place.Parent.Name())
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		return places.isLibrarysProperty(place.Parent, place.Name())
	case ast.KindObjectLiteralExpression:
		return places.isLibrarysProperty(place, value.Name())
	case ast.KindClassDeclaration, ast.KindClassExpression:
		return places.isLibrarysMember(value)
	case ast.KindPropertyDeclaration:
		return places.isLibrarysMember(place)
	case ast.KindBinaryExpression:
		// `button.onclick = save`. The variable of `run = save` is the project's own.
		name := lastNameOf(place.AsBinaryExpression().Left)
		return name != nil && rule.IsDeclaredOnlyInDeclarationFiles(places.typeChecker.GetSymbolAtLocation(name))
	}
	return false
}

// isTakenByLibrary is whether the argument of call at index goes to a library's function that starts it or keeps it
// for later.
//
// `forEach` starts it and goes on at once, so what comes after runs too early. And a parameter that takes whatever a
// type parameter stands for, as `handlers.push(save)` does, only holds the function for whoever reads the list.
func (places libraryPlaces) isTakenByLibrary(call *ast.Node, index int) bool {
	if writtenName(lastNameOf(call.Expression())) == "forEach" ||
		!isLibraryType(places.typeChecker.GetTypeAtLocation(call.Expression())) {
		return false
	}
	signature := places.typeChecker.GetResolvedSignature(call)
	for signature != nil && signature.Target() != nil {
		signature = signature.Target()
	}
	if signature == nil || len(signature.Parameters()) == 0 {
		return false
	}
	parameter := signature.Parameters()[min(index, len(signature.Parameters())-1)]
	taken := places.typeChecker.GetTypeOfSymbol(parameter)
	if checker.CheckerIsArrayType(places.typeChecker, taken) {
		taken = checker.CheckerGetTypeArguments(places.typeChecker, taken)[0]
	}
	return !type_checking.IsTypeParameter(taken)
}

// isLibrarysProperty is whether name is a library's property in the type wanted of holder, an object literal or a JSX
// element's attributes.
func (places libraryPlaces) isLibrarysProperty(holder *ast.Node, name *ast.Node) bool {
	wanted := checker.CheckerGetContextualType(places.typeChecker, holder, checker.ContextFlagsNone)
	isLibrarys := false
	for part := range type_checking.UnionTypePartsSequence(wanted) {
		if part == nil {
			return false
		}
		property := checker.CheckerGetPropertyOfType(places.typeChecker, part, writtenName(name))
		if property == nil {
			continue
		}
		if !rule.IsDeclaredOnlyInDeclarationFiles(property) {
			return false
		}
		isLibrarys = true
	}
	return isLibrarys
}

// isLibrarysMember is whether every type member's class extends or implements that has a member of its name is a
// library's.
func (places libraryPlaces) isLibrarysMember(member *ast.Node) bool {
	isLibrarys := false
	for _, heritageType := range places.heritageTypesOf(member.Parent) {
		inherited := places.memberIfExists(heritageType, member.Name().Text())
		if inherited == nil {
			continue
		}
		if !rule.IsDeclaredOnlyInDeclarationFiles(inherited) {
			return false
		}
		isLibrarys = true
	}
	return isLibrarys
}
