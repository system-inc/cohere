package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/scope"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// How nexus/correctness-require-schema-serialization follows a value through one const: a read's outcome to the test of
// it and the schema's decode, and a write's text to where its site handles there being none.

// The members of a read's outcome, `Json`'s and a schema's alike, and the word each gives a failure and a success.
const (
	outcomeMember        = "outcome"
	outcomeValueMember   = "value"
	outcomeMessageMember = "message"
)

var (
	jsonOutcomeWords   = outcomeWords{failure: "Invalid", success: "Decoded"}
	schemaOutcomeWords = outcomeWords{failure: "Failure", success: "Success"}
)

// failuresNotShownAlike is the note on a read left alone because the rule can't show that its code answers text that
// isn't JSON and a value of the wrong shape the same way.
const failuresNotShownAlike = "left alone: bad JSON and a wrong shape aren't shown to get one answer"

// outcomeWords are the two words an outcome says how it went with.
type outcomeWords struct {
	failure string
	success string
}

// schemaSerializationRead is what `Json` read on its way to a schema's decode: the read, the const that holds it, nil
// where the decode takes it directly, and the one test of its outcome, nil for a read that throws.
type schemaSerializationRead struct {
	jsonCall *memberCall
	held     *heldConst
	tested   *outcomeTest
}

// outcomeTest is one test of an outcome: the `if` or the conditional that makes it, and what that does with a failure,
// nil for an `if` that goes on to whatever follows it.
type outcomeTest struct {
	holder  *ast.Node
	failure *ast.Node
}

// checkRead reports a schema's decode of what `Json` read, unless a deserialize can't stand in for the two.
func (judgment *schemaSerializationJudgment) checkRead(node *ast.Node) {
	decoded := memberCallOf(node)
	if decoded == nil || len(decoded.arguments) < 1 || len(decoded.arguments) > 2 ||
		!judgment.isSchemaCall(decoded, schemaSerializationDecode) {
		return
	}
	read := judgment.readHandedTo(decoded)
	if read == nil {
		return
	}
	ruleContext := judgment.ruleContext
	if !judgment.receiverHas(decoded, schemaSerializationDeserialize) {
		ruleContext.Note("no fix: the schema has no " + schemaSerializationDeserialize)
		ruleContext.ReportNode(node, schemaSerializationSaid(schemaSerializationReadMessage, capabilityMessageNone))
		return
	}
	if !judgment.deserializeTakes(decoded, len(decoded.arguments)) {
		return
	}
	message := schemaSerializationSaid(schemaSerializationReadMessage, capabilityMessageMember)
	call := ruleContext.NodeText(decoded.receiver) + "." + schemaSerializationDeserialize
	edit, isWritable := judgment.readEdit(node, decoded, read, call)
	if !isWritable {
		ruleContext.ReportNode(node, message)
		return
	}
	changed := schemaSerializationReadOutcome
	if read.tested == nil {
		changed = schemaSerializationReadThrow
	}
	ruleContext.ReportNodeWithSuggestions(node, message, rule.Suggestion{
		Message: rule.Message{Id: changed.Id, Description: changed.Render(map[string]string{"call": call})},
		Fixes:   []rule.Fix{edit},
	})
}

// deserializeTakes says whether the schema's deserialize takes as many arguments as its decode was given, the text
// standing where the value did.
func (judgment *schemaSerializationJudgment) deserializeTakes(decoded *memberCall, count int) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	receiverType := typeChecker.GetNonNullableType(typeChecker.GetTypeAtLocation(decoded.receiver))
	member := typeChecker.GetTypeOfSymbol(typeChecker.GetPropertyOfType(receiverType, schemaSerializationDeserialize))
	for _, signature := range typeChecker.GetSignaturesOfType(member, checker.SignatureKindCall) {
		if len(signature.Parameters()) >= count {
			return true
		}
	}
	return false
}

