package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// How a rule delivers a rewrite whose value may have another type than the value it replaces. A fix is applied with
// nobody reading it, and one that changes a value's type changes what every reader of the value does: most stop
// compiling, and a comparison whose two sides changed together goes on passing while it proves nothing. So a rewrite
// is a fix only where the checker proves the type stays, and the same edit is a suggestion everywhere else, in a test
// as in source.

// replacementTexts are a rule's two messages for a rewrite it suggests, each naming the call it writes and the type
// the value had: changesType names the type it has after, and hasUnreadType is for a call whose type can't be read.
type replacementTexts struct {
	changesType   policy.MessageHandle
	hasUnreadType policy.MessageHandle
}

// reportReplacement reports node with message and the edit that writes call, a call returning one of returnTypes, over
// it: as a fix where each of them keeps the type node has, and as a suggestion saying what the type becomes where one
// doesn't, or where there are none, a type that couldn't be read.
func reportReplacement(
	ruleContext rule.Context,
	node *ast.Node,
	message rule.Message,
	edit rule.Fix,
	call string,
	returnTypes []*checker.Type,
	texts replacementTexts,
) {
	typeChecker := ruleContext.TypeChecker
	replacedType := typeChecker.GetTypeAtLocation(node)
	suggest := func(text policy.MessageHandle, values map[string]string) {
		values["call"] = call
		values["before"] = type_checking.StableTypeText(typeChecker, replacedType)
		ruleContext.ReportNodeWithSuggestions(node, message, rule.Suggestion{
			Message: rule.Message{Id: text.Id, Description: text.Render(values)},
			Fixes:   []rule.Fix{edit},
		})
	}
	for _, returnType := range returnTypes {
		if !keepsType(typeChecker, replacedType, returnType) {
			suggest(texts.changesType, map[string]string{
				"after": type_checking.StableTypeText(typeChecker, returnType),
			})
			return
		}
	}
	if len(returnTypes) == 0 {
		suggest(texts.hasUnreadType, map[string]string{})
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, edit)
}

// keepsType says whether a value of the type after stands wherever one of the type before stood and reads the same
// there: each is assignable to the other. Assignable one way alone, a class extending Date for a Date or a
// `Date | null` for one, the value gained or lost something a reader can tell. `any`, which an unresolved type is
// too, and `unknown` prove nothing: `any` is assignable both ways to nearly everything.
func keepsType(typeChecker *checker.Checker, before *checker.Type, after *checker.Type) bool {
	for _, each := range []*checker.Type{before, after} {
		if each == nil || type_checking.IsTypeAnyType(each) || type_checking.IsTypeUnknownType(each) {
			return false
		}
	}
	return typeChecker.IsTypeAssignableTo(after, before) && typeChecker.IsTypeAssignableTo(before, after)
}

// memberReturnTypes are the types a call of owner's member may return, one for each of its signatures, read through
// the checker by name, and none where owner has no such member or the member can't be called.
func memberReturnTypes(typeChecker *checker.Checker, owner *checker.Type, member string) []*checker.Type {
	if owner == nil {
		return nil
	}
	property := typeChecker.GetPropertyOfType(owner, member)
	if property == nil {
		return nil
	}
	returnTypes := []*checker.Type{}
	signatures := typeChecker.GetSignaturesOfType(typeChecker.GetTypeOfSymbol(property), checker.SignatureKindCall)
	for _, signature := range signatures {
		returnTypes = append(returnTypes, typeChecker.GetReturnTypeOfSignature(signature))
	}
	return returnTypes
}
