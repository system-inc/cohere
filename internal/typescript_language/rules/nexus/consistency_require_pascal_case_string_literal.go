package nexus

import (
	"strings"
	"unicode"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequirePascalCaseStringLiteralText is the rule's one message, whose wording lives in
// `policy/messages/typescript/consistency-require-pascal-case-string-literal.json`.
var consistencyRequirePascalCaseStringLiteralText = policy.MessageOf(
	"nexus/consistency-require-pascal-case-string-literal",
	"notPascalCase",
)

func messageNotPascalCaseStringLiteral(value string) rule.Message {
	return rule.Message{
		Id:          "notPascalCase",
		Description: consistencyRequirePascalCaseStringLiteralText.Render(map[string]string{"value": value}),
	}
}

// ConsistencyRequirePascalCaseStringLiteral holds every string literal type our code declares to PascalCase,
// `^[A-Z][A-Za-z0-9]*$`, so a value reads the same in code, in stored data and in logs.
//
//	valid:   type ModeType = 'Read' | 'Write'
//	valid:   readonly outcome: 'Success'
//	invalid: type ModeType = 'read' | 'write'
//	invalid: readonly originType: 'public' | 'internal'
//	invalid: function open(format: 'table' | 'json'): void
//
// No fix. A rename crosses every call site and sometimes stored data, so the rule reports and a codemod or
// the compiler does the rename. The empty string is not PascalCase and is reported like any other, though it
// holds no letter: it stands for an absent value, and its fix is a named member such as `'None'`.
//
// A literal containing whitespace is text a person reads, not the name of a value, so PascalCase has nothing
// to hold and it is left alone. So is a literal with no cased letter, as `'1.0'`, `'404'`, `'*'` or `'日本'`,
// which has no casing to judge: a caseless script has no PascalCase spelling, so reporting it would leave only
// a disable as its fix. `'v1'`, `'1a'` and `'日本a'` hold a cased letter and are judged. So is every literal type in a
// JavaScript file: we declare our types in TypeScript, and a JSDoc type in a `.js` file is a vendored
// loader's or generated code's. A `.d.ts` of ours beside such a file is TypeScript and is judged.
//
// A union naming another type's properties or methods, as `property: 'name' | 'message'` does, is reported
// like any other. Its truthful spelling ties it to the type it names, `Extract<keyof Error, 'name' |
// 'message'>`, which is a type argument and so left alone, and the compiler then checks the names exist. A
// union that also keys a `Record` or a mapped type is a value set the project owns, and renaming its members
// renames those keys with it.
//
// A literal is judged where it declares the values a thing can hold. Climbing from it through unions,
// intersections, parentheses, arrays, tuples and their members, `readonly`, and the members of a type
// literal and the function types and signatures they hold, it reaches a type alias's body, an interface's
// member, a class property's type, a variable's type, or a function's or method's parameter or return type.
// Every other place a string literal type is written names something declared elsewhere or tests another
// type, so it is never judged, and neither is a type literal written there: an indexed access's index
// (`Props['onClick']`), a mapped type (`[K in 'a' | 'b']`), a type argument (`Pick<T, 'name'>`,
// `Record<'a', X>`), a conditional type (`T extends { name: '__typename' } ? ...`), a template literal's
// spans, a `keyof` operand, a type parameter's constraint, an assertion, and an import type's module name.
//
// That leaves one gap on purpose. A type argument declares values when the parameter it fills is not a key,
// as `useState<'idle' | 'loading'>`, `new Map<string, { status: 'idle' }>()` and `typeOnly<{ verb: 'update'
// }>()` do, and no syntax tells that apart from `Pick<T, 'name'>`, so every type argument is passed over,
// with any type literal written in it. A later unit can read the parameter a
// type argument fills and judge it when the parameter is not constrained by `keyof`.
//
// Two spellings are someone else's, so they are left alone:
//   - a literal anywhere in a type alias or interface named `...ExternalType`, `...ExternalInterface` or
//     `...ExternalKindType` (rule.IsInExternalContractType), whose spelling an API, a protocol or a file format
//     decides, as `BaseRpcCallExternalKindType = 'request'` is the wire's;
//   - a literal that is the type of a property a dependency or an External type declares too, read through
//     the checker on the property's containing type (rule.IsDeclaredByAContract): an interface or class
//     restating a member it inherits from one, an interface merging with one, or a type literal intersected
//     with one. When the checker cannot give the containing type or the property, the literal is reported.
//
// A word a person types at a command line is not exempt: the command line maps it to a PascalCase value at
// its edge, so the value the program declares is the project's.
var ConsistencyRequirePascalCaseStringLiteral = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-require-pascal-case-string-literal",
	// The checker answers whether a contract declares the property a literal types.
	NeedsTypeChecker: true,
	// Contents, the default, said here because a declaration of the property can sit inside an imported function's
	// body, reached through the return type the checker infers from it, and rule.IsDeclaredByAContract climbs from
	// it to the name of the const or type that holds it. A shape cuts that body out, so a rename there alone can
	// turn a verdict here while every shape stays as it was (#qbqfw0w).
	TypeReach: rule.TypeReachContents,
	// Whether a contract's declaration is a package's is the program's answer (rule.IsDeclaredByAContract).
	ProgramReads: rule.ReadsModuleResolution,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindLiteralType: func(node *ast.Node) {
				literal := node.AsLiteralTypeNode().Literal
				// The shape first, the cheap question nearly every literal answers.
				if literal == nil ||
					(literal.Kind != ast.KindStringLiteral && literal.Kind != ast.KindNoSubstitutionTemplateLiteral) ||
					isPascalCaseValue(literal.Text()) {
					return
				}
				// A literal with no cased letter, as `'1.0'`, `'*'` or `'日本'`, has no casing to judge. The empty
				// string has none either and is still reported, since it stands for an absent value and has a
				// named fix.
				if literal.Text() != "" && !strings.ContainsFunc(literal.Text(), isCasedLetter) {
					return
				}
				// Whether the literal declares values the project owns, the judgment nexus/consistency-no-replaced-word
				// shares (declared_value_literal.go).
				if !isDeclaredValueLiteral(ruleContext, node) {
					return
				}
				ruleContext.ReportNode(node, messageNotPascalCaseStringLiteral(literal.Text()))
			},
		}
	},
}