// readHandedTo is the read whose value a schema's decode takes, and nil where it takes anything else, or a value the
// code still needs once the schema has read it.
func (judgment *schemaSerializationJudgment) readHandedTo(decoded *memberCall) *schemaSerializationRead {
	value := ast.SkipParentheses(decoded.arguments[0])
	if called := memberCallOf(value); judgment.isPlainRead(called, schemaSerializationReadsOrThrow) {
		return judgment.throwingRead(decoded.call, &schemaSerializationRead{jsonCall: called})
	}
	held := judgment.jsonReadHeldBy(value)
	if held == nil || held.isExported() {
		return nil
	}
	read := &schemaSerializationRead{jsonCall: memberCallOf(held.initializer), held: held}
	uses := held.uses(judgment.ruleContext)
	if value.Kind == ast.KindIdentifier {
		if len(uses) != 1 || !schemaSerializationReadsOrThrow[read.jsonCall.name.Text()] {
			return nil
		}
		return judgment.throwingRead(decoded.call, read)
	}
	for _, use := range uses {
		access := use.Parent
		if access.Kind != ast.KindPropertyAccessExpression || access.Expression() != use {
			return nil
		}
		switch access.Name().Text() {
		case outcomeMessageMember:
		case outcomeValueMember:
			if access != value {
				return nil
			}
		case outcomeMember:
			tested := outcomeTestOf(access, jsonOutcomeWords)
			if tested == nil || read.tested != nil {
				judgment.ruleContext.Note(failuresNotShownAlike)
				return nil
			}
			read.tested = tested
		default:
			return nil
		}
	}
	if read.tested == nil {
		return nil
	}
	if !judgment.answersFailuresAlike(decoded.call, read) {
		judgment.ruleContext.Note(failuresNotShownAlike)
		return nil
	}
	return read
}

// throwingRead is a read that throws for text that isn't JSON, and nil, which it notes, where the code reads the
// outcome of the schema's decode for anything but to throw as well. Bad text then stops the code and a wrong shape
// doesn't, and that difference is information a deserialize would lose. A result returned, handed on whole or never
// tested shows no such difference.
func (judgment *schemaSerializationJudgment) throwingRead(
	decodeCall *ast.Node,
	read *schemaSerializationRead,
) *schemaSerializationRead {
	for _, access := range judgment.outcomeReads(decodeCall) {
		tested := outcomeTestOf(access, schemaOutcomeWords)
		if tested == nil || !throws(failureStatement(tested)) {
			judgment.ruleContext.Note(failuresNotShownAlike)
			return nil
		}
	}
	return read
}

// outcomeReads are the reads of the outcome a schema's decode answers, off the call itself or off the const holding it.
func (judgment *schemaSerializationJudgment) outcomeReads(decodeCall *ast.Node) []*ast.Node {
	holder := ast.WalkUpParenthesizedExpressions(decodeCall.Parent)
	if isOutcomeRead(holder) {
		return []*ast.Node{holder}
	}
	if holder.Kind != ast.KindVariableDeclaration {
		return nil
	}
	result := heldConstDeclaredBy(holder.Symbol(), holder)
	if result == nil {
		return nil
	}
	var reads []*ast.Node
	for _, use := range result.uses(judgment.ruleContext) {
		if isOutcomeRead(use.Parent) {
			reads = append(reads, use.Parent)
		}
	}
	return reads
}

// isOutcomeRead says whether a node reads a member named outcome.
func isOutcomeRead(node *ast.Node) bool {
	return node.Kind == ast.KindPropertyAccessExpression && node.Name().Text() == outcomeMember
}

// throws says whether what a test does with a failure always throws: it is a throw, or a block that only declares and
// calls before its last statement throws.
func throws(statement *ast.Node) bool {
	if statement == nil || statement.Kind == ast.KindThrowStatement {
		return statement != nil
	}
	if statement.Kind != ast.KindBlock || len(statement.Statements()) == 0 {
		return false
	}
	statements := statement.Statements()
	for _, before := range statements[:len(statements)-1] {
		if before.Kind != ast.KindExpressionStatement && before.Kind != ast.KindVariableStatement {
			return false
		}
	}
	return throws(statements[len(statements)-1])
}

// jsonReadHeldBy is the const holding what a value was read from, where one of `Json`'s reads is what it holds: the
// const itself, or the const whose `value` it is. Nil for any other value.
func (judgment *schemaSerializationJudgment) jsonReadHeldBy(value *ast.Node) *heldConst {
	holder := value
	if value.Kind == ast.KindPropertyAccessExpression && value.Name().Text() == outcomeValueMember {
		holder = ast.SkipParentheses(value.Expression())
	}
	held := heldConstNamed(judgment.ruleContext, holder)
	if held == nil || !judgment.isJsonRead(memberCallOf(held.initializer)) {
		return nil
	}
	return held
}

