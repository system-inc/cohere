package adamic

import (
	"path"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// The ExactType marker's messages, beside the contract's others in `policy/messages/typescript/single-spread.json`.
var (
	misplacedExactMarkerText = policy.MessageOf(singleSpreadName, "misplacedExactMarker")
	genericExactMarkerText   = policy.MessageOf(singleSpreadName, "genericExactMarker")
	untrustedExactMarkerText = policy.MessageOf(singleSpreadName, "untrustedExactMarker")
	declaredExactMarkerText  = policy.MessageOf(singleSpreadName, "declaredExactMarker")
	exactRecordKeyText       = policy.MessageOf(singleSpreadName, "exactRecordKey")
)

/*
 * # The ExactType marker (Adamic's ruling on #6bjfem3)
 *
 * The exact contract is said in the type, `shape: ExactType<Shape>`, an identity alias the parameter or property
 * carries, so renaming the parameter moves the marker with it, where a doc tag naming the parameter as text would
 * silently name nothing (the `@exact` tag, which declares nothing and adamic/single-spread refuses). It is read by two
 * readers, exactMarkingOf for a parameter and exactPropertyMarker for a property, so wherever the contract trusts a
 * marked value it checks every way the value is acquired too (Adamic's condition e). Five conditions hold it:
 *
 *  - (a) The checker erases an identity alias from every type it produces, so the marker is read from the
 *    annotation as written, its reference resolved through the checker to the alias's declaration, never from a type.
 *  - (b) Only the outermost type of a parameter or a property signature counts: `shape: ExactType<S>`,
 *    `shape?: ExactType<S>`, `readonly shape: ExactType<S>`, and `ExactType<S> | undefined`, the one union admitted,
 *    since `undefined` changes no key the object holds. The parameter is a plain one (exactParameterNameable), of a
 *    declaration whose calls the contract checks (exactContractCarrier): not `this`, not a rest parameter, not a
 *    destructured one. Anywhere else (a member of another union, an array's element, a generic argument, a variable,
 *    a class field, an arrow's or a function expression's parameter) it is reported as misplaced and declares
 *    nothing. Three amendments admit more: a function's declared result (exact_result.go, form 2), a readonly
 *    Record's value type on a parameter, inline, through the function's own type parameter's constraint or through
 *    one alias (exact_reading_marked_record.go, form 3), and a parameter's union of the marker and classes, which
 *    holds every argument but an instance (exact_marker_beside_class.go).
 *  - (c) A marker whose argument is a type parameter counts only on a parameter of the function that declares that
 *    type parameter, which each call binds, and only where the type parameter appears in the signature beyond the
 *    marker: `function object<T extends object>(shape: ExactType<T>): T`. Each call's argument is then judged by
 *    where it comes from, a fresh literal, an unwidened literal const or a value already held exact (exactHeld), never
 *    by comparing its type with the T it binds, which the call inferred from that very type: `const v: { a: number }
 *    = { a: 1, b: 2 }` binds T to `{ a: number }` exactly and still carries `b`. An explicit type argument changes
 *    nothing. A type parameter no call binds (a class's, an interface's, one on a property) or one appearing only in
 *    the marker is reported and declares nothing (exactTypeParameterBound).
 *  - (d) The marker is an alias named ExactType written exactly `export type ExactType<T> = T`, in any file, and
 *    every declaration of its symbol is that alias (type_checking.ExactMarker): Nexus's, Adamic's standard library's
 *    under its `adamic:` specifier, or a project's own. One that looks like the marker and isn't, an identity alias of
 *    the name with a constraint, another type parameter's name, no export, or a value merged with it, is reported where
 *    it is used as the marker as one cohere can't trust (exactMarkerLookalike), and grants nothing. An alias of the
 *    name whose body is no identity, such as a GraphQL codegen's mapped `{ [K in keyof T]: T[K] }`, is a different
 *    type: not reported, and never trusted. By (e) a copy gains no trust without the checks.
 *  - (e) Trust and the checks travel together, as above.
 *
 * A marker in a declaration file is not read at all, so no body cohere can't see is trusted. It is reported there
 * (declaredExactMarker), so a reader sees why it grants nothing.
 */

// exactMarkerReference is the type reference an annotation's outermost type is, past parentheses, or the one member
// of `Reference | undefined` that isn't `undefined`, when it holds exactly one type argument: the only places (b)
// admits a marker. nil for any other annotation.
func exactMarkerReference(typeNode *ast.Node) *ast.Node {
	outer := exactPastUndefined(typeNode)
	if outer == nil || outer.Kind != ast.KindTypeReference || len(outer.TypeArguments()) != 1 {
		return nil
	}
	return outer
}

// exactPastUndefined is a type node past parentheses, or past `| undefined` when it is a union of two of which one is
// `undefined`, the one union (b) admits, since `undefined` changes no key the object holds. nil for any other union.
func exactPastUndefined(typeNode *ast.Node) *ast.Node {
	outer := skipParenthesizedTypes(typeNode)
	if outer == nil || outer.Kind != ast.KindUnionType {
		return outer
	}
	members := outer.AsUnionTypeNode().Types.Nodes
	if len(members) != 2 {
		return nil
	}
	first, second := skipParenthesizedTypes(members[0]), skipParenthesizedTypes(members[1])
	switch {
	case second.Kind == ast.KindUndefinedKeyword:
		return first
	case first.Kind == ast.KindUndefinedKeyword:
		return second
	}
	return nil
}

// skipParenthesizedTypes is a type node past any parentheses around it.
func skipParenthesizedTypes(typeNode *ast.Node) *ast.Node {
	inner := typeNode
	for inner != nil && inner.Kind == ast.KindParenthesizedType {
		inner = inner.Type()
	}
	return inner
}

// exactMarkerOf is the marker a parameter's or property signature's annotation is, read as written, where (b) admits
// it and written as the marker (d), with the type parameter its argument names, nil for a known shape. nil and nil when
// the annotation is no marker. Whether (c) admits the type parameter is the caller's: a property never does, and a
// parameter does where exactTypeParameterBound says, a walk of the signature a property's reader never takes, so a rule
// reading only properties keeps its claim to read no body.
func exactMarkerOf(typeChecker *checker.Checker, holder *ast.Node) (*ast.Node, *ast.Symbol) {
	reference := exactMarkerReference(holder.Type())
	if reference == nil || typeChecker == nil {
		return nil, nil
	}
	markers := type_checking.NewContractMarkers(typeChecker)
	if !markers.Names(reference.AsTypeReferenceNode().TypeName, type_checking.ExactMarker) {
		return nil, nil
	}
	return reference, exactMarkerTypeParameter(typeChecker, reference)
}

// exactMarkerTypeParameter is the type parameter a marker's one argument, past parentheses, names, or nil.
func exactMarkerTypeParameter(typeChecker *checker.Checker, reference *ast.Node) *ast.Symbol {
	argument := skipParenthesizedTypes(reference.TypeArguments()[0])
	if argument == nil || argument.Kind != ast.KindTypeReference {
		return nil
	}
	symbol := typeChecker.GetSymbolAtLocation(argument.AsTypeReferenceNode().TypeName)
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsTypeParameter == 0 {
		return nil
	}
	return symbol
}

// exactTypeParameterBound is whether a marker's type parameter is one (c) admits: the holder is a parameter, the
// signature it belongs to declares the type parameter, so each call binds it, and the type parameter appears in that
// signature beyond the marker, in another parameter's type, the return type or another type parameter's constraint
// or default. A class's or an interface's type parameter, one on a property, and one the marker alone names are not.
func exactTypeParameterBound(typeChecker *checker.Checker, typeParameter *ast.Symbol, reference *ast.Node,
	holder *ast.Node) bool {
	// A parameter's signature is its function, a declared result's the function itself.
	signature := holder
	switch holder.Kind {
	case ast.KindParameter:
		signature = holder.Parent
	case ast.KindFunctionDeclaration, ast.KindMethodDeclaration, ast.KindGetAccessor:
	default:
		return false
	}
	declaration := typeParameter.Declarations()
	if signature == nil || len(declaration) == 0 || declaration[0].Parent != signature {
		return false
	}
	var parts []*ast.Node
	for _, other := range signature.TypeParameters() {
		if other != declaration[0] {
			parts = append(parts, other)
		}
	}
	for _, parameter := range signature.Parameters() {
		if parameter.Type() != nil {
			parts = append(parts, parameter.Type())
		}
	}
	if returned := signature.Type(); returned != nil {
		parts = append(parts, returned)
	}
	found := false
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if found || node == reference {
			return found
		}
		if node.Kind == ast.KindIdentifier && typeChecker.GetSymbolAtLocation(node) == typeParameter {
			found = true
			return true
		}
		return node.ForEachChild(visit)
	}
	for _, part := range parts {
		if visit(part) {
			return true
		}
	}
	return false
}

