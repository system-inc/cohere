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

// replacementTexts are a rule's two messages for a rewrite it suggests, each quoting the code it writes and the type
// the value had: changesType names the type it has after, and hasUnreadType is for a call whose type can't be read.
type replacementTexts struct {
	changesType   policy.MessageHandle
	hasUnreadType policy.MessageHandle
}

// newReplacementTexts are a rule's two messages, each by the id every rule's message file gives it.
func newReplacementTexts(ruleName string) replacementTexts {
	return replacementTexts{
		changesType:   policy.MessageOf(ruleName, "typeChange"),
		hasUnreadType: policy.MessageOf(ruleName, "unreadType"),
	}
}

// reportReplacement reports node with message and the edits that write call, a call returning one of returnTypes, over
// it: as a fix where each of them keeps the type node has, and as a suggestion saying what the type becomes where one
// doesn't, or where there are none, a type that couldn't be read. call is what the suggestion quotes: the code as the
// edits write it, but from schema-serialization, which leaves off its call's argument, since that can be any code.
// program is the rule's own, handed in by name so each rule declares what keepsType reads of it.
//
// A fix is the edits joined into one, since the fix pass takes or refuses each edit alone, and a call can't land
// without its import. A suggestion holds them apart, each no wider than what it changes: whoever takes it takes the
// whole list, and joined they would copy in all the code between the import and the call, where they would overlap
// every other suggestion in the file.
func reportReplacement(
	ruleContext rule.Context,
	program rule.Program,
	node *ast.Node,
	message rule.Message,
	edits []rule.Fix,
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
			Fixes:   edits,
		})
	}
	for _, returnType := range returnTypes {
		if !keepsType(typeChecker, program, replacedType, returnType) {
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
	reportJoinedFix(ruleContext, node, message, edits)
}

// reportJoinedFix reports node with message and edits as one fix, which the fix pass applies whole or not at all.
func reportJoinedFix(ruleContext rule.Context, node *ast.Node, message rule.Message, edits []rule.Fix) {
	fix, isJoined := ruleContext.MergeFixes(edits)
	if !isJoined {
		ruleContext.Note("no fix: the rewrite's edits overlap")
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}

// keepsType says whether a value of the type after stands wherever one of the type before stood and reads the same
// there: each is assignable to the other. Assignable one way alone, a class extending Date for a Date or a
// `Date | null` for one, the value gained or lost something a reader can tell. `unknown` proves nothing, and neither
// does `any`, which an unresolved type is too, alone or held inside a type, `Promise<any>` for a `Promise<number>`:
// `any` is assignable both ways to nearly everything.
//
// Whether a type holds one stops at the types the default library declares (type_checking.HoldsAny), so a rule asking
// declares ReadsDefaultLibrary.
func keepsType(
	typeChecker *checker.Checker,
	program rule.Program,
	before *checker.Type,
	after *checker.Type,
) bool {
	for _, each := range []*checker.Type{before, after} {
		if each == nil || type_checking.IsTypeUnknownType(each) || type_checking.HoldsAny(typeChecker, program, each) {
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

// chainedReturnTypes are the types a call of next may return on what a call of owner's member returns, as
// `Clock.instant().toDate()` is written, and none where any of member's signatures returns a type with no next that can
// be called.
func chainedReturnTypes(
	typeChecker *checker.Checker,
	owner *checker.Type,
	member string,
	next string,
) []*checker.Type {
	chainedTypes := []*checker.Type{}
	for _, returnType := range memberReturnTypes(typeChecker, owner, member) {
		nextTypes := memberReturnTypes(typeChecker, returnType, next)
		if len(nextTypes) == 0 {
			return nil
		}
		chainedTypes = append(chainedTypes, nextTypes...)
	}
	return chainedTypes
}
