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

// isLibrarysPlace is whether value, a function isJudged says yes to, stands where only a library calls it: a
// timer, a server, a listener, a DOM or a React handler. Nobody there could have waited for a promise, however it was
// written. A place of the project's own could, and that its type says `() => void` may be the very mistake, so it is
// never one: a function, a component or a variable of ours, whoever's type it has.
//
// Nor is a library's place that only holds the function for the project to call: a `ref.current`, an item of a list or
// a map, a piece of state. What tells the two apart is who wrote the function's type. A library that calls a function
// says itself what it calls it with, and one that only holds it takes whatever type the project hands in
// (isWrittenByLibrary).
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
		return name != nil && places.isPropertyWrittenByLibrary(places.typeChecker.GetSymbolAtLocation(name))
	}
	return false
}

// isTakenByLibrary is whether the argument of call at index goes to a library's function that starts it or keeps it
// for later. `forEach` starts it and goes on at once, so what comes after runs too early.
func (places libraryPlaces) isTakenByLibrary(call *ast.Node, index int) bool {
	if writtenName(lastNameOf(call.Expression())) == "forEach" || !places.isCallOfLibrary(call) {
		return false
	}
	resolved := places.typeChecker.GetResolvedSignature(call)
	declared := resolved
	for declared != nil && declared.Target() != nil {
		declared = declared.Target()
	}
	if declared == nil {
		return false
	}
	// The last parameter is the one that takes all the rest. A function that takes nothing has none.
	at := min(index, len(declared.Parameters())-1, len(resolved.Parameters())-1)
	return at >= 0 && places.isWrittenByLibrary(places.takenBy(declared.Parameters()[at]),
		places.takenBy(resolved.Parameters()[at]), declared.Parameters()[at].ValueDeclaration())
}

// isCallOfLibrary is whether call, or `new`, runs a library's function. The type of the `on` in `port?.on(...)` holds
// `undefined` beside that function, and then nothing is run.
func (places libraryPlaces) isCallOfLibrary(call *ast.Node) bool {
	return isLibraryType(places.typeChecker.GetNonNullableType(places.typeChecker.GetTypeAtLocation(call.Expression())))
}

// takenBy is the type of what parameter takes, and of each thing one like `...listeners` does.
func (places libraryPlaces) takenBy(parameter *ast.Symbol) *checker.Type {
	taken := places.typeChecker.GetTypeOfSymbol(parameter)
	if checker.CheckerIsArrayType(places.typeChecker, taken) {
		return checker.CheckerGetTypeArguments(places.typeChecker, taken)[0]
	}
	return taken
}

// isWrittenByLibrary is whether a function's type, declared as declared at declaration, is one the library writes out.
// It isn't where any part of it is only a name for what the project hands in, the `T` of `current: T` and the
// `S | (() => S)` of `useState`, or where what the function gives back is.
//
// A type may be chosen by what the project hands in and still be the library's: Node writes `(...args: T[E]) => void`
// for the listener of an `EventEmitter<{ save: [] }>`, or `any[]`. Such a choice can't be read before it's made, so
// what it came to is asked, workedOut, and has to be written in the file the place is declared in.
func (places libraryPlaces) isWrittenByLibrary(
	declared *checker.Type,
	workedOut *checker.Type,
	declaration *ast.Node,
) bool {
	isWritten := false
	for part := range type_checking.UnionTypePartsSequence(declared) {
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsConditional) {
			for _, signature := range type_checking.CollectAllCallSignatures(places.typeChecker, workedOut) {
				if signature.Declaration() == nil ||
					ast.GetSourceFileOfNode(signature.Declaration()) != ast.GetSourceFileOfNode(declaration) {
					return false
				}
				isWritten = true
			}
			continue
		}
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsInstantiable) {
			return false
		}
		if symbol := checker.SymbolOfType(part); symbol != nil && symbol.Name() == "Function" {
			// The DOM takes a timer's as `string | Function`, which says that it's called and not with what.
			isWritten = true
		}
		for _, signature := range type_checking.GetCallSignatures(places.typeChecker, part) {
			if places.isHandedIn(places.typeChecker.GetReturnTypeOfSignature(signature)) {
				return false
			}
			isWritten = true
		}
	}
	return isWritten
}

// isHandedIn is whether any part of given is a name for what the project hands in, as the `T` of `map<T>` is.
func (places libraryPlaces) isHandedIn(given *checker.Type) bool {
	for part := range type_checking.UnionTypePartsSequence(given) {
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsInstantiable) {
			return true
		}
	}
	return false
}

// isPropertyWrittenByLibrary is whether property, one a class or an interface has or a variable, is declared by a
// library alone, with a function's type the library writes out.
func (places libraryPlaces) isPropertyWrittenByLibrary(property *ast.Symbol) bool {
	return rule.IsDeclaredOnlyInDeclarationFiles(property) &&
		!slices.ContainsFunc(property.Declarations(), func(declaration *ast.Node) bool {
			annotation := declaration.Type()
			if ast.IsSetAccessorDeclaration(declaration) && len(declaration.Parameters()) > 0 {
				annotation = declaration.Parameters()[0].Type()
			}
			if annotation == nil {
				return true
			}
			declared := places.typeChecker.GetTypeFromTypeNode(annotation)
			if ast.IsMethodSignatureDeclaration(declaration) || ast.IsMethodDeclaration(declaration) {
				// The library writes the method, and its annotation is of what it gives back.
				return places.isHandedIn(declared)
			}
			return !places.isWrittenByLibrary(declared, places.typeChecker.GetTypeOfSymbol(property), declaration)
		})
}

// isHeldByOurs is whether holder, an object literal, a list or a JSX element's attributes, goes straight to a function
// or a component of the project's, inside another or not. That one may call what holder holds, whoever's type it has.
func (places libraryPlaces) isHeldByOurs(holder *ast.Node) bool {
	if ast.IsJsxAttributes(holder) {
		// An element's own tag, `button`, is declared where the library lists its elements.
		component := places.typeChecker.GetSymbolAtLocation(holder.Parent.TagName())
		return component == nil ||
			!rule.IsDeclaredOnlyInDeclarationFiles(checker.SkipAlias(component, places.typeChecker))
	}
	switch around := holder.Parent; around.Kind {
	case ast.KindCallExpression, ast.KindNewExpression:
		return !places.isCallOfLibrary(around)
	case ast.KindPropertyAssignment, ast.KindJsxAttribute:
		// The object or the attributes around it.
		return places.isHeldByOurs(around.Parent)
	case ast.KindArrayLiteralExpression, ast.KindJsxExpression, ast.KindParenthesizedExpression,
		ast.KindAsExpression, ast.KindSatisfiesExpression:
		return places.isHeldByOurs(around)
	}
	return false
}

// isLibrarysProperty is whether name is a library's property in the type wanted of holder, an object literal or a JSX
// element's attributes.
func (places libraryPlaces) isLibrarysProperty(holder *ast.Node, name *ast.Node) bool {
	if places.isHeldByOurs(holder) {
		return false
	}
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
		if !places.isPropertyWrittenByLibrary(property) {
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
		if !places.isPropertyWrittenByLibrary(inherited) {
			return false
		}
		isLibrarys = true
	}
	return isLibrarys
}
