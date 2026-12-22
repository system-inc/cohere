package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in
// `policy/messages/typescript/correctness-require-schema-serialization.json`: one for each finding, naming the schema's
// member where the program's schemas have it and none where they don't, and one for each suggestion that needs more
// said than the type it changes.
var (
	schemaSerializationWriteMessage = newCapabilityMessage(schemaSerializationRule, "write", nil)
	schemaSerializationReadMessage  = newCapabilityMessage(schemaSerializationRule, "read", nil)
	schemaSerializationCastMessage  = newCapabilityMessage(schemaSerializationRule, "cast", nil)
	schemaSerializationMissingText  = policy.MessageOf(schemaSerializationRule, "missingText")
	schemaSerializationReadOutcome  = policy.MessageOf(schemaSerializationRule, "readOutcome")
	schemaSerializationReadThrow    = policy.MessageOf(schemaSerializationRule, "readThrow")
	schemaSerializationReplacements = newReplacementTexts(schemaSerializationRule)
)

// schemaSerializationSaid is a finding's message said one way, naming the schema's member or none. It names no module,
// since the member is the schema's own and a file calling it imports nothing.
func schemaSerializationSaid(message capabilityMessage, way string) rule.Message {
	return rule.Message{Id: message.text.Id, Description: message.text.Render(nil, message.ways[way])}
}

// schemaSerializationJudgment is one file's state: nexus's `Json` and its schemas' members, read of the program on the
// first call that could be a crossing, since most files have none.
type schemaSerializationJudgment struct {
	ruleContext rule.Context
	// program is the rule's own, handed in by name so the rule declares what this reads of it.
	program rule.Program
	// json is nexus's `Json`, which gates the program: one that doesn't export it is never judged.
	json *capabilityJudgment
	// basePaths is where the program's `paths` map BaseSchema's module, each without an extension.
	basePaths []string
	// programRead is whether the program was read yet.
	programRead bool
	// jsonSymbol is the declaration nexus's module exports as `Json`, nil when it exports none.
	jsonSymbol *ast.Symbol
	// schemaTypes are SchemaInterface and BaseSchema, whichever the program's nexus exports, and schemaMembers the
	// declarations of their `encode` and `decode`.
	schemaTypes   []*checker.Type
	schemaMembers map[*ast.Node]bool
}

// newSchemaSerializationJudgment is a file's judgment, with where the program's `paths` map the helpers' modules.
func newSchemaSerializationJudgment(ruleContext rule.Context, program rule.Program) *schemaSerializationJudgment {
	return &schemaSerializationJudgment{
		ruleContext: ruleContext,
		program:     program,
		json: newCapabilityJudgment(ruleContext, program, schemaSerializationJsonModule,
			schemaSerializationJsonName),
		basePaths: mapped_module.Paths(program.Options(), program.GetCurrentDirectory(),
			schemaSerializationBaseModule),
	}
}

// isHelperModule says whether a file is one of the two modules the helpers are written in.
func (judgment *schemaSerializationJudgment) isHelperModule(fileName string) bool {
	return mapped_module.IsFile(judgment.basePaths, judgment.json.caseSensitive, fileName) ||
		mapped_module.IsFile(judgment.json.modulePaths, judgment.json.caseSensitive, fileName)
}

// programIsJudged reads nexus's modules once for the file, and says whether the program has `Json` and a schema.
func (judgment *schemaSerializationJudgment) programIsJudged() bool {
	if !judgment.programRead {
		judgment.programRead = true
		judgment.readProgram()
	}
	return judgment.jsonSymbol != nil && len(judgment.schemaTypes) > 0
}

