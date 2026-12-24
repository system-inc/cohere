package nexus

import (
	"crypto/sha256"
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

const consistencyNoIsoStringDateCutId = "isoStringCutToDate"

// consistencyNoIsoStringDateCutText is the rule's message, whose wording lives in
// `policy/messages/consistency-no-iso-string-date-cut.json`.
var consistencyNoIsoStringDateCutText = policy.MessageOf(
	"nexus/consistency-no-iso-string-date-cut",
	consistencyNoIsoStringDateCutId,
)

// The two ways the message says to name the zone: with nexus's time classes, and in the language alone.
var (
	consistencyNoIsoStringDateCutLibraryRepair = consistencyNoIsoStringDateCutText.Option("repair", "library")
	consistencyNoIsoStringDateCutPlainRepair   = consistencyNoIsoStringDateCutText.Option("repair", "plain")
)

// consistencyNoIsoStringDateCutModules are the modules the library's repair names.
var consistencyNoIsoStringDateCutModules = []string{instantCapabilityModule, "@nexus/source/time/TimeZone"}

// consistencyNoIsoStringDateCutMessage names nexus's time classes only to a program that can import both.
func consistencyNoIsoStringDateCutMessage(program rule.Program) rule.Message {
	repair := consistencyNoIsoStringDateCutLibraryRepair
	for _, module := range consistencyNoIsoStringDateCutModules {
		if !mapped_module.CanImport(program, module) {
			repair = consistencyNoIsoStringDateCutPlainRepair
		}
	}
	return rule.Message{
		Id:          consistencyNoIsoStringDateCutId,
		Description: consistencyNoIsoStringDateCutText.Render(nil, repair),
	}
}

// consistencyNoIsoStringDateCutFingerprint is the rule's program fingerprint: which of the modules its message names
// the program can import.
func consistencyNoIsoStringDateCutFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.CanImportFingerprint(program, consistencyNoIsoStringDateCutModules)
}

// ConsistencyNoIsoStringDateCut reports a `toISOString()` string cut down to its date part, in favour of
// `Instant.toCalendarDate({ timeZone })`, so every calendar day in the code names the zone it is in.
//
//	invalid: const loggedDay = (): string => new Date().toISOString().slice(0, 10);
//	invalid: return date.toISOString().substring(0, 10);
//	invalid: const day = notice.postedAt.toISOString().split('T')[0];
//	invalid: const [firstDay = ''] = first.toISOString().split('T');
//	invalid: const iso = new Date().toISOString(); const dayPart = iso.slice(0, 10);
//	valid:   const loggedDay = instant.toCalendarDate({ timeZone: TimeZone.current() }).toIso8601Date();
//	valid:   return Instant.fromDate(date).toCalendarDate({ timeZone: 'UTC' }).toIso8601Date();
//	valid:   const isReadAtUtcMidnight = readAtIso.slice(11, 23) === '00:00:00.000';
//	valid:   return new Date(epochInMilliseconds).toISOString().slice(0, 16).replace('T', ' ');
//
// # Where it came from
//
// The new-rules sweep (`#tevhg3f`) counted dozens of these in a large project, built as task `#qd05ghr`.
// The shape is a day with its zone left implicit, and the implicit zone is UTC. Two kinds of bug
// sit behind it:
//
//   - **Local arithmetic read as a UTC day.** Code that steps a Date back with
//     `setDate(getDate() - days)`, in local days, then slices the UTC day, starts its window a day
//     late on any evening west of Greenwich.
//   - **Today as a UTC day.** A shared helper that supplies the default day for every write that takes
//     one, cut this way, stamps an evening write with tomorrow's date.
//
// Many other cuts mean the UTC day on purpose (a helper that anchors at `T00:00:00Z` and steps with
// `setUTCDate`), and nothing in the code can tell those from the bugs. That is why this is a ban on the
// shape rather than a guess at intent: the cut is the violation wherever it is, and the fix at a UTC
// site is the same call with `'UTC'`, which says on the line what the cut left unsaid.
//
// # What counts as the date part
//
// The string a `toISOString()` call returns, the call's symbol resolved to the method the default
// library declares on `Date`, cut by one of:
//
//   - `.slice(a, b)`, `.substring(a, b)` (in either order) or `.substr(a, length)` with non-negative
//     integer literals whose range is non-empty and ends at or before index 10, so the result lies
//     inside `YYYY-MM-DD`. `.slice(0, 16)` (date and time) and `.slice(11, 23)` (time only) are not the
//     date part; neither is a negative index, which counts from an end that moves with the year.
//   - `.split('T')[0]`, the split taking exactly that one argument.
//   - `const [day] = <iso>.split('T')`, the first element bound and not a rest.
//
// The ISO string may be held in a `const` first (`const iso = date.toISOString(); iso.slice(0, 10)`),
// declared in the same file: a `const` cannot change between the two, and another file's binding is a
// walk this rule does not make. A `let` is not followed.
//
// A `toISOString` that is not the default library's (a local class, moment, dayjs) is not reported:
// what its string holds is that library's business. A string cut after anything else touched it
// (`.replace('T', ' ').slice(0, 19)`) is not reported either; those are timestamps with their time.
//
// # The definition is a use
//
// A helper that writes a calendar day may cut the ISO string itself on its no-zone branch, and this
// rule reports it like any other site, with no path or name in the rule. The fix there is to give that
// branch the zone too (`'UTC'` through the same `Intl.DateTimeFormat` the zoned branch uses).
//
// # What it says
//
// A day whose zone is unsaid is a fault in any project, so the rule reports in every one. Where the program can import
// nexus's Instant and TimeZone the message names them (mapped_module.CanImport), and elsewhere it names what the
// language promises: `formatToParts` gives each part of a day by its type, where the text `format` writes for a locale
// is that locale's, and has changed with an update (`en-CA`, once relied on for `YYYY-MM-DD`, did). A project with no
// calendar day of its own has no short way to write the UTC day but the cut, so the message says how to keep one that
// is meant, with its reason.
//
// # No fix
//
// The zone is the author's call, and choosing `'UTC'` or `TimeZone.current()` for them is exactly the
// guess the rule exists to stop.
var ConsistencyNoIsoStringDateCut = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-no-iso-string-date-cut",

	// Symbol identity is what tells the default library's `Date.prototype.toISOString` from a local
	// class or a date library wearing the same name, and one `const` from a shadowing one.
	NeedsTypeChecker: true,

	// Compiler options and the default library, through type_checking's default-library test, and whether the program
	// can import what the message names, which reads its `paths` and whether a file is there.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsOtherFiles,
	ProgramFingerprint: consistencyNoIsoStringDateCutFingerprint,

	// The rule follows a `const` only in this file, and of an imported member reads only the interface
	// it is declared on, which no function body holds, so its findings key on imports' shapes.
	TypeReach: rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return nil
		}
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				consistencyNoIsoStringDateCutCheckRange(ruleContext, node)
			},
			ast.KindElementAccessExpression: func(node *ast.Node) {
				consistencyNoIsoStringDateCutCheckSplitIndex(ruleContext, node)
			},
			ast.KindVariableDeclaration: func(node *ast.Node) {
				consistencyNoIsoStringDateCutCheckDestructuredSplit(ruleContext, node)
			},
		}
	},
}

