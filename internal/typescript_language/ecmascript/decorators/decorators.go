// Package decorators reads TypeScript decorators and the declared/actual nullability that the
// decorator parity rules compare.
//
// Four rules in the base layer ask the same two questions in different vocabularies:
// `graphql-nullable-parity`, `orm-column-nullable-parity`, `serializable-nullable-parity` and
// `cohere-optional-parity` each read a boolean flag off a decorator call and compare it against
// whether a TypeScript type admits nothing. The flag's name differs per rule; the judgment does not.
//
// So the judgment lives here rather than four times over. The original TypeScript layer reached the
// same conclusion from the other direction: its own comment says these helpers "consolidate the
// three drifting unwrap implementations across base-lint", which is the drift already having
// happened once.
package decorators

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// NullableTypeFlags is the mask that decides whether a type counts as nullable for parity.
//
// Wider than null and undefined, and the width is the interesting part. `any` and `unknown` are
// included because they erase the distinction rather than answering it: a decorator saying
// `nullable: false` beside a value typed `any` is a claim nothing checked, so the parity rules treat
// it as unmet rather than as satisfied. `void` is included for the same reason on the return side.
//
// Copied from the TypeScript layer's `nullableTypeFlags`, whose comment states exactly this
// reasoning. Widening or narrowing it changes all four parity rules at once, which is the argument
// for it living in one place.
const NullableTypeFlags = checker.TypeFlagsNull |
	checker.TypeFlagsUndefined |
	checker.TypeFlagsAny |
	checker.TypeFlagsUnknown |
	checker.TypeFlagsVoid

// IsNullableType answers whether a type admits nothing, recursing through unions.
//
// A union is nullable when any member is, which is the opposite of how the union arm reads in a
// rule about what a value may be: here the question is whether the value can be absent, and one
// absent-admitting member is enough.
func IsNullableType(subject *checker.Type) bool {
	if subject == nil {
		return false
	}
	if type_checking.IsTypeFlagSet(subject, NullableTypeFlags) {
		return true
	}
	if subject.IsUnion() {
		for _, member := range subject.AsUnionType().Types() {
			if IsNullableType(member) {
				return true
			}
		}
	}
	return false
}

// CallName reads the identifier a decorator calls, or "" when the decorator is not a plain call.
//
// `@Foo()` answers "Foo". `@Foo` without parentheses, `@ns.Foo()`, and anything else answer "",
// because every rule using this keys on a bare identifier and a qualified name is a different
// symbol that happens to end in the same word.
func CallName(decorator *ast.Node) string {
	return IdentifierCallName(CallOf(decorator))
}

// CallOf gives a decorator's call expression, or nil when the decorator is not a call.
//
// The call is what a decorator and an entry of a method's `parameters` option have in common, so a
// rule that judges a call reads both forms through this and ParametersOption.
func CallOf(decorator *ast.Node) *ast.Node {
	if decorator == nil || decorator.Kind != ast.KindDecorator {
		return nil
	}
	expression := decorator.AsDecorator().Expression
	if expression == nil || expression.Kind != ast.KindCallExpression {
		return nil
	}
	return expression
}

// IdentifierCallName reads the identifier a call calls, or "" when its callee is anything else.
//
// CallName's reading of a call: `Foo()` answers "Foo", and `ns.Foo()` answers "".
func IdentifierCallName(call *ast.Node) string {
	if call == nil || call.Kind != ast.KindCallExpression {
		return ""
	}
	callee := call.AsCallExpression().Expression
	if callee == nil || !ast.IsIdentifier(callee) {
		return ""
	}
	return callee.Text()
}

// BooleanOption reads a boolean literal from an object argument of a decorator call.
//
// Three outcomes, and the difference between the second and third is a real decision rather than a
// nicety:
//
//	found=true,  value=v   the key is present and its value is a boolean literal
//	found=true,  value is meaningless with skip=true
//	                       the key is present and its value is NOT a boolean literal
//	found=false            the key is absent
//
// The middle case is what makes `nullable: 'items'` skippable: a list-nullability spelling is not a
// claim this rule can check, so the caller declines rather than reading it as false. The TypeScript
// original expresses the same three outcomes as `boolean | null` with absent folded into `false`,
// which conflates "absent" with "explicitly false". That conflation is deliberate there and
// reproduced by the callers here rather than by this function, so a caller that wants to tell the
// two apart can.
func BooleanOption(decorator *ast.Node, keyName string) (value bool, skip bool, found bool) {
	return CallBooleanOption(CallOf(decorator), keyName)
}