// isCasedLetter reports whether character has a capital and a lowercase form that differ, so a word holding it
// can be spelled in PascalCase. Digits, punctuation and the letters of a caseless script, such as Han, Arabic
// or Devanagari, have none.
func isCasedLetter(character rune) bool {
	return unicode.ToUpper(character) != unicode.ToLower(character)
}

// isPascalCaseValue reports whether text is PascalCase: an ASCII capital, then ASCII letters and digits.
func isPascalCaseValue(text string) bool {
	if text == "" || text[0] < 'A' || text[0] > 'Z' {
		return false
	}
	for index := 1; index < len(text); index++ {
		character := text[index]
		if (character < 'A' || character > 'Z') && (character < 'a' || character > 'z') &&
			(character < '0' || character > '9') {
			return false
		}
	}
	return true
}

// pascalCaseLiteralDeclaresValues reports whether a string literal type declares the values a thing can
// hold, and returns the property it is the type of, the first property signature or class property the
// climb passes, or nil when it passes none. See ConsistencyRequirePascalCaseStringLiteral for the positions.
func pascalCaseLiteralDeclaresValues(literal *ast.Node) (bool, *ast.Node) {
	var property *ast.Node
	current := literal
	for parent := current.Parent; parent != nil; current, parent = parent, parent.Parent {
		switch parent.Kind {
		case ast.KindUnionType, ast.KindIntersectionType, ast.KindParenthesizedType, ast.KindArrayType,
			ast.KindTupleType, ast.KindNamedTupleMember, ast.KindOptionalType, ast.KindRestType,
			ast.KindTypeLiteral:
		case ast.KindTypeOperator:
			// `readonly` makes an array or tuple of the values; `keyof` and `unique` name keys and symbols.
			if parent.AsTypeOperatorNode().Operator != ast.KindReadonlyKeyword {
				return false, nil
			}
		case ast.KindInterfaceDeclaration:
			// Reached through one of its members, whose type was the climb's.
			return true, property
		case ast.KindTypeAliasDeclaration, ast.KindVariableDeclaration, ast.KindPropertyDeclaration:
			// Each holds its type in Type, beside a name, an initializer or type parameters, none of which
			// declares values.
			if parent.Type() != current {
				return false, nil
			}
			if parent.Kind == ast.KindPropertyDeclaration && property == nil {
				property = parent
			}
			return true, property
		case ast.KindPropertySignature:
			// A member of an interface or a type literal, which the climb goes on to.
			if parent.Type() != current {
				return false, nil
			}
			if property == nil {
				property = parent
			}
		case ast.KindParameter:
			if parent.Type() != current {
				return false, nil
			}
			if !pascalCaseLiteralIsShapeSignature(parent.Parent) {
				return true, property
			}
		default:
			// A signature's or function's return type, and an index signature's value, or a shape signature
			// reached from a parameter the case above judged.
			if !ast.IsFunctionLike(parent) || (parent.Type() != current && current.Kind != ast.KindParameter) {
				return false, nil
			}
			if !pascalCaseLiteralIsShapeSignature(parent) {
				return true, property
			}
		}
	}
	return false, nil
}

