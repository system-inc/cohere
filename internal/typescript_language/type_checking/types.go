// Package typecheck answers questions about types that only the type checker can settle.
//
// It is the shelf's type-aware layer, and until it landed there was no such layer: no package under
// `internal/utilities/` imported `shim/checker` at all. Every type-aware rule needs the same handful of
// primitives -- what a union is made of, whether a type is thenable, whether a symbol came from the
// default library -- and before this they were reachable only through a path named `upstream`.
//
// # Provenance
//
// These helpers are vendored from tsgolint (https://github.com/typescript-eslint/tsgolint), MIT
// licensed, `Copyright (c) 2025 typescript-eslint and other contributors`. The full text sits in
// `LICENSE` beside this file, and each file names the tsgolint source it came from.
//
// tsgolint is a dead project and we will never re-sync, so the `upstream/` path these lived under
// was actively misleading: it told a reader to expect a sync that cannot happen and to treat edits
// as merge hazards. This code is ours to maintain now, and the next change to one of these helpers
// is an ordinary edit. The vendored commit was `4178710` (2025-07-13), recorded here because it is
// the provenance a reader wants rather than a baseline anyone will diff against.
//
// # What was changed from tsgolint
//
// Import paths, and nothing else about the logic. Upstream vendored against `microsoft/typescript-go`
// and we are on `microsoft/TypeScript` at `tsc/`, which renamed part of the surface: `ast.IsParameter`
// became `IsParameterDeclaration` and `AsTypeParameter` became `AsTypeParameterDeclaration`. Those
// renames are the only edits inside a function body. A reader who expects byte-identical files needs
// this note.
//
// # Why it compiles against our shim
//
// Every `github.com/microsoft/TypeScript/tsc/shim/...` path is `replace`-directed in `go.mod` to
// `./shim/...`. There is exactly one shim tree in this repo and it is ours, so `ast.Node` and
// `checker.Checker` are not merely the same shape across two trees, they are the same package. A
// mismatch fails loudly at compile rather than quietly at runtime.

// Source: tsgolint `internal/utilities/ts_api_utils.go`.
//
// The type predicates: what a type's flags say, what a union or intersection is made of, and the
// signature and thenable questions that read the checker to answer.
package type_checking

import (
	"iter"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
)

func UnionTypeParts(subjectType *checker.Type) []*checker.Type {
	if IsUnionType(subjectType) {
		return subjectType.Types()
	}
	return []*checker.Type{subjectType}
}

// UnionTypePartsSequence yields what UnionTypeParts returns, for a caller that only loops over it, as
// strings.SplitSeq does for strings.Split.
//
// UnionTypeParts builds a one-element slice for every type that is not a union, and that slice
// reaches the heap: the function is over the inlining budget (cost 88 of 80, the call to Types alone
// is most of it), so the compiler cannot see the caller drop it. That was 1.05M objects on a cold run of a large
// project, three quarters of them from strict-void-return (#rwsffzm). This one is small enough to inline,
// so a range loop over it allocates nothing, which TestUnionTypePartsSeqAllocatesNothing holds.
func UnionTypePartsSequence(subjectType *checker.Type) iter.Seq[*checker.Type] {
	return func(yield func(*checker.Type) bool) {
		if !IsUnionType(subjectType) {
			yield(subjectType)
			return
		}
		for _, part := range subjectType.Types() {
			if !yield(part) {
				return
			}
		}
	}
}
func IntersectionTypeParts(subjectType *checker.Type) []*checker.Type {
	if IsIntersectionType(subjectType) {
		return subjectType.Types()
	}
	return []*checker.Type{subjectType}
}

func IsTypeFlagSet(subjectType *checker.Type, flags checker.TypeFlags) bool {
	return subjectType != nil && checker.FlagsOfType(subjectType)&flags != 0
}

func IsIntrinsicType(subjectType *checker.Type) bool {
	return IsTypeFlagSet(subjectType, checker.TypeFlagsIntrinsic)
}

