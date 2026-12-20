// Package string_integer_conv is vet's stringintconv pass, a conversion `string(x)` of an integer x that is neither a
// byte nor a rune, which yields the UTF-8 encoding of the code point x, a string of one rune, where the writer most
// likely meant x's decimal digits. A conversion to a type parameter, or of a value of one, is judged over the type
// sets: it is reported when some type in the target's set is a string and some type in the source's set is such an
// integer. A finding offers two fixes, the first keeping what the conversion yields, as `go fix` applies it before Go
// 1.28 makes the conversion an error: converting the value to a rune first where that is exact, every type in the
// source's set at most 32 bits wide or the value a constant that fits in 32 bits, and otherwise formatting it with
// fmt.Sprintf's %c, which yields "\uFFFD" for every value that is no code point, as the conversion does. The second
// formats the number as a decimal with fmt.Sprintf's %d, a change of behavior. Each fmt fix imports fmt where the
// file needs it, and is offered only where each side's set holds one type and the source's type has no methods, %c
// besides only for a value of no type parameter and no untyped constant. Where no first fix applies, the finding
// offers none.
//
// It is translated, not copied, from golang.org/x/tools@v0.53.0 internal/analysis/intconv/intconv.go, the logic
// go/analysis/passes/stringintconv/string.go runs, with the helpers it calls from x/tools' internal packages
// (typeparams.TypeSetOf, typesinternal.TypeNameFor and refactor.AddImport) translated beside it, and it reports the
// original's messages word for word, at the same position. Its suggested fixes are the original's, edit for edit, but
// in one place, where the port withholds the original's "Format number as decimal (changes behavior)" because
// applying it would not format the number: a value of a type parameter whose constraint gives it a fmt.Formatter's
// Format method, through which fmt.Sprintf prints for every verb, %d among them; the original reads only the methods
// of the constraint's one term. The registry runs the port in the original's place, and the original stays the
// oracle: the parity tests beside this file run both over the same packages and compare findings and fixes, and the
// differences fixture pins each fix withheld.
//
// It sits on cohere-go's syntax dispatcher, entering each file and hearing each call within it on the walk the
// dispatcher makes once for every syntax rule.
package string_integer_conv

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"math"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/dispatch"
)

// passName is the original's name, which the port takes, so the rule, its settings and every `//cohere:ignore`
// naming it read the same as before the port took the original's place.
const passName = "stringintconv"

// passDoc is the original's documentation, word for word, so the rule is described in `go vet`'s own words.
const passDoc = "check for string(int) conversions\n\n" +
	"This checker flags conversions of the form string(x) where x is an integer\n" +
	"(but not byte or rune) type. Such conversions are discouraged because they\n" +
	"return the UTF-8 representation of the Unicode code point x, and not a decimal\n" +
	"string representation of x as one might expect. Furthermore, if x denotes an\n" +
	"invalid code point, the conversion cannot be statically rejected.\n\n" +
	"As of Go 1.28, such conversions are rejected by the compiler in\n" +
	"files whose Go version is go1.28 or later.\n\n" +
	"The checker offers two fixes. The first, which is applied by \"go\n" +
	"fix\", preserves the existing behavior by converting x to a rune\n" +
	"first: string(rune(x)). If x may be wider than 32 bits, truncation\n" +
	"to a rune could turn an invalid code point into a valid one, so\n" +
	"the fix instead uses fmt.Sprintf(\"%c\", x), which, like string(x),\n" +
	"yields \"\\uFFFD\" for all values outside the range of valid code\n" +
	"points.\n\n" +
	"The second fix formats the number as a decimal using\n" +
	"fmt.Sprintf(\"%d\", x), which is usually what was intended,\n" +
	"but changes the behavior.\n\n" +
	"To migrate a module to Go 1.28, run \"go fix\" before updating the\n" +
	"go directive in its go.mod file, since after that, the package no\n" +
	"longer compiles and cannot be analyzed."

