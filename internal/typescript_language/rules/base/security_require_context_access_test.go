package base

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// securityRequireContextAccessFile is where the fixtures pretend to live.
const securityRequireContextAccessFile = "/repository/source/SecurityRequireContextAccess.ts"

// securityRequireContextAccessCatalogOptions wires the rule for an invented library catalog.
//
// It keeps the shape of the wiring the oracle below was driven with, and only the names are new: three
// requirements, the first unlocked by either of two shared decorators, each of the other two by a
// decorator of its own or either shared one. The rule compares these names only for equality, so a
// consistent renaming leaves every verdict the oracle gave unchanged. A simpler wiring, one key and one
// decorator, would have let the fixtures agree with a rule configured unlike any project that uses it.
func securityRequireContextAccessCatalogOptions() SecurityRequireContextAccessOptions {
	return securityRequireContextAccessOptions(`[
		{"contextKey":"PatronRequestContextKey",
		 "requiresAny":["RequireLibraryCard","WithLibraryCard"]},
		{"contextKey":"LibrarianRequestContextKey",
		 "requiresAny":["RequireStaffBadge","RequireLibraryCard","WithLibraryCard"]},
		{"contextKey":"BranchRequestContextKey",
		 "requiresAny":["RequireBranchCode","RequireLibraryCard","WithLibraryCard"]}
	]`)
}

// securityRequireContextAccessOptions builds options from a requirements array, through the real decoder.
//
// Through the decoder rather than by building the struct, because the decoder is where the two
// schema constraints live -- both fields required, and `requiresAny` non-empty -- and neither has
// an upstream counterpart to inherit correctness from.
func securityRequireContextAccessOptions(requirementsJson string) SecurityRequireContextAccessOptions {
	decoded, decodeContextRequiresAccessOptionsError := DecodeContextRequiresAccessOptions(
		[]byte(`{"requirements":` + requirementsJson + `}`))
	if decodeContextRequiresAccessOptionsError != nil {
		panic("the fixture options do not decode: " + decodeContextRequiresAccessOptionsError.Error())
	}
	return decoded
}

// securityRequireContextAccessCase is one measured row.
type securityRequireContextAccessCase struct {
	name       string
	sourceText string
	options    SecurityRequireContextAccessOptions
	// wantKeys is the context key each finding names, in order. nil means the case is clean.
	wantKeys []string
}

func runContextRequiresAccess(
	test *testing.T,
	testCase securityRequireContextAccessCase,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunWithOptions(test, SecurityRequireContextAccess, securityRequireContextAccessFile,
		testCase.sourceText, testCase.options)
}

