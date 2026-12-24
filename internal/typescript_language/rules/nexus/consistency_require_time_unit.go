package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's five messages, whose wording lives in `policy/messages/typescript/consistency-require-time-unit.json`:
// one per kind of time a name says, one that offers both where neither the name nor its value tells which, one for a
// span often held as a count, which offers its unit beside the Duration, and one for a position read off the default
// library under a time's name.
var (
	timeUnitDurationText          = policy.MessageOf("nexus/consistency-require-time-unit", "duration")
	timeUnitInstantText           = policy.MessageOf("nexus/consistency-require-time-unit", "instant")
	timeUnitInstantOrDurationText = policy.MessageOf("nexus/consistency-require-time-unit", "instantOrDuration")
	timeUnitUnitOrDurationText    = policy.MessageOf("nexus/consistency-require-time-unit", "unitOrDuration")
	timeUnitPositionText          = policy.MessageOf("nexus/consistency-require-time-unit", "position")
)

// ConsistencyRequireTimeUnit holds the rule on numbers of time (#fq6sjh9): a time is a Duration or an
// Instant, and a bare number of time stays only where another system or storage holds it, named with its unit.
//
//	valid:   interface RetryInterface { timeoutInMilliseconds: number }
//	valid:   interface RowInterface { createdAt: Instant; updatedAt: string }
//	valid:   interface PulseInterface { heartbeat: number }   (beat is no time word)
//	valid:   function formatTime(): string                    (a function is named by its verb)
//	valid:   interface TokenExternalInterface { expires_in: number }
//	valid:   get('https://example.com', { timeout: 5 })       (the library's option)
//	invalid: interface RetryInterface { timeout: number }
//	invalid: interface RowInterface { createdAt: number }
//	invalid: interface CacheInterface { cacheTtl: NumberIntegerType }
//	invalid: function poll(interval: number): void
//	invalid: const elapsed = 5
//	invalid: const RetryFields = { timeout: Schema.number() }
//
// A name is a time by its words, read by the house's word split (file_name_words.WordsOf), so `format` and
// `heartbeat` are none and `createdAt` is one. The words are policy/TimeWords.json's: a name whose last word is at,
// time, timeout, delay, ttl, age, interval, duration or elapsed, whose last two are reset after, retry after, time
// start or time end, or whose first word is expires or elapsed. Its first word decides before its last, so
// `elapsedTime` is a span. A moment, at or expires at, is asked to be an Instant, and a span, as nearly every other
// is, a Duration: `retryAfter` and `expiresIn` are how long to wait, and `timeStart` how far into a recording a part
// of it starts. A word said of both, time or a bare expires, is offered both, since `startTime` is a moment and
// `loadTime` a span. What the declaration starts from decides before its name, where it shows which: one moment taken
// from another is a span, and Date.now() is a moment (time_value_reader.go).
//
// A name that says In and then a unit, nanoseconds through years, names its unit and is left alone, as
// `expiresInSeconds` and `ageInYears` are. A unit said without In, `millisecondsElapsed`, names none, since the house
// spells it `elapsedInMilliseconds`. An age is often a count a schema reads, a person's in years, so its finding
// offers `ageInYears` beside the Duration (the word's unitExample). A name whose initializer reads a position off the
// default library, `const insertAt = text.indexOf(marker)` or `let at = pieces.length`, is told it holds a position
// under a time's name, to be named `index` or `position`, since an At name reads as a moment.
//
// What is judged is a declaration of our own whose type the checker reads as a number: a property, a private field, a
// getter, a member of a type, a constructor's parameter property, a key of an object literal, a parameter, and a
// `const` or `let` binding, a renaming or array binding among them. A number is `number`, a number literal, or a brand
// over one, a primitive number intersected with members only the compiler sees, as NumberIntegerType is, alone or
// with undefined or null. A bigint, an enum and a union with any other type are not. A schema's field that holds a
// number, `timeout: Schema.number().optional()`, is judged as the member it declares is (schema_field_reader.go), under
// a name of its own or, taken from another field, `waitTime: RetryFields.timeout`, as the time that one's name says;
// one taken under the same name is judged at the field it is taken from. A function or a method is named by its verb
// and is not judged, nor is a destructured `{ timeout }`, whose name is the member's.
//
// Whose a name is, it never decides itself: it asks the judgment the boolean and word rules ask
// (declared_name_ownership.go), so a member a library or lib declares, one an External type or schema declares, a key
// of an External mapped type, one implementing, overriding or intersected with such a member, and a key a declared
// member types are each left to their declaration, as a library option `{ timeout: 5 }` is. A name that only repeats
// one of ours declared elsewhere, a member its base declares or a key its literal's contextual type gives, is judged
// there, once (declared_name_repeats.go). A member typed by reference, `Source['key']`, is one: under its source's name
// it is left to the source, also where TypeScript's NonNullable or an added null surrounds it, and under a time's name
// of its own it is judged as the time its source's name says, a Duration for `endTime: RetryInterface['timeout']`, or
// its own where the source's says none or could be either. A key only an index signature gives,
// `Record<string, number>`, names an entry rather than a time, and is left alone.
//
// A timer's handle is no time, though a browser's types write it a number, and a name that holds one is left alone. Its
// file says so (timer_handle_search.go): the name is given what the platform's setTimeout, setInterval,
// requestAnimationFrame or requestIdleCallback answers, a browser's, a Worker's or React Native's, it is handed to the
// function that clears one, or it is typed `ReturnType<typeof setTimeout>`. A name the file also gives a length, `5000`
// or the wait of a timer, is judged.
//
// A name that opens with a share of something is no time, whatever it ends in: percent, percentage, fraction or ratio,
// with of, within or per straight after it, as `percentWithinTimeout` and `fractionOfTime` open.
//
// A number whose unit is declared beside it is left alone (time_unit_beside.go), `interval` in
// `{ interval: number; intervalUnit: 'day' | 'month' }`: the two are one time together, and a Duration can't hold a
// month, which is no fixed length.
//
// Known limits. A handle is still reported on a member or an exported name given it in another file, on what a function
// of ours answers that its own file never clears, and on what a getter answers. A length goes unreported where a
// declaration file of the project's describes a global setTimeout of its own, whose answer is no handle.
//
// Some names often hold a length and are never read as one, since the same name with the same type as often holds
// something else: `timeLeft`, `lifetime` and `latency` a price, a count or a score, `uptime` a percentage, a name
// ending in `wait` a flag, a moment or how many are waiting, and a plural, `timeouts` or `delays`, how many there were.
// A record or a list of lengths, `pollIntervals`, is no number, and is not judged either.
//
// A type that names a unit doesn't say it for the name: `timeout: Milliseconds` is reported, since a number that stays
// says its unit in its own name, where it is read, and an alias of number takes seconds as well. A type of a few
// numbers is reported, `delay: 1 | 2 | 3`, though they may be stars, since `interval: 1 | 7 | 30` is a length of the
// same type. So is a bare name among a table's widths or a score's weights, `{ price: 0.5, time: 0.3 }`, where nothing
// says what the number is. A share that doesn't say what it is one of, `percentIdleTime`, is reported too, since
// `percentRefreshInterval` is a length and opens the same way.
//
// A member whose name opens with a capital, `RequestTimeout` in a table of HTTP's statuses, is another vocabulary's
// word and is left alone. An exported const, which the house spells with a capital, is still judged.
//
// A key no type can name is left alone too: one of a value test material, a test or any file in a `tests` folder, hands
// to a parameter typed `unknown` or `any`, or to a type parameter with no constraint, `age` in
// `JSON.stringify({ age: 25 })`, straight or by a const only ever handed over (isMadeUpTestKey).
//
// What it can't judge: a name whose type is any or unknown, since nothing says it is a number, and a `let` with no
// annotation and no initializer, whose type the checker reads off each later assignment rather than at its
// declaration.
//
// No fix. A Duration or an Instant changes every read and write of the value, across files the rule doesn't see,
// which a codemod does.
var ConsistencyRequireTimeUnit = rule.Rule[rule.NoOptions]{
	Name:             "nexus/consistency-require-time-unit",
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	TypeReach:        rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		// Whether a name is a number is the checker's to say, so a run without one judges nothing.
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		fromRoot := ruleContext.FilePathFromRoot()
		fields := newSchemaFieldReader(ruleContext.Program, ruleContext.TypeChecker)
		handles := timerHandles{
			ruleContext: ruleContext, program: ruleContext.Program, globals: newGlobalSymbols(),
		}
		return declaredTimeNameListeners(ruleContext, ruleContext.Program, fromRoot, declaredTimeName{
			saysTime: func(name string) bool {
				_, found := timeWordOfName(name)
				return found
			},
			holdsWrongType: func(node *ast.Node) bool {
				return isTimeNumberType(declaredNameType(ruleContext, node))
			},
			holdsWrongField: func(node *ast.Node) bool {
				return fields.holds(node, isTimeNumberType) && !fields.repeatsSource(node)
			},
			report: func(node *ast.Node, name string) {
				word, found := timeWordOfName(name)
				// The handle is asked last, since it may read the file's uses of the name, and nearly every name is
				// settled before.
				if !found || saysUnitBeside(ruleContext, fields, node) || handles.isNameOfOne(node) {
					return
				}
				// A member that renames the one its type is taken from holds that one's time, and so does a schema's
				// field that renames another. An ordinary key's value, `timing.elapsed`, says nothing of the key's
				// time.
				member := namedDeclaration(node)
				source, isReference := referencedMemberName(ruleContext.Program, ruleContext.TypeChecker, member)
				if !isReference && fields.holds(node, isTimeNumberType) {
					source, isReference = fields.sourceName(node)
				}
				if isReference {
					sourceWord, isTime := timeWordOfName(source)
					if isTime && sourceWord.Kind != policy.TimeKindEither {
						word = sourceWord
					}
				}
				shown := timeValueReader{handles: handles}.kindOf(node)
				if shown != "" && shown != word.Kind {
					word = policy.TimeWord{Kind: shown}
				}
				// Each message takes the values its text names and no others.
				values := map[string]string{"name": name}
				text := timeUnitInstantText
				if source := timePositionSource(ruleContext, node); source != "" {
					text = timeUnitPositionText
					values["source"] = source
				} else if word.UnitExample != "" {
					text = timeUnitUnitOrDurationText
					values["example"] = word.UnitExample
				} else if word.Kind == policy.TimeKindDuration {
					text = timeUnitDurationText
				} else if word.Kind == policy.TimeKindEither {
					text = timeUnitInstantOrDurationText
				}
				ruleContext.ReportRange(rule.TokenRange(ruleContext.SourceFile, node), rule.Message{
					Id:          text.Id,
					Description: text.Render(values),
				})
			},
		})
	},
}

