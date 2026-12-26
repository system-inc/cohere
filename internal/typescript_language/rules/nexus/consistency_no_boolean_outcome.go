package nexus

import (
	"regexp"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// roleSuffixes are stripped from a declaration name so the suggestion reads right:
// OrderPlacementResultInterface suggests OrderPlacement, and SaveOutputSchema suggests Save.
var roleSuffixes = regexp.MustCompile(`(Interface|Type|Result|Outcome|Response|Properties|OutputSchema|Schema)+$`)

// ConsistencyNoBooleanOutcomeOptions exempts declarations by exact name.
type ConsistencyNoBooleanOutcomeOptions struct {
	AllowedTypeNames []string `json:"allowedTypeNames"`
}

// The rule's messages, for a flag beside what it is about and for a flag that is all a result says, whose wording lives
// in `policy/messages/consistency-no-boolean-outcome.json`.
var (
	booleanOutcomeText     = policy.MessageOf("nexus/consistency-no-boolean-outcome", "booleanOutcome")
	loneBooleanOutcomeText = policy.MessageOf("nexus/consistency-no-boolean-outcome", "loneBooleanOutcome")
)

// messageBooleanOutcome is the message an outcome earns.
func messageBooleanOutcome(outcome *booleanOutcome) rule.Message {
	text := booleanOutcomeText
	if outcome.isLone {
		text = loneBooleanOutcomeText
	}
	suggested := roleSuffixes.ReplaceAllString(outcome.place.subject, "")
	if suggested == "" {
		suggested = outcome.place.subject
	}
	// A function's name opens in lower case, and the type suggested from it doesn't.
	first, size := utf8.DecodeRuneInString(suggested)
	if size > 0 {
		suggested = string(unicode.ToUpper(first)) + suggested[size:]
	}
	return rule.Message{
		Id: text.Id,
		Description: text.Render(map[string]string{
			"flagName":    booleanOutcomeMemberName(outcome.flag),
			"declaration": outcome.place.declaration,
			"suggested":   suggested,
		}),
	}
}

// ConsistencyNoBooleanOutcome flags a result shape that reports how an operation turned out with a
// boolean flag, paired with an error or value field or all alone.
//
//	valid:   type PostOutcomeType = { outcome: 'Found'; value: PostView } | { outcome: 'NotFound' }
//	valid:   interface ToggleState { isVisible: boolean }
//	valid:   interface Job { id: string; hasFailed: boolean; errorMessage: string }   (a job, and how it stands)
//	valid:   interface FailedJob extends Job { hasFailed: boolean; errorMessage: string }
//	valid:   interface UploadState { hasFailed: boolean; errorMessage: string }
//	valid:   function useUpload(): { hasFailed: boolean; errorMessage?: string }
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
// error or errors, or what an error or a failure tells, `errorMessage`, `failureReason`, `errorCode`. Only a bare
// `boolean` is a flag: a literal `success: true` is an arm of a union that is told apart already.
//
// # Where it looks
//
// An interface, an alias of a bare type literal, a type literal that is a function's written return type, alone,
// beside undefined or null or in a Promise, and the fields written in a call of Nexus's `Schema.output`
// (boolean_outcome_reader.go). A flag beside a companion is reported in each. A flag that is all the shape holds is
// reported where the shape is all something answers: a return type, an output, and a type whose name ends in Result or
// Outcome. Anywhere else a lone flag is ordinary state.
//
// A literal inside a field or a parameter, a return type nobody wrote, the name of a type a function returns, a list of
// results, and fields handed to `Schema.output` by name or added by a merge are not read.
//
// # What is left alone
//
// The exemptions are what make it usable. A field that is neither a flag nor a companion and is always there, no `?`
// and no undefined or null in its type as written, says the shape describes a thing: a result holds nothing for sure
// beside how it went, so what it found or made is optional. A schema's field is optional where its type admits
// undefined or null, and one that can't be read, a spread among them, counts as always there. An interface is asked of
// the fields it inherits too, by their types, and one that extends a type that can't be resolved is left alone. A code,
// a statusCode and messages say nothing of it, since an API's envelope sends them whichever way a request went.
//
// A type whose name ends in Result or Outcome says what it is, so this isn't asked of it. A name ending in State or
// Properties says the shape is what something is now, or what to render. Each name is read before its Interface, Type
// or OutputSchema. What a React hook answers (react.IsHookName) is state too, read each time its component renders.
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
// The checker is asked only for Nexus's builder, what a schema's field holds, the library's Promise and what an
// interface inherits, and only of a shape that holds a flag's name. Without one, interfaces and aliases are still
// judged, each by its own members.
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
