package base

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/consistency-no-hand-compared-caller.json`.
var (
	handComparedCallerText     = policy.MessageOf("base/consistency-no-hand-compared-caller", "comparedByHand")
	handComparedCallerLinkText = policy.MessageOf(
		"base/consistency-no-hand-compared-caller", "comparedByHandThroughLink")
	handComparedCallerHelperText = policy.MessageOf("base/consistency-no-hand-compared-caller", "handedToHelper")
)

/*
 * ConsistencyNoHandComparedCaller reports a comparison of what is the caller's own with a column an access table goes
 * by. The table says once who somebody is to an entity, so a comparison beside it says it again:
 *
 *     export const LoanAccess = Access.fromEntity(LoanEntitySchema, {
 *         namedBy: 'id', notFound: 'LoanNotFound',
 *         relationships: { Holder: { holderProfileId: Caller.profileId } },
 *     });
 *
 *     invalid: if(loan.holderProfileId === account.profileId) { ... }
 *     invalid: isSameEmailAddress(loan.emailAddress, provenEmailAddressFromRequest(request))
 *     invalid: isMine(loan, account.profileId)        where isMine, in this file, compares it with the column
 *     valid:   if(await request.isCallerTo(LoanAccess.Holder, loan)) { ... }
 *     valid:   loan.editedByProfileId === account.profileId        a column no table goes by
 *     valid:   visit.deviceKey === request.deviceId                a visit alone, where the table asks about a loan
 *     valid:   LoanData.findOne({ holderProfileId: account.profileId })
 *
 * # Why
 *
 * The two drift apart. A table that comes to let a loan's sponsor in, or to go by another column, changes every
 * function that asks it, and leaves the comparison as it was.
 *
 * # Both sides are certain
 *
 * The caller's own is known by where the member or the function is declared, by name, in a file the program reaches by
 * Base's `@base/*` alias (callersMembers, callersFunctions). The folder is never read, so Base can move its files. A
 * `profileId` of anything else is somebody's and not the caller's, and so is one read of a copy, `{ ...account }`. An
 * account's addresses are the caller's where the account is what their context's `getAccount()` returns.
 *
 * The column is known by its field's declaration, which the row's type leads back to through the schema's mapped types,
 * and never by its name: a review's `holderProfileId` is no finding because a loan's table has one. The tables are read
 * from syntax (accessTables).
 *
 * # The advice has to work
 *
 * Only a relationship that goes by the column and nothing else says the same as the comparison. One that asks a status,
 * a date or a null beside it answers false for an ended loan whose holder the caller is, so nobody is told to ask it.
 *
 * It holds the column to this one of the caller's own, a profile, a device or an address. The row has the column, and
 * never as undefined, since `isCallerTo` throws on a row that lacks it. A linked column counts as it is read through
 * its link, `loan.visit.deviceKey`, from a row of the table's own entity. Where no relationship is left, nothing is
 * reported.
 *
 * # What is followed
 *
 * A const of the file, a destructuring, a parameter never written, `??` with something written out, `!`, `as`,
 * parentheses and `await`. A function the file keeps to itself is followed one step, and the finding is at the call
 * that hands it the caller's own: the same function may be handed somebody else's id, and that call is right.
 *
 * # What it misses
 *
 * A column whose field an entity spreads in, `{ ...KeptFields }`, since each entity that spreads it has the same field.
 * A row whose type is written out by hand. A comparison in a callback handed a list's own element,
 * `addresses.some((address) => isSameEmailAddress(address, loan.emailAddress))`. A `switch`. A field one status alone
 * of a status entity holds. The rule's page lists the rest.
 *
 * # A known false finding
 *
 * An entity made with another's fields, `{ ...LoanEntitySchema.fields, closedAt }`, reads the loan's own fields, so a
 * comparison on one of its rows is reported by the loan's table though it has none itself.
 *
 * # Which programs
 *
 * One with an access table and with Base. A program with a table and files of Base's that declare none of the names the
 * caller's own is known by is skipped, and says so, since nothing in it could be judged. Test material is never judged,
 * nor is a table in it read.
 */