// exactMarkerPlacement is the parameter, property signature or function whose annotation a reference is, where (b)
// admits a marker, or nil: the reference past parentheses, or past `| undefined`, is the whole type of a plain
// parameter (exactParameterNameable), of a property signature that is no carrier, or the declared return type of a
// function, method or getter that may declare its result exact (exactResultHolder, #3b0v08n).
func exactMarkerPlacement(reference *ast.Node) *ast.Node {
	outer := reference
	for outer.Parent != nil && outer.Parent.Kind == ast.KindParenthesizedType {
		outer = outer.Parent
	}
	if outer.Parent != nil && outer.Parent.Kind == ast.KindUnionType {
		outer = outer.Parent
		for outer.Parent != nil && outer.Parent.Kind == ast.KindParenthesizedType {
			outer = outer.Parent
		}
	}
	holder := outer.Parent
	if holder == nil || holder.Type() != outer || exactMarkerReference(outer) != reference {
		return nil
	}
	switch holder.Kind {
	case ast.KindPropertySignature:
		if exactContractCarrier(holder) == nil {
			return holder
		}
	case ast.KindParameter:
		if exactContractCarrier(holder.Parent) != nil && exactParameterNameable(holder) {
			return holder
		}
	case ast.KindFunctionDeclaration, ast.KindMethodDeclaration, ast.KindGetAccessor:
		if exactResultHolder(holder) {
			return holder
		}
	}
	return nil
}

