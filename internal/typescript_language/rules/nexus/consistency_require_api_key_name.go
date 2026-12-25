package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/consistency-require-api-key-name.json`.
var (
	apiKeyCasingText           = apiKeyMessage("requireUpperCamelCase")
	apiKeyCasingUnspelledText  = apiKeyMessage("requireUpperCamelCaseUnspelled")
	apiKeyTwoFunctionsText     = apiKeyMessage("noTwoFunctions")
	apiKeyReadGoesOnText       = apiKeyMessage("requireNameOfWhatIsRead")
	apiKeyReadGoesOnTakenText  = apiKeyMessage("requireNameOfWhatIsReadTaken")
	apiKeyNoVerbText           = apiKeyMessage("requireVerb")
	apiKeyRunTogetherText      = apiKeyMessage("requireVerbApart")
	apiKeyOtherFormText        = apiKeyMessage("requirePlainVerb")
	apiKeyVerbLastText         = apiKeyMessage("requireVerbFirst")
	apiKeyMisspelledText       = apiKeyMessage("requireSpelledVerb")
	apiKeyMisspelledEitherText = apiKeyMessage("requireSpelledVerbEither")
)

// apiKeyMessage is one of the rule's messages by its id.
func apiKeyMessage(id string) policy.MessageHandle {
	return policy.MessageOf("nexus/consistency-require-api-key-name", id)
}

// ConsistencyRequireApiKeyName holds the keys of an Api to the names its functions are called by: every key is
// UpperCamelCase, a write's key is a verb, and a read's key is `Read`, `List`, or the thing you get (#2j6jhf3).
//
//	valid:   Api.fromEntity(OrderEntitySchema, { Read: Api.read({ ... }), Cancel: Api.write({ ... }) })
//	valid:   Api.fromEntity(OrderEntitySchema, { ReadyToPrint: Api.read({ ... }), CheckOut: Api.write({ ... }) })
//	invalid: { cancel: Api.write({ ... }) }            (Cancel)
//	invalid: { Publsh: Api.write({ ... }) }            (Publish)
//	invalid: { Thing: Api.write({ ... }) }             (no verb)
//	invalid: { AssignOrUnassign: Api.write({ ... }) }  (two functions)
//	invalid: { ReadNewest: Api.read({ ... }) }         (Newest)
//
// Nobody types an API function's name: it is worked out from the keys that lead to it, and so are its address, its
// command and its tool. A key is then the one place a slip or a word that says nothing can be caught.
//
// # What it judges
//
// Each key spelled in the object handed to Nexus's `Api.fromEntity` or `Api.group`, told by where Nexus declares them
// (apiKeysOf), an object with `as const` or `satisfies` after it too. One made elsewhere and handed over by its name
// isn't read. A write and a read are told by the value's class, the streaming kinds included, so a const of another
// file is read as one made in place. Any other value, an Api nested in this one among them, is a thing, and only its
// key's casing is judged.
//
// # A write's verb
//
// The key's first word is judged and no other, `CheckOut` by Check. It is refused only when something shows it is no
// verb (verb_words.Read): a thing, `Thing`; a slip, `Publsh`; a verb in another form, `Cancelled`; or a verb and a
// small word run together, `Checkout`. A word nobody knows passes, so a project never has to teach the rule a word, and
// so do a thing that is a verb too, `Order`, initials, `OtpSend`, and a word with a number in it, `E2eRun`. A word of
// four letters is a slip only when it is a verb's letters with two swapped, `Lsit`, since `Totp` and `Iban` are
// initials.
//
// `Or` and `And` as a word of a write's key say it is two functions. A read's key may hold one, since a thing's own
// name can: `TermsAndConditions`.
//
// # A thing whose own name opens with Read or List
//
// `ReadReceipts`, `ReadStatus` and `ListPrice` can be what a read gets, and the rule still tells them to drop their
// first word, since nothing in the key says which was meant. Name the thing by another word: `SeenReceipts`,
// `SeenStatus`, `CatalogPrice`.
//
// # One finding for a key
//
// The first mistake speaks: the casing, then an initialism in capitals, which nexus/consistency-no-uppercase-initialism
// reports and this rule leaves to it, then two functions in one, then the verb or what follows `Read`.
//
// A key that holds an abbreviation or a word we have replaced, `Msg` or `fetchOrder`, is left to the rule that reports
// it, nexus/consistency-no-abbreviated-identifier or nexus/consistency-no-replaced-word. This rule says nothing of such
// a key, even in a project that turns that rule off, so there nothing reports it.
//
// A key Nexus refuses by itself when the file loads, `XPost`, whose first word is one capital alone, is told nothing
// more, and no such key is ever suggested.
//
// # No fix
//
// Every caller spells the key, in this file and in others, so the rename is the author's.
var ConsistencyRequireApiKeyName = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-require-api-key-name",

	// What a call's callee is, and the class of each value, are the checker's.
	NeedsTypeChecker: true,

	// Whether a declaration is Nexus's is where the program's `paths` map its module, a compiler option.
	ProgramReads: rule.ReadsCompilerOptions,
	TypeReach:    rule.TypeReachContents,
	TypeReachReason: "It asks which file declares a call's callee and a value's class, and follows a class to the " +
		"one it extends, in files other than its own. Those are shapes, but no case holds it to reading nothing more.",

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return nil
		}
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				keys := apiKeysOf(ruleContext.TypeChecker, ruleContext.Program, node)
				for _, key := range keys {
					message, isMistaken := apiKeyMistake(key.text, keys, func() apiFunctionKind {
						return apiFunctionKindOf(ruleContext.TypeChecker, ruleContext.Program, key)
					})
					if isMistaken && !isApiKeyToldItsWords(key.text) {
						ruleContext.ReportNode(key.name, message)
					}
				}
			},
		}
	},
}
