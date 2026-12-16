package consistency_no_any

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// flowAnalysis follows values through the package to learn which declarations have a type fixed elsewhere.
//
// A value handed to a place whose type is no interface must have that type, so the place fixes the declaration the
// value comes from: sinkFixed. A declaration given a value of exactly its own type from another package holds what
// that package hands it: sourceFixed. The two are kept apart, because a place fixing a value's type says nothing
// about where the value came from, and joining them would let two of our own declarations excuse each other.
type flowAnalysis struct {
	// context is the rule's, which matching a method against the import closure records its lookups in, nil for flows
	// recorded outside the rule (RecordFlows), which match no method. information and own are the package's type
	// information and types, which every flow reads.
	context     *rule.Context
	information *types.Info
	own         *types.Package
	sinkFixed   map[flowKey]bool
	// definedFrom maps a variable a short declaration, or a var with no type, defines to the declaration its value
	// came from. Its type is that declaration's, so a place that fixes it fixes that declaration.
	definedFrom map[flowKey][]flowKey
	sourceFixed map[flowKey]bool
	// feeds maps a declaration to those given its value at its own type, which take their type from it.
	feeds map[flowKey][]flowKey
	// methodFixed caches whether a method's signature matches a method of another package.
	methodFixed map[*types.Func]bool
	// reached are the methods of the packages the import closure reaches, one index to each in the order the walk
	// first reached it, nil until a method is first asked about.
	reached []*foreignMethods
	// paired is the buffer valuesOf pairs values in, reused by every assignment, var declaration and return.
	paired []flowingValue
	// leadingFixed is how many candidates, from the first, allFixed has found fixed. A candidate once fixed stays
	// fixed, so they are never asked about again.
	leadingFixed int
}

// recordUntilFixed records the flows of the package under root, the files holding a candidate first and then the
// rest, a top-level declaration at a time, until every candidate is fixed or every flow is recorded.
func (flows *flowAnalysis) recordUntilFixed(root inspector.Cursor, candidates []candidate) {
	for _, holdingCandidate := range []bool{true, false} {
		for file := range root.Children() {
			if holdsCandidate(file.Node(), candidates) != holdingCandidate {
				continue
			}
			for declaration := range file.Children() {
				if flows.allFixed(candidates) {
					return
				}
				for cursor := range declaration.Preorder(handingKinds...) {
					flows.record(cursor)
				}
			}
		}
	}
}

// holdsCandidate is whether any of candidates is written in file.
func holdsCandidate(file ast.Node, candidates []candidate) bool {
	for _, found := range candidates {
		if file.Pos() <= found.node.Pos() && found.node.End() <= file.End() {
			return true
		}
	}
	return false
}

// allFixed is whether every candidate has a declaration fixed by the flows recorded so far or by a method, before
// settle has spread them.
func (flows *flowAnalysis) allFixed(candidates []candidate) bool {
	for flows.leadingFixed < len(candidates) && flows.anyFixed(candidates[flows.leadingFixed].declarations) {
		flows.leadingFixed++
	}
	return flows.leadingFixed == len(candidates)
}

// record notes every place the node at cursor hands a value on.
func (flows *flowAnalysis) record(cursor inspector.Cursor) {
	switch handing := cursor.Node().(type) {
	case *ast.CallExpr:
		flows.recordCall(handing)
	case *ast.AssignStmt:
		flows.recordAssignment(handing)
	case *ast.ValueSpec:
		flows.recordValueSpec(handing)
	case *ast.ReturnStmt:
		flows.recordReturn(handing, flows.enclosingSignature(cursor))
	case *ast.CompositeLit:
		flows.recordCompositeLiteral(handing)
	case *ast.SendStmt:
		flows.recordSend(handing)
	}
}