// outcomeTestOf is the test an outcome is read for: compared with one of its two words as the whole condition of an
// `if` or a conditional. Nil where it is read for anything else, whose failure the rule can't follow.
func outcomeTestOf(access *ast.Node, words outcomeWords) *outcomeTest {
	comparison := ast.WalkUpParenthesizedExpressions(access.Parent)
	if comparison.Kind != ast.KindBinaryExpression {
		return nil
	}
	binary := comparison.AsBinaryExpression()
	isEqual := binary.OperatorToken.Kind == ast.KindEqualsEqualsEqualsToken
	if !isEqual && binary.OperatorToken.Kind != ast.KindExclamationEqualsEqualsToken {
		return nil
	}
	word := ast.SkipParentheses(binary.Right)
	if ast.SkipParentheses(binary.Left) != access {
		word = ast.SkipParentheses(binary.Left)
	}
	if !ast.IsStringLiteralLike(word) || word.Text() != words.failure && word.Text() != words.success {
		return nil
	}
	failsWhenTrue := isEqual == (word.Text() == words.failure)
	holder := ast.WalkUpParenthesizedExpressions(comparison.Parent)
	switch holder.Kind {
	case ast.KindIfStatement:
		test := holder.AsIfStatement()
		if failsWhenTrue {
			return &outcomeTest{holder: holder, failure: test.ThenStatement}
		}
		return &outcomeTest{holder: holder, failure: test.ElseStatement}
	case ast.KindConditionalExpression:
		test := holder.AsConditionalExpression()
		if ast.SkipParentheses(test.Condition) != comparison {
			return nil
		}
		if failsWhenTrue {
			return &outcomeTest{holder: holder, failure: test.WhenTrue}
		}
		return &outcomeTest{holder: holder, failure: test.WhenFalse}
	}
	return nil
}

// answersFailuresAlike says whether the code is shown to answer text that isn't JSON as it answers a value that isn't
// the schema's. Which of the two went wrong is information: a peer that sends no JSON is broken another way than one
// that sends the wrong shape. A deserialize answers one Failure for both, so it stands in only where the code already
// keeps no difference. That is shown two ways. The code hands the schema's result on as it is and hands on the same
// schema's Failure for bad text, so its caller gets a Failure either way, whose message says which. Or a const holds
// the result, and every test of it does with a failure exactly what the test of `Json`'s does. Two answers that say one
// thing in different words, or of which one logs, are different answers.
func (judgment *schemaSerializationJudgment) answersFailuresAlike(
	decodeCall *ast.Node,
	read *schemaSerializationRead,
) bool {
	function := scope.EnclosingFunctionLike(decodeCall)
	if scope.EnclosingFunctionLike(read.tested.holder) != function {
		return false
	}
	holder := ast.WalkUpParenthesizedExpressions(decodeCall.Parent)
	if holder == read.tested.holder {
		return judgment.isFailureOf(decodeCall, read.tested.failure)
	}
	if holder.Kind == ast.KindReturnStatement {
		returned := onlyStatement(failureStatement(read.tested))
		return returned != nil && returned.Kind == ast.KindReturnStatement && returned.Expression() != nil &&
			judgment.isFailureOf(decodeCall, returned.Expression())
	}
	if holder.Kind != ast.KindVariableDeclaration {
		return false
	}
	result := heldConstDeclaredBy(holder.Symbol(), holder)
	if result == nil || result.isExported() {
		return false
	}
	answer, isTested := judgment.failureAnswer(read.tested, read.held), false
	for _, use := range result.uses(judgment.ruleContext) {
		access := use.Parent
		if access.Kind != ast.KindPropertyAccessExpression || access.Expression() != use {
			return false
		}
		if access.Name().Text() != outcomeMember {
			continue
		}
		tested := outcomeTestOf(access, schemaOutcomeWords)
		if tested == nil || answer == "" || scope.EnclosingFunctionLike(tested.holder) != function ||
			judgment.failureAnswer(tested, result) != answer {
			return false
		}
		isTested = true
	}
	return isTested
}

// isFailureOf says whether an expression is the Failure a schema's decode answers: its type is a part of the type the
// decode returns, the part whose outcome is the word for a failure.
func (judgment *schemaSerializationJudgment) isFailureOf(decodeCall *ast.Node, expression *ast.Node) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	answered := typeChecker.GetTypeAtLocation(expression)
	if !slices.Contains(type_checking.UnionTypeParts(typeChecker.GetTypeAtLocation(decodeCall)), answered) {
		return false
	}
	outcome := typeChecker.GetPropertyOfType(answered, outcomeMember)
	if outcome == nil {
		return false
	}
	word := typeChecker.GetTypeOfSymbol(outcome)
	return word.Flags()&checker.TypeFlagsStringLiteral != 0 &&
		word.AsLiteralType().Value() == schemaOutcomeWords.failure
}

