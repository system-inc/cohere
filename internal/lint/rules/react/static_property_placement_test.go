package react

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// The corpus is upstream's seventy seven cases, extracted by stubbing its RuleTester and capturing
// the case objects the test file hands it, so no case was retyped. All seventy seven were replayed
// against the installed build before being written down and every one reproduced its upstream
// verdict exactly, with no substitution needed.
//
// Each row carries its options as the raw JSON the config layer would deliver, routed through this
// rule's own decoder rather than built as a struct. That matters more here than usual: upstream's
// option surface is a positional pair whose two slots have different types, and flattening it into
// a per-property map is this port's own code with no upstream counterpart. Building the struct
// directly in a fixture would leave the whole decoder untested.
const staticPropertyPlacementFile = "/repository/source/StaticPropertyPlacement.tsx"

// staticPropertyPlacementDecode routes a fixture's raw options through the exported decoder.
func staticPropertyPlacementDecode(test *testing.T, raw string) StaticPropertyPlacementOptions {
	test.Helper()
	decoded, decodeStaticPropertyPlacementOptionsError := DecodeStaticPropertyPlacementOptions([]byte(raw))
	if decodeStaticPropertyPlacementOptionsError != nil {
		test.Fatalf("decoding %s returned %v", raw, decodeStaticPropertyPlacementOptionsError)
	}
	return decoded
}

// TestStaticPropertyPlacementPositionMatrix pins every arm against every configured position.
//
// All nine rows measured against the installed build on 2026-08-27. The two that would not occur to
// a reader are the last two: a non-static getter is silent under every configuration, because
// upstream requires both `static` and the getter kind before it looks at the name at all, and an
// unrelated static field is silent because it is not one of the six names.
func TestStaticPropertyPlacementPositionMatrix(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, sourceText, rawOptions string
		messageIds                   []string
	}{
		{
			"a static getter under the getter position is correct",
			"class MyComponent extends React.Component { static get propTypes(){ return {}; } render(){ return null; } }",
			`["static getter"]`, nil,
		},
		{
			"a static getter under the field position reports as a field",
			"class MyComponent extends React.Component { static get propTypes(){ return {}; } render(){ return null; } }",
			`["static public field"]`, []string{"notStaticClassProp"},
		},
		{
			"a non static field under the field position still reports",
			"class MyComponent extends React.Component { propTypes = {}; render(){ return null; } }",
			`["static public field"]`, []string{"notStaticClassProp"},
		},
		{
			"a non static field under the getter position reports as a getter",
			"class MyComponent extends React.Component { propTypes = {}; render(){ return null; } }",
			`["static getter"]`, []string{"notGetterClassFunc"},
		},
		{
			"a non static field under the assignment position reports as an assignment",
			"class MyComponent extends React.Component { propTypes = {}; render(){ return null; } }",
			`["property assignment"]`, []string{"declareOutsideClass"},
		},
		{
			"a static field under the assignment position reports",
			"class MyComponent extends React.Component { static propTypes = {}; render(){ return null; } }",
			`["property assignment"]`, []string{"declareOutsideClass"},
		},
		{
			"displayName is one of the six names",
			"class MyComponent extends React.Component { static displayName = \"x\"; render(){ return null; } }",
			`["property assignment"]`, []string{"declareOutsideClass"},
		},
		{
			"a NON static getter is silent under the getter position",
			"class MyComponent extends React.Component { get propTypes(){ return {}; } render(){ return null; } }",
			`["static getter"]`, nil,
		},
		{
			// The two rows below are what make the getter arm's static gate visible. Under the
			// getter position a non static getter is silent either way, because the arm passes
			// through and the configured position matches, so only a different configured position
			// separates a rule that gates from one that does not. Both measured silent upstream.
			"a NON static getter is silent under the field position too",
			"class MyComponent extends React.Component { get propTypes(){ return {}; } render(){ return null; } }",
			`["static public field"]`, nil,
		},
		{
			"a NON static getter is silent under the assignment position too",
			"class MyComponent extends React.Component { get propTypes(){ return {}; } render(){ return null; } }",
			`["property assignment"]`, nil,
		},
		{
			"a static field with an unrelated name is not judged",
			"class MyComponent extends React.Component { static other = {}; render(){ return null; } }",
			`["property assignment"]`, nil,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, StaticPropertyPlacement,
				staticPropertyPlacementFile, testCase.sourceText,
				staticPropertyPlacementDecode(test, testCase.rawOptions))
			if len(testCase.messageIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.messageIds...)
		})
	}
}

