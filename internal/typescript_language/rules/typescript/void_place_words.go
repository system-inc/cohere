package typescript

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/caught_promise"
)

// longestTypeInWords is how many characters of a type a finding prints. A longer one buries what the finding says to
// do, and the reader has the type in the code.
const longestTypeInWords = 60

// nothingHears is what a finding says of a function that would catch all its failures, but for an empty `.catch`.
const nothingHears = "Nothing hears of a failure in this function: the `.catch` at its end does nothing with it. Say " +
	"in it what should happen then, or in a comment why nothing should."

// voidPlaceWords says what a finding of no-misused-promises says of a place voidPlaces found.
type voidPlaceWords struct {
	ruleContext rule.Context

	// checked is the kinds of place the rule looks at.
	checked checkedVoidPlaces
}

// nobodyWaits is what a finding says of value, a function that gives back a promise, put where the type wanted gives
// nothing back. opening says where the function went and that nothing waits for it.
//
// What to do depends on whose type it is. The project's own can be changed to wait. A library's can't, so there the
// function has to look after itself.
func (words voidPlaceWords) nobodyWaits(value *ast.Node, opening string, wanted *checker.Type) string {
	return words.nobodyWaitsIn(value, opening, "", wanted)
}

// nobodyWaitsIn is nobodyWaits for a type that where, words of its own, says how to find.
//
// Where all that's wrong is a `.catch` with nothing in it, the function does look after itself, and told to catch the
// failure inside, its reader would find that done. So the finding speaks of the `.catch`. It says what that one does
// and not that it's empty, since `.catch(() => null)` holds something.
func (words voidPlaceWords) nobodyWaitsIn(
	value *ast.Node,
	opening string,
	where string,
	wanted *checker.Type,
) string {
	if fateOfUnwaited(words.ruleContext, value, words.checked) == caught_promise.Unheard {
		return nothingHears
	}
	function := words.voidFunctionIn(wanted)
	if isLibraryType(function) {
		return opening + ". Nothing catches a failure that gets out of it, so catch it inside the function. " +
			"Whatever has to happen after it belongs inside it too."
	}
	return opening + ", since its type" + where + " gives nothing back" + words.typeInBrackets(function) +
		". If something should wait, let that type give back `Promise<void>` and `await` it where it's called. If " +
		"not, catch any failure inside the function, because nothing else does."
}

// ofArgument is nobodyWaits for value, an argument of call, which names what is called. That takes the function and may
// start it now or keep it for later, as `addEventListener` does, so the words say no more than that.
func (words voidPlaceWords) ofArgument(call *ast.Node, value *ast.Node, wanted *checker.Type) string {
	name := writtenName(lastNameOf(call.Expression()))
	switch {
	case name == "forEach" && isLibraryType(words.voidFunctionIn(wanted)):
		return "`forEach` starts this function for each item and waits for none of them. To take them one at a time, " +
			"use a `for ... of` loop with `await` in it. To run them together, `await Promise.all(...)` over a `map`."
	case name == "":
		return words.nobodyWaits(value, nothingWaitsFor(nil), wanted)
	}
	return words.nobodyWaits(value, "`"+name+"` takes this function, and nothing waits for it when it runs", wanted)
}

// ofFinally is what a finding says of a function handed to a promise's `finally`, where nobody takes the promise that
// gives. `finally` does wait for the function, so it's the failure alone that is lost. fate is what becomes of it.
func (words voidPlaceWords) ofFinally(fate caught_promise.Fate) string {
	if fate == caught_promise.Unheard {
		return nothingHears
	}
	return "`finally` waits for this function, and nothing catches a failure that gets out of it. Put a `.catch` " +
		"after the `finally`, or catch it inside the function."
}

// ofInheritedMember is nobodyWaits for value, that of member of a class or an interface, and says where its type comes
// from. value is nil where a class only declares it.
func (words voidPlaceWords) ofInheritedMember(member *ast.Node, value *ast.Node, inherited inheritedMember) string {
	where := " in `" + words.ruleContext.TypeChecker.TypeToString(inherited.heritageType) + "`"
	return words.nobodyWaitsIn(value, nothingWaitsFor(member.Name()), where, inherited.wanted)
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
func (words voidPlaceWords) voidFunctionIn(wanted *checker.Type) *checker.Type {
	for part := range type_checking.UnionTypePartsSequence(wanted) {
		for _, signature := range type_checking.GetCallSignatures(words.ruleContext.TypeChecker, part) {
			if type_checking.IsTypeFlagSet(
				checker.CheckerGetReturnTypeOfSignature(words.ruleContext.TypeChecker, signature),
				checker.TypeFlagsVoid,
			) {
				return part
			}
		}
	}
	return wanted
}

// isLibraryType is whether function, a function's type, is declared in declaration files alone. `window` is `Window &
// typeof globalThis`, so the type of `window.setTimeout` is two put together, and each has to be.
func isLibraryType(function *checker.Type) bool {
	return type_checking.Every(type_checking.IntersectionTypeParts(function), func(part *checker.Type) bool {
		return rule.IsDeclaredOnlyInDeclarationFiles(checker.SymbolOfType(part))
	})
}

// typeInBrackets prints function the way it's written, for a reader who has to find it and change it. One with a name
// is printed by its name, to look for, and as what it stands for, to change. Where that's too long the name is left,
// and where that is too, nothing.
func (words voidPlaceWords) typeInBrackets(function *checker.Type) string {
	name := type_checking.StableTypeText(words.ruleContext.TypeChecker, function)
	if signatures := type_checking.GetCallSignatures(words.ruleContext.TypeChecker, function); len(signatures) == 1 {
		shape := type_checking.StableSignatureText(words.ruleContext.TypeChecker, signatures[0])
		if shape != name && len(name)+len(shape) <= longestTypeInWords {
			return " (`" + name + "`, which is `" + shape + "`)"
		}
	}
	if len(name) <= longestTypeInWords {
		return " (`" + name + "`)"
	}
	return ""
}
