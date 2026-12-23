package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// answerNameText is the rule's one message, whose wording lives in
// `policy/messages/typescript/consistency-no-answer-in-outcome-name.json`.
var answerNameText = policy.MessageOf("nexus/consistency-no-answer-in-outcome-name", "valueNamedAnswer")

// answerNameWords are the forms of the word the rule judges, each a whole word of a name, so `unanswered` is none.
var answerNameWords = map[string]bool{"answer": true, "answers": true, "answered": true, "answering": true}

// ConsistencyNoAnswerInOutcomeName refuses `answer` in the name of a value that is what a transport's request came back
// as (#yj78rfq). A request is responded to and returns; a form, a ticket or a prompt is answered.
//
//	valid:   const response = await order.request()
//	valid:   const answer = sent.value                    (a success's output, a form's answer)
//	valid:   interface TicketInterface { answer: string }
//	valid:   function answerWith(time: string): Promise<ApiOutcomeType>    (a function says what it does)
//	valid:   const answer = await fetch(url)               (the platform's Response)
//	invalid: const answer = await order.request()
//	invalid: outcomes.every((answer) => answer.outcome === 'Success')
//	invalid: interface CallInterface { lastAnswer?: HttpServerResponseInterface }
//
// The word alone can't say which meaning a name has, so the type decides (transportOutcomeTypes): the value's type
// carries Nexus's TransportOutcomeInterface. A union that is an outcome only in some of its members is none, and what
// an outcome holds, `sent.value`, is not marked, so it is named for what it is.
//
// The platform's Response is not judged. It carries no marker of ours, and what a project calls one is its own word. A
// type of ours that extends it is judged when it carries the marker.
//
// What is judged is a declaration of our own that holds a value: a variable, a parameter, a renaming or array binding,
// a property, a private field, an accessor and a key of an object literal. A destructured `{ answer }` takes the
// member's name, which is judged where the member is declared.
//
// A function is not judged, nor a method, nor a name that holds one. A value's name says what it is, so its type can
// check the word, but a function's name says what it does: `answerWith(time)` answers a form's question, though a
// request's outcome comes back, and its return type can't tell that from a server answering a request.
//
// Whose a name is, it never decides itself: it asks the judgment the boolean and word rules ask
// (declared_name_ownership.go), so a member a library or lib declares, one an External type declares, and a key or a
// member such a declaration gives are left to it. Of that judgment it asks only the half before the vocabulary. The
// other half reads a schema's keys and an interface's own name, and neither is ever an outcome. A name that only
// repeats one of ours declared elsewhere is judged there, once, a member typed `CallInterface['lastAnswer']` under that
// same name among them, and a key only an index signature gives names an entry (declared_name_repeats.go).
//
// What it can't judge: a name whose type is any or unknown, and a `let` with no annotation and no initializer, whose
// type the checker reads off each later assignment rather than at its declaration. A type's own name isn't judged: it
// holds no value.
//
// No fix and no suggestion. Whether a name says what the other side sent back or how the request ended is the
// author's to say, so the message offers both words and the rule picks neither.
var ConsistencyNoAnswerInOutcomeName = rule.Rule[rule.NoOptions]{
	Name:             "nexus/consistency-no-answer-in-outcome-name",
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		// Whether a name holds an outcome is the checker's to say, so a run without one judges nothing.
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		ownership := newDeclaredNameOwnership(ruleContext, ruleContext.FilePathFromRoot())
		outcomeTypes := newTransportOutcomeTypes(ruleContext)
		judge := func(node *ast.Node) {
			// Cheapest first: nearly every name stops at its words, so most declarations cost the checker nothing.
			name := declaredNameText(node)
			if !saysAnswer(name) || !declaresHeldValue(node) {
				return
			}
			// A quoted key no identifier could spell, `'x-answer'`, names something outside the language.
			if node.Kind == ast.KindStringLiteral && !scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
				return
			}
			if _, declared := ownership.declares(node, name); !declared ||
				!outcomeTypes.isOutcome(declaredNameType(ruleContext, node)) {
				return
			}
			if repeatsJudgedDeclaration(ruleContext, ruleContext.Program, node) || namesRecordEntry(ruleContext, node) {
				return
			}
			ruleContext.ReportRange(rule.TokenRange(ruleContext.SourceFile, node), rule.Message{
				Id:          answerNameText.Id,
				Description: answerNameText.Render(map[string]string{"name": name}),
			})
		}
		return declaredNameListeners(judge)
	},
}

// declaredNameType is the type of what a name declares. A key written `['answer']` is a string to the checker where it
// is written, so its type is asked of the member it names.
func declaredNameType(ruleContext rule.Context, node *ast.Node) *checker.Type {
	if node.Parent.Kind != ast.KindComputedPropertyName {
		return ruleContext.TypeChecker.GetTypeAtLocation(node)
	}
	symbol := node.Parent.Parent.Symbol()
	if symbol == nil {
		return nil
	}
	return ruleContext.TypeChecker.GetTypeOfSymbol(symbol)
}

// saysAnswer reports whether one of a name's words, as the house splits a name, is a form of the word.
func saysAnswer(name string) bool {
	// The letters are asked before the split, which nearly every name of a program would otherwise pay for.
	if !strings.Contains(strings.ToLower(name), "answer") {
		return false
	}
	for _, word := range file_name_words.WordsOf(name) {
		if answerNameWords[strings.ToLower(word)] {
			return true
		}
	}
	return false
}