// recordCall notes each argument handed to its parameter, and a conversion's operand handed to the type it names.
func (flows *flowAnalysis) recordCall(call *ast.CallExpr) {
	typeInformation := flows.information
	if typeInformation.Types[call.Fun].IsType() {
		if len(call.Args) == 1 {
			flows.sink(typeInformation.TypeOf(call), flows.valueOf(call.Args[0]))
		}
		return
	}
	// A builtin's parameters are typed from its own arguments, append's from the slice it is given, so they fix
	// nothing that was not already fixed.
	if typeInformation.Types[call.Fun].IsBuiltin() {
		return
	}
	calleeType := typeInformation.TypeOf(call.Fun)
	if calleeType == nil {
		return
	}
	signature, isSignature := calleeType.Underlying().(*types.Signature)
	if !isSignature {
		return
	}
	// One multi-value call spread over the parameters, f(g()), hands values no single expression holds.
	if len(call.Args) == 1 {
		if _, isTuple := typeInformation.TypeOf(call.Args[0]).(*types.Tuple); isTuple {
			return
		}
	}
	// A function of this package receives what its callers hand it, so its parameter takes the type of a value
	// another package hands it. The declared parameters are the generic origin's, whose objects the declaration
	// defines, while the expected types are the instantiation's, which the arguments are checked against.
	var declaredParameters *types.Tuple
	function, isFunction := typeutil.Callee(typeInformation, call).(*types.Func)
	if isFunction && function.Pkg() == flows.own {
		declaredParameters = function.Origin().Signature().Params()
	}
	for index, argument := range call.Args {
		expected, parameterIndex := parameterType(signature, index, call.Ellipsis.IsValid())
		value := flows.valueOf(argument)
		flows.sink(expected, value)
		if declaredParameters != nil && parameterIndex < declaredParameters.Len() {
			parameter := declaredParameters.At(parameterIndex)
			flows.source(reference{key: flowKey{object: parameter}}, expected, value)
		}
	}
}

// recordAssignment notes each value handed to what is left of `=`, or defined by `:=`.
func (flows *flowAnalysis) recordAssignment(assignment *ast.AssignStmt) {
	// An operator assignment, `+=`, computes a value of the left side's own type, handing nothing new to it.
	if assignment.Tok != token.ASSIGN && assignment.Tok != token.DEFINE {
		return
	}
	values := flows.valuesOf(assignment.Rhs, len(assignment.Lhs))
	for index, left := range assignment.Lhs {
		if index >= len(values) {
			return
		}
		if identifier, isIdentifier := left.(*ast.Ident); isIdentifier && assignment.Tok == token.DEFINE {
			// A name := declares anew is defined by its value; one it redeclares is assigned like any other.
			if defined := flows.information.Defs[identifier]; defined != nil {
				flows.define(defined, values[index])
				continue
			}
		}
		leftType := flows.information.TypeOf(left)
		flows.sink(leftType, values[index])
		flows.source(flows.referenceOf(left, -1), leftType, values[index])
	}
}

// recordValueSpec notes each value a var declaration gives its names.
func (flows *flowAnalysis) recordValueSpec(spec *ast.ValueSpec) {
	values := flows.valuesOf(spec.Values, len(spec.Names))
	for index, name := range spec.Names {
		variable, isVariable := flows.information.Defs[name].(*types.Var)
		if !isVariable || index >= len(values) {
			continue
		}
		if spec.Type == nil {
			flows.define(variable, values[index])
			continue
		}
		flows.sink(variable.Type(), values[index])
		flows.source(reference{key: flowKey{object: variable}}, variable.Type(), values[index])
	}
}

// recordReturn notes each value a return statement hands to its function's results.
func (flows *flowAnalysis) recordReturn(statement *ast.ReturnStmt, signature *types.Signature) {
	if signature == nil {
		return
	}
	results := signature.Results()
	for index, value := range flows.valuesOf(statement.Results, results.Len()) {
		result := results.At(index)
		flows.sink(result.Type(), value)
		flows.source(reference{key: flowKey{object: result}}, result.Type(), value)
	}
}

// recordCompositeLiteral notes each element a composite literal hands to its field, element or key type.
func (flows *flowAnalysis) recordCompositeLiteral(literal *ast.CompositeLit) {
	literalType := flows.information.TypeOf(literal)
	if literalType == nil {
		return
	}
	underlying := literalType.Underlying()
	// An element of a []*T whose type is elided, {...} for &T{...}, is recorded as the pointer.
	if pointer, isPointer := underlying.(*types.Pointer); isPointer {
		underlying = pointer.Elem().Underlying()
	}
	switch composite := underlying.(type) {
	case *types.Struct:
		for index, element := range literal.Elts {
			if keyValue, isKeyValue := element.(*ast.KeyValueExpr); isKeyValue {
				if identifier, isIdentifier := keyValue.Key.(*ast.Ident); isIdentifier {
					if field, isField := flows.information.Uses[identifier].(*types.Var); isField {
						flows.recordField(field, keyValue.Value)
					}
				}
				continue
			}
			if index < composite.NumFields() {
				flows.recordField(composite.Field(index), element)
			}
		}
	case *types.Slice:
		flows.recordElements(literal, nil, composite.Elem())
	case *types.Array:
		flows.recordElements(literal, nil, composite.Elem())
	case *types.Map:
		flows.recordElements(literal, composite.Key(), composite.Elem())
	}
}