// failureStatement is what a test does with a failure, which for an `if` that does nothing with one is the statement
// after it, and nil where none follows.
func failureStatement(tested *outcomeTest) *ast.Node {
	if tested.failure == nil {
		return statementAfter(tested.holder)
	}
	return tested.failure
}

// onlyStatement is a block's one statement, and anything else as it is.
func onlyStatement(statement *ast.Node) *ast.Node {
	if statement != nil && statement.Kind == ast.KindBlock && len(statement.Statements()) == 1 {
		return statement.Statements()[0]
	}
	return statement
}

// failureAnswer is what a test does with a failure, its tokens as written with the const it tests named alike in every
// test, so two that do the same read the same, and empty where nothing in its block follows the test. A returned value
// is itself, whether a statement returns it or a returned conditional does.
func (judgment *schemaSerializationJudgment) failureAnswer(tested *outcomeTest, held *heldConst) string {
	answer := onlyStatement(failureStatement(tested))
	if answer == nil {
		return ""
	}
	opening := ""
	switch {
	case answer.Kind == ast.KindReturnStatement && answer.Expression() != nil:
		answer = answer.Expression()
	case tested.holder.Kind == ast.KindIfStatement ||
		ast.WalkUpParenthesizedExpressions(tested.holder.Parent).Kind != ast.KindReturnStatement:
		opening = "not returned: "
	}
	tokens := judgment.answerTokens(answer, held.uses(judgment.ruleContext))
	return opening + strings.Join(tokens, "\x00")
}

// answerTokens are the tokens of a node, each as written but a use of the tested const, which reads the same whatever
// the const is named. The space between two tokens is left out, so layout makes no difference and a space
// inside a string does. A comment between them stays, so an answer that explains itself reads as another one.
func (judgment *schemaSerializationJudgment) answerTokens(node *ast.Node, uses []*ast.Node) []string {
	if slices.Contains(uses, node) {
		return []string{"<outcome>"}
	}
	ruleContext := judgment.ruleContext
	nodeRange := rule.TokenRange(ruleContext.SourceFile, node)
	children := correctnessNoIdenticalBranchesChildren(node)
	if len(children) == 0 {
		return []string{ruleContext.SourceFile.Text()[nodeRange.Pos():nodeRange.End()]}
	}
	tokens, from := []string{}, nodeRange.Pos()
	for _, child := range children {
		childRange := rule.TokenRange(ruleContext.SourceFile, child)
		// A name that isn't written yet, as in `[ 'failed', .message ]`, can end before the text around it starts.
		between := ruleContext.SourceFile.Text()[min(from, childRange.Pos()):childRange.Pos()]
		tokens = append(tokens, text.WhitespaceFields(between)...)
		tokens = append(tokens, judgment.answerTokens(child, uses)...)
		from = min(max(from, childRange.End()), nodeRange.End())
	}
	return append(tokens, text.WhitespaceFields(ruleContext.SourceFile.Text()[from:nodeRange.End()])...)
}

// readEdit is the edit that writes one deserialize over a read and its decode, and false where the rule offers none,
// which it notes. A read the decode takes directly is rewritten in place. One a const holds is written over the const's
// statement, the test of its outcome and the decode, so it needs the three to be statements in a row and the test to
// have no `else`, which the edit would drop. The test leaves on a failure, or the decode's value wouldn't type-check,
// and nothing after them can read the const: its value has its one use, and its message is a failure's.
func (judgment *schemaSerializationJudgment) readEdit(
	node *ast.Node,
	decoded *memberCall,
	read *schemaSerializationRead,
	call string,
) (rule.Fix, bool) {
	ruleContext := judgment.ruleContext
	kept := []*ast.Node{decoded.receiver, read.jsonCall.arguments[0]}
	written := call + "(" + ruleContext.NodeText(read.jsonCall.arguments[0])
	if len(decoded.arguments) > 1 {
		kept = append(kept, decoded.arguments[1])
		written += ", " + ruleContext.NodeText(decoded.arguments[1])
	}
	written += ")"
	if !judgment.canRewrite(read.jsonCall, decoded) {
		return rule.Fix{}, false
	}
	if read.held == nil {
		return ruleContext.ReplaceNode(node, written), judgment.keepsComments(
			rule.TokenRange(ruleContext.SourceFile, node).Pos(), node.End(), kept...)
	}
	decodeStatement := statementOfWholeValue(node)
	before := statementAfter(read.held.statement)
	if read.tested != nil && before == read.tested.holder &&
		read.tested.holder.AsIfStatement().ElseStatement == nil {
		before = statementAfter(before)
	}
	from := rule.TokenRange(ruleContext.SourceFile, read.held.statement).Pos()
	if decodeStatement == nil || before != decodeStatement || !read.held.isDeclaredAlone() {
		ruleContext.Note("no fix: the read, its test and the decode aren't three statements in a row")
		return rule.Fix{}, false
	}
	if !judgment.keepsComments(from, node.End(), kept...) {
		return rule.Fix{}, false
	}
	// What the decode's statement opens with, `return` or `const order =`, stands before the new call.
	decodeFrom := rule.TokenRange(ruleContext.SourceFile, decodeStatement).Pos()
	nodeRange := rule.TokenRange(ruleContext.SourceFile, node)
	opening := ruleContext.SourceFile.Text()[decodeFrom:nodeRange.Pos()]
	return rule.ReplaceRange(nodeRange.WithPos(from), opening+written), true
}