// readProgram reads `Json` and the schema types off what nexus's modules export.
func (judgment *schemaSerializationJudgment) readProgram() {
	typeChecker := judgment.ruleContext.TypeChecker
	if judgment.json.programHasCapability() {
		judgment.jsonSymbol = mapped_module.Export(judgment.program, typeChecker, schemaSerializationJsonModule,
			schemaSerializationJsonName, ast.SymbolFlagsValue)
	}
	judgment.schemaMembers = map[*ast.Node]bool{}
	for _, exported := range []*ast.Symbol{
		mapped_module.Export(judgment.program, typeChecker, schemaInterfaceModule, schemaInterfaceName,
			ast.SymbolFlagsInterface),
		mapped_module.Export(judgment.program, typeChecker, schemaSerializationBaseModule,
			schemaSerializationBaseName, ast.SymbolFlagsClass),
	} {
		if exported == nil {
			continue
		}
		schemaType := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, exported)
		if schemaType == nil {
			continue
		}
		judgment.schemaTypes = append(judgment.schemaTypes, schemaType)
		for _, member := range []string{schemaSerializationEncode, schemaSerializationDecode} {
			property := typeChecker.GetPropertyOfType(schemaType, member)
			if property == nil {
				continue
			}
			for _, declaration := range property.Declarations() {
				judgment.schemaMembers[declaration] = true
			}
		}
	}
}

// memberCall is a call written `receiver.member(...)`, through any parentheses.
type memberCall struct {
	call      *ast.Node
	receiver  *ast.Node
	name      *ast.Node
	arguments []*ast.Node
}

// memberCallOf is an expression as a member call, and nil where it is anything else or spreads an argument, which
// hides how many it is given.
func memberCallOf(expression *ast.Node) *memberCall {
	call := ast.SkipParentheses(expression)
	if call.Kind != ast.KindCallExpression {
		return nil
	}
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return nil
	}
	var arguments []*ast.Node
	if written := call.AsCallExpression().Arguments; written != nil {
		arguments = written.Nodes
	}
	for _, argument := range arguments {
		if argument.Kind == ast.KindSpreadElement {
			return nil
		}
	}
	return &memberCall{call: call, receiver: callee.Expression(), name: callee.Name(), arguments: arguments}
}

// isJsonCall says whether a call is one of members off nexus's `Json`. The member's name is compared first, so the
// checker is asked only about a call that could be one.
func (judgment *schemaSerializationJudgment) isJsonCall(called *memberCall, members map[string]bool) bool {
	if called == nil || !members[called.name.Text()] || !judgment.programIsJudged() {
		return false
	}
	receiver := ast.SkipParentheses(called.receiver)
	if receiver.Kind == ast.KindPropertyAccessExpression {
		// Json read off a namespace import of its module.
		receiver = receiver.Name()
	}
	if receiver.Kind != ast.KindIdentifier {
		return false
	}
	typeChecker := judgment.ruleContext.TypeChecker
	symbol := typeChecker.GetSymbolAtLocation(receiver)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	return symbol != nil && symbol == judgment.jsonSymbol
}

// isSchemaCall says whether a call is of a schema's member: every declaration its name resolves to, one for each part
// of a union, is the one SchemaInterface or BaseSchema declares, or overrides it.
func (judgment *schemaSerializationJudgment) isSchemaCall(called *memberCall, member string) bool {
	if called == nil || called.name.Text() != member || !judgment.programIsJudged() {
		return false
	}
	symbol := judgment.ruleContext.TypeChecker.GetSymbolAtLocation(called.name)
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if !judgment.isSchemaMember(declaration) {
			return false
		}
	}
	return true
}

// isSchemaMember says whether a declaration is one of nexus's schemas' `encode` and `decode`, or overrides one.
func (judgment *schemaSerializationJudgment) isSchemaMember(declaration *ast.Node) bool {
	if judgment.schemaMembers[declaration] {
		return true
	}
	overridden := type_checking.OverriddenMembers(judgment.ruleContext.TypeChecker, declaration,
		func(*ast.Node) bool { return true })
	for _, member := range overridden {
		if judgment.schemaMembers[member] {
			return true
		}
	}
	return false
}

// receiverHas says whether the schema a call is made on has a member.
func (judgment *schemaSerializationJudgment) receiverHas(called *memberCall, member string) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	receiverType := typeChecker.GetNonNullableType(typeChecker.GetTypeAtLocation(called.receiver))
	return typeChecker.GetPropertyOfType(receiverType, member) != nil
}

// checkCall judges a call as either half of a crossing: `Json`'s write of what a schema encoded, or a schema's decode
// of what `Json` read.
func (judgment *schemaSerializationJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return
	}
	name := callee.Name().Text()
	if schemaSerializationWrites[name] {
		judgment.checkWrite(node)
	}
	if name == schemaSerializationDecode {
		judgment.checkRead(node)
	}
}