// consistencyNoIsoStringDateCutDatePartEnd is the length of `YYYY-MM-DD`, where an ISO string's date
// part ends for every year from 0000 to 9999.
const consistencyNoIsoStringDateCutDatePartEnd = 10

// consistencyNoIsoStringDateCutCheckRange reports `<iso>.slice|substring|substr(a, b)` whose range lies
// inside the date part.
func consistencyNoIsoStringDateCutCheckRange(ruleContext rule.Context, call *ast.Node) {
	method, receiver, arguments := consistencyNoIsoStringDateCutMethodCall(call)
	if receiver == nil || len(arguments) != 2 {
		return
	}
	first, firstOk := consistencyNoIsoStringDateCutIndex(arguments[0])
	second, secondOk := consistencyNoIsoStringDateCutIndex(arguments[1])
	if !firstOk || !secondOk {
		return
	}
	var start int
	var end int
	switch method {
	case "slice":
		start, end = first, second
	case "substring":
		start, end = min(first, second), max(first, second)
	case "substr":
		start, end = first, first+second
	default:
		return
	}
	if start >= end || end > consistencyNoIsoStringDateCutDatePartEnd {
		return
	}
	if consistencyNoIsoStringDateCutIsIsoString(ruleContext, receiver) {
		ruleContext.ReportNode(call, consistencyNoIsoStringDateCutMessage(ruleContext.Program))
	}
}

// consistencyNoIsoStringDateCutCheckSplitIndex reports `<iso>.split('T')[0]`.
func consistencyNoIsoStringDateCutCheckSplitIndex(ruleContext rule.Context, node *ast.Node) {
	access := node.AsElementAccessExpression()
	if index, ok := consistencyNoIsoStringDateCutIndex(access.ArgumentExpression); !ok || index != 0 {
		return
	}
	if consistencyNoIsoStringDateCutIsSplitOnT(ruleContext, ast.SkipParentheses(access.Expression)) {
		ruleContext.ReportNode(node, consistencyNoIsoStringDateCutMessage(ruleContext.Program))
	}
}

// consistencyNoIsoStringDateCutCheckDestructuredSplit reports `const [day] = <iso>.split('T')`, at the
// split.
func consistencyNoIsoStringDateCutCheckDestructuredSplit(ruleContext rule.Context, node *ast.Node) {
	name := node.Name()
	initializer := node.AsVariableDeclaration().Initializer
	if name == nil || name.Kind != ast.KindArrayBindingPattern || initializer == nil {
		return
	}
	elements := name.Elements()
	// A hole (`[, time]`) parses as a binding element with no name, and binds nothing.
	if len(elements) == 0 || elements[0].Kind != ast.KindBindingElement || elements[0].Name() == nil ||
		elements[0].AsBindingElement().DotDotDotToken != nil {
		return
	}
	split := ast.SkipParentheses(initializer)
	if consistencyNoIsoStringDateCutIsSplitOnT(ruleContext, split) {
		ruleContext.ReportNode(split, consistencyNoIsoStringDateCutMessage(ruleContext.Program))
	}
}