// recordField notes value handed to field in a struct literal.
func (flows *flowAnalysis) recordField(field *types.Var, value ast.Expr) {
	handed := flows.valueOf(value)
	flows.sink(field.Type(), handed)
	flows.source(flows.referenceToObject(field), field.Type(), handed)
}

// recordElements notes each element of a slice, array or map literal handed to the element type, and each map key
// to the key type. An index in a slice literal, {2: value}, is a constant and hands nothing.
func (flows *flowAnalysis) recordElements(literal *ast.CompositeLit, keyType types.Type, elementType types.Type) {
	for _, element := range literal.Elts {
		if keyValue, isKeyValue := element.(*ast.KeyValueExpr); isKeyValue {
			if keyType != nil {
				flows.sink(keyType, flows.valueOf(keyValue.Key))
			}
			flows.sink(elementType, flows.valueOf(keyValue.Value))
			continue
		}
		flows.sink(elementType, flows.valueOf(element))
	}
}

// recordSend notes the value a send statement hands to its channel's element type.
func (flows *flowAnalysis) recordSend(statement *ast.SendStmt) {
	channelType := flows.information.TypeOf(statement.Chan)
	if channelType == nil {
		return
	}
	channel, isChannel := channelType.Underlying().(*types.Chan)
	if !isChannel {
		return
	}
	value := flows.valueOf(statement.Value)
	flows.sink(channel.Elem(), value)
	flows.source(flows.referenceOf(statement.Chan, -1), channel.Elem(), value)
}

// enclosingSignature is the signature of the innermost function cursor is inside, whose results a return statement
// hands its values to, or nil outside any function.
func (flows *flowAnalysis) enclosingSignature(cursor inspector.Cursor) *types.Signature {
	for enclosing := range cursor.Enclosing((*ast.FuncLit)(nil), (*ast.FuncDecl)(nil)) {
		switch function := enclosing.Node().(type) {
		case *ast.FuncLit:
			signature, _ := flows.information.TypeOf(function).(*types.Signature)
			return signature
		case *ast.FuncDecl:
			if object, isFunction := flows.information.Defs[function.Name].(*types.Func); isFunction {
				return object.Signature()
			}
			return nil
		}
	}
	return nil
}

func (flows *flowAnalysis) valueOf(expression ast.Expr) flowingValue {
	return flowingValue{expression: expression, resultIndex: -1, valueType: flows.information.TypeOf(expression)}
}

// valuesOf pairs count receivers with the values right of an assignment or return: one expression each, or one
// multi-value expression spread over them, a call or a comma-ok form. Nil when the two cannot be paired.
//
// The values are paired in flows.paired, which the next call overwrites, rather than in a slice made for each
// statement. Each caller is done reading its values before the next statement is recorded, and the slice handed back
// is capped at its length, so an append copies it out: each statement reads the values a fresh slice would hold, and
// no finding changes.
func (flows *flowAnalysis) valuesOf(right []ast.Expr, count int) []flowingValue {
	flows.paired = flows.paired[:0]
	if len(right) == count {
		for _, expression := range right {
			flows.paired = append(flows.paired, flows.valueOf(expression))
		}
		return flows.paired[:count:count]
	}
	if len(right) != 1 {
		return nil
	}
	tuple, isTuple := flows.information.TypeOf(right[0]).(*types.Tuple)
	if !isTuple || tuple.Len() != count {
		return nil
	}
	for index := range count {
		flows.paired = append(flows.paired,
			flowingValue{expression: right[0], resultIndex: index, valueType: tuple.At(index).Type()})
	}
	return flows.paired[:count:count]
}

