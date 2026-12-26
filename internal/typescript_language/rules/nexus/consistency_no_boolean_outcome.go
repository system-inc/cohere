package nexus

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// roleSuffixes are stripped from a declaration name so the suggestion reads right:
// OrderPlacementResultInterface suggests OrderPlacement, and SaveOutput and SaveOutputSchema suggest Save.
var roleSuffixes = regexp.MustCompile(`(Interface|Type|Result|Outcome|Response|Properties|Output|Schema)+$`)

// ConsistencyNoBooleanOutcomeOptions exempts declarations by exact name.
type ConsistencyNoBooleanOutcomeOptions struct {
	AllowedTypeNames []string `json:"allowedTypeNames"`
}

// The rule's messages, for a flag beside what it is about and for a flag that is all a result says, whose wording lives
// in `policy/messages/consistency-no-boolean-outcome.json`. Either suggests a name where there is one to make, and the
// first ends on how a state is named, where the shape may be one.
var (
	booleanOutcomeText     = policy.MessageOf("nexus/consistency-no-boolean-outcome", "booleanOutcomeType")
	outcomeNamed           = booleanOutcomeText.Option("suggestion", "named")
	outcomeUnnamed         = booleanOutcomeText.Option("suggestion", "none")
	outcomeNamedForState   = booleanOutcomeText.Option("state", "named")
	outcomeTypedForState   = booleanOutcomeText.Option("state", "unnamed")
	outcomeNoState         = booleanOutcomeText.Option("state", "none")
	loneBooleanOutcomeText = policy.MessageOf("nexus/consistency-no-boolean-outcome", "loneBooleanOutcome")
	loneOutcomeNamed       = loneBooleanOutcomeText.Option("suggestion", "named")
	loneOutcomeUnnamed     = loneBooleanOutcomeText.Option("suggestion", "none")
)

// messageBooleanOutcome is the message an outcome earns.
func messageBooleanOutcome(outcome *booleanOutcome) rule.Message {
	values := map[string]string{
		"flagName":    booleanOutcomeMemberName(outcome.flag),
		"declaration": outcome.place.declaration,
	}
	suggestion, loneSuggestion := outcomeUnnamed, loneOutcomeUnnamed
	if suggested := suggestedOutcomeName(outcome.place); suggested != "" {
		values["suggested"] = suggested
		suggestion, loneSuggestion = outcomeNamed, loneOutcomeNamed
	}
	if outcome.isLone {
		return rule.Message{
			Id:          loneBooleanOutcomeText.Id,
			Description: loneBooleanOutcomeText.Render(values, loneSuggestion),
		}
	}
	state := outcomeNoState
	switch {
	case outcome.place.nameKind != booleanOutcomeNameNone:
	case outcome.place.isDeclared:
		state = outcomeNamedForState
		values["name"] = outcome.place.name
	case outcome.place.isPromised:
		// What a job's status or a stored setting is now may have to be waited for.
		state = outcomeTypedForState
	}
	return rule.Message{
		Id:          "booleanOutcome",
		Description: booleanOutcomeText.Render(values, state, suggestion),
	}
}

// suggestedOutcomeName is the name a message suggests, made from a type's, a schema's or a function's:
// `SaveOutcomeType`, or `SaveOutcomeSchema` for a const that holds a schema. It is empty when the name leaves nothing
// to make one from, and when it is the very name suggested.
func suggestedOutcomeName(place booleanOutcomePlace) string {
	base := roleSuffixes.ReplaceAllString(strings.TrimLeft(place.subject, "_#"), "")
	if base == "" {
		return ""
	}
	suggested := base + "OutcomeSchema"
	if !place.isSchema {
		// A function's name opens in lower case, and the type suggested from it doesn't.
		first, size := utf8.DecodeRuneInString(base)
		suggested = string(unicode.ToUpper(first)) + base[size:] + "OutcomeType"
	}
	if suggested == place.subject {
		return ""
	}
	return suggested
}

