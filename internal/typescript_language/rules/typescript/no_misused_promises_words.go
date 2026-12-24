package typescript

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// longestTypeInWords is how many characters of a type a finding prints. A longer one buries what the finding says to
// do, and the reader has the type in the code.
const longestTypeInWords = 60

// nobodyWaits is what a finding says of a function that gives back a promise, put where the type wanted gives nothing
// back. opening says where the function went and that nothing waits for it.
//
// What to do depends on whose type it is. The project's own can be changed to wait. A library's can't, so there the
// function has to look after itself.
func (places voidPlaces) nobodyWaits(opening string, wanted *checker.Type) string {
	return places.nobodyWaitsIn(opening, "", wanted)
}

// nobodyWaitsIn is nobodyWaits for a type that where, words of its own, says how to find.
func (places voidPlaces) nobodyWaitsIn(opening string, where string, wanted *checker.Type) string {
	function := places.voidFunctionIn(wanted)
	if isLibraryType(function) {
		return opening + ". Nothing catches a failure that gets out of it, so catch it inside the function. " +
			"Whatever has to happen after it belongs inside it too."
	}
	return opening + ", since its type" + where + " gives nothing back" + places.typeInBrackets(function) +
		". If something should wait, let that type give back `Promise<void>` and `await` it where it's called. If " +
		"not, catch any failure inside the function, because nothing else does."
}

// argumentWords is nobodyWaits for an argument of call, which names what is called. That takes the function and may
// start it now or keep it for later, as `addEventListener` does, so the words say no more than that.
func (places voidPlaces) argumentWords(call *ast.Node, wanted *checker.Type) string {
	name := writtenName(lastNameOf(call.Expression()))
	switch {
	case name == "forEach" && isLibraryType(places.voidFunctionIn(wanted)):
		return "`forEach` starts this function for each item and waits for none of them. To take them one at a time, " +
			"use a `for ... of` loop with `await` in it. To run them together, `await Promise.all(...)` over a `map`."
	case name == "":
		return places.nobodyWaits(nothingWaitsFor(nil), wanted)
	}
	return places.nobodyWaits("`"+name+"` takes this function, and nothing waits for it when it runs", wanted)
}

// inheritedWords is nobodyWaits for a member of a class or an interface, which says where its type comes from.
func (places voidPlaces) inheritedWords(member *ast.Node, inherited inheritedMember) string {
	where := " in `" + places.typeChecker.TypeToString(inherited.heritageType) + "`"
	return places.nobodyWaitsIn(nothingWaitsFor(member.Name()), where, inherited.wanted)
}

// nothingWaitsFor opens a finding about a function kept under name, a property's or a variable's, and about one kept
// under none, where name is nil or is worked out as the program runs.
func nothingWaitsFor(name *ast.Node) string {
	if written := writtenName(name); written != "" {
		return "Nothing waits for `" + written + "` when it runs"
	}
	return "Nothing waits for this function when it runs"
}

// writtenName is name as it's written, and empty where it isn't a plain name.
func writtenName(name *ast.Node) string {
	if name == nil {
		return ""
	}
	written, _ := strictVoidReturnPropertyName(name)
	return written
}

// lastNameOf is the `push` of `hooks.push` and the `later` of `later`, and nil for anything else.
func lastNameOf(expression *ast.Node) *ast.Node {
	switch expression.Kind {
	case ast.KindIdentifier:
		return expression
	case ast.KindPropertyAccessExpression:
		return expression.Name()
	}
	return nil
}

// voidFunctionIn is the part of wanted, a type that wants nothing back, that is the function giving nothing back: the
// `() => void` of `(() => void) | undefined`.
func (places voidPlaces) voidFunctionIn(wanted *checker.Type) *checker.Type {
	for part := range type_checking.UnionTypePartsSequence(wanted) {
		for _, signature := range type_checking.GetCallSignatures(places.typeChecker, part) {
			if type_checking.IsTypeFlagSet(
				checker.CheckerGetReturnTypeOfSignature(places.typeChecker, signature),
				checker.TypeFlagsVoid,
			) {
				return part
			}
		}
	}
	return wanted
}

// isLibraryType is whether function, a function's type, is declared in declaration files alone.
func isLibraryType(function *checker.Type) bool {
	return rule.IsDeclaredOnlyInDeclarationFiles(checker.SymbolOfType(function))
}

// typeInBrackets prints function the way it's written, for a reader who has to find it and change it. One with a name
// is printed by its name, to look for, and as what it stands for, to change. Where that's too long the name is left,
// and where that is too, nothing.
func (places voidPlaces) typeInBrackets(function *checker.Type) string {
	name := type_checking.StableTypeText(places.typeChecker, function)
	if signatures := type_checking.GetCallSignatures(places.typeChecker, function); len(signatures) == 1 {
		shape := type_checking.StableSignatureText(places.typeChecker, signatures[0])
		if shape != name && len(name)+len(shape) <= longestTypeInWords {
			return " (`" + name + "`, which is `" + shape + "`)"
		}
	}
	if len(name) <= longestTypeInWords {
		return " (`" + name + "`)"
	}
	return ""
}