// pascalCaseLiteralIsShapeSignature reports whether signature, a function-like node, is part of a type's
// shape rather than a function of its own: a function or constructor type, or a method, call, construct,
// index or accessor signature in an interface or type literal. A literal in its parameters or return type
// declares values only if the type holding it does, so the climb goes on to that type.
func pascalCaseLiteralIsShapeSignature(signature *ast.Node) bool {
	if signature == nil {
		return false
	}
	if signature.Kind == ast.KindFunctionType || signature.Kind == ast.KindConstructorType {
		return true
	}
	return signature.Parent != nil &&
		(signature.Parent.Kind == ast.KindInterfaceDeclaration || signature.Parent.Kind == ast.KindTypeLiteral)
}

// pascalCaseLiteralFixedByAContract reports whether property, the property a literal is the type of, is one
// whose spelling a contract fixes: a dependency or an External type declares it too, read through the
// checker on the property's containing type. A type literal's containing type is the outermost intersection
// it is a constituent of, whose property the checker makes from every constituent's declaration. An
// interface's or class's is its declared type, which carries a dependency's declaration when the two merge,
// and then each base it extends or implements, at any depth, since a member it restates is its own
// declaration alone.
//
// It fails closed: no property, a computed or static property, and a containing type or property the
// checker cannot give are all reported.
func pascalCaseLiteralFixedByAContract(ruleContext rule.Context, property *ast.Node) bool {
	typeChecker := ruleContext.TypeChecker
	if typeChecker == nil || property == nil || ast.IsStatic(property) {
		return false
	}
	propertySymbol := property.Symbol()
	if propertySymbol == nil || property.Name() == nil || property.Name().Kind == ast.KindComputedPropertyName {
		return false
	}
	owner := property.Parent
	switch owner.Kind {
	case ast.KindTypeLiteral:
		var intersection *ast.Node
		for current := owner; current.Parent != nil; current = current.Parent {
			if current.Parent.Kind == ast.KindIntersectionType {
				intersection = current.Parent
			} else if current.Parent.Kind != ast.KindParenthesizedType {
				break
			}
		}
		if intersection == nil {
			return false
		}
		containing := typeChecker.GetTypeAtLocation(intersection)
		return containing != nil &&
			rule.IsDeclaredByAContract(ruleContext.Program,
				typeChecker.GetPropertyOfType(containing, propertySymbol.Name()))
	case ast.KindInterfaceDeclaration, ast.KindClassDeclaration, ast.KindClassExpression:
		// The symbol the checker gives the name is the merged one, so an interface merging into a dependency's,
		// in a module augmentation or `declare global`, reads the dependency's members too. The declaration's
		// own symbol is the augmentation's alone. A class expression with no name has only its own.
		ownerSymbol := owner.Symbol()
		if owner.Name() != nil {
			ownerSymbol = typeChecker.GetSymbolAtLocation(owner.Name())
		}
		if ownerSymbol == nil {
			return false
		}
		seen := map[*checker.Type]bool{}
		if pascalCaseLiteralInheritedFromAContract(
			ruleContext.Program,
			typeChecker,
			typeChecker.GetDeclaredTypeOfSymbol(ownerSymbol),
			propertySymbol.Name(),
			seen,
		) {
			return true
		}
		// A class's base types are what it extends. What it implements is read from its own heritage, which
		// is this file's syntax.
		for _, implemented := range ast.GetImplementsHeritageClauseElements(owner) {
			if pascalCaseLiteralInheritedFromAContract(
				ruleContext.Program,
				typeChecker,
				typeChecker.GetTypeAtLocation(implemented),
				propertySymbol.Name(),
				seen,
			) {
				return true
			}
		}
	}
	return false
}

// pascalCaseLiteralInheritedFromAContract reports whether a contract declares the property named name on
// declared, an interface's or class's declared type, or on any type it extends or implements, at any depth.
// The bases are read through the checker, never through another file's heritage syntax.
//
// Mutates: seen marks every type the walk visits, so one guard spans the recursion through erroneous
// heritage that names itself.
func pascalCaseLiteralInheritedFromAContract(
	program rule.Program,
	typeChecker *checker.Checker,
	declared *checker.Type,
	name string,
	seen map[*checker.Type]bool,
) bool {
	if declared == nil || seen[declared] {
		return false
	}
	seen[declared] = true
	if rule.IsDeclaredByAContract(program, typeChecker.GetPropertyOfType(declared, name)) {
		return true
	}
	target := declared
	// An instantiated generic base keeps its bases on the declared type it instantiates.
	if checker.IsNonDeferredTypeReference(declared) && declared.Target() != nil {
		target = declared.Target()
	}
	if checker.ObjectFlagsOfType(target)&(checker.ObjectFlagsInterface|checker.ObjectFlagsClass) == 0 {
		return false
	}
	for _, base := range typeChecker.GetBaseTypes(target) {
		if pascalCaseLiteralInheritedFromAContract(program, typeChecker, base, name, seen) {
			return true
		}
	}
	return false
}