// sink notes value handed to a place of type expected. A place whose type is an interface accepts a value of any
// type that has its methods, so it fixes nothing; any other place accepts only its own type, or one with the same
// underlying type, so the declaration the value comes from takes its type from that place.
func (flows *flowAnalysis) sink(expected types.Type, value flowingValue) {
	if expected == nil || value.valueType == nil || types.IsInterface(expected) {
		return
	}
	if _, isTuple := value.valueType.(*types.Tuple); isTuple {
		return
	}
	if !types.AssignableTo(value.valueType, expected) {
		return
	}
	if from := flows.referenceOf(value.expression, value.resultIndex); from.key != (flowKey{}) {
		flows.sinkFixed[from.key] = true
	}
}

// source notes value given to receiver, a declaration of type receiverType. Only a value of exactly that type fixes
// it, since a declaration that could have held a narrower type than its value's chose its own.
func (flows *flowAnalysis) source(receiver reference, receiverType types.Type, value flowingValue) {
	if receiver.key == (flowKey{}) || receiverType == nil || value.valueType == nil {
		return
	}
	if !types.Identical(receiverType, value.valueType) {
		return
	}
	from := flows.referenceOf(value.expression, value.resultIndex)
	switch {
	case from.foreign:
		flows.sourceFixed[receiver.key] = true
	case from.key != (flowKey{}):
		flows.feeds[from.key] = append(flows.feeds[from.key], receiver.key)
	}
}

// define notes variable defined by value with no type of its own, which then stands for the value's declaration:
// a place fixing the variable fixes that declaration, and the variable takes its type from wherever that came from.
func (flows *flowAnalysis) define(variable types.Object, value flowingValue) {
	key := flowKey{object: variable}
	from := flows.referenceOf(value.expression, value.resultIndex)
	if from.foreign {
		flows.sourceFixed[key] = true
	}
	if from.key != (flowKey{}) {
		flows.definedFrom[key] = append(flows.definedFrom[key], from.key)
		flows.feeds[from.key] = append(flows.feeds[from.key], key)
	}
}

// referenceOf is the declaration value comes from: the variable, field or function it names, the function literal
// it is, the container it is read from, or the result of the function it calls. A value built where it stands, a
// literal of another kind or a conversion, comes from no declaration.
func (flows *flowAnalysis) referenceOf(expression ast.Expr, resultIndex int) reference {
	unwrapped := ast.Unparen(expression)
	if call, isCall := unwrapped.(*ast.CallExpr); isCall {
		return flows.referenceToResult(call, max(resultIndex, 0))
	}
	// The second value of a comma-ok form is a bool the form makes, not anything its operand holds.
	if resultIndex > 0 {
		return reference{}
	}
	switch operand := unwrapped.(type) {
	case *ast.Ident:
		return flows.referenceToObject(flows.information.Uses[operand])
	case *ast.SelectorExpr:
		return flows.referenceToObject(flows.information.Uses[operand.Sel])
	case *ast.FuncLit:
		return reference{key: flowKey{literal: operand}}
	case *ast.IndexExpr:
		// An element read from a container, or a generic function instantiated, comes from what is indexed.
		return flows.referenceOf(operand.X, -1)
	case *ast.IndexListExpr:
		return flows.referenceOf(operand.X, -1)
	case *ast.StarExpr:
		return flows.referenceOf(operand.X, -1)
	case *ast.UnaryExpr:
		if operand.Op == token.AND || operand.Op == token.ARROW {
			return flows.referenceOf(operand.X, -1)
		}
	}
	return reference{}
}

// referenceToResult is where the value at index of call's results comes from: the result of a function of this
// package, which is judged where it is declared, another package's function, or the function value called, whose
// own type gives the result its type.
func (flows *flowAnalysis) referenceToResult(call *ast.CallExpr, index int) reference {
	typeInformation := flows.information
	if typeInformation.Types[call.Fun].IsType() {
		return reference{}
	}
	if typeInformation.Types[call.Fun].IsBuiltin() {
		// recover returns any because the language says so, while every other builtin's result is typed from its
		// own arguments, append's from the slice it is given, and so comes from no declaration of its own.
		if typeutil.Callee(typeInformation, call) == types.Universe.Lookup("recover") {
			return reference{foreign: true}
		}
		return reference{}
	}
	if function, isFunction := typeutil.Callee(typeInformation, call).(*types.Func); isFunction {
		// A method of the predeclared error belongs to no package and returns no empty interface.
		if function.Pkg() == nil {
			return reference{}
		}
		if function.Pkg() != flows.own {
			return reference{foreign: true}
		}
		results := function.Origin().Signature().Results()
		if index >= results.Len() {
			return reference{}
		}
		return reference{key: flowKey{object: results.At(index)}}
	}
	return flows.referenceOf(call.Fun, -1)
}