// statementOfWholeValue is the statement whose whole value an expression is, the one const it declares or what it
// returns, and nil where the expression is part of anything larger.
func statementOfWholeValue(expression *ast.Node) *ast.Node {
	holder := ast.WalkUpParenthesizedExpressions(expression.Parent)
	if holder.Kind == ast.KindReturnStatement {
		return holder
	}
	if holder.Kind != ast.KindVariableDeclaration {
		return nil
	}
	if result := heldConstDeclaredBy(holder.Symbol(), holder); result != nil && result.isDeclaredAlone() {
		return result.statement
	}
	return nil
}

// handlesMissingText says whether a write's site handles the value having no JSON text: it tests the text there or
// through the const that holds it, or it puts the text where a declared type admits undefined, a const's or the
// enclosing function's.
func (judgment *schemaSerializationJudgment) handlesMissingText(write *ast.Node) bool {
	if isTestedForNone(write) {
		return true
	}
	holder := ast.WalkUpParenthesizedExpressions(write.Parent)
	switch holder.Kind {
	case ast.KindVariableDeclaration:
		if holder.Type() != nil {
			return judgment.admitsUndefined(holder.Type())
		}
		held := heldConstDeclaredBy(holder.Symbol(), holder)
		return held != nil && slices.ContainsFunc(held.uses(judgment.ruleContext), isTestedForNone)
	case ast.KindReturnStatement, ast.KindArrowFunction:
		function := scope.EnclosingFunctionLike(write)
		return function != nil && function.Type() != nil && judgment.admitsUndefined(function.Type())
	}
	return false
}

// admitsUndefined says whether a written type, or what it promises, is a union holding undefined.
func (judgment *schemaSerializationJudgment) admitsUndefined(typeNode *ast.Node) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	declared := checker.CheckerGetTypeFromTypeNode(typeChecker, typeNode)
	if promised := typeChecker.GetPromisedTypeOfPromise(declared); promised != nil {
		declared = promised
	}
	for _, part := range type_checking.UnionTypeParts(declared) {
		if part.Flags()&checker.TypeFlagsUndefined != 0 {
			return true
		}
	}
	return false
}

// isTestedForNone says whether an expression is read for whether it is there at all: the left of `??`, `||` or `&&`, a
// side of a comparison with undefined or null, under `!` or `typeof`, or a whole condition.
func isTestedForNone(expression *ast.Node) bool {
	outer := expression
	for outer.Parent.Kind == ast.KindParenthesizedExpression {
		outer = outer.Parent
	}
	parent := outer.Parent
	switch parent.Kind {
	case ast.KindBinaryExpression:
		binary := parent.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindQuestionQuestionToken, ast.KindBarBarToken, ast.KindAmpersandAmpersandToken:
			return binary.Left == outer
		case ast.KindEqualsEqualsToken, ast.KindEqualsEqualsEqualsToken, ast.KindExclamationEqualsToken,
			ast.KindExclamationEqualsEqualsToken:
			other := ast.SkipParentheses(binary.Right)
			if binary.Right == outer {
				other = ast.SkipParentheses(binary.Left)
			}
			return other.Kind == ast.KindNullKeyword || other.Kind == ast.KindIdentifier && other.Text() == "undefined"
		}
	case ast.KindPrefixUnaryExpression:
		return parent.AsPrefixUnaryExpression().Operator == ast.KindExclamationToken
	case ast.KindTypeOfExpression:
		return true
	case ast.KindIfStatement:
		return parent.Expression() == outer
	case ast.KindConditionalExpression:
		return parent.AsConditionalExpression().Condition == outer
	}
	return false
}
