package typescript

import (
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// PreferEnumInitializers flags an enum member written without an explicit value.
//
//	valid:   enum Direction {}
//	valid:   enum Direction { Up = 1 }
//	valid:   enum Direction { Up = 'Up', Down = 'Down' }
//	invalid: enum Direction { Up }
//	invalid: enum Direction { Up = 'Up', Down }
//
// An uninitialized member takes its value from its position, so inserting a member above it or
// reordering two silently renumbers everything below. That is invisible in a diff of the enum and
// catastrophic anywhere the number was persisted: a value written to a database or sent over a wire
// last week now means a different member. Writing the value down makes the enum's contract explicit
// and makes a reorder a no-op.
//
// # The repair is three suggestions, never a fix
//
// Upstream sets `hasSuggestions` and offers three, and the reason it cannot be a fix is the whole
// point of the rule: the correct value is not recoverable from the source. The rule does not know
// whether the author wanted the positional number, the next number, or the member's own name as a
// string, and picking one unattended would bake a guess into a value that may already have been
// persisted. So all three are offered and a human chooses:
//
//	Name = <index>       the value it has today, made explicit
//	Name = <index + 1>   the value it would have if the enum were one-based
//	Name = 'Name'        a string enum, where position cannot matter at all
//
// `index` is the member's position in the enum rather than the value TypeScript would compute for
// it. Those differ whenever an earlier member carries an initializer, and upstream uses the position
// in both the suggestion text and the applied edit. Measured on `enum D { A, B = 1, C }`, where `C`
// is offered `C = 2` and `C = 3` while its actual computed value is 2: the first suggestion happens
// to be right here and would not be if `B = 10`. That is upstream's behavior and it is reproduced
// rather than corrected, because a port that computed the real value would write a different edit
// than the corpus asserts and the differential harness would read it as a disagreement.
//
// # The member's own text is the interpolated name, and a quoted one is its own value
//
// The name in every message is `sourceCode.getText(member)`, which for an uninitialized member is
// the member's whole text and therefore just its key. For a quoted key that text includes the
// quotes, so the finding renders them twice, as upstream's does:
//
//	enum D { 'quoted' }   The value of the member ''quoted'' should be explicitly defined.
//
// The third suggestion differs from upstream's on purpose. Upstream quotes the text of any key, so
// for a quoted one it offers this, which doesn't parse and breaks the code of whoever takes it:
//
//	'quoted' = ''quoted''
//
// Here a key that is written as a string is its own value, with the quotes and escapes it has, and a
// computed key's value is what stands in its brackets:
//
//	'quoted' = 'quoted'    "it's" = "it's"    ['computed'] = 'computed'
//
// `rule.TokenRange` supplies that text, and it is the right accessor rather than a near one:
// `node.Pos()` includes leading trivia, so a member indented on its own line would render a name
// beginning at the end of the previous line and would anchor the replacement over the whitespace
// too, which is a fix hazard as much as a span one.
//
// # Where our parser and upstream's differ
//
// `@typescript-eslint/parser` refuses a computed enum key outright:
//
//	enum D { ['computed'] }   Parsing error: Computed property names are not allowed in enums.
//
// The rule never runs on that input, so upstream's silence says nothing about what the rule believes
// and everything about what its parser accepts. The tell is that the finding does not merely vanish,
// every other diagnostic vanishes with it. TypeScript itself refuses only a computed key that isn't a
// literal (IsComputedNonLiteralName), and our parser hands back a real enum member for either, so this
// port reports it, with the member's whole computed text as the name.
//
// # Cost
//
// One listener on `KindEnumDeclaration`, which is a rare anchor, and the body is a single pass over
// the member list. No checker, no program, no per-file state.
var PreferEnumInitializers = rule.Rule[rule.NoOptions]{
	Name: "@typescript-eslint/prefer-enum-initializers",

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindEnumDeclaration: func(node *ast.Node) {
				// Members is never nil, so there is no guard here.
				//
				// Measured over eight parses rather than assumed, including source the parser has
				// to recover from: `enum D {}`, `enum D`, `enum`, `enum D {`, `enum D { ,, }`,
				// `const enum D`, `declare enum D;` and a well-formed enum. Every one returns a
				// non-nil list, empty where the source has no members. Error recovery synthesizes
				// the list rather than omitting it.
				//
				// Written down because a nil check here would be indistinguishable from a
				// load-bearing one and nothing would ever delete it. If a future parser change
				// makes the list optional, this loop is where it surfaces.
				for index, member := range node.AsEnumDeclaration().Members.Nodes {
					if member.AsEnumMember().Initializer != nil {
						continue
					}

					// Upstream interpolates `getText(member)`, which for a member with no
					// initializer is the key and nothing else. The same text anchors the
					// replacement, so the two cannot drift apart.
					memberRange := rule.TokenRange(ruleContext.SourceFile, member)
					name := ruleContext.SourceFile.Text()[memberRange.Pos():memberRange.End()]

					ruleContext.ReportNodeWithSuggestions(member, buildDefineInitializerMessage(name),
						buildEnumInitializerSuggestion(memberRange, name, strconv.Itoa(index)),
						buildEnumInitializerSuggestion(memberRange, name, strconv.Itoa(index+1)),
						buildEnumInitializerSuggestion(memberRange, name,
							enumMemberNameValue(ruleContext, member.Name(), name)),
					)
				}
			},
		}
	},
}

// enumMemberNameValue is the value that gives a member its own name: the key as it stands where it is a string
// already, what a computed key holds in its brackets, and any other key in quotes.
func enumMemberNameValue(ruleContext rule.Context, key *ast.Node, name string) string {
	switch key.Kind {
	case ast.KindStringLiteral:
		return name
	case ast.KindComputedPropertyName:
		return ruleContext.NodeText(key.Expression())
	}
	return "'" + name + "'"
}

// buildEnumInitializerSuggestion offers one of the three repairs, replacing the member's own text.
//
// The suggested value arrives already rendered, because the third form is the name as a string while
// the first two are bare numbers, and deciding that here would put the quoting two call sites away
// from the message that has to agree with it.
func buildEnumInitializerSuggestion(memberRange core.TextRange, name string, suggested string) rule.Suggestion {
	return rule.Suggestion{
		Message: rule.Message{
			Id:          "defineInitializerSuggestion",
			Description: "Write `" + name + " = " + suggested + "`.",
		},
		Fixes: []rule.Fix{rule.ReplaceRange(memberRange, name+" = "+suggested)},
	}
}

func buildDefineInitializerMessage(name string) rule.Message {
	return rule.Message{
		Id:          "defineInitializer",
		Description: "The value of the member '" + name + "' should be explicitly defined.",
	}
}