// exactParameterNameable is a parameter a marker counts on: a plain name, neither `this` nor a rest parameter.
func exactParameterNameable(parameter *ast.Node) bool {
	name := parameter.Name()
	return !ast.IsThisParameter(parameter) && name != nil && name.Kind == ast.KindIdentifier &&
		parameter.AsParameterDeclaration().DotDotDotToken == nil
}

// exactMarkerJudge reports, at each type reference to an alias named ExactType, the marker no condition lets count:
// one whose alias isn't written as the marker (d), one written anywhere (b) doesn't admit, and one whose type
// parameter (c) doesn't admit. Each declares nothing, so without the report it would silently mean nothing.
func exactMarkerJudge(typeChecker *checker.Checker, report func(*ast.Node, policy.MessageHandle,
	map[string]string)) func(node *ast.Node) {
	markers := type_checking.NewContractMarkers(typeChecker)
	return func(reference *ast.Node) {
		if len(reference.TypeArguments()) != 1 {
			return
		}
		alias := markers.AliasDeclarationOf(reference)
		if alias == nil || alias.Name().Text() != type_checking.ExactMarker.Name {
			return
		}
		// By identity, as exactMarkerOf reads it: every declaration of the symbol has to be the marker's own.
		if !markers.Names(reference.AsTypeReferenceNode().TypeName, type_checking.ExactMarker) {
			if exactMarkerLookalike(alias) {
				report(reference, untrustedExactMarkerText, map[string]string{
					"file": path.Base(ast.GetSourceFileOfNode(alias).FileName().AsString()),
				})
			}
			return
		}
		// A declaration file's marker is never read, so no body cohere can't see is trusted; said here so a reader sees
		// why it grants nothing.
		if file := ast.GetSourceFileOfNode(reference); file != nil && file.IsDeclarationFile {
			report(reference, declaredExactMarkerText, nil)
			return
		}
		// A marked readonly record's value (exact_reading_marked_record.go): its key and its V are judged where it's
		// placed.
		if placed, keyAllowed := exactMarkedRecordPlaced(typeChecker, reference); placed {
			if typeParameter := exactMarkerTypeParameter(typeChecker, reference); typeParameter != nil {
				report(reference, genericExactMarkerText, map[string]string{"argument": typeParameter.Name()})
				return
			}
			if !keyAllowed {
				record := reference.Parent
				for record.Kind == ast.KindParenthesizedType {
					record = record.Parent
				}
				report(reference, exactRecordKeyText, map[string]string{
					"key": typeChecker.TypeToString(checker.CheckerGetTypeFromTypeNode(typeChecker,
						record.TypeArguments()[0])),
				})
			}
			return
		}
		holder := exactMarkerPlacement(reference)
		if holder == nil {
			holder = exactMarkerBesideClassPlacement(typeChecker, reference)
		}
		if holder == nil {
			report(reference, misplacedExactMarkerText, nil)
			return
		}
		if typeParameter := exactMarkerTypeParameter(typeChecker, reference); typeParameter != nil &&
			!exactTypeParameterBound(typeChecker, typeParameter, reference, holder) {
			report(reference, genericExactMarkerText, map[string]string{"argument": typeParameter.Name()})
		}
	}
}

// exactMarkerLookalike is whether an alias named ExactType that isn't the marker looks like it to a reader, and so is
// reported where it is used as one: one type parameter, whatever its constraint or default, whose whole body is that
// parameter. An alias of the name with any other body is another type, which is neither reported nor trusted (Adamic's
// narrowing of (d) on #6bjfem3).
func exactMarkerLookalike(alias *ast.Node) bool {
	parameters := alias.TypeParameters()
	body := alias.Type()
	if len(parameters) != 1 || body == nil || body.Kind != ast.KindTypeReference || len(body.TypeArguments()) > 0 {
		return false
	}
	name := body.AsTypeReferenceNode().TypeName
	return name.Kind == ast.KindIdentifier && name.Text() == parameters[0].Name().Text()
}