// timeWordOfName is the word of policy/TimeWords.json that says name is a time, read by its words, and false for a
// name that says no time or names its unit: In followed by a unit, anywhere in it.
func timeWordOfName(name string) (policy.TimeWord, bool) {
	words, saysUnit := timeNameWords(name)
	if saysUnit {
		return policy.TimeWord{}, false
	}
	return timeWordOfWords(words)
}

// timeNameWords are a name's words, lowercase, up to the In that says its unit, and whether it says one.
func timeNameWords(name string) ([]string, bool) {
	words := file_name_words.WordsOf(name)
	for index, word := range words {
		words[index] = strings.ToLower(word)
	}
	for index := 0; index+1 < len(words); index++ {
		if words[index] == "in" && policy.TimeWords.IsUnit(words[index+1]) {
			return words[:index], true
		}
	}
	return words, false
}

// timeWordOfWords is the word that says a name of these words is a time, and false for one that names a share. One it
// opens with decides before one it ends in.
func timeWordOfWords(words []string) (policy.TimeWord, bool) {
	if namesShare(words) {
		return policy.TimeWord{}, false
	}
	if entry, found := policy.TimeWords.Opening(words); found {
		return entry, true
	}
	return policy.TimeWords.Ending(words)
}

// shareWords are the words a name of a share opens with, and shareJoins those that say what it is a share of.
var (
	shareWords = map[string]bool{"percent": true, "percentage": true, "fraction": true, "ratio": true}
	shareJoins = map[string]bool{"of": true, "within": true, "per": true}
)