// checkWrite reports `Json.encode(schema.encode(value))`, unless its site handles a value with no JSON text itself.
func (judgment *schemaSerializationJudgment) checkWrite(node *ast.Node) {
	written := memberCallOf(node)
	if written == nil || len(written.arguments) != 1 {
		// A replacer or an indent is one the helper doesn't take.
		return
	}
	encoded := memberCallOf(written.arguments[0])
	if encoded == nil || len(encoded.arguments) != 1 || !judgment.isSchemaCall(encoded, schemaSerializationEncode) ||
		!judgment.isJsonCall(written, schemaSerializationWrites) || judgment.handlesMissingText(node) {
		return
	}
	ruleContext := judgment.ruleContext
	if !judgment.receiverHas(encoded, schemaSerializationSerialize) {
		ruleContext.Note("no fix: the schema has no " + schemaSerializationSerialize)
		ruleContext.ReportNode(node, schemaSerializationSaid(schemaSerializationWriteMessage, capabilityMessageNone))
		return
	}
	message := schemaSerializationSaid(schemaSerializationWriteMessage, capabilityMessageMember)
	receiverText, valueText := ruleContext.NodeText(encoded.receiver), ruleContext.NodeText(encoded.arguments[0])
	if !judgment.canRewrite(written, encoded) || !judgment.keepsComments(
		rule.TokenRange(ruleContext.SourceFile, node).Pos(), node.End(), encoded.receiver, encoded.arguments[0]) {
		ruleContext.ReportNode(node, message)
		return
	}
	call := receiverText + "." + schemaSerializationSerialize
	edit := ruleContext.ReplaceNode(node, call+"("+valueText+")")
	typeChecker := ruleContext.TypeChecker
	if !alwaysHasJsonText(typeChecker, typeChecker.GetTypeAtLocation(encoded.arguments[0])) {
		ruleContext.ReportNodeWithSuggestions(node, message, rule.Suggestion{
			Message: rule.Message{
				Id:          schemaSerializationMissingText.Id,
				Description: schemaSerializationMissingText.Render(map[string]string{"call": call}),
			},
			Fixes: []rule.Fix{edit},
		})
		return
	}
	reportReplacement(ruleContext, judgment.program, node, message, edit, call,
		memberReturnTypes(typeChecker, typeChecker.GetTypeAtLocation(encoded.receiver), schemaSerializationSerialize),
		schemaSerializationReplacements)
}

// canRewrite says whether an edit may write one call of the schema's over the two of a crossing: each is one the
// program's objects have, and neither is optional, since `schema?.encode(value)` may never run. It notes the reason
// where it may not.
func (judgment *schemaSerializationJudgment) canRewrite(jsonCall *memberCall, schemaCall *memberCall) bool {
	if !judgment.json.hasMembers(jsonCall.name.Text()) {
		judgment.ruleContext.Note("no fix: Json has no " + jsonCall.name.Text())
		return false
	}
	if ast.IsOptionalChain(jsonCall.call) || ast.IsOptionalChain(schemaCall.call) {
		judgment.ruleContext.Note("no fix: an optional call")
		return false
	}
	return true
}

// keepsComments says whether every comment from one position to another sits inside one of the nodes an edit of that
// span keeps, and notes it where one doesn't.
func (judgment *schemaSerializationJudgment) keepsComments(from int, to int, kept ...*ast.Node) bool {
	for _, comment := range comments.ForFile(judgment.ruleContext) {
		if comment.Range.Pos() < from || comment.Range.End() > to {
			continue
		}
		isKept := false
		for _, node := range kept {
			keptRange := rule.TokenRange(judgment.ruleContext.SourceFile, node)
			isKept = isKept || comment.Range.Pos() >= keptRange.Pos() && comment.Range.End() <= keptRange.End()
		}
		if !isKept {
			judgment.ruleContext.Note("no fix: a comment inside the crossing")
			return false
		}
	}
	return true
}