// passUrl is the original's address.
const passUrl = "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/stringintconv"

// Listener is what the port hears of each package from the dispatcher: each file as the walk enters it, and every
// call within it, in preorder, as the original's Preorder over calls visits them, each read with the file that
// encloses it, of which it judges the conversions of an integer to a string.
var Listener = rule.Listener{
	FileEnter: enterFile,
	Nodes:     []ast.Node{(*ast.CallExpr)(nil)},
	Node:      checkCall,
}

// Analyzer runs the port under the original's name, documentation and address, reporting what the shared syntax
// dispatcher's walk found for Listener.
var Analyzer = newAnalyzer(dispatch.SharedSyntax())

// newAnalyzer registers Listener on dispatcher and gives the analyzer it returns the original's address, which
// RuleAnalyzer leaves unset.
func newAnalyzer(dispatcher *dispatch.Syntax) *analysis.Analyzer {
	analyzer := dispatcher.RuleAnalyzer(rule.Namespace+passName, passName, passDoc, &Listener)
	analyzer.URL = passUrl
	return analyzer
}

// walkState is what the port keeps over the package's walk, held in its context's state.
type walkState struct {
	// file is the file the walk is in, which a fix that imports fmt edits, the file the original's EnclosingFile
	// finds for the call. The walk enters each file before the calls within it.
	file *ast.File
}

// enterFile records file as the one the walk is in.
func enterFile(context *rule.Context, file *ast.File) {
	rule.State[walkState](context).file = file
}

// checkCall judges node, a call within the file the walk is in, as a conversion.
func checkCall(context *rule.Context, node ast.Node, _ []ast.Node) {
	call, isCall := node.(*ast.CallExpr)
	if !isCall {
		return
	}
	checkConversion(context, rule.State[walkState](context).file, call)
}