// TestStaticPropertyPlacementAssignmentReceiver pins which assignment receivers resolve.
//
// Upstream's corpus writes exactly one receiver shape, a bare identifier naming a class declared in
// the same file, so nothing imported can distinguish a rule that resolves receivers from one that
// accepts every identifier. Each row below was measured against the installed build.
//
// The nested-path row matters because upstream walks a member PATH rather than a single name, and
// the corpus never writes one. The function-declaration row is the other direction: upstream
// requires an ES6 class specifically, so a function component with `propTypes` attached is silent
// even though that is the most common way the property is written in real code.
func TestStaticPropertyPlacementAssignmentReceiver(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, sourceText string
		messageIds       []string
	}{
		{
			"a class declaration resolves",
			"class MyComponent extends React.Component { render(){ return null; } }\nMyComponent.propTypes = {};",
			[]string{"notStaticClassProp"},
		},
		{
			"a variable holding a class expression resolves",
			"const MyComponent = class extends React.Component { render(){ return null; } };\nMyComponent.propTypes = {};",
			[]string{"notStaticClassProp"},
		},
		{
			"a nested member path resolves",
			"const ns = { MyComponent: class extends React.Component { render(){ return null; } } };\nns.MyComponent.propTypes = {};",
			[]string{"notStaticClassProp"},
		},
		{
			"a class extending something other than React does not resolve",
			"class MyComponent extends Other { render(){ return null; } }\nMyComponent.propTypes = {};",
			nil,
		},
		{
			"a function declaration is not an ES6 component",
			"function MyComponent(){ return null; }\nMyComponent.propTypes = {};",
			nil,
		},
		{
			"an assignment written inside the class body is skipped",
			"class MyComponent extends React.Component { render(){ MyComponent.propTypes = {}; return null; } }",
			nil,
		},
		{
			"an unresolved receiver is silent",
			"Unknown.propTypes = {};",
			nil,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, StaticPropertyPlacement,
				staticPropertyPlacementFile, testCase.sourceText,
				staticPropertyPlacementDecode(test, `["static public field"]`))
			if len(testCase.messageIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.messageIds...)
		})
	}
}

// TestStaticPropertyPlacementMessageText asserts each rendered message exactly.
//
// The property name is interpolated into all three, so a message-id assertion cannot see anything
// the interpolation does. Asserted against literals typed here rather than against the rule's own
// builder, which would move both sides together under mutation.
func TestStaticPropertyPlacementMessageText(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, sourceText, rawOptions, wantId, wantText string
	}{
		{
			"the field message names the property",
			"class MyComponent extends React.Component { propTypes = {}; render(){ return null; } }",
			`["static public field"]`,
			"notStaticClassProp",
			"'propTypes' should be declared as a static class property. This file's configuration " +
				"puts React statics in the class body as static fields, and a reader looking for " +
				"them will look there.",
		},
		{
			"the getter message names the property",
			"class MyComponent extends React.Component { defaultProps = {}; render(){ return null; } }",
			`["static getter"]`,
			"notGetterClassFunc",
			"'defaultProps' should be declared as a static getter class function. This file's " +
				"configuration puts React statics in the class body as getters, and a reader " +
				"looking for them will look there.",
		},
		{
			"the assignment message names the property",
			"class MyComponent extends React.Component { static displayName = \"x\"; render(){ return null; } }",
			`["property assignment"]`,
			"declareOutsideClass",
			"'displayName' should be declared outside the class body. This file's configuration " +
				"puts React statics after the class as assignments, and a reader looking for them " +
				"will look there.",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, StaticPropertyPlacement,
				staticPropertyPlacementFile, testCase.sourceText,
				staticPropertyPlacementDecode(test, testCase.rawOptions))
			if len(result.Diagnostics) != 1 {
				test.Fatalf("wanted one finding, got %d", len(result.Diagnostics))
			}
			if result.Diagnostics[0].Message.Id != testCase.wantId {
				test.Fatalf("id is %q, wanted %q", result.Diagnostics[0].Message.Id, testCase.wantId)
			}
			if result.Diagnostics[0].Message.Description != testCase.wantText {
				test.Fatalf("message is %q", result.Diagnostics[0].Message.Description)
			}
			if len(result.Diagnostics[0].Fixes) != 0 || len(result.Diagnostics[0].Suggestions) != 0 {
				test.Fatal("upstream marks this rule not fixable and neither does this port")
			}
		})
	}
}