// referenceToObject is the declaration object is: one of this package's variables, fields or functions, by its
// generic origin when it is an instantiation's, or another package's.
func (flows *flowAnalysis) referenceToObject(object types.Object) reference {
	var origin types.Object
	switch declared := object.(type) {
	case *types.Var:
		origin = declared.Origin()
	case *types.Func:
		origin = declared.Origin()
	default:
		return reference{}
	}
	if origin.Pkg() == nil {
		return reference{}
	}
	if origin.Pkg() != flows.own {
		return reference{foreign: true}
	}
	return reference{key: flowKey{object: origin}}
}

// candidateAt is node as a candidate when it is any or an empty interface written in a declaration's type.
func (flows *flowAnalysis) candidateAt(node ast.Node, stack []ast.Node) (candidate, bool) {
	spelling := ""
	switch written := node.(type) {
	case *ast.Ident:
		// The predeclared any by its object, so a local type named any, or a parameter named any, is not it. Only a
		// name spelled any can use it, so any other name is set aside before the lookup.
		if written.Name != "any" || flows.information.Uses[written] != types.Universe.Lookup("any") {
			return candidate{}, false
		}
		spelling = "any"
	case *ast.InterfaceType:
		if written.Methods != nil && len(written.Methods.List) > 0 {
			return candidate{}, false
		}
		spelling = "interface{}"
	default:
		return candidate{}, false
	}
	declarations, judged := flows.declarationsAround(node, stack)
	if !judged {
		return candidate{}, false
	}
	return candidate{node: node, spelling: spelling, declarations: declarations}, true
}

// declarationsAround climbs from a candidate through the type it is written in to the declaration that states it,
// collecting each declaration on the way whose type could be fixed elsewhere. judged is false when the climb leaves
// type syntax for an expression, or passes through a constraint or an interface's embedded element, where the
// words are no value's type.
func (flows *flowAnalysis) declarationsAround(node ast.Node, stack []ast.Node) ([]flowKey, bool) {
	declarations := []flowKey{}
	child := node
	for index := len(stack) - 1; index >= 0; index-- {
		switch parent := stack[index].(type) {
		case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.StarExpr, *ast.Ellipsis, *ast.ParenExpr,
			*ast.IndexExpr, *ast.IndexListExpr, *ast.FuncType, *ast.FieldList, *ast.StructType, *ast.InterfaceType:
			// Type syntax: the candidate is part of a larger type, an element, a pointer's target, a type argument.
		case *ast.Field:
			fieldDeclarations, judged := flows.fieldDeclarations(parent, stack[:index])
			if !judged {
				return nil, false
			}
			declarations = append(declarations, fieldDeclarations...)
		case *ast.FuncDecl:
			// A receiver's type is never an empty interface, so a climb from it is no signature's.
			if child != parent.Type {
				return nil, false
			}
			if object := flows.information.Defs[parent.Name]; object != nil {
				declarations = append(declarations, flowKey{object: object})
			}
			return declarations, true
		case *ast.FuncLit:
			if child != parent.Type {
				return nil, false
			}
			return append(declarations, flowKey{literal: parent}), true
		case *ast.TypeSpec:
			return declarations, child == parent.Type
		case *ast.ValueSpec:
			if child != parent.Type {
				return nil, false
			}
			for _, name := range parent.Names {
				if object := flows.information.Defs[name]; object != nil {
					declarations = append(declarations, flowKey{object: object})
				}
			}
			return declarations, true
		default:
			return nil, false
		}
		child = stack[index]
	}
	return nil, false
}