// CallBooleanOption is BooleanOption's reading of a call, for an entry of a `parameters` option.
func CallBooleanOption(call *ast.Node, keyName string) (value bool, skip bool, found bool) {
	if call == nil || call.Kind != ast.KindCallExpression {
		return false, false, false
	}
	arguments := call.AsCallExpression().Arguments
	if arguments == nil {
		return false, false, false
	}

	for _, argument := range arguments.Nodes {
		if argument == nil || argument.Kind != ast.KindObjectLiteralExpression {
			continue
		}
		for _, property := range argument.AsObjectLiteralExpression().Properties.Nodes {
			if property == nil {
				continue
			}
			// Every named member counts, not only `key: value`. A shorthand `{ nullable }`, a method
			// or an accessor names the key just as surely, and its value is not a literal this can
			// read, so it is present and skipped. Read as absent, an unknowable flag would become
			// `false` in the callers that fold absent into false, and a nullable property would
			// report. estree, where the original runs, gives all of these one node kind with an
			// identifier key, so it skips them too. A spread has no name and is passed over, as it
			// is there.
			name := property.Name()
			if name == nil || !ast.IsIdentifier(name) || name.Text() != keyName {
				continue
			}
			if property.Kind == ast.KindPropertyAssignment {
				switch property.AsPropertyAssignment().Initializer.Kind {
				case ast.KindTrueKeyword:
					return true, false, true
				case ast.KindFalseKeyword:
					return false, false, true
				}
			}
			// Present but not a boolean literal, which the callers read as "not my question".
			return false, true, true
		}
	}
	return false, false, false
}

// HasDecoratorInSet answers whether a node carries any decorator whose call name is in the set.
//
// The node is anything the parser gives modifiers to: a method, a property, a parameter, a class.
// A node with no modifiers answers false rather than erroring, because "no decorators" and "no
// matching decorator" are the same answer to this question.
func HasDecoratorInSet(node *ast.Node, names map[string]struct{}) bool {
	for _, decorator := range Of(node) {
		if _, matched := names[CallName(decorator)]; matched {
			return true
		}
	}
	return false
}

// Of returns the decorators on a node, in source order.
//
// typescript-go keeps decorators in the modifier list rather than in a field of their own, which is
// the shape difference that matters when porting from an estree rule: there is no `.decorators`
// to read, and a modifier list holds `public`, `readonly` and `async` alongside them.
func Of(node *ast.Node) []*ast.Node {
	if node == nil {
		return nil
	}
	modifiers := node.Modifiers()
	if modifiers == nil {
		return nil
	}

	var found []*ast.Node
	for _, modifier := range modifiers.Nodes {
		if modifier != nil && modifier.Kind == ast.KindDecorator {
			found = append(found, modifier)
		}
	}
	return found
}

// ParameterDecoration is one decorator call a method parameter carries, in either of its two forms.
//
//	parameter form:  m(@GraphQlArgument('id', () => String) id: string)
//	option form:     @GraphQlQuery(() => Thing, { parameters: [GraphQlArgument('id', () => String)] })
//	                 m(id: string)
//
// Standard decorators have no parameter form, so Base moves each parameter decorator into the
// `parameters` option of the method decorator that owns it, index i naming parameter i. Call is the
// decorator's call in either form, and Parameter the parameter it describes. Decorator is the
// parameter form's decorator node, and nil in the option form.
type ParameterDecoration struct {
	Call      *ast.Node
	Parameter *ast.Node
	Decorator *ast.Node
}

// ParametersOption lists the option form's decorations on a method, in source order.
//
// Any decorator call on the method with an object argument carrying a `parameters` array is read,
// whatever its name, since the owners are several (the GraphQL operations, HttpRoute and Rpc) and
// the rules reading this judge each entry by its own callee. Entry i pairs with parameter i. A hole
// or `undefined` marks an undecorated parameter and is passed over. What this can't pair is left
// out here and named by ParametersOptionGaps, for a rule where a miss is a hole.
func ParametersOption(method *ast.Node) []ParameterDecoration {
	decorations, _ := readParametersOption(method)
	return decorations
}

// ParametersOptionGapKind names why a `parameters` option, or one of its entries, can't be read.
type ParametersOptionGapKind string

const (
	// ParametersOptionNotALiteralList is a `parameters` key whose value is not written as `[...]`:
	// a shorthand, a name, a call, a list built elsewhere.
	ParametersOptionNotALiteralList ParametersOptionGapKind = "NotALiteralList"
	// ParametersOptionSpreadEntry is a spread, after which no entry has a knowable index.
	ParametersOptionSpreadEntry ParametersOptionGapKind = "SpreadEntry"
	// ParametersOptionEntryNotACall is an entry that is neither a call, `undefined` nor a hole, such as a
	// name holding a decorator call made elsewhere.
	ParametersOptionEntryNotACall ParametersOptionGapKind = "EntryNotACall"
	// ParametersOptionEntryPastLastParameter is an entry whose index has no parameter.
	ParametersOptionEntryPastLastParameter ParametersOptionGapKind = "EntryPastLastParameter"
)

