package typescript

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

/*
 * unsafeReturnPromiseAdvice is what the finding of a `Promise<any>` returned at returnNode goes on to say, where
 * promised is what whoever awaits it is told they get (#yc7pnyb).
 *
 * It says to take the data as `unknown`, since a check of the `any` itself is reported at each member it reads. A
 * function that returns whatever type its caller asks for has nothing to check against, so it's told to take the check
 * as an argument, and one that returns what its class was made for, to take it in the constructor. Where the check is
 * there already and the data is returned past it, the first words are the right ones.
 */
func unsafeReturnPromiseAdvice(ruleContext rule.Context, returnNode *ast.Node, promised *checker.Type) string {
	const unchecked = " Nothing has checked what it resolves to, and "
	text := unsafeReturnPromisedText(ruleContext, promised)
	parameter := unsafeReturnTypeParameterIn(ruleContext, promised, 0)
	if parameter != nil {
		name := parameter.Symbol().Name()
		owner, hasCheck := unsafeReturnTypeParameterOwner(ruleContext, returnNode, parameter)
		check := "`decode: (value: unknown) => " + text + "`, or promise `unknown`."
		switch {
		case hasCheck:
		case owner != nil && ast.IsClassLike(owner):
			made := "one of this class"
			if className := owner.Name(); className != nil {
				made = "a `" + className.Text() + "`"
			}
			return unchecked + "this code can't, since whoever makes " + made + " chooses `" + name +
				"`. Take the check in the constructor, " + check
		default:
			return unchecked + "this code can't, since whoever calls it chooses `" + name +
				"`. Take the check as an argument, " + check
		}
	}
	return unchecked + "whoever awaits it is told it's `" + text +
		"`. Take the data as `unknown` and check it before you return it."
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

// unsafeReturnTypeParameterOwner is the function or class around returnNode that declares parameter, nil for one a type
// declares elsewhere, and whether a check of it is within reach there: an argument of a function on the way, or what
// the class is made with or keeps.
func unsafeReturnTypeParameterOwner(
	ruleContext rule.Context,
	returnNode *ast.Node,
	parameter *checker.Type,
) (owner *ast.Node, hasCheck bool) {
	isCheck := func(holder *ast.Node) bool {
		return unsafeReturnIsCheck(ruleContext, ruleContext.TypeChecker.GetTypeAtLocation(holder), parameter)
	}
	declares := func(declaration *ast.Node) bool {
		return slices.ContainsFunc(declaration.TypeParameters(), func(declared *ast.Node) bool {
			return ruleContext.TypeChecker.GetTypeAtLocation(declared) == parameter
		})
	}
	for around := returnNode.Parent; around != nil; around = around.Parent {
		switch {
		case ast.IsFunctionLikeDeclaration(around):
			hasCheck = hasCheck || slices.ContainsFunc(around.Parameters(), isCheck)
		case ast.IsClassLike(around):
			if !declares(around) {
				continue
			}
			return around, hasCheck || slices.ContainsFunc(around.Members(), func(member *ast.Node) bool {
				if ast.IsConstructorDeclaration(member) {
					return slices.ContainsFunc(member.Parameters(), isCheck)
				}
				return ast.IsPropertyDeclaration(member) && isCheck(member)
			})
		default:
			continue
		}
		if declares(around) {
			return around, hasCheck
		}
	}
	return nil, hasCheck
}

/*
 * unsafeReturnIsCheck is whether a value of held can check data against parameter, `Body`:
 *
 *	(value: unknown) => Body               a function that takes the data and gives a Body
 *	(value: unknown) => value is Body      a guard
 *	{ parse(value: unknown): Body }        a schema, or options with either of the two in them
 *
 * A function that takes nothing, or takes a Body, has a Body from somewhere else. Among an object's members only one
 * that takes `unknown` or `any` counts, since a list's `slice` and a map's `get` give a Body too.
 */
func unsafeReturnIsCheck(ruleContext rule.Context, held *checker.Type, parameter *checker.Type) bool {
	if held == nil {
		return false
	}
	typeChecker := ruleContext.TypeChecker
	holds := func(subject *checker.Type) bool {
		return subject != nil && unsafeReturnTypeParameterIn(ruleContext, subject, 0) == parameter
	}
	checks := func(subject *checker.Type, takesAnything bool) bool {
		return slices.ContainsFunc(typeChecker.GetSignaturesOfType(subject, checker.SignatureKindCall),
			func(signature *checker.Signature) bool {
				if len(signature.Parameters()) == 0 {
					return false
				}
				taken := typeChecker.GetTypeOfSymbol(signature.Parameters()[0])
				if holds(taken) ||
					takesAnything && checker.FlagsOfType(taken)&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) == 0 {
					return false
				}
				if predicate := typeChecker.GetTypePredicateOfSignature(signature); predicate != nil {
					return holds(predicate.Type())
				}
				return holds(typeChecker.GetReturnTypeOfSignature(signature))
			})
	}
	return checks(held, false) ||
		slices.ContainsFunc(typeChecker.GetPropertiesOfType(held), func(property *ast.Symbol) bool {
			return checks(typeChecker.GetTypeOfSymbol(property), true)
		})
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