// fieldDeclarations are the declarations field states: parameters or results of a function whose signature is
// known, struct fields, or an interface's method. judged is false for a type parameter, a receiver, and an
// interface's embedded element, whose types are constraints or are fixed by the type they name.
func (flows *flowAnalysis) fieldDeclarations(field *ast.Field, above []ast.Node) ([]flowKey, bool) {
	if len(above) < 2 {
		return nil, false
	}
	list, isList := above[len(above)-1].(*ast.FieldList)
	if !isList {
		return nil, false
	}
	switch owner := above[len(above)-2].(type) {
	case *ast.FuncType:
		if list == owner.TypeParams {
			return nil, false
		}
		signature := flows.signatureOwning(owner, above[:len(above)-2])
		// A function type written as a type, func(any) in a field or a named type, declares no variables.
		if signature == nil {
			return nil, true
		}
		variables := signature.Params()
		if list == owner.Results {
			variables = signature.Results()
		}
		declarations := []flowKey{}
		for _, variable := range variablesOf(list, field, variables.Len(), variables.At) {
			declarations = append(declarations, flowKey{object: variable})
		}
		return declarations, true
	case *ast.StructType:
		structure, isStruct := flows.information.TypeOf(owner).(*types.Struct)
		if !isStruct {
			return nil, true
		}
		declarations := []flowKey{}
		for _, variable := range variablesOf(list, field, structure.NumFields(), structure.Field) {
			declarations = append(declarations, flowKey{object: variable})
		}
		return declarations, true
	case *ast.InterfaceType:
		// An embedded element, an interface or a type set's term, is a constraint or names its own methods.
		if len(field.Names) == 0 {
			return nil, false
		}
		if method := flows.information.Defs[field.Names[0]]; method != nil {
			return []flowKey{{object: method}}, true
		}
		return nil, true
	}
	return nil, false
}

// signatureOwning is the signature of the function, function literal or interface method a function type belongs to,
// whose parameters and results are variables, or nil for a function type written as a type.
func (flows *flowAnalysis) signatureOwning(functionType *ast.FuncType, above []ast.Node) *types.Signature {
	if len(above) == 0 {
		return nil
	}
	switch owner := above[len(above)-1].(type) {
	case *ast.FuncDecl:
		object, isFunction := flows.information.Defs[owner.Name].(*types.Func)
		if isFunction && owner.Type == functionType {
			return object.Signature()
		}
	case *ast.FuncLit:
		signature, _ := flows.information.TypeOf(owner).(*types.Signature)
		return signature
	case *ast.Field:
		// A method of an interface: a named field whose type is this function type, inside an interface.
		if len(owner.Names) == 0 || owner.Type != functionType || len(above) < 3 {
			return nil
		}
		if _, isInterface := above[len(above)-3].(*ast.InterfaceType); !isInterface {
			return nil
		}
		if method, isFunction := flows.information.Defs[owner.Names[0]].(*types.Func); isFunction {
			return method.Signature()
		}
	}
	return nil
}

// matchMethods decides, for each method among the candidates' declarations, whether its signature matches a method
// of another package, which fixes it. The answer reads no flow, so it is decided before any is recorded.
func (flows *flowAnalysis) matchMethods(candidates []candidate) {
	flows.methodFixed = map[*types.Func]bool{}
	for _, found := range candidates {
		for _, key := range found.declarations {
			if method, isMethod := key.object.(*types.Func); isMethod && method.Signature().Recv() != nil {
				if _, decided := flows.methodFixed[method]; !decided {
					flows.methodFixed[method] = flows.matchesForeignMethod(method)
				}
			}
		}
	}
}

// settle finishes the analysis once the flows are recorded and the methods matched: a place fixing a defined variable
// fixes what it was defined from, a fixed function's parameters and results hold what that fixing hands them, and a
// declaration fed by a fixed one takes its type.
func (flows *flowAnalysis) settle() {
	// Each walk starts from the keys marked fixed, by their value rather than their presence in the map, so an entry
	// ever written false could not spread.
	pending := []flowKey{}
	for key, fixed := range flows.sinkFixed {
		if fixed {
			pending = append(pending, key)
		}
	}
	for len(pending) > 0 {
		key := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, from := range flows.definedFrom[key] {
			if !flows.sinkFixed[from] {
				flows.sinkFixed[from] = true
				pending = append(pending, from)
			}
		}
	}
	// A function whose signature is fixed receives values of the types that fixing chose, so its parameters and
	// results count as given from elsewhere. The function itself is not marked, since a place of this package may be
	// what fixed it, and the function's value given to a variable must not then excuse that variable.
	for key, fixed := range flows.sinkFixed {
		if fixed {
			flows.seedSignature(key)
		}
	}
	for method, fixed := range flows.methodFixed {
		if fixed {
			flows.seedSignature(flowKey{object: method})
		}
	}
	for key, fixed := range flows.sourceFixed {
		if fixed {
			pending = append(pending, key)
		}
	}
	for len(pending) > 0 {
		key := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, fed := range flows.feeds[key] {
			if !flows.sourceFixed[fed] {
				flows.sourceFixed[fed] = true
				pending = append(pending, fed)
			}
		}
	}
}