func IsIntrinsicErrorType(subjectType *checker.Type) bool {
	return IsIntrinsicType(subjectType) && subjectType.AsIntrinsicType().IntrinsicName() == "error"
}

func IsIntrinsicVoidType(subjectType *checker.Type) bool {
	return IsTypeFlagSet(subjectType, checker.TypeFlagsVoid)
}

func IsUnionType(subjectType *checker.Type) bool {
	return IsTypeFlagSet(subjectType, checker.TypeFlagsUnion)
}
func IsIntersectionType(subjectType *checker.Type) bool {
	return IsTypeFlagSet(subjectType, checker.TypeFlagsIntersection)
}
func IsTypeAnyType(subjectType *checker.Type) bool {
	return IsTypeFlagSet(subjectType, checker.TypeFlagsAny)
}
func IsTypeUnknownType(subjectType *checker.Type) bool {
	return IsTypeFlagSet(subjectType, checker.TypeFlagsUnknown)
}
func IsObjectType(subjectType *checker.Type) bool {
	return IsTypeFlagSet(subjectType, checker.TypeFlagsObject)
}
func IsTypeParameter(subjectType *checker.Type) bool {
	return IsTypeFlagSet(subjectType, checker.TypeFlagsTypeParameter)
}
func IsBooleanLiteralType(subjectType *checker.Type) bool {
	return IsTypeFlagSet(subjectType, checker.TypeFlagsBoolean)
}
func IsTrueLiteralType(subjectType *checker.Type) bool {
	return IsBooleanLiteralType(subjectType) &&
		IsIntrinsicType(subjectType) &&
		subjectType.AsIntrinsicType().IntrinsicName() == "true"
}
func IsFalseLiteralType(subjectType *checker.Type) bool {
	return IsBooleanLiteralType(subjectType) &&
		IsIntrinsicType(subjectType) &&
		subjectType.AsIntrinsicType().IntrinsicName() == "false"
}

func GetCallSignatures(typeChecker *checker.Checker, subjectType *checker.Type) []*checker.Signature {
	return checker.CheckerGetSignaturesOfType(typeChecker, subjectType, checker.SignatureKindCall)
}
func GetConstructSignatures(typeChecker *checker.Checker, subjectType *checker.Type) []*checker.Signature {
	return checker.CheckerGetSignaturesOfType(typeChecker, subjectType, checker.SignatureKindConstruct)
}

// ex. getCallSignaturesOfType
func CollectAllCallSignatures(typeChecker *checker.Checker, subjectType *checker.Type) []*checker.Signature {
	if IsUnionType(subjectType) {
		signatures := []*checker.Signature{}
		for _, subtype := range subjectType.Types() {
			signatures = append(signatures, GetCallSignatures(typeChecker, subtype)...)
		}
		return signatures
	}
	if IsIntersectionType(subjectType) {
		var signatures []*checker.Signature
		for _, subtype := range subjectType.Types() {
			signature := GetCallSignatures(typeChecker, subtype)
			if len(signature) != 0 {
				if signatures != nil {
					return []*checker.Signature{}
				}
				signatures = signature
			}
		}
		if signatures == nil {
			return []*checker.Signature{}
		}
		return signatures
	}
	return checker.CheckerGetSignaturesOfType(typeChecker, subjectType, checker.SignatureKindCall)
}

func IsSymbolFlagSet(symbol *ast.Symbol, flag ast.SymbolFlags) bool {
	return symbol != nil && symbol.Flags()&flag != 0
}