// These fixtures are measured rather than imported, because this rule is ours and has no upstream
// corpus.
//
// The brief warns that a fixture a porter invents encodes the same belief as the port, so it passes
// for exactly the reason the code is wrong. With no corpus that risk is live rather than
// theoretical, and the mitigation is the source repository: the original TypeScript rule was loaded
// into the ESLint Linter with its project's wiring, the shape securityRequireContextAccessCatalogOptions
// keeps under new names, and driven over forty-six inputs. Every expectation below is what that run
// answered, not what the source reads like it should answer.
//
// Two of those answers contradict a careful reading of the source, and both are pinned below in
// TestContextRequiresAccessSurprises. Three more inputs turned out to be parse errors rather than
// cases, and are recorded in TestContextRequiresAccessUnmeasurableShapes.
func securityRequireContextAccessFiresCases() []securityRequireContextAccessCase {
	return []securityRequireContextAccessCase{
		// The option form standard decorators leave: the injection as an entry of a method
		// decorator's `parameters`, naming the parameter at its index. It reports as the parameter
		// form does, and two entries report in parameter order, each naming its own key.
		{
			"option form: unprotected reports",
			"class A { @GraphQlQuery(() => X, { parameters: [InjectRequestContext(PatronRequestContextKey)] }) m(a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"option form: two keys in parameter order",
			"class A { @GraphQlMutation(() => X, { parameters: [InjectRequestContext(LibrarianRequestContextKey), InjectRequestContext(BranchRequestContextKey)] }) m(l: string, b: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"LibrarianRequestContextKey", "BranchRequestContextKey"},
		},
		// Base's standard-decorators rename of the factory, `RequestContextValue`, is an injection
		// in both forms, so the rename can't take a protected key past the check.
		{
			"renamed factory: option form reports",
			"class A { @GraphQlQuery(() => X, { parameters: [RequestContextValue(PatronRequestContextKey)] }) m(a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"lowerCamelCase factory: option form reports",
			"class A { @GraphQlMutation(() => X, { parameters: [undefined, requestContextValue(LibrarianRequestContextKey)] }) m(first: string, l: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"LibrarianRequestContextKey"},
		},
		{
			"renamed factory: parameter form reports",
			"class A { m(@RequestContextValue(BranchRequestContextKey) b: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"BranchRequestContextKey"},
		},
		{
			"bare: unprotected reports",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"bare: a decorator for a different key does not protect",
			"class A { @RequireBranchCode() m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"class decorator, wrong one",
			"@RequireBranchCode() class A { m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"member-access key resolves to the property",
			"class A { m(@InjectRequestContext(Keys.PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"no annotation at all is NOT soft use",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"parameter property, unprotected",
			"class A { constructor(@InjectRequestContext(PatronRequestContextKey) private a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"defaulted parameter, unprotected",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string = 'x') {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"two protected keys, both unprotected",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string, @InjectRequestContext(BranchRequestContextKey) b: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey", "BranchRequestContextKey"},
		},
		{
			"two keys, decorator satisfies only one",
			"class A { @RequireBranchCode() m(@InjectRequestContext(PatronRequestContextKey) a: string, @InjectRequestContext(BranchRequestContextKey) b: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"same key twice reports once",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string, @InjectRequestContext(PatronRequestContextKey) b: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"import alias resolves to the exported name",
			"import { PatronRequestContextKey as AK } from 'x';\nclass A { m(@InjectRequestContext(AK) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"non-aliased import is unaffected",
			"import { PatronRequestContextKey } from 'x';\nclass A { m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"computed method name",
			"class A { [key](@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"static method, unprotected",
			"class A { static m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"getter with a decorated parameter is not a method definition shape",
			"class A { set m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
		{
			"librarian key, unprotected",
			"class A { m(@InjectRequestContext(LibrarianRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"LibrarianRequestContextKey"},
		},
		{
			"namespaced access decorator does not match",
			"class A { @Access.RequireLibraryCard() m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			[]string{"PatronRequestContextKey"},
		},
	}
}