// TestStaticPropertyPlacementSpans asserts where each finding points.
//
// The in-class arms anchor on the whole member and the assignment arm anchors on the left side of
// the assignment rather than on the statement, which is upstream reporting the MemberExpression it
// was visiting. A message-id assertion cannot see either.
func TestStaticPropertyPlacementSpans(test *testing.T) {
	test.Parallel()

	cases := []struct{ name, sourceText, rawOptions, reported string }{
		{
			"a class field spans the whole member",
			"class MyComponent extends React.Component { propTypes = {}; render(){ return null; } }",
			`["static public field"]`,
			"propTypes = {};",
		},
		{
			"a static getter spans the whole member",
			"class MyComponent extends React.Component { static get propTypes(){ return {}; } render(){ return null; } }",
			`["static public field"]`,
			"static get propTypes(){ return {}; }",
		},
		{
			"an assignment spans the left side only",
			"class MyComponent extends React.Component { render(){ return null; } }\nMyComponent.propTypes = {};",
			`["static public field"]`,
			"MyComponent.propTypes",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, StaticPropertyPlacement,
				staticPropertyPlacementFile, testCase.sourceText,
				staticPropertyPlacementDecode(test, testCase.rawOptions))
			if len(result.Diagnostics) != 1 {
				test.Fatalf("wanted one finding, got %d", len(result.Diagnostics))
			}
			// The typed harness writes `strings.TrimSpace(contents)+"\n"`, so the expectation is
			// transformed the same way the input was rather than sliced from the Go literal.
			onDisk := strings.TrimSpace(testCase.sourceText) + "\n"
			reported := onDisk[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
			if reported != testCase.reported {
				test.Fatalf("finding points at %q, wanted %q", reported, testCase.reported)
			}
		})
	}
}

// TestDecodeStaticPropertyPlacementOptions covers the decoder's accepted list shapes.
//
// This is the port's own code with no upstream counterpart: upstream reads two positional options
// and applies the default lazily per property, while this flattens both into one map at decode
// time. The nil row is the one that matters most, because a rule configured as a bare "error" is
// handed empty input and a decoder without a fallback would give every property an unmatched
// position and silently invert the rule.
func TestDecodeStaticPropertyPlacementOptions(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, raw string
		want      map[string]StaticPropertyPlacementPosition
	}{
		{
			"absent configuration expects a static public field everywhere",
			"",
			map[string]StaticPropertyPlacementPosition{
				"propTypes": StaticPublicField, "displayName": StaticPublicField,
			},
		},
		{
			"a positional array with only a default",
			`["property assignment"]`,
			map[string]StaticPropertyPlacementPosition{
				"propTypes": PropertyAssignment, "displayName": PropertyAssignment,
			},
		},
		{
			"a per property override wins over the default",
			`["property assignment", {"displayName": "static getter"}]`,
			map[string]StaticPropertyPlacementPosition{
				"propTypes": PropertyAssignment, "displayName": StaticGetter,
			},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			decoded, decodeStaticPropertyPlacementOptionsError := DecodeStaticPropertyPlacementOptions(
				[]byte(testCase.raw),
			)
			if decodeStaticPropertyPlacementOptionsError != nil {
				test.Fatalf("decode returned %v", decodeStaticPropertyPlacementOptionsError)
			}
			if len(decoded.Positions) != len(staticPropertyPlacementProperties) {
				test.Fatalf("decoded %d positions, wanted %d",
					len(decoded.Positions), len(staticPropertyPlacementProperties))
			}
			for property, want := range testCase.want {
				if decoded.Positions[property] != want {
					test.Fatalf("%s is %q, wanted %q", property, decoded.Positions[property], want)
				}
			}
		})
	}
}

// TestDecodeStaticPropertyPlacementOptionsRefusesWhatUpstreamRefuses is the other half.
//
// Each of these used to decode to the default, so a typo in a position or a property name produced a
// rule enforcing something the author did not write. Upstream's schema refuses every one.
func TestDecodeStaticPropertyPlacementOptionsRefusesWhatUpstreamRefuses(test *testing.T) {
	test.Parallel()

	for _, raw := range []string{
		`["nonsense"]`,
		`["static getter", {"notAThing": "property assignment"}]`,
		`["static getter", {"displayName": "nonsense"}]`,
		`["static getter", {"displayName": "property assignment"}, "static public field"]`,
		// A bare string, which the config layer never delivers to a list rule.
		`"static getter"`,
	} {
		if decoded, decodeStaticPropertyPlacementOptionsError := DecodeStaticPropertyPlacementOptions(
			[]byte(raw),
		); decodeStaticPropertyPlacementOptionsError == nil {
			test.Errorf("%s decoded to %+v; it must be refused", raw, decoded)
		}
	}
}