// IsCallback reports whether a signature's first parameter takes a callback, as tsutils' isCallback does for it: a
// rest parameter through the element type it collects.
//
// Whether that parameter is the rest one is read off the signature, never off the parameter's declaration, which can
// sit inside a function body in another file (a `then` method of an object an imported function returns), where a
// rule keyed on its imports' shapes may not read (rule.TypeReachShapes). For a declared signature the checker sets
// the flag from that same `...` token, so the two give the same answer. A signature the checker combines for a union
// or an intersection differs: its parameters are new symbols with no declaration, so a declaration read takes a
// combined rest parameter for a plain one, while the flag, set from the combined parameter, reads it as the rest it
// is. There the flag's answer is the more correct one.
func IsCallback(
	typeChecker *checker.Checker,
	signature *checker.Signature,
	node *ast.Node,
) bool {
	parameters := checker.ParametersOfSignature(signature)
	if len(parameters) == 0 {
		return false
	}
	subjectType := checker.CheckerGetApparentType(
		typeChecker,
		typeChecker.GetTypeOfSymbolAtLocation(parameters[0], node),
	)

	// A rest parameter is the last, so the first is the rest one only when it is the only one.
	if len(parameters) == 1 && signature.HasRestParameter() {
		subjectType = checker.CheckerGetIndexTypeOfType(
			typeChecker,
			subjectType,
			checker.NumberTypeOfChecker(typeChecker),
		)
		if subjectType == nil {
			return false
		}
	}

	for subType := range UnionTypePartsSequence(subjectType) {
		if len(GetCallSignatures(typeChecker, subType)) != 0 {
			return true
		}
	}

	return false
}

// IsThenableType splits only a union into its parts, as tsutils' isThenableType does, so an intersection is
// read whole, through its apparent type.
func IsThenableType(
	typeChecker *checker.Checker,
	node *ast.Node,
	subjectType *checker.Type,
) bool {
	// The type passed in, or the node's own when none was.
	thenableType := subjectType
	if thenableType == nil {
		thenableType = typeChecker.GetTypeAtLocation(node)
	}
	for typePart := range UnionTypePartsSequence(checker.CheckerGetApparentType(typeChecker, thenableType)) {
		then := checker.CheckerGetPropertyOfType(typeChecker, typePart, "then")
		if then == nil {
			continue
		}

		thenType := typeChecker.GetTypeOfSymbolAtLocation(then, node)

		for subTypePart := range UnionTypePartsSequence(thenType) {
			for _, signature := range checker.CheckerGetSignaturesOfType(
				typeChecker,
				subTypePart,
				checker.SignatureKindCall,
			) {
				if IsCallback(typeChecker, signature, node) {
					return true
				}
			}
		}
	}
	return false
}

func GetWellKnownSymbolPropertyOfType(
	subjectType *checker.Type,
	name string,
	typeChecker *checker.Checker,
) *ast.Symbol {
	return checker.CheckerGetPropertyOfType(
		typeChecker,
		subjectType,
		checker.CheckerGetPropertyNameForKnownSymbolName(typeChecker, name),
	)
}

// IsStrictCompilerOptionEnabled reports whether a strict-family option is on, as the compiler resolves
// it: an explicit value wins, and an unset one follows `strict`, which is itself on unless set false.
//
// That last clause is TypeScript 6's default, and it is what ts-api-utils 2.5 reads too
// (`options[option] ?? options.strict ?? isTsVersionAtLeast(6)`), so upstream's rules see it. This
// helper used to read an unset `strict` as off, TypeScript 5's default. In a project whose tsconfig
// never writes `strict`, every caller then believed `strictNullChecks` and `noImplicitThis` were
// off, and no-useless-default-assignment declined every file there while it fired in one that
// writes `strict: true` (#6ar414z). The compiler's own GetStrictOptionValue is the resolution the
// checker uses, so asking it keeps a rule's premise and the types it reads in step.
//
// Upstream also ties `strictPropertyInitialization` to `strictNullChecks`. No caller asks about that
// option, so the clause is not reproduced.
func IsStrictCompilerOptionEnabled(
	options *core.CompilerOptions,
	option core.Tristate,
) bool {
	return options.GetStrictOptionValue(option)
}