// namesShare reports a name that opens with a share of something, `percentWithinTimeout` or `fractionOfTime`, which is
// no time whatever it ends in. The share word alone doesn't say it, since `percentRefreshInterval` is a length.
func namesShare(words []string) bool {
	return len(words) > 1 && shareWords[words[0]] && shareJoins[words[1]]
}

// timePositionMethods and timePositionProperties are the default library's members that answer a position or a count
// rather than a time: a string's or an array's indexOf and its kin, and a length. They are what the rule judges a
// value read off them by, so they are its own.
var (
	timePositionMethods = map[string]bool{
		"indexOf": true, "lastIndexOf": true, "findIndex": true, "findLastIndex": true, "search": true,
	}
	timePositionProperties = map[string]bool{"length": true}
)

// timePositionSource is the default library's member a declaration's initializer reads a position off, `indexOf` in
// `const insertAt = text.indexOf(marker)` or `length` in `let at = pieces.length`, and "" for any other initializer.
// Only the initializer is read, so a loop's `at += 1` and a later assignment are not, and the member is the default
// library's by its declaration, so a method of ours named indexOf answers "".
func timePositionSource(ruleContext rule.Context, name *ast.Node) string {
	initializer := declaredInitializer(name)
	if initializer == nil {
		return ""
	}
	var member *ast.Node
	switch initializer.Kind {
	case ast.KindCallExpression:
		if callee := ast.SkipParentheses(initializer.Expression()); callee.Kind == ast.KindPropertyAccessExpression &&
			timePositionMethods[callee.Name().Text()] {
			member = callee.Name()
		}
	case ast.KindPropertyAccessExpression:
		if timePositionProperties[initializer.Name().Text()] {
			member = initializer.Name()
		}
	}
	if member == nil || member.Kind != ast.KindIdentifier ||
		!rule.IsSymbolFromDefaultLibrary(ruleContext.Program, ruleContext.TypeChecker.GetSymbolAtLocation(member)) {
		return ""
	}
	return member.Text()
}