// TestStaticPropertyPlacementNilOptionsUsesTheDefault bypasses the decoder entirely.
//
// Every other fixture for this rule reaches the rule through the decoder, so nothing else can see
// the rule's own unconfigured fallback. A rule handed the zero `rule.Given` would otherwise read a
// nil map, find no position for any property, and go silent on everything.
func TestStaticPropertyPlacementNilOptionsUsesTheDefault(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTyped(test, StaticPropertyPlacement, staticPropertyPlacementFile,
		"class MyComponent extends React.Component { propTypes = {}; render(){ return null; } }")
	rule_testing.ExpectFindings(test, result, "notStaticClassProp")
}

// TestStaticPropertyPlacementRequiresTheTypedHarness asserts the checker is genuinely needed.
//
// `GetSymbolAtLocation` on a nil checker returns nil rather than crashing, so a rule that lost its
// guard would go quietly narrower rather than announcing itself. The assignment arm is the half
// that needs resolution; the in-class arms do not, which is why the untyped run is asserted to be
// silent on an assignment and the typed run to report it.
func TestStaticPropertyPlacementRequiresTheTypedHarness(test *testing.T) {
	test.Parallel()

	if !StaticPropertyPlacement.NeedsTypeChecker {
		test.Fatal("the assignment arm resolves its receiver through the checker and must declare it")
	}
	source := "class MyComponent extends React.Component { render(){ return null; } }\nMyComponent.propTypes = {};"
	untyped := rule_testing.RunWithOptions(test, StaticPropertyPlacement, staticPropertyPlacementFile,
		source, DefaultStaticPropertyPlacementOptions())
	rule_testing.ExpectClean(test, untyped)

	typed := rule_testing.RunTypedWithOptions(test, StaticPropertyPlacement,
		staticPropertyPlacementFile, source, DefaultStaticPropertyPlacementOptions())
	rule_testing.ExpectFindings(test, typed, "notStaticClassProp")
}

// TestStaticPropertyPlacementFlowAliases pins the two names that map onto a different reported name.
//
// Upstream's `propTypes` predicate accepts a class field named `props` when it carries a type
// annotation, and its `contextTypes` predicate accepts one named `context` the same way. Both
// report under the mapped name rather than the written one, measured against the installed build:
// `props: {a: number}` produces a finding naming `propTypes`.
//
// The annotation is required. A field named `props` with no annotation is silent, which is what
// separates the alias from an ordinary field that happens to share the name. Upstream's corpus
// writes neither shape, so a mutation disabling the alias survived until these rows existed.
func TestStaticPropertyPlacementFlowAliases(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, sourceText, wantId, wantName string
	}{
		{
			"an annotated props field reports as propTypes",
			"class MyComponent extends React.Component { props: { a: number }; render(){ return null; } }",
			"declareOutsideClass", "propTypes",
		},
		{
			"an annotated context field reports as contextTypes",
			"class MyComponent extends React.Component { context: { a: number }; render(){ return null; } }",
			"declareOutsideClass", "contextTypes",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, StaticPropertyPlacement,
				staticPropertyPlacementFile, testCase.sourceText,
				staticPropertyPlacementDecode(test, `["property assignment"]`))
			rule_testing.ExpectFindings(test, result, testCase.wantId)
			if !strings.Contains(result.Diagnostics[0].Message.Description, "'"+testCase.wantName+"'") {
				test.Fatalf("message %q does not name %q",
					result.Diagnostics[0].Message.Description, testCase.wantName)
			}
		})
	}

	// An unannotated field named `props` is not the alias, so it is not one of the six names and is
	// silent. Measured.
	plain := rule_testing.RunTypedWithOptions(test, StaticPropertyPlacement,
		staticPropertyPlacementFile,
		"class MyComponent extends React.Component { props = {}; render(){ return null; } }",
		staticPropertyPlacementDecode(test, `["property assignment"]`))
	rule_testing.ExpectClean(test, plain)
}

// TestStaticPropertyPlacementMergedReceiverDeclaration pins the declaration loop.
//
// Declaration merging puts an `interface MyComponent` written above the class at declaration index
// zero, so a rule reading `symbol.Declarations[0]` instead of looping goes silent on it. Measured:
// the installed build reports, so the loop is what reproduces upstream and the index would be a
// silent false negative. This is the index-zero trap this tree names for six other rules.
func TestStaticPropertyPlacementMergedReceiverDeclaration(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTypedWithOptions(test, StaticPropertyPlacement,
		staticPropertyPlacementFile,
		"interface MyComponent { a: number }\nclass MyComponent extends React.Component { render(){ return null; } }\nMyComponent.propTypes = {};",
		staticPropertyPlacementDecode(test, `["static public field"]`))
	rule_testing.ExpectFindings(test, result, "notStaticClassProp")
}
