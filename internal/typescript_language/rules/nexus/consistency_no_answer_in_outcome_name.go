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

// The rule's two messages, one for a name that holds an outcome and one for a function that returns one, whose wording
// lives in `policy/messages/typescript/consistency-no-answer-in-outcome-name.json`.
var (
	answerNameValueText    = policy.MessageOf("nexus/consistency-no-answer-in-outcome-name", "valueNamedAnswer")
	answerNameFunctionText = policy.MessageOf("nexus/consistency-no-answer-in-outcome-name", "functionNamedAnswer")
)

// answerNameWords are the forms of the word the rule judges, each a whole word of a name, so `unanswered` is none.
var answerNameWords = map[string]bool{"answer": true, "answers": true, "answered": true, "answering": true}

// ConsistencyNoAnswerInOutcomeName refuses `answer` in the name of a value that is what a transport's request came back
// as (#yj78rfq). A request is responded to and returns; a form, a ticket or a prompt is answered.
//
//	valid:   const response = await order.request()
//	valid:   const answer = sent.value                    (a success's output, a form's answer)
//	valid:   interface TicketInterface { answer: string }
//	valid:   function onAnswer(outcome: ApiOutcomeType): void
//	invalid: const answer = await order.request()
//	invalid: const answered = await fetch(url)
//	invalid: outcomes.every((answer) => answer.outcome === 'Success')
//	invalid: interface CallInterface { lastAnswer?: HttpServerResponseInterface }
//	invalid: function answerFrom(body: string): Response
//
// The word alone can't say which meaning a name has, so the type decides (transportOutcomeTypes): the value's type
// carries Nexus's TransportOutcomeInterface, or is the platform's Response. A union that is an outcome only in some of
// its members is neither, and what an outcome holds, `sent.value`, is not marked, so it is named for what it is.
//
// What is judged is a declaration of our own: a variable, a parameter, a renaming or array binding, a property, a
// private field, an accessor, a key of an object literal, and a function or a method. A name whose type is a function
// is judged by what that function returns, and never by what it takes, so a callback handed an outcome is judged by its
// own name's type. A function with overloads is judged once, at its first declaration in the file. A destructured
// `{ answer }` takes the member's name, which is judged where the member is declared.
//
// Whose a name is, it never decides itself: it asks the judgment the boolean and word rules ask
// (declared_name_ownership.go), so a member a library or lib declares, one an External type declares, and a key or a
// member such a declaration gives are left to it. Of that judgment it asks only the half before the vocabulary. The
// other half reads a schema's keys and an interface's own name, and neither is ever an outcome. A name that only
// repeats one of ours declared elsewhere is judged there, once, and a key only an index signature gives names an entry
// (declared_name_repeats.go).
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
		outcomeTypes := newTransportOutcomeTypes(ruleContext, ruleContext.Program)
		judge := func(node *ast.Node) {
			// Cheapest first: nearly every name stops at its words, so most declarations cost the checker nothing.
			name := declaredNameText(node)
			if !saysAnswer(name) || !(declaresHeldValue(node) || declaresFunction(node)) {
				return
			}
			// A quoted key no identifier could spell, `'x-answer'`, names something outside the language.
			if node.Kind == ast.KindStringLiteral && !scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
				return
			}
			if _, declared := ownership.declares(node, name); !declared {
				return
			}
			text := answerNameValueText
			if nameType := declaredNameType(ruleContext, node); !outcomeTypes.isOutcome(nameType) {
				if !outcomeTypes.returnsOutcome(nameType) {
					return
				}
				text = answerNameFunctionText
			}
			if repeatsJudgedDeclaration(ruleContext, node) || namesRecordEntry(ruleContext, node) {
				return
			}
			ruleContext.ReportRange(rule.TokenRange(ruleContext.SourceFile, node), rule.Message{
				Id:          text.Id,
				Description: text.Render(map[string]string{"name": name}),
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

// declaresFunction reports whether node is the name of a function or a method, the first of its declarations in this
// file where it has overloads, so each is judged once.
func declaresFunction(node *ast.Node) bool {
	declaration := node.Parent
	if declaration.Kind == ast.KindComputedPropertyName {
		declaration = declaration.Parent
	}
	switch declaration.Kind {
	case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindMethodDeclaration, ast.KindMethodSignature:
	default:
		return false
	}
	symbol := declaration.Symbol()
	if symbol == nil {
		return false
	}
	sourceFile := ast.GetSourceFileOfNode(declaration)
	for _, other := range symbol.Declarations() {
		if ast.IsFunctionLike(other) && ast.GetSourceFileOfNode(other) == sourceFile {
			return other == declaration
		}
	}
	return false
}