// consistencyNoIsoStringDateCutMethodCall splits `receiver.method(arguments)` into its parts, the
// receiver with parentheses skipped, or returns a nil receiver for any other node.
func consistencyNoIsoStringDateCutMethodCall(call *ast.Node) (string, *ast.Node, []*ast.Node) {
	if call == nil || call.Kind != ast.KindCallExpression {
		return "", nil, nil
	}
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression {
		return "", nil, nil
	}
	access := callee.AsPropertyAccessExpression()
	if access.Name().Kind != ast.KindIdentifier {
		return "", nil, nil
	}
	return access.Name().Text(), ast.SkipParentheses(access.Expression), call.Arguments()
}

// consistencyNoIsoStringDateCutIsSplitOnT says whether a node is `<iso>.split('T')`, with exactly that
// one argument. A limit changes what index 0 can be (`split('T', 0)` is empty), so it is left alone.
func consistencyNoIsoStringDateCutIsSplitOnT(ruleContext rule.Context, node *ast.Node) bool {
	method, receiver, arguments := consistencyNoIsoStringDateCutMethodCall(node)
	if method != "split" || receiver == nil || len(arguments) != 1 {
		return false
	}
	separator := arguments[0]
	if (separator.Kind != ast.KindStringLiteral && separator.Kind != ast.KindNoSubstitutionTemplateLiteral) ||
		separator.Text() != "T" {
		return false
	}
	return consistencyNoIsoStringDateCutIsIsoString(ruleContext, receiver)
}

// consistencyNoIsoStringDateCutIndex reads a non-negative integer literal.
func consistencyNoIsoStringDateCutIndex(node *ast.Node) (int, bool) {
	unwrapped := ast.SkipParentheses(node)
	if unwrapped == nil || unwrapped.Kind != ast.KindNumericLiteral {
		return 0, false
	}
	value, parseError := strconv.Atoi(unwrapped.Text())
	if parseError != nil || value < 0 {
		return 0, false
	}
	return value, true
}

// consistencyNoIsoStringDateCutIsIsoString says whether an expression is the default library's
// `<date>.toISOString()`, called directly or held in a `const` of this file.
func consistencyNoIsoStringDateCutIsIsoString(ruleContext rule.Context, expression *ast.Node) bool {
	// The call to judge: the expression itself, or the initializer of the `const` it names.
	candidate := expression
	if expression.Kind == ast.KindIdentifier {
		initializer := consistencyNoIsoStringDateCutConstInitializer(ruleContext, expression)
		if initializer == nil {
			return false
		}
		candidate = ast.SkipParentheses(initializer)
	}
	method, receiver, arguments := consistencyNoIsoStringDateCutMethodCall(candidate)
	if method != "toISOString" || receiver == nil || len(arguments) != 0 {
		return false
	}
	name := ast.SkipParentheses(candidate.AsCallExpression().Expression).AsPropertyAccessExpression().Name()
	return consistencyNoIsoStringDateCutIsDateMember(ruleContext, name)
}

// consistencyNoIsoStringDateCutConstInitializer is the initializer of the `const` an identifier names,
// when that `const` is the symbol's only declaration, binds a plain identifier, and is in this file.
func consistencyNoIsoStringDateCutConstInitializer(ruleContext rule.Context, identifier *ast.Node) *ast.Node {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(identifier)
	if symbol == nil || len(symbol.Declarations()) != 1 {
		return nil
	}
	declaration := symbol.Declarations()[0]
	if ast.GetSourceFileOfNode(declaration) != ruleContext.SourceFile ||
		declaration.Kind != ast.KindVariableDeclaration ||
		declaration.Name() == nil ||
		declaration.Name().Kind != ast.KindIdentifier {
		return nil
	}
	list := declaration.Parent
	if list == nil ||
		list.Kind != ast.KindVariableDeclarationList ||
		list.Flags&ast.NodeFlagsBlockScoped != ast.NodeFlagsConst {
		return nil
	}
	return declaration.AsVariableDeclaration().Initializer
}

// consistencyNoIsoStringDateCutIsDateMember says whether a member name resolves to a method the
// default library declares on `Date`.
func consistencyNoIsoStringDateCutIsDateMember(ruleContext rule.Context, name *ast.Node) bool {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(name)
	if symbol == nil || !rule.IsSymbolFromDefaultLibrary(ruleContext.Program, symbol) {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		parent := declaration.Parent
		if parent != nil &&
			parent.Kind == ast.KindInterfaceDeclaration &&
			parent.Name() != nil &&
			parent.Name().Text() == "Date" {
			return true
		}
	}
	return false
}