var ConsistencyNoHandComparedCaller = rule.Rule[rule.NoOptions]{
	Name:             "base/consistency-no-hand-compared-caller",
	NeedsTypeChecker: true,

	// The declarations it comes to in other files are read by their nodes: a member's holder, a field's place in the
	// call that makes its entity.
	TypeReach: rule.TypeReachShapes,

	// The alias a file is reached by, where an import of a table's file resolves, and every file for a table.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: accessTablesFingerprint,

	// A program with no table, a file with none of the names, a JavaScript file and test material are declined.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	// A table's edit asks for every file again, and one with no name a finding needs isn't type-checked for it.
	FindsNothingIn: func(file *ast.SourceFile) bool { return !holdsCallersWord(file) },

	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil ||
			ruleContext.SourceFile.IsDeclarationFile || ast.IsSourceFileJS(ruleContext.SourceFile) ||
			test_material.IsTestMaterial(ruleContext.SourceFile.FileName().AsString(), ruleContext.FilePathFromRoot(),
				ruleContext.TestsRoutes()) {
			return nil
		}
		tables := accessTablesOf(ruleContext.Program)
		if !tables.hasTable || !holdsCallersWord(ruleContext.SourceFile) {
			return nil
		}
		if tables.isBaseNameless {
			// Nothing in the project could be judged, and it would read clean.
			ruleContext.Skip("the project has an access table, and Base declares no name the caller's own is known by")
			return nil
		}
		if len(tables.byColumn) == 0 {
			return nil
		}
		comparisons := &callerComparisons{ruleContext: ruleContext, program: ruleContext.Program, tables: tables}
		judge := func(node *ast.Node) {
			if column := comparisons.comparedWithCaller(node); column != nil {
				ruleContext.ReportNode(node, handComparedMessage(ruleContext, column))
			}
		}
		return rule.Listeners{
			ast.KindBinaryExpression: judge,
			ast.KindCallExpression: func(node *ast.Node) {
				judge(node)
				if column := comparisons.comparedByHelper(node); column != nil {
					ruleContext.ReportNode(node, handedToHelperMessage(ruleContext, node, column))
				}
			},
		}
	},
}

// foundRow is what a message calls the row where the code gives it no name to repeat, `isCallerTo`'s own word for it.
const foundRow = "found"

// handComparedMessage is what a comparison is told: the relationships that go by the column, and what to ask instead.
func handComparedMessage(ruleContext rule.Context, column *comparedColumn) rule.Message {
	asked := column.relationships[0]
	values := map[string]string{
		"column":        writtenOnOneLine(ruleContext, column.read, nameRead(column.read)),
		"relationships": relationshipsNamed(column.relationships),
		"relationship":  asked.name,
		"row":           foundRow,
	}
	if column.row != nil {
		values["row"] = writtenOnOneLine(ruleContext, column.row, foundRow)
	}
	if asked.link == "" {
		return rule.Message{Id: handComparedCallerText.Id, Description: handComparedCallerText.Render(values)}
	}
	values["link"] = asked.link
	return rule.Message{Id: handComparedCallerLinkText.Id, Description: handComparedCallerLinkText.Render(values)}
}

// handedToHelperMessage is what a call is told that hands the caller's own to a function comparing it with a column.
func handedToHelperMessage(ruleContext rule.Context, call *ast.Node, column *comparedColumn) rule.Message {
	return rule.Message{Id: handComparedCallerHelperText.Id, Description: handComparedCallerHelperText.Render(
		map[string]string{
			"helper":        unwrapped(call.Expression()).Text(),
			"column":        writtenOnOneLine(ruleContext, column.read, nameRead(column.read)),
			"relationships": relationshipsNamed(column.relationships),
			"relationship":  column.relationships[0].name,
		},
	)}
}

// writtenOnOneLine is a path of names as the file writes it, `mapping.order`, and otherwise where it is anything else:
// a call, a binding, or one written over lines.
func writtenOnOneLine(ruleContext rule.Context, expression *ast.Node, otherwise string) string {
	for inner := expression; ; inner = inner.Expression() {
		switch inner.Kind {
		case ast.KindIdentifier, ast.KindThisKeyword:
			if written := ruleContext.NodeText(expression); !strings.Contains(written, "\n") {
				return written
			}
			return otherwise
		case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression, ast.KindNonNullExpression:
		default:
			return otherwise
		}
	}
}

// relationshipsNamed lists relationships as a message names them: `LoanAccess.Holder`, and one known through a link
// with the link's name.
func relationshipsNamed(relationships []tableRelationship) string {
	names := make([]string, 0, len(relationships))
	for _, relationship := range relationships {
		name := "`" + relationship.name + "`"
		if relationship.link != "" {
			name += " (through its `" + relationship.link + "`)"
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}
