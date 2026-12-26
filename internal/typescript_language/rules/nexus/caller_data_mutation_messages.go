package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/correctness-no-caller-data-mutation.json`. Each says
// what is changed, by the name its function has for it, and what to do, which isn't the same for data of a caller's, a
// component's properties and React's state: a marker answers for the first alone.
var (
	callerDataMutationWritten = policy.MessageOf(
		"nexus/correctness-no-caller-data-mutation",
		"callerDataWritten",
	)
	callerDataMutationHandedOn = policy.MessageOf(
		"nexus/correctness-no-caller-data-mutation",
		"callerDataHandedOn",
	)
	callerDataMutationSharedInsideCopy = policy.MessageOf(
		"nexus/correctness-no-caller-data-mutation",
		"sharedInsideCopy",
	)

	callerDataMutationWrittenOptions = callerDataMutationOptionsOf(
		callerDataMutationWritten, "written", "caller", "callerInPattern", "properties",
	)
	callerDataMutationHandedOnOptions = callerDataMutationOptionsOf(
		callerDataMutationHandedOn, "handedOn", "caller", "callerInPattern", "state", "properties",
	)
	// What a copy still shares: a property of an object's, or a list's elements.
	callerDataMutationSharedOptions = callerDataMutationOptionsOf(
		callerDataMutationSharedInsideCopy, "shared", "callerProperty", "callerElements", "stateProperty",
		"stateElements", "propertiesProperty", "propertiesElements",
	)
)

// callerDataMutationOptionsOf are the options a message has for a phrase, by their names.
func callerDataMutationOptionsOf(
	message policy.MessageHandle,
	phrase string,
	names ...string,
) map[string]policy.MessageOption {
	options := map[string]policy.MessageOption{}
	for _, name := range names {
		options[name] = message.Option(phrase, name)
	}
	return options
}

// callerDataMutationWhose is whose data a value is, as the options name it: React's state, the properties of a
// component, or the caller's.
func callerDataMutationWhose(ruleContext rule.Context, reached *callerDataMutationReached) string {
	if reached.state != nil {
		return "state"
	}
	if react.IsComponentFileName(ruleContext.SourceFile.FileName().AsString()) &&
		react.IsComponentPropertiesParameter(
			correctnessNoCallerDataMutationParameterOf(ruleContext, reached.parameter),
		) {
		return "properties"
	}
	return "caller"
}

// callerDataMutationTold is the option for data that is handed over or written as it is. A caller's is told where its
// marker goes, which is on the pattern where one takes the value out of the parameter.
func callerDataMutationTold(ruleContext rule.Context, reached *callerDataMutationReached) string {
	whose := callerDataMutationWhose(ruleContext, reached)
	if whose == "caller" && correctnessNoCallerDataMutationParameterOf(
		ruleContext, reached.parameter,
	).Name().Kind != ast.KindIdentifier {
		return "callerInPattern"
	}
	return whose
}

// callerDataMutationWrittenMessage is what's said at a write.
func callerDataMutationWrittenMessage(ruleContext rule.Context, reached *callerDataMutationReached) rule.Message {
	return rule.Message{
		Id: callerDataMutationWritten.Id,
		Description: callerDataMutationWritten.Render(
			map[string]string{"value": reached.parameter.Name()},
			callerDataMutationWrittenOptions[callerDataMutationTold(ruleContext, reached)],
		),
	}
}

// callerDataMutationHandedMessage is what's said at a call that hands a helper what isn't its function's own. One that
// hands over a copy has done half of what the plain words ask for, so it's told what the copy still shares. isAlone
// says that nothing else is in what's handed over.
func callerDataMutationHandedMessage(
	ruleContext rule.Context,
	helper *ast.Node,
	handed *ast.Node,
	reached *callerDataMutationReached,
	isAlone bool,
) rule.Message {
	values := map[string]string{
		"helper": callerDataMutationHelperName(helper),
		"value":  callerDataMutationValueName(handed, reached, isAlone),
	}
	whose := callerDataMutationWhose(ruleContext, reached)
	switch {
	case !reached.isCopy:
		return rule.Message{
			Id: callerDataMutationHandedOn.Id,
			Description: callerDataMutationHandedOn.Render(
				values,
				callerDataMutationHandedOnOptions[callerDataMutationTold(ruleContext, reached)],
			),
		}
	case reached.shared != "":
		values["property"] = reached.shared
		whose += "Property"
	default:
		whose += "Elements"
	}
	return rule.Message{
		Id:          callerDataMutationSharedInsideCopy.Id,
		Description: callerDataMutationSharedInsideCopy.Render(values, callerDataMutationSharedOptions[whose]),
	}
}

// callerDataMutationValueName is the name of what is changed where a call hands it over: the parameter's, or for
// React's state the name the handed value starts from, `cart` in `cart.items`. Where that's the name of a copy or of a
// value that holds something else as well, or there is none, `isNew ? cart : lines`, the state goes by the one its own
// pattern takes, `cart` in `const [cart, setCart] = useState(...)`.
func callerDataMutationValueName(handed *ast.Node, reached *callerDataMutationReached, isAlone bool) string {
	if reached.parameter != nil {
		return reached.parameter.Name()
	}
	const passed = ast.OEKParentheses | ast.OEKAssertions
	root := ast.SkipOuterExpressions(handed, passed)
	for ast.IsAccessExpression(root) {
		root = ast.SkipOuterExpressions(root.Expression(), passed)
	}
	if root.Kind == ast.KindIdentifier && isAlone && !reached.isCopy {
		return root.Text()
	}
	state := ast.FindAncestor(reached.state, ast.IsVariableDeclaration).Name().Elements()[0]
	if name := state.Name(); name != nil && name.Kind == ast.KindIdentifier {
		return name.Text()
	}
	// `const [, setCart]` and `const [{ items }, setCart]` give the state itself no name.
	return "state"
}
