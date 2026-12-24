package typescript

import (
	"regexp"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// unsafeReturnAnyInText is the type `any` in a type's text, `any[]` or `Record<string, any>`, and not a property or a
// word of that name.
var unsafeReturnAnyInText = regexp.MustCompile(`(^|[^\w$."'])any($|[^\w$"'?:(])`)

/*
 * unsafeReturnPromiseAdvice is what the finding of a returned `Promise<any>` goes on to say, where chain is read for
 * it from its start and promised is what whoever awaits it is told they get (#yc7pnyb).
 *
 * It claims only what the types show, since the data may have been checked by code that says `any` of it, and says how
 * to get the type back:
 *
 *   - by taking the data as `unknown`, since a check of the `any` itself is reported at each member it reads;
 *   - returned as `unknown[]` where `any[]` is what's promised, which a check gives and the rule reports;
 *   - at the rejection handler, where it alone turned a typed promise into `any`;
 *   - with a check from whoever uses the code, where they choose what's promised and there is nothing here to check
 *     against. The words are the same for a function, for a class, and for one given a check it doesn't use.
 */
func unsafeReturnPromiseAdvice(ruleContext rule.Context, chain *unsafeReturnChain, promised *checker.Type) string {
	const unknown = " TypeScript can't say what it resolves to, and "
	text := unsafeReturnPromisedText(ruleContext, promised)
	told := unknown + "whoever awaits it is told it's `" + text + "`."
	if handler, givenTo := chain.handlerThatLosesTheType(chain.readFor); handler != nil {
		named := "the handler given to `" + givenTo + "`"
		if name := unsafeReturnNameOf(handler); name != "" {
			named = "`" + name + "`"
		}
		return told + " The `any` comes from " + named +
			". Declare what that returns, or `Promise<never>` if it always throws or rejects."
	}
	if parameter := unsafeReturnTypeParameterIn(ruleContext, promised, 0); parameter != nil {
		return unknown + "neither can this code, since whoever uses it chooses `" + parameter.Symbol().Name() +
			"`. Check it with a `decode: (value: unknown) => " + text + "` that they give you, or promise `unknown`."
	}
	if closed := unsafeReturnAnyInText.ReplaceAllString(text, "${1}unknown${2}"); closed != text {
		return told + " Take the data as `unknown`, check it, and return it as `" + closed + "`."
	}
	return told + " Take the data as `unknown` and check it before you return it."
}

// unsafeReturnNameOf is a name as its author wrote it, `handleError` or `this.handleError`, and "" for anything else.
func unsafeReturnNameOf(node *ast.Node) string {
	switch node.Kind {
	case ast.KindIdentifier:
		return node.Text()
	case ast.KindThisKeyword:
		return "this"
	case ast.KindPropertyAccessExpression:
		if owner := unsafeReturnNameOf(node.Expression()); owner != "" {
			return owner + "." + node.Name().Text()
		}
	}
	return ""
}

// unsafeReturnPromisedText is promised as its author wrote it. The checker awaits a type parameter into a type of its
// own, `Awaited<Body>`, alone or in a union, which to a reader is the Body.
func unsafeReturnPromisedText(ruleContext rule.Context, promised *checker.Type) string {
	text := ruleContext.TypeChecker.TypeToString(promised)
	for part := range type_checking.UnionTypePartsSequence(promised) {
		alias := checker.AliasOfType(part)
		if alias != nil && alias.Symbol().Name() == "Awaited" && len(alias.TypeArguments()) == 1 {
			text = strings.ReplaceAll(text, ruleContext.TypeChecker.TypeToString(part),
				ruleContext.TypeChecker.TypeToString(alias.TypeArguments()[0]))
		}
	}
	return text
}

// unsafeReturnTypeParameterDepth is how many types in unsafeReturnTypeParameterIn looks. A type parameter deeper than
// that is told as a type like any other.
const unsafeReturnTypeParameterDepth = 5

/*
 * unsafeReturnTypeParameterIn is the first type parameter subject is or holds, `Body` in `Body`, `Body[]`,
 * `Page<Body>` and `{ data: Body }`, and nil where it holds none. It is read from what the type is made of and never
 * from a type declared elsewhere by name: a Person whose method has a type parameter of its own is a Person. A class's
 * own `this` is no parameter anybody chooses.
 */
func unsafeReturnTypeParameterIn(ruleContext rule.Context, subject *checker.Type, depth int) *checker.Type {
	if subject == nil || depth > unsafeReturnTypeParameterDepth {
		return nil
	}
	firstOf := func(parts []*checker.Type) *checker.Type {
		for _, part := range parts {
			if parameter := unsafeReturnTypeParameterIn(ruleContext, part, depth+1); parameter != nil {
				return parameter
			}
		}
		return nil
	}
	flags := checker.FlagsOfType(subject)
	switch alias := checker.AliasOfType(subject); {
	case subject.IsTypeParameter():
		if symbol := subject.Symbol(); symbol != nil && symbol.Flags()&ast.SymbolFlagsTypeParameter != 0 {
			return subject
		}
		return nil
	case alias != nil && len(alias.TypeArguments()) > 0:
		return firstOf(alias.TypeArguments())
	case flags&checker.TypeFlagsUnionOrIntersection != 0:
		return firstOf(subject.Types())
	case flags&checker.TypeFlagsIndexedAccess != 0:
		access := subject.AsIndexedAccessType()
		return firstOf([]*checker.Type{access.ObjectType(), access.IndexType()})
	case isTypeReferenceType(subject):
		return firstOf(ruleContext.TypeChecker.GetTypeArguments(subject))
	case flags&checker.TypeFlagsObject != 0 &&
		checker.ObjectFlagsOfType(subject)&checker.ObjectFlagsAnonymous != 0:
		var properties []*checker.Type
		for _, property := range ruleContext.TypeChecker.GetPropertiesOfType(subject) {
			properties = append(properties, ruleContext.TypeChecker.GetTypeOfSymbol(property))
		}
		return firstOf(properties)
	}
	return nil
}