// ConsistencyNoBooleanOutcome flags a result shape that reports how an operation turned out with a
// boolean flag, paired with an error or value field or all alone.
//
//	valid:   type PostOutcomeType = { outcome: 'Found'; value: PostView } | { outcome: 'NotFound' }
//	valid:   interface ToggleState { isVisible: boolean }
//	valid:   interface Job { id: string; hasFailed: boolean; errorMessage: string }   (a job, and how it stands)
//	valid:   interface FailedJob extends Job { hasFailed: boolean; errorMessage: string }
//	valid:   interface Upload { hasFailed: boolean; errorMessage?: string; retry(): void }
//	valid:   interface JobChanges { hasFailed?: boolean; errorMessage?: string }
//	valid:   interface Toast { isError: boolean; message: string }
//	valid:   interface UploadState { hasFailed: boolean; errorMessage: string }
//	valid:   interface CheckoutContextValue { hasFailed: boolean; errorMessage?: string }
//	valid:   function selectUpload(store: Store): { hasFailed: boolean; errorMessage?: string }
//	valid:   interface BoundaryState { hasError: boolean; error: Error }
//	invalid: interface LookupResult { success: boolean; error: string }
//	invalid: interface LookupReply { isSuccessful: boolean; errorMessage?: string }
//	invalid: interface OrderReply { isSuccessful: boolean; orderId?: string; errorMessage?: string }
//	invalid: interface ApiReply { success: boolean; code: number; message: string }
//	invalid: Schema.output({ isSuccessful: Schema.boolean() })
//	invalid: function save(): Promise<{ isSuccessful: boolean }>
//
// A boolean collapses every way an operation can turn out into one bit. "Not shaped like a code at
// all" and "shaped like one, but no such code exists" are different facts a caller usually wants to
// act on. A named member set also stops framing ordinary answers as failures: a lookup that finds
// nothing is an answer, not a fault.
//
// # The names
//
// A flag and what sits beside it are read by their words (boolean_outcome_words.go), so a flag is known however its
// owner asks the question, which nexus/consistency-require-boolean-name has them do. A flag is success, succeeded,
// successful, ok or failed alone, one of those or error or failure after is or was, succeeded or failed after has, and
// succeed or fail after did. Its companion is error, errors, message, value, result, reason or data, a name ending in
// error or errors, or what an error or a failure tells, `errorMessage`, `failureReason`, `errorCode`. A field that
// holds a function or a boolean is no companion, since `clearError` and `showErrors` hold nothing that came back.
// isError and wasError need one that says what went wrong: beside a message, a value, a result or data they say how to
// draw or read what those hold, as a toast's or a text field's does. Where the shape is all something answers they say
// how that went, and take any companion. Only a bare `boolean` is a flag: a literal
// `success: true` is an arm of a union that is told apart already.
//
// # Where it looks
//
// An interface, an alias of a bare type literal, a type literal that a function's written return type promises, alone
// or beside undefined or null, and the fields written in a call of Nexus's `Schema.output`
// (boolean_outcome_reader.go). A flag beside a companion is reported in each. A flag that is all the shape holds is
// reported where the shape is all something answers: a return type, an output, and a type whose name ends in Result or
// Outcome. Anywhere else a lone flag is ordinary state.
//
// What a function answers at once isn't read, since a selector, a reducer, a hook or a store's snapshot says what
// something is now in the very shape an operation says how it went. What it promises was waited for, so it is an
// operation's. A literal inside a field or a parameter, a return type nobody wrote, the name of a type a function
// returns, a list of results, and fields handed to `Schema.output` by name or added by a merge are not read. So a
// test's double is best typed from what it stands in for, `Promise<Pick<Response, 'ok'>>`.
//
// # What is left alone
//
// The exemptions are what make it usable. A field that is neither a flag nor a companion and is always there, no `?`
// and no undefined or null in its type, says the shape describes a thing: a result holds nothing for sure beside how it
// went, so what it found or made is optional. A method and an accessor are fields like any other, and one that can't be
// read, a schema's spread among them, counts as always there. So does a type's own call or `new`. A code and a
// statusCode say nothing of it, since an API's envelope sends them whichever way a request went, and neither do
// messages beside errors. An interface is asked of every piece it is declared in and of what it inherits, and one that
// extends a type that can't be resolved is left alone (boolean_outcome_field.go).
//
// A type whose name ends in Result or Outcome says what it is, so this isn't asked of it. A name ending in State,
// Context, ContextValue, Properties or Props says the shape is what something is now, or what to render. Each name is
// read before its Interface, Type or OutputSchema. A type whose name opens with Use, `UseUploadResult`, is what a React
// hook answers, read each time its component renders, but for a use case's. A type whose every field may be left out is
// a change to something or a filter for it, unless its name says Result or Outcome.
//
// A declaration carrying TanStack Query's field names is the shape Structure's older read and write hooks keep for
// their callers, so its naming is not decided here; that skip retires when those hooks leave. isSuccess and isError
// together describe one settled state from two sides, which is that same TanStack shape rather than an envelope.
//
// A shape someone outside the project decides is declared under a name that says so, and that name is
// the escape: a type named `...ExternalType`, `...ExternalInterface` or `...ExternalKindType`, and a const
// `...ExternalSchema` (rule.IsExternalContractMember), is left alone. The rule keeps no list of third-party shapes of
// its own, so a type of the project's own that happens to carry a wire envelope's fields is still reported, and is
// renamed External when it really is that envelope:
//
//	valid:   interface CloudflareEnvelopeExternalInterface { success: boolean; errors: unknown[]; result: unknown }
//	invalid: interface CloudflareEnvelope { success: boolean; errors: unknown[]; result: unknown }
//
// A declaration file the project writes is judged like any other.
//
// An interface that a class implements can't become a union: there the outcome goes into a field of its own.
//
// The checker is asked only for Nexus's builder, the library's Promise and what a shape's fields hold, and only of a
// shape that holds a flag's name. Without one, interfaces and aliases are still judged, each by the members it is
// written with and their types as written.
//
// No fix. Naming the ways an operation can turn out is the judgment the pattern exists for.
var ConsistencyNoBooleanOutcome = rule.Rule[ConsistencyNoBooleanOutcomeOptions]{
	Name:             "nexus/consistency-no-boolean-outcome",
	NeedsTypeChecker: true,
	// Nexus's builder is told by where the program's `paths` map its module, a compiler option, and Promise by being
	// the default library's. No file is looked up by name, so there is no program fingerprint.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,
	TypeReach:    rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[ConsistencyNoBooleanOutcomeOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		allowedTypeNames := map[string]bool{}
		if settings, hasSettings := options.Read(); hasSettings {
			for _, name := range settings.AllowedTypeNames {
				allowedTypeNames[name] = true
			}
		}

		var fields *schemaFieldReader
		if ruleContext.TypeChecker != nil {
			fields = newSchemaFieldReader(ruleContext.Program, ruleContext.TypeChecker)
		}
		report := func(shape *ast.Node) {
			outcome := booleanOutcomeOf(ruleContext.Program, fields, shape)
			if outcome == nil || (outcome.place.name != "" && allowedTypeNames[outcome.place.name]) {
				return
			}
			ruleContext.ReportNode(outcome.flag, messageBooleanOutcome(outcome))
		}

		return rule.Listeners{
			ast.KindInterfaceDeclaration:    report,
			ast.KindTypeLiteral:             report,
			ast.KindObjectLiteralExpression: report,
		}
	},
}
