package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// How nexus/consistency-no-abbreviated-identifier finds the interface a schema's key mirrors. A schema built from an
// object literal, `Schema.object({ idx: Schema.number() })`, gives its key a record as its contextual type, so no
// declaration reaches it the way an annotated literal's does. The house then holds the schema to an interface by
// annotating its check: `const isEntry: GuardType<EntryInterface> = entrySchema.check`, which the compiler accepts
// only when what the check narrows to fits the interface. Where the interface declares the key, the name was chosen
// there and is judged there, under that declaration's own directive, so the schema's copy of it is not judged again
// (#502an5t). The same principle as a literal whose contextual type declares the key (abbreviatedOwnsProperty).
//
// It is read through the checker, never through names: a guard is any value whose type has one call signature
// narrowing its first parameter, the schema's key is found in the type its check narrows to by the declaration the
// checker carries over from the literal, and the interface's member is the property of the same name, at the same
// place in the annotated type.

// abbreviatedGuardMirrorDepth bounds how deep the walk follows a schema's nested shapes, past any real schema's
// nesting, so a recursive type ends the walk.
const abbreviatedGuardMirrorDepth = 8

// abbreviatedGuardMirror is one declaration that annotates a guard: checked is what its initializer narrows to, the
// schema's own output, and annotated is what its annotation says it narrows to, the interface.
type abbreviatedGuardMirror struct {
	checked   *checker.Type
	annotated *checker.Type
}

// abbreviatedGuardMirrors are the file's variable declarations whose annotation and initializer are each a guard,
// at any depth.
func abbreviatedGuardMirrors(ruleContext rule.Context) []abbreviatedGuardMirror {
	mirrors := []abbreviatedGuardMirror{}
	if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
		return mirrors
	}
	var collect func(node *ast.Node) bool
	collect = func(node *ast.Node) bool {
		if node.Kind == ast.KindVariableDeclaration {
			declaration := node.AsVariableDeclaration()
			if declaration.Type != nil && declaration.Initializer != nil {
				annotated := abbreviatedGuardedType(
					ruleContext,
					ruleContext.TypeChecker.GetTypeAtLocation(declaration.Type),
				)
				checked := abbreviatedGuardedType(
					ruleContext,
					ruleContext.TypeChecker.GetTypeAtLocation(declaration.Initializer),
				)
				if annotated != nil && checked != nil {
					mirrors = append(mirrors, abbreviatedGuardMirror{checked: checked, annotated: annotated})
				}
			}
		}
		node.ForEachChild(collect)
		return false
	}
	ruleContext.SourceFile.AsNode().ForEachChild(collect)
	return mirrors
}

// abbreviatedGuardedType is the type a guard narrows its value to: the type of the predicate on the first parameter
// of a type's one call signature, `(value: unknown) => value is EntryInterface`. Nil for anything else.
func abbreviatedGuardedType(ruleContext rule.Context, guardType *checker.Type) *checker.Type {
	if guardType == nil {
		return nil
	}
	signatures := ruleContext.TypeChecker.GetSignaturesOfType(guardType, checker.SignatureKindCall)
	if len(signatures) != 1 {
		return nil
	}
	predicate := ruleContext.TypeChecker.GetTypePredicateOfSignature(signatures[0])
	if predicate == nil || predicate.Kind() != checker.TypePredicateKindIdentifier || predicate.ParameterIndex() != 0 {
		return nil
	}
	return predicate.Type()
}

// abbreviatedGuardMirrorsKey says whether a key of an object literal is one an annotated guard's interface declares:
// some mirror whose checked type carries the key, at the place where its annotated type declares a member of that
// name outside the literal.
func abbreviatedGuardMirrorsKey(ruleContext rule.Context, mirrors []abbreviatedGuardMirror, member *ast.Node) bool {
	for _, mirror := range mirrors {
		if abbreviatedMirroredKey(ruleContext, mirror.checked, mirror.annotated, member, 0) {
			return true
		}
	}
	return false
}

// abbreviatedMirroredKey walks the checked and annotated types together: through a union on either side, `undefined`
// and `null` taken away, an array's elements, and each property the two share. Where the checked property is the
// literal's own member, the annotated one answers.
func abbreviatedMirroredKey(
	ruleContext rule.Context,
	checked *checker.Type,
	annotated *checker.Type,
	member *ast.Node,
	depth int,
) bool {
	if checked == nil || annotated == nil || depth > abbreviatedGuardMirrorDepth {
		return false
	}
	typeChecker := ruleContext.TypeChecker
	// `undefined` and `null` taken away, from an optional key or a nullable schema.
	checkedPresent := typeChecker.GetNonNullableType(checked)
	annotatedPresent := typeChecker.GetNonNullableType(annotated)
	if annotatedPresent.Flags()&checker.TypeFlagsUnion != 0 {
		for _, part := range annotatedPresent.Types() {
			if abbreviatedMirroredKey(ruleContext, checkedPresent, part, member, depth+1) {
				return true
			}
		}
		return false
	}
	if checkedPresent.Flags()&checker.TypeFlagsUnion != 0 {
		for _, part := range checkedPresent.Types() {
			if abbreviatedMirroredKey(ruleContext, part, annotatedPresent, member, depth+1) {
				return true
			}
		}
		return false
	}
	if typeChecker.IsArrayType(checkedPresent) && typeChecker.IsArrayType(annotatedPresent) {
		checkedElements := typeChecker.GetTypeArguments(checkedPresent)
		annotatedElements := typeChecker.GetTypeArguments(annotatedPresent)
		if len(checkedElements) == 0 || len(annotatedElements) == 0 {
			return false
		}
		return abbreviatedMirroredKey(ruleContext, checkedElements[0], annotatedElements[0], member, depth+1)
	}
	for _, property := range typeChecker.GetPropertiesOfType(checkedPresent) {
		counterpart := typeChecker.GetPropertyOfType(annotatedPresent, property.Name())
		if counterpart == nil {
			continue
		}
		if slices.Contains(property.Declarations(), member) {
			return abbreviatedDeclaredOutside(counterpart, member.Parent)
		}
		// Only a key some literal wrote leads further into the schema's shape. Any other property, a method a
		// primitive's or a Date's apparent type lends it, leads into types no literal built.
		if !abbreviatedWrittenByLiteral(property) {
			continue
		}
		if abbreviatedMirroredKey(
			ruleContext,
			typeChecker.GetTypeOfSymbol(property),
			typeChecker.GetTypeOfSymbol(counterpart),
			member,
			depth+1,
		) {
			return true
		}
	}
	return false
}

// abbreviatedDeclaredOutside says whether a property is declared as a member somewhere other than the literal: an
// interface's or a type literal's member, where its name is judged.
func abbreviatedDeclaredOutside(property *ast.Symbol, literal *ast.Node) bool {
	for _, declaration := range property.Declarations() {
		if abbreviatedPropertyMember(declaration.Name()) == declaration && declaration.Parent != literal {
			return true
		}
	}
	return false
}

// abbreviatedWrittenByLiteral says whether a property is declared by a key of an object literal, as each key of a
// schema's shape is, carried over by the checker into the type its check narrows to.
func abbreviatedWrittenByLiteral(property *ast.Symbol) bool {
	for _, declaration := range property.Declarations() {
		if declaration.Kind == ast.KindPropertyAssignment || declaration.Kind == ast.KindShorthandPropertyAssignment {
			return true
		}
	}
	return false
}