func securityRequireContextAccessSilentCases() []securityRequireContextAccessCase {
	return []securityRequireContextAccessCase{
		// The option form's exits are the parameter form's: an access decorator on the method, a
		// parameter that admits a missing value, and a field resolver. The second pins that soft
		// use is read off the parameter the entry's index names, the second one here.
		{
			"option form: protected by an access decorator",
			"class A { @RequireLibraryCard() @GraphQlQuery(() => X, { parameters: [InjectRequestContext(PatronRequestContextKey)] }) m(a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"option form: soft use on the indexed parameter",
			"class A { @GraphQlQuery(() => X, { parameters: [undefined, InjectRequestContext(PatronRequestContextKey)] }) m(first: string, a?: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		// An unreadable list is silent where nothing hidden in it could be unprotected: the decorators
		// here satisfy every configured key (WithLibraryCard is in all three requirements), and a
		// field resolver is exempt. A hole and `undefined` are readable markers, not gaps.
		{
			"option form: unreadable but every key is protected",
			"class A { @WithLibraryCard() @GraphQlQuery(() => X, { parameters: injections }) m(a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"option form: unreadable under a field resolver",
			"class A { @GraphQlFieldResolver(() => X, { parameters: [...shared] }) m(a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"option form: holes and undefined are readable",
			"class A { @GraphQlQuery(() => X, { parameters: [, undefined, InjectRequestContext(PatronRequestContextKey)] }) m(a: string, b: string, c?: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		// The renamed factory takes the same exits, and the keyless `RequestContext()` that replaces
		// `InjectRequestContext()` names no key, so it has nothing to protect.
		{
			"renamed factory: protected by an access decorator",
			"class A { @RequireStaffBadge() @GraphQlMutation(() => X, { parameters: [RequestContextValue(LibrarianRequestContextKey)] }) m(l: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"lowerCamelCase factory: the keyless context",
			"class A { @GraphQlQuery(() => X, { parameters: [requestContext()] }) m(context: object) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"renamed factory: the keyless context",
			"class A { @GraphQlQuery(() => X, { parameters: [RequestContext()] }) m(context: object) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"option form: a field resolver is exempt",
			"class A { @GraphQlFieldResolver(() => X, { parameters: [InjectRequestContext(PatronRequestContextKey)] }) m(a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"bare: method decorator protects",
			"class A { @RequireLibraryCard() m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"bare: the other alternative also protects",
			"class A { @WithLibraryCard() m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"class decorator protects",
			"@RequireLibraryCard() class A { m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"unconfigured key is ignored",
			"class A { m(@InjectRequestContext(SomeOtherKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"computed member access does not resolve",
			"class A { m(@InjectRequestContext(Keys['PatronRequestContextKey']) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"soft use: optional parameter",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a?: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"soft use: union with undefined",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string | undefined) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"soft use: union with null",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string | null) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"soft use: any",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: any) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"soft use: unknown",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: unknown) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"soft use: void",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: void) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"soft use: bare undefined annotation",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: undefined) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"nested union counts as soft use",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string | (number | null)) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"GraphQlFieldResolver exempts the method",
			"class A { @GraphQlFieldResolver() m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"parameter property, optional is soft use",
			"class A { constructor(@InjectRequestContext(PatronRequestContextKey) private a?: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"defaulted parameter, optional-typed is soft use",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string | undefined = undefined) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"two keys, one decorator satisfies both",
			"class A { @RequireLibraryCard() m(@InjectRequestContext(PatronRequestContextKey) a: string, @InjectRequestContext(BranchRequestContextKey) b: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"import alias, protected",
			"import { PatronRequestContextKey as AK } from 'x';\nclass A { @RequireLibraryCard() m(@InjectRequestContext(AK) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"an alias TO a configured name from something else",
			"import { Something as PatronRequestContextKey } from 'x';\nclass A { m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"a different decorator entirely is ignored",
			"class A { m(@InjectSomethingElse(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"decorator with no argument",
			"class A { m(@InjectRequestContext() a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"bare decorator, not a call",
			"class A { m(@InjectRequestContext a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"librarian key, its own alternative",
			"class A { @RequireStaffBadge() m(@InjectRequestContext(LibrarianRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"branch key, its own alternative",
			"class A { @RequireBranchCode() m(@InjectRequestContext(BranchRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"bare access decorator, not a call",
			"class A { @RequireLibraryCard m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"empty requirements: rule is inert",
			"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessOptions("[]"),
			nil,
		},
		{
			"parameter property, class-protected",
			"@RequireLibraryCard() class A { constructor(@InjectRequestContext(PatronRequestContextKey) private readonly a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"alias TO a configured name (recheck)",
			"import { Something as PatronRequestContextKey } from 'x';\nclass A { m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"bare access decorator, not a call (recheck)",
			"class A { @RequireLibraryCard m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
		{
			"bare access decorator on the class",
			"@RequireLibraryCard class A { m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			securityRequireContextAccessCatalogOptions(),
			nil,
		},
	}
}

func TestContextRequiresAccessFires(test *testing.T) {
	test.Parallel()

	for _, testCase := range securityRequireContextAccessFiresCases() {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			wantIds := make([]string, len(testCase.wantKeys))
			for index := range testCase.wantKeys {
				wantIds[index] = "missingProtector"
			}
			rule_testing.ExpectFindings(test, runContextRequiresAccess(test, testCase), wantIds...)
		})
	}
}

func TestContextRequiresAccessStaysSilent(test *testing.T) {
	test.Parallel()

	for _, testCase := range securityRequireContextAccessSilentCases() {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runContextRequiresAccess(test, testCase))
		})
	}
}