// checkCast reports a cast of what `Json` read to any type but `unknown`, which claims nothing. A cast through
// `unknown`, `Json.decodeOrThrow(text) as unknown as OrderType`, is the outer cast's.
func (judgment *schemaSerializationJudgment) checkCast(node *ast.Node) {
	if ast.IsConstTypeReference(node.Type()) || judgment.castsToUnknown(node) {
		return
	}
	read := ast.SkipParentheses(node.Expression())
	for (read.Kind == ast.KindAsExpression || read.Kind == ast.KindTypeAssertionExpression) &&
		judgment.castsToUnknown(read) {
		read = ast.SkipParentheses(read.Expression())
	}
	if !judgment.isJsonRead(memberCallOf(read)) && judgment.jsonReadHeldBy(read) == nil {
		return
	}
	way := capabilityMessageNone
	for _, schemaType := range judgment.schemaTypes {
		if judgment.ruleContext.TypeChecker.GetPropertyOfType(schemaType, schemaSerializationDeserialize) != nil {
			way = capabilityMessageMember
		}
	}
	judgment.ruleContext.ReportNode(node, schemaSerializationSaid(schemaSerializationCastMessage, way))
}

// castsToUnknown says whether a cast is to `unknown`.
func (judgment *schemaSerializationJudgment) castsToUnknown(cast *ast.Node) bool {
	return type_checking.IsTypeUnknownType(
		checker.CheckerGetTypeFromTypeNode(judgment.ruleContext.TypeChecker, cast.Type()))
}

// isJsonRead says whether a call is either of `Json`'s reads given no schema: the text, and the name its failure gives
// the input where one is written.
func (judgment *schemaSerializationJudgment) isJsonRead(called *memberCall) bool {
	return judgment.isPlainRead(called, schemaSerializationReads) ||
		judgment.isPlainRead(called, schemaSerializationReadsOrThrow)
}

// isPlainRead says whether a call is one of members off `Json` given no schema. One given a schema has checked its
// value already.
func (judgment *schemaSerializationJudgment) isPlainRead(called *memberCall, members map[string]bool) bool {
	return called != nil && len(called.arguments) >= 1 && len(called.arguments) <= 2 &&
		judgment.isJsonCall(called, members)
}

// alwaysHasJsonText says whether every value of a type has JSON text once a schema encodes it: a primitive but
// undefined and a symbol, or an object that can't be a function and whose toJSON, where it has one, answers such a
// value. `any`, `unknown`, `object`, `{}` and a type parameter may be anything, so they don't.
func alwaysHasJsonText(typeChecker *checker.Checker, valueType *checker.Type) bool {
	if valueType == nil {
		return false
	}
	for _, part := range type_checking.UnionTypeParts(valueType) {
		if !partAlwaysHasJsonText(typeChecker, part) {
			return false
		}
	}
	return true
}

// textedPrimitives are the primitives JSON always has text for, and bigint, which both the pair and the helper throw
// for.
const textedPrimitives = checker.TypeFlagsNull | checker.TypeFlagsStringLike | checker.TypeFlagsNumberLike |
	checker.TypeFlagsBooleanLike | checker.TypeFlagsBigIntLike

// partAlwaysHasJsonText is alwaysHasJsonText for one part of a union.
func partAlwaysHasJsonText(typeChecker *checker.Checker, part *checker.Type) bool {
	if part.Flags()&textedPrimitives != 0 {
		return true
	}
	// A branded string joins a string and an object. A type parameter joined to an object may still be a function.
	for _, joined := range type_checking.IntersectionTypeParts(part) {
		if joined.Flags()&(textedPrimitives|checker.TypeFlagsObject) == 0 {
			return false
		}
	}
	if len(typeChecker.GetSignaturesOfType(part, checker.SignatureKindCall)) > 0 ||
		len(typeChecker.GetSignaturesOfType(part, checker.SignatureKindConstruct)) > 0 ||
		len(typeChecker.GetPropertiesOfType(part)) == 0 && len(typeChecker.GetIndexInfosOfType(part)) == 0 {
		return false
	}
	for _, written := range memberReturnTypes(typeChecker, part, "toJSON") {
		if written == part || !alwaysHasJsonText(typeChecker, written) {
			return false
		}
	}
	return true
}