// seedSignature marks the parameters and results of the function key names as given from elsewhere.
func (flows *flowAnalysis) seedSignature(key flowKey) {
	var signature *types.Signature
	switch {
	case key.literal != nil:
		signature, _ = flows.information.TypeOf(key.literal).(*types.Signature)
	default:
		if function, isFunction := key.object.(*types.Func); isFunction {
			signature = function.Signature()
		}
	}
	if signature == nil {
		return
	}
	for index := range signature.Params().Len() {
		flows.sourceFixed[flowKey{object: signature.Params().At(index)}] = true
	}
	for index := range signature.Results().Len() {
		flows.sourceFixed[flowKey{object: signature.Results().At(index)}] = true
	}
}

// anyFixed is whether any of declarations has its type fixed elsewhere.
func (flows *flowAnalysis) anyFixed(declarations []flowKey) bool {
	for _, key := range declarations {
		if flows.sinkFixed[key] || flows.sourceFixed[key] {
			return true
		}
		if method, isMethod := key.object.(*types.Func); isMethod && flows.methodFixed[method] {
			return true
		}
	}
	return false
}

// matchesForeignMethod is whether a method of another package in the import graph has method's name and signature
// and fixes it. Implementing an interface takes exactly its method's signature, and an interface written here to be
// satisfied by another package's type copies that type's method, so in both cases the signature is that package's.
// Those are the only two: a concrete method of another package fixes nothing of a concrete method here, which Go
// relates to it by no rule, not even when ours shadows it through an embedded field, since a shadowing method may
// take any signature (#9bm8bdt). A near miss, a generic type's method with as many parameters and results, is left
// alone too, since some instantiation may be what it matches. The question and the method that answers it, or none,
// are recorded in the context's reads, since the answer depends on every method of the import closure, which no type
// read of the package holds (#b2t9xmf).
func (flows *flowAnalysis) matchesForeignMethod(method *types.Func) bool {
	matched := flows.matchingForeignMethod(method)
	flows.context.Reads().AddLookup(build_reads.Lookup{
		Query:   build_reads.QueryMethod,
		Name:    method.Name(),
		Subject: method,
		Found:   matched != nil,
		Answer:  matched,
		Rule:    flows.context.RuleName(),
	})
	return matched != nil
}

// matchingForeignMethod is the first method of another package that matchesForeignMethod matches method to, nil when
// none does.
func (flows *flowAnalysis) matchingForeignMethod(method *types.Func) *types.Func {
	if flows.reached == nil {
		flows.reached = reachedMethodsOf(methodsByLoad.Load(flows.context.FileSet), flows.own)
	}
	// Only an interface fixes a concrete method of ours, and a concrete method of another package only an interface
	// method of ours.
	ours := types.IsInterface(method.Signature().Recv().Type())
	// The packages in the order the walk reached them, and each one's methods in the order of its type names, are the
	// order one index of the whole closure would hold them in, so the first match, the answer recorded, is the same.
	for _, declared := range flows.reached {
		for _, foreignMethod := range declared.byName[method.Name()] {
			if !ours && !types.IsInterface(foreignMethod.Signature().Recv().Type()) {
				continue
			}
			if types.Identical(method.Signature(), foreignMethod.Signature()) {
				return foreignMethod
			}
		}
	}
	for _, declared := range flows.reached {
		for _, foreignMethod := range declared.genericByName[method.Name()] {
			if !ours && !types.IsInterface(foreignMethod.Signature().Recv().Type()) {
				continue
			}
			if sameShape(method.Signature(), foreignMethod.Signature()) {
				return foreignMethod
			}
		}
	}
	return nil
}