// ParametersOptionGap is one place in a method's `parameters` option this can't pair with a parameter.
//
// Node is what can't be read, the value or the entry. Owner is the method decorator that carries the
// option. Index is the entry's place in the list, or -1 for a value that is not a list.
type ParametersOptionGap struct {
	Kind  ParametersOptionGapKind
	Node  *ast.Node
	Owner *ast.Node
	Index int
}

// ParametersOptionGaps names every place in a method's `parameters` options that ParametersOption
// left out because it can't be paired with a parameter, in source order.
//
// A rule for which a missed decoration is an unchecked hole, such as an access check, reports these
// rather than reading them as no decoration. One ending at a spread stops there, so a spread is one
// gap and the entries after it are not each another.
func ParametersOptionGaps(method *ast.Node) []ParametersOptionGap {
	_, gaps := readParametersOption(method)
	return gaps
}

// readParametersOption is the one reading both answers come from, so what ParametersOption leaves out
// and what ParametersOptionGaps names never drift apart.
func readParametersOption(method *ast.Node) ([]ParameterDecoration, []ParametersOptionGap) {
	if method == nil {
		return nil, nil
	}
	parameters := method.Parameters()
	var found []ParameterDecoration
	var gaps []ParametersOptionGap
	for _, decorator := range Of(method) {
		for _, value := range parametersValuesOf(CallOf(decorator)) {
			if value.Kind != ast.KindArrayLiteralExpression {
				gaps = append(gaps, ParametersOptionGap{
					Kind: ParametersOptionNotALiteralList, Node: value, Owner: decorator, Index: -1,
				})
				continue
			}
			for index, entry := range value.AsArrayLiteralExpression().Elements.Nodes {
				if entry == nil || entry.Kind == ast.KindOmittedExpression || isUndefinedName(entry) {
					continue
				}
				if entry.Kind == ast.KindSpreadElement {
					gaps = append(gaps, ParametersOptionGap{
						Kind: ParametersOptionSpreadEntry, Node: entry, Owner: decorator, Index: index,
					})
					break
				}
				if entry.Kind != ast.KindCallExpression {
					gaps = append(gaps, ParametersOptionGap{
						Kind: ParametersOptionEntryNotACall, Node: entry, Owner: decorator, Index: index,
					})
					continue
				}
				if index >= len(parameters) {
					gaps = append(gaps, ParametersOptionGap{
						Kind: ParametersOptionEntryPastLastParameter, Node: entry, Owner: decorator, Index: index,
					})
					continue
				}
				found = append(found, ParameterDecoration{Call: entry, Parameter: parameters[index]})
			}
		}
	}
	return found, gaps
}

// isUndefinedName says whether an entry is the bare name `undefined`, the marker for an undecorated
// parameter.
func isUndefinedName(node *ast.Node) bool {
	return ast.IsIdentifier(node) && node.Text() == "undefined"
}

// ParameterDecorations lists every decoration on a function-like's parameters in both forms, in
// parameter order, and within one parameter its own decorators before its option entries.
func ParameterDecorations(function *ast.Node) []ParameterDecoration {
	if function == nil {
		return nil
	}
	fromOption := ParametersOption(function)
	var found []ParameterDecoration
	for _, parameter := range function.Parameters() {
		for _, decorator := range Of(parameter) {
			if call := CallOf(decorator); call != nil {
				found = append(found, ParameterDecoration{Call: call, Parameter: parameter, Decorator: decorator})
			}
		}
		for _, decoration := range fromOption {
			if decoration.Parameter == parameter {
				found = append(found, decoration)
			}
		}
	}
	return found
}

// parametersValuesOf gives the value of each `parameters` member among a call's object arguments.
//
// The member is found by its name whatever its form, a shorthand `{ parameters }` included, so a
// list the option names but doesn't spell out is still seen, and its reader can say it can't read it.
// For a shorthand the value is the name itself. A method spelling is not a list and is treated as one
// not written as `[...]`. A spread of other options can carry a `parameters` this can't see and is
// passed over: nothing in the source names the key there.
func parametersValuesOf(call *ast.Node) []*ast.Node {
	if call == nil || call.Kind != ast.KindCallExpression {
		return nil
	}
	arguments := call.AsCallExpression().Arguments
	if arguments == nil {
		return nil
	}
	var values []*ast.Node
	for _, argument := range arguments.Nodes {
		if argument == nil || argument.Kind != ast.KindObjectLiteralExpression {
			continue
		}
		for _, property := range argument.AsObjectLiteralExpression().Properties.Nodes {
			if property == nil {
				continue
			}
			name := property.Name()
			if name == nil || !ast.IsIdentifier(name) || name.Text() != "parameters" {
				continue
			}
			switch property.Kind {
			case ast.KindPropertyAssignment:
				values = append(values, property.AsPropertyAssignment().Initializer)
			case ast.KindShorthandPropertyAssignment:
				values = append(values, name)
			default:
				values = append(values, property)
			}
		}
	}
	return values
}
