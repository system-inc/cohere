package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
)

// isMadeUpTestKey reports a key, node, of a value a test makes up for a parameter that declares nothing of it,
// `extra` in `frame.isValid({ kind: 'tick', extra: true })`. No type can name such a key, so its name is the test's
// data. A key of an object or a list nested in the value is the value's own, and a value first given a name,
// `const frame = { extra: true }`, is handed over where every use of the name is. A test's helper makes values up as
// the test does, so all test material is read alike (test_material.IsTestMaterial). Outside it an object sent off as
// `unknown` is one nobody typed, and is judged. The rule declares ReadsCompilerOptions, for the file's path from the
// project root and the `tests` folders Next serves as routes.
func isMadeUpTestKey(ruleContext rule.Context, program rule.Program, node *ast.Node) bool {
	member := objectLiteralMember(node)
	if member == nil {
		return false
	}
	fileName := ruleContext.SourceFile.FileName().AsString()
	pathFromRoot := rule.PathFromRoot(rule.ProjectRoot(program), fileName)
	if !test_material.IsTestMaterial(fileName, pathFromRoot, program.TestsRoutes()) {
		return false
	}
	value := member.Parent
	for {
		switch value.Parent.Kind {
		case ast.KindParenthesizedExpression, ast.KindArrayLiteralExpression, ast.KindObjectLiteralExpression,
			ast.KindPropertyAssignment:
			value = value.Parent
			continue
		}
		return isHandedToUndeclared(ruleContext.TypeChecker, value) || isNamedAndHandedToUndeclared(ruleContext, value)
	}
}

// isNamedAndHandedToUndeclared reports a value that a const holds, where every use of the const hands it whole to a
// parameter that declares nothing of it. A const read by one of its keys, spread, or exported has readers of its names,
// so its keys are judged, and a key the const's own type declares is judged at that type before this is asked.
func isNamedAndHandedToUndeclared(ruleContext rule.Context, value *ast.Node) bool {
	declaration := value.Parent
	if !ast.IsVariableDeclaration(declaration) {
		return false
	}
	held := heldConstDeclaredBy(ruleContext.TypeChecker.GetSymbolAtLocation(declaration.Name()), declaration)
	if held == nil || held.isExported() {
		return false
	}
	uses := held.uses(ruleContext)
	return len(uses) > 0 && !slices.ContainsFunc(uses, func(use *ast.Node) bool {
		return !isHandedToUndeclared(ruleContext.TypeChecker, use)
	})
}

// isHandedToUndeclared reports an expression that is an argument whose parameter, as the function it is handed to
// writes it, is `unknown`, `any`, as the library writes JSON.stringify's, or a type parameter with no constraint, bare
// or seen through a view of it.
func isHandedToUndeclared(typeChecker *checker.Checker, value *ast.Node) bool {
	call := value.Parent
	if call.Kind != ast.KindCallExpression && call.Kind != ast.KindNewExpression {
		return false
	}
	position := slices.Index(call.Arguments(), value)
	signature := typeChecker.GetResolvedSignature(call)
	if position < 0 || signature == nil || signature.Declaration() == nil {
		return false
	}
	parameters := signature.Declaration().Parameters()
	if len(parameters) > 0 && ast.IsThisParameter(parameters[0]) {
		parameters = parameters[1:]
	}
	if len(parameters) == 0 {
		return false
	}
	annotation := parameters[min(position, len(parameters)-1)].Type()
	if parameters[min(position, len(parameters)-1)].AsParameterDeclaration().DotDotDotToken != nil {
		// A rest parameter's list says what each argument is.
		if annotation == nil || annotation.Kind != ast.KindArrayType {
			return false
		}
		annotation = annotation.AsArrayTypeNode().ElementType
	}
	if annotation == nil {
		return false
	}
	declared := typeChecker.GetTypeFromTypeNode(annotation)
	if viewed := viewedParameter(typeChecker, annotation, declared); viewed != nil {
		declared = viewed
	}
	if declared.Flags()&checker.TypeFlagsTypeParameter == 0 {
		return declared.Flags()&(checker.TypeFlagsUnknown|checker.TypeFlagsAny) != 0
	}
	return slices.ContainsFunc(declared.Symbol().Declarations(), func(declaration *ast.Node) bool {
		return declaration.Kind == ast.KindTypeParameter && declaration.AsTypeParameterDeclaration().Constraint == nil
	})
}

// viewedParameter is the type parameter that an annotation views, `Readonly<Value>` or a conditional type of it, whose
// keys are the parameter's own, and nil for an annotation of any other type. It is read as it's written, since the
// checker steps into an alias whose first condition it can settle.
func viewedParameter(typeChecker *checker.Checker, annotation *ast.Node, declared *checker.Type) *checker.Type {
	isView := declared.Flags()&checker.TypeFlagsConditional != 0 ||
		declared.Flags()&checker.TypeFlagsObject != 0 && declared.ObjectFlags()&checker.ObjectFlagsMapped != 0
	if !isView || annotation.Kind != ast.KindTypeReference || len(annotation.TypeArguments()) == 0 {
		return nil
	}
	viewed := typeChecker.GetTypeFromTypeNode(annotation.TypeArguments()[0])
	if viewed.Flags()&checker.TypeFlagsTypeParameter == 0 {
		return nil
	}
	return viewed
}