// declaredInitializer is what the declaration name names starts from, out of its parentheses, and nil for one that
// starts from nothing.
func declaredInitializer(name *ast.Node) *ast.Node {
	declaration := namedDeclaration(name)
	// The kinds that hold an initializer, of those the rule judges; a getter, a setter and a shorthand key hold none.
	switch declaration.Kind {
	case ast.KindVariableDeclaration, ast.KindPropertyDeclaration, ast.KindParameter, ast.KindPropertyAssignment,
		ast.KindBindingElement:
	default:
		return nil
	}
	initializer := declaration.Initializer()
	if initializer == nil {
		return nil
	}
	return ast.SkipParentheses(initializer)
}

// isTimeNumberType reports a type the rule judges a name of: a number (isPlainTimeNumberType), alone or in a union
// with undefined or null, as an optional member's is. A union enum is the union of its members, each of which is none.
func isTimeNumberType(valueType *checker.Type) bool {
	if valueType == nil {
		return false
	}
	if valueType.Flags()&checker.TypeFlagsUnion == 0 {
		return isPlainTimeNumberType(valueType)
	}
	holdsNumber := false
	for _, part := range valueType.Types() {
		switch {
		case isPlainTimeNumberType(part):
			holdsNumber = true
		case part.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0:
		default:
			return false
		}
	}
	return holdsNumber
}

// isPlainTimeNumberType reports `number`, a number literal, or a brand over one: an intersection of a number with
// object types only, the members a brand adds that only the compiler sees, as NumberIntegerType's mark is. An enum's
// member is a number literal the enum names, and is none.
func isPlainTimeNumberType(valueType *checker.Type) bool {
	isNumber := func(part *checker.Type) bool {
		return part.Flags()&checker.TypeFlagsEnumLike == 0 &&
			part.Flags()&(checker.TypeFlagsNumber|checker.TypeFlagsNumberLiteral) != 0
	}
	if isNumber(valueType) {
		return true
	}
	if valueType.Flags()&checker.TypeFlagsIntersection == 0 {
		return false
	}
	holdsNumber := false
	for _, part := range valueType.Types() {
		switch {
		case isNumber(part):
			holdsNumber = true
		case part.Flags()&checker.TypeFlagsObject != 0:
		default:
			return false
		}
	}
	return holdsNumber
}