// Which key each finding names, which the message-id assertions above cannot see.
//
// A method injecting two protected keys reports twice, and the two findings must name different
// keys. A rule that found the right methods through the wrong key would report the right count with
// the wrong word, and would tell the reader to add a decorator that fixes nothing.
func TestContextRequiresAccessNamesTheKey(test *testing.T) {
	test.Parallel()

	for _, testCase := range securityRequireContextAccessFiresCases() {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runContextRequiresAccess(test, testCase)
			if len(result.Diagnostics) != len(testCase.wantKeys) {
				test.Fatalf("wanted %d findings, got %d", len(testCase.wantKeys),
					len(result.Diagnostics))
			}
			for index, wantKey := range testCase.wantKeys {
				got := result.Diagnostics[index].Message.Description
				needle := "injects `" + wantKey + "`"
				if !strings.Contains(got, needle) {
					test.Errorf("finding %d rendered\n  %q\nwhich does not name the key %q",
						index, got, wantKey)
				}
			}
		})
	}
}

// Two answers that contradict a careful reading of the source, both measured.
//
// These are the rows that justify building an oracle at all. Reading the source, both look like they
// should go the other way, and a port written from the source alone would have got both wrong while
// every other fixture stayed green.
//
//	an alias TO a configured name    `import { Something as PatronRequestContextKey }` reads as
//	                                 though it should protect, since the injection site spells the
//	                                 configured key. It does NOT: the alias map is keyed by LOCAL
//	                                 name, so the configured spelling maps AWAY to `Something`.
//	                                 That is correct rather than unfortunate -- the local name is a
//	                                 different symbol that happens to share a spelling.
//	a bare access decorator          `@RequireLibraryCard` without parentheses reads as though it
//	                                 should not match, because the exemption check next to it
//	                                 accepts calls only. It DOES: the access check uses a different
//	                                 helper that also accepts a bare identifier.
func TestContextRequiresAccessSurprises(test *testing.T) {
	test.Parallel()

	cases := []securityRequireContextAccessCase{
		{
			name: "an alias TO a configured name protects nothing and is clean",
			sourceText: "import { Something as PatronRequestContextKey } from 'x';\n" +
				"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			options:  securityRequireContextAccessCatalogOptions(),
			wantKeys: nil,
		},
		{
			name: "the control: the same import unaliased DOES report",
			sourceText: "import { PatronRequestContextKey } from 'x';\n" +
				"class A { m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			options:  securityRequireContextAccessCatalogOptions(),
			wantKeys: []string{"PatronRequestContextKey"},
		},
		{
			name: "a bare access decorator with no parentheses protects",
			sourceText: "class A { @RequireLibraryCard " +
				"m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			options:  securityRequireContextAccessCatalogOptions(),
			wantKeys: nil,
		},
		{
			name: "the control: a bare decorator of the WRONG name does not protect",
			sourceText: "class A { @RequireBranchCode " +
				"m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			options:  securityRequireContextAccessCatalogOptions(),
			wantKeys: []string{"PatronRequestContextKey"},
		},
		{
			name: "a namespaced access decorator does NOT protect, called or not",
			sourceText: "class A { @Access.RequireLibraryCard() " +
				"m(@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
			options:  securityRequireContextAccessCatalogOptions(),
			wantKeys: []string{"PatronRequestContextKey"},
		},
		{
			name: "but a namespaced KEY does resolve, by its property",
			sourceText: "class A { " +
				"m(@InjectRequestContext(Keys.PatronRequestContextKey) a: string) {} }",
			options:  securityRequireContextAccessCatalogOptions(),
			wantKeys: []string{"PatronRequestContextKey"},
		},
		{
			name:       "an unannotated parameter is NOT soft use, though implicit any would be",
			sourceText: "class A { m(@InjectRequestContext(PatronRequestContextKey) a) {} }",
			options:    securityRequireContextAccessCatalogOptions(),
			wantKeys:   []string{"PatronRequestContextKey"},
		},
		{
			name:       "the control: an explicit any IS soft use",
			sourceText: "class A { m(@InjectRequestContext(PatronRequestContextKey) a: any) {} }",
			options:    securityRequireContextAccessCatalogOptions(),
			wantKeys:   nil,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runContextRequiresAccess(test, testCase)
			if len(testCase.wantKeys) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			wantIds := make([]string, len(testCase.wantKeys))
			for index := range testCase.wantKeys {
				wantIds[index] = "missingProtector"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}
}

// Three shapes our parser accepts and the ESLint oracle rejects, so their verdicts are unmeasured.
//
// This is a parser difference rather than a rule difference, and it is the one thing about this port
// that has no analogue in an upstream port: normally the oracle and the target parse the same
// language. Here `@typescript-eslint/parser` answers `Decorators are not valid here` for a decorated
// constructor, a decorated parameter on a plain function, and decorators inside a class expression,
// while typescript-go parses all three without a diagnostic.
//
// So this rule will meet them and the oracle cannot say what should happen. Rather than invent a
// verdict, the behaviour is asserted as whatever the ported logic does, with the reasoning recorded:
//
//	a decorated constructor    treated like any other member, which is what the source's own
//	                          `MethodDefinition` visitor does for constructors in ESTree.
//	a plain function           NOT a member, so no listener sees it, matching the source's visitor.
//	a class expression         its members are visited and its decorators collected, because the
//	                          source's class lookup accepts `ClassExpression` explicitly.
//
// Measured separately: none of the three occurs anywhere in the source project's code today, so
// nothing turns on these answers in practice. If one appears, this test is where the decision was
// recorded rather than inferred.
func TestContextRequiresAccessUnmeasurableShapes(test *testing.T) {
	test.Parallel()

	cases := []securityRequireContextAccessCase{
		{
			name: "a decorated constructor is a member like any other",
			sourceText: "class A { @RequireLibraryCard() constructor(" +
				"@InjectRequestContext(PatronRequestContextKey) private a: string) {} }",
			options:  securityRequireContextAccessCatalogOptions(),
			wantKeys: nil,
		},
		{
			name: "an unprotected constructor reports",
			sourceText: "class A { constructor(" +
				"@InjectRequestContext(PatronRequestContextKey) private a: string) {} }",
			options:  securityRequireContextAccessCatalogOptions(),
			wantKeys: []string{"PatronRequestContextKey"},
		},
		{
			name:       "a plain function is not a member and is never checked",
			sourceText: "function m(@InjectRequestContext(PatronRequestContextKey) a: string) {}",
			options:    securityRequireContextAccessCatalogOptions(),
			wantKeys:   nil,
		},
		{
			name: "a class expression's members are checked",
			sourceText: "const A = class { " +
				"m(@InjectRequestContext(PatronRequestContextKey) a: string) {} };",
			options:  securityRequireContextAccessCatalogOptions(),
			wantKeys: []string{"PatronRequestContextKey"},
		},
		{
			name: "and a class expression's decorators protect its members",
			sourceText: "const A = @RequireLibraryCard() class { " +
				"m(@InjectRequestContext(PatronRequestContextKey) a: string) {} };",
			options:  securityRequireContextAccessCatalogOptions(),
			wantKeys: nil,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runContextRequiresAccess(test, testCase)
			if len(testCase.wantKeys) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			wantIds := make([]string, len(testCase.wantKeys))
			for index := range testCase.wantKeys {
				wantIds[index] = "missingProtector"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}
}

// With no requirements configured the rule registers no listener at all.
//
// This is the source's `if(requirementMap.size === 0) return {}`, and it is the property that makes
// the rule's finding count on an unwired project structurally zero rather than evidence of clean
// code. It is also why this port ships registered and unenabled: enabling it without requirements
// would look enabled while enforcing nothing.
//
// Asserted on the listener set rather than on findings, because that is the layer where the
// difference exists -- an empty requirement map matches nothing either way, so no fixture over
// findings could tell a guarded rule from an unguarded one.
func TestContextRequiresAccessRegistersNothingUnconfigured(test *testing.T) {
	test.Parallel()

	listenersFor := func(options rule.Given[SecurityRequireContextAccessOptions]) rule.Listeners {
		return SecurityRequireContextAccess.Run(rule.Context{}, options)
	}

	if got := len(listenersFor(rule.Given[SecurityRequireContextAccessOptions]{})); got != 0 {
		test.Errorf("nil options registered %d listeners, wanted none", got)
	}
	if got := len(listenersFor(rule.Configured(SecurityRequireContextAccessOptions{}))); got != 0 {
		test.Errorf("an empty requirement list registered %d listeners, wanted none", got)
	}
	// The control: a configured requirement registers, so the zeros above are the guard rather
	// than a rule that never registers at all.
	if got := len(listenersFor(rule.Configured(securityRequireContextAccessCatalogOptions()))); got == 0 {
		test.Error("the catalog wiring registered no listeners")
	}
}

// The decoder, which enforces the two constraints the source states in its JSON schema.
//
// We have no schema layer, so an entry missing `contextKey` or carrying an empty `requiresAny` would
// be accepted silently. The second is the dangerous one: it reports on every injection of that key
// with a message naming no decorator to add.
func TestDecodeContextRequiresAccessOptions(test *testing.T) {
	test.Parallel()

	test.Run("nil input yields an empty list", func(test *testing.T) {
		test.Parallel()
		decoded, decodeContextRequiresAccessOptionsError := DecodeContextRequiresAccessOptions(nil)
		if decodeContextRequiresAccessOptionsError != nil {
			test.Fatalf("unexpected error: %v", decodeContextRequiresAccessOptionsError)
		}
		if len(decoded.Requirements) != 0 {
			test.Error("nil input produced requirements")
		}
	})

	test.Run("a requirement with no contextKey is rejected", func(test *testing.T) {
		test.Parallel()
		if _, decodeContextRequiresAccessOptionsError := DecodeContextRequiresAccessOptions(
			[]byte(`{"requirements":[{"requiresAny":["A"]}]}`)); decodeContextRequiresAccessOptionsError == nil {
			test.Error("a requirement naming no key decoded")
		}
	})

	test.Run("an empty requiresAny is rejected", func(test *testing.T) {
		test.Parallel()
		if _, decodeContextRequiresAccessOptionsError := DecodeContextRequiresAccessOptions(
			[]byte(`{"requirements":[{"contextKey":"K","requiresAny":[]}]}`),
		); decodeContextRequiresAccessOptionsError == nil {
			test.Error("a requirement nothing could satisfy decoded")
		}
	})

	test.Run("the catalog wiring decodes", func(test *testing.T) {
		test.Parallel()
		if _, decodeContextRequiresAccessOptionsError := DecodeContextRequiresAccessOptions(
			[]byte(
				`{"requirements":[{"contextKey":"PatronRequestContextKey",` +
					`"requiresAny":["RequireLibraryCard","WithLibraryCard"]}]}`),
		); decodeContextRequiresAccessOptionsError != nil {
			test.Errorf(
				"the catalog wiring did not decode: %v",
				decodeContextRequiresAccessOptionsError,
			)
		}
	})
}

// Parameter shapes that must not take the linter down.
//
// A probe written while checking whether this rule needed the upstream `resolveDecoratedParameterNode`
// helper panicked on the third of these: `Node.Text()` raises `Unhandled case in Node.Text:
// *ast.BindingPattern` for a destructured parameter name. The walk recovers per file rather than per
// rule, so one such panic costs every rule its verdict on that file.
//
// This rule is safe by construction rather than by guard -- it never reads a parameter's name, only
// its decorators, its type annotation and its question token, and it reports on the enclosing
// member's name rather than the parameter's. These rows turn that argument into a measurement, since
// an argument about what a rule does not call is exactly the kind that stops being true after an
// edit.
func TestContextRequiresAccessSurvivesUnusualParameters(test *testing.T) {
	test.Parallel()

	for _, source := range []string{
		// A destructured parameter, whose name is a binding pattern rather than an identifier.
		"class A { m(@InjectRequestContext(PatronRequestContextKey) { a }: { a: string }) {} }",
		"class A { m(@InjectRequestContext(PatronRequestContextKey) [a]: string[]) {} }",
		// A rest parameter.
		"class A { m(@InjectRequestContext(PatronRequestContextKey) ...rest: string[]) {} }",
		// A computed member name, where the enclosing member's own name is not an identifier
		// either, so the report target falls back to the member itself.
		"class A { [computed](@InjectRequestContext(PatronRequestContextKey) a: string) {} }",
	} {
		test.Run(source, func(test *testing.T) {
			test.Parallel()
			// The assertion is that this returns at all. What it reports is covered above; a panic
			// here would be invisible to every other test in this file, which all use ordinary
			// parameters.
			rule_testing.RunWithOptions(test, SecurityRequireContextAccess, securityRequireContextAccessFile,
				source, securityRequireContextAccessCatalogOptions())
		})
	}
}

// A `parameters` option the rule can't read reports at each place it can't read, under the message
// for that way, so an injection hidden there is never read as none. One finding each, and the span is
// the part to rewrite: the value, the spread, or the entry.
func TestContextRequiresAccessReportsAListItCannotRead(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantId     string
		wantSpan   string
	}{
		{"a list built elsewhere",
			"const injections = [InjectRequestContext(PatronRequestContextKey)]; class A { @GraphQlQuery(() => X, { parameters: injections }) m(a: string) {} }",
			"unreadableParametersList", "injections"},
		// RequireStaffBadge establishes access to the librarian key alone, so the list could still
		// hide a patron or branch injection: protecting one key is not protecting all.
		{"a list built elsewhere under a decorator that protects one key",
			"const injections = [InjectRequestContext(PatronRequestContextKey)]; class A { @RequireStaffBadge() @GraphQlQuery(() => X, { parameters: injections }) m(a: string) {} }",
			"unreadableParametersList", "injections"},
		{"a shorthand list",
			"const parameters = [InjectRequestContext(PatronRequestContextKey)]; class A { @GraphQlQuery(() => X, { parameters }) m(a: string) {} }",
			"unreadableParametersList", "parameters"},
		{"a spread, reported once though entries follow",
			"class A { @GraphQlQuery(() => X, { parameters: [...shared, InjectRequestContext(PatronRequestContextKey)] }) m(a: string, b: string) {} }",
			"unreadableParametersSpread", "...shared"},
		{"an entry that is a name",
			"const inject = InjectRequestContext(PatronRequestContextKey); class A { @GraphQlQuery(() => X, { parameters: [inject] }) m(a: string) {} }",
			"unreadableParametersEntry", "inject"},
		{"an entry past the last parameter",
			"class A { @GraphQlQuery(() => X, { parameters: [undefined, InjectRequestContext(PatronRequestContextKey)] }) m(a: string) {} }",
			"unreadableParametersPastEnd", "InjectRequestContext(PatronRequestContextKey)"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, SecurityRequireContextAccess, securityRequireContextAccessFile,
				testCase.sourceText, securityRequireContextAccessCatalogOptions())
			rule_testing.ExpectFindings(test, result, testCase.wantId)
			source := result.SourceFile.Text()
			got := source[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
			if got != testCase.wantSpan {
				test.Errorf("span: expected %q, got %q", testCase.wantSpan, got)
			}
			if !strings.Contains(result.Diagnostics[0].Message.Description, "`@GraphQlQuery`") {
				test.Errorf("the message does not name the owning decorator: %q",
					result.Diagnostics[0].Message.Description)
			}
		})
	}
}