// checkConversion reports call, within file, when it converts an integer that is neither a byte nor a rune to a
// string, with the fixes that apply.
func checkConversion(context *rule.Context, file *ast.File, call *ast.CallExpr) {
	if len(call.Args) != 1 {
		return
	}
	// The type the call converts to, named as written: an identifier or a qualified one. A call of anything else,
	// a parenthesized type among them, is left alone, as the original leaves it.
	var converter types.Object
	switch named := call.Fun.(type) {
	case *ast.Ident:
		converter = context.TypeInformation.Uses[named]
	case *ast.SelectorExpr:
		converter = context.TypeInformation.Uses[named.Sel]
	}
	// A call of a function, a method or a value of function type is no conversion.
	target, isTypeName := converter.(*types.TypeName)
	if !isTypeName {
		return
	}

	// In the conversion T(v) of a value v of type V to a target type T, a type T0 in the type set of T and a type V0
	// in the type set of V make the conversion one of an integer to a string. When neither is a type parameter, each
	// set is the type alone.

	// First, the first type in T's set whose underlying type is a string. A set that lists no types, an unrestricted,
	// empty or ill-formed one, holds none.
	targetTypes := typeSetOf(target.Type())
	var targetString types.Type
	for _, candidate := range targetTypes {
		underlying, isBasic := candidate.Underlying().(*types.Basic)
		if isBasic && underlying.Kind() == types.String {
			targetString = candidate
			break
		}
	}
	if targetString == nil {
		return
	}

	// Next, the first type in V's set whose underlying type is an integer that is neither a byte nor a rune. types.Byte
	// and types.Rune are the kinds of uint8 and int32, so those are passed over too.
	argument := call.Args[0]
	sourceType := context.TypeInformation.TypeOf(argument)
	sourceTypes := typeSetOf(sourceType)
	var sourceInteger types.Type
	for _, candidate := range sourceTypes {
		underlying, isBasic := candidate.Underlying().(*types.Basic)
		if !isBasic || underlying.Info()&types.IsInteger == 0 {
			continue
		}
		if kind := underlying.Kind(); kind == types.Byte || kind == types.Rune || kind == types.UntypedRune {
			continue
		}
		sourceInteger = candidate
		break
	}
	if sourceInteger == nil {
		return
	}

	targetDescription := describe(targetString, target.Type(), target.Name())
	sourceDescription := describe(sourceInteger, sourceType, typeName(sourceType))
	if targetDescription == "" || sourceDescription == "" {
		return // A type with no name to print, which the original passes over too.
	}

	diagnostic := analysis.Diagnostic{
		Pos: call.Pos(),
		Message: fmt.Sprintf(
			"conversion from %s to %s yields a string of one rune, not a string of digits",
			sourceDescription, targetDescription,
		),
	}
	// A value some type in V's set of which does not convert to a rune, as `~string | ~int`'s, has no fix.
	if !convertibleToRune(sourceTypes) {
		context.Report(diagnostic)
		return
	}

	// fmt.Sprintf may format the value only where each side's set holds one type, since a type parameter's many
	// terms leave too many combinations, and the source's type has no methods, since a Format method may change what
	// it prints.
	sprintfAllowed := len(targetTypes) == 1 && len(sourceTypes) == 1 && types.NewMethodSet(sourceInteger).Len() == 0

	// Fix 1 keeps what the conversion yields, since it is the one `go fix` applies, so code moves before Go 1.28 makes
	// the conversion an error. Converting the value to a rune first, `string(rune(x))`, is exact where runeIsExact
	// says so. Otherwise fmt.Sprintf's %c yields what the conversion does, "\uFFFD" for every value that is no code
	// point, but not for a value of a type parameter, since a type with a Format method may instantiate even a
	// constraint of one term, nor for an untyped constant, whose default type, int, may not hold it. Where neither
	// applies, the finding offers no fix at all.
	_, sourceIsParameter := types.Unalias(sourceType).(*types.TypeParam)
	switch {
	case runeIsExact(context.TypeInformation, argument, sourceTypes):
		diagnostic.SuggestedFixes = append(diagnostic.SuggestedFixes, analysis.SuggestedFix{
			Message: "Convert a single rune to a string",
			TextEdits: []analysis.TextEdit{
				{Pos: argument.Pos(), End: argument.Pos(), NewText: []byte("rune(")},
				{Pos: argument.End(), End: argument.End(), NewText: []byte(")")},
			},
		})
	case sprintfAllowed && !sourceIsParameter && !isUntypedConstant(context.TypeInformation, argument):
		diagnostic.SuggestedFixes = append(diagnostic.SuggestedFixes, analysis.SuggestedFix{
			Message:   "Convert single rune to string (preserves behavior)",
			TextEdits: sprintfEdits(context.TypeInformation, file, call, target.Type(), "c"),
		})
	default:
		context.Report(diagnostic)
		return
	}

	// Fix 2 formats the number as a decimal, fmt.Sprintf's %d, which works for any integer type where strconv.Itoa,
	// FormatInt and FormatUint each take one, and changes what the conversion yields. The port withholds it in one
	// more place, where it would not format the number: a value of a type parameter whose constraint has a
	// fmt.Formatter's Format method, which fmt calls for %d too. A term of the constraint with such a method is passed
	// over already: it is the one term, sourceInteger, whose methods sprintfAllowed reads. Every other suggestion is
	// the original's.
	if sprintfAllowed && !printsItself(sourceType) {
		diagnostic.SuggestedFixes = append(diagnostic.SuggestedFixes, analysis.SuggestedFix{
			Message:   "Format number as decimal (changes behavior)",
			TextEdits: sprintfEdits(context.TypeInformation, file, call, target.Type(), "d"),
		})
	}
	context.Report(diagnostic)
}

// sprintfEdits is the edits that write call's argument x as `fmt.Sprintf("%<verb>", x)`, importing fmt as file
// needs, in place of the conversion where target, the type it converts to, is string itself, under any name:
// `string(x)` becomes `fmt.Sprintf("%d", x)`. A conversion to any other type keeps its conversion, and so its type,
// `mystring(fmt.Sprintf("%d", x))`, a type parameter whose one term is string among them. x/tools' intconv sprintf.
func sprintfEdits(
	information *types.Info, file *ast.File, call *ast.CallExpr, target types.Type, verb string,
) []analysis.TextEdit {
	argument := call.Args[0]
	start, end := argument.Pos(), argument.End()
	if types.Identical(target, types.Typ[types.String]) {
		start, end = call.Pos(), call.End()
	}
	prefix, importEdits := addImport(information, file, "fmt", "fmt", "Sprintf", argument.Pos())
	return append(importEdits,
		analysis.TextEdit{Pos: start, End: argument.Pos(), NewText: []byte(prefix + `Sprintf("%` + verb + `", `)},
		analysis.TextEdit{Pos: argument.End(), End: end, NewText: []byte(")")},
	)
}

// runeIsExact is whether `string(rune(x))` yields what `string(x)` does for argument, x, the types in whose type set
// are candidates: where x is a constant that fits in 32 bits, or every one of candidates is at most 32 bits wide.
// `string(x)` yields "\uFFFD" for every x that is no code point, where a conversion to a rune of a wider type keeps
// only its low 32 bits, which may make a code point of one that was not. A uint32 of 1<<31 or more becomes a
// negative rune, which is no code point either. x/tools' intconv runeIsExact.
func runeIsExact(information *types.Info, argument ast.Expr, candidates []types.Type) bool {
	if information.Types[argument].Value != nil {
		value, exact := constant.Int64Val(constant.ToInt(information.Types[argument].Value))
		return exact && math.MinInt32 <= value && value <= math.MaxInt32
	}
	for _, candidate := range candidates {
		underlying, isBasic := candidate.Underlying().(*types.Basic)
		if !isBasic {
			return false
		}
		switch underlying.Kind() {
		case types.Int8, types.Int16, types.Int32, types.Uint8, types.Uint16, types.Uint32:
		default:
			return false // int, int64, uint, uint64 and uintptr, each of which may be wider.
		}
	}
	return true
}

// isUntypedConstant is whether argument is a constant of no type, as `1 << 40` is. x/tools' intconv isUntypedConst.
func isUntypedConstant(information *types.Info, argument ast.Expr) bool {
	if information.Types[argument].Value == nil {
		return false
	}
	basic, isBasic := information.Types[argument].Type.(*types.Basic)
	return isBasic && basic.Info()&types.IsUntyped != 0
}

// convertibleToRune is whether every one of candidates converts to a rune.
func convertibleToRune(candidates []types.Type) bool {
	for _, candidate := range candidates {
		if !types.ConvertibleTo(candidate, types.Typ[types.Rune]) {
			return false
		}
	}
	return true
}

// typeSetOf is the types in candidate's type set, the type of each of its normalized terms in the original's order:
// those of a type parameter's constraint, and of an interface or a union, a declared type whose underlying type is an
// interface among them, and for any other type, candidate alone, as written, an alias kept. An unrestricted set, as
// `any`'s, an empty one and an ill-formed one list no types. x/tools' typeparams TypeSetOf and its Terms.
func typeSetOf(candidate types.Type) []types.Type {
	unaliased := types.Unalias(candidate)
	if named, isNamed := unaliased.(*types.Named); isNamed {
		unaliased = named.Underlying()
	}
	switch set := unaliased.(type) {
	case *types.TypeParam:
		// Kept for fidelity, and no package that type-checks reaches either: there every type parameter's constraint
		// has an interface as its underlying type.
		if set.Constraint() == nil {
			return nil
		}
		constraint, isInterface := set.Constraint().Underlying().(*types.Interface)
		if !isInterface {
			return nil
		}
		return termSetOf(constraint)
	case *types.Interface, *types.Union:
		return termSetOf(set)
	default:
		return []types.Type{candidate}
	}
}
