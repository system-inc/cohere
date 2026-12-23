package adamic

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// predicateFixture is one program of testdata/no_type_predicate and the rule's verdict on it: the message id
// it reports, or "" for none, and for an unproven body the obligation the message names, as stage 0 words it.
type predicateFixture struct {
	id     string
	reason string

	// narrower is why the rule reports a body Adamic's stage 0 accepts or stops on for another reason, which is
	// sound since the rule then accepts less. Empty when stage 0 refuses the predicate too.
	narrower string
}

// predicateFixtures holds each program in testdata/no_type_predicate, by its name. The task's (a) pair and
// Adamic's two (a) fixtures lead; `refused-` are stage 0's TestUnprovenPredicateReturnsAreRefused, `proven-`
// its TestPredicateBodiesAreProven and `body-` its TestPredicateBodyProof, each row a program; `w1-` to `w4-`
// are where the port would have been wider than stage 0; `helper-` and `condition-` are the cell verifier's own;
// the rest are the rule's own.
var predicateFixtures = map[string]predicateFixture{
	"assert-condition-proven":         {},
	"assert-condition-helper":         {id: "unprovenPredicate", reason: "branch is not a trusted parameter check"},
	"assert-condition-runtime-switch": {id: "unprovenPredicate", reason: "branch is not a trusted parameter check"},
	"predicate-parameter-reassigned":  {id: "unprovenPredicate", reason: "the predicate parameter is assigned"},

	"refused-unconditional-true":          {id: "unprovenPredicate", reason: "true return"},
	"refused-different-variable":          {id: "unprovenPredicate", reason: "return expression"},
	"refused-wider-narrowing":             {id: "unprovenPredicate", reason: "true return narrows to number, not 1"},
	"refused-partial-true-set":            {id: "unprovenPredicate", reason: "does not match"},
	"refused-narrower-narrowing":          {id: "unprovenPredicate", reason: "false return"},
	"refused-false-branch-lie":            {id: "unprovenPredicate", reason: "false return"},
	"refused-positive-number":             {id: "unprovenPredicate", reason: "return expression"},
	"refused-opaque-call":                 {id: "unprovenPredicate", reason: "return expression"},
	"refused-modified-parameter":          {id: "unprovenPredicate", reason: "parameter is assigned"},
	"refused-captured-write":              {id: "unprovenPredicate", reason: "parameter is assigned"},
	"refused-aliased-discriminant-call":   {id: "unprovenPredicate", reason: "true return"},
	"refused-aliased-discriminant-write":  {id: "unprovenPredicate", reason: "true return"},
	"refused-aliased-discriminant-getter": {id: "unprovenPredicate", reason: "true return"},
	"refused-nominal-guard-mismatch":      {id: "unprovenPredicate", reason: "true return"},
	"refused-nominal-assertion-mismatch":  {id: "unprovenPredicate", reason: "normal return"},
	"refused-assertion-empty":             {id: "unprovenPredicate", reason: "normal return"},
	"refused-assertion-early-return":      {id: "unprovenPredicate", reason: "normal return"},
	"refused-assertion-wrong-branch":      {id: "unprovenPredicate", reason: "normal return"},
	"refused-assertion-call-invalidation": {id: "unprovenPredicate", reason: "normal return"},
	"refused-assert-cond-empty":           {id: "unprovenPredicate", reason: "normal return"},
	"refused-assert-cond-false":           {id: "unprovenPredicate", reason: "normal return"},
	"refused-assert-cond-nonboolean":      {id: "unprovenPredicate", reason: "asserted condition's truthiness"},
	"refused-default-argument":            {id: "unprovenPredicate", reason: "unchanged plain parameter"},
	"refused-unknown-control-flow":        {id: "unprovenPredicate", reason: "return paths"},

	"proven-typeof":                 {},
	"proven-typeof-early-false":     {},
	"proven-not-undefined":          {},
	"proven-literal-left":           {},
	"proven-either-literal":         {},
	"proven-literal-then-return":    {},
	"proven-assertion-throw":        {},
	"proven-assertion-return-first": {},
	"proven-assert-condition":       {},
	"proven-arrow":                  {},

	"body-condition-assertion":        {},
	"body-returning-fail":             {id: "unprovenPredicate", reason: "a failure helper can return normally"},
	"body-empty-condition-assertion":  {id: "unprovenPredicate", reason: "asserted condition's truthiness"},
	"body-condition-mutation":         {id: "unprovenPredicate", reason: "mutation invalidates the facts"},
	"body-diagnostic-work-on-failure": {},
	"body-typeof":                     {},
	"body-helper":                     {},
	"body-false-branch-lies":          {id: "unprovenPredicate", reason: "return expression"},
	"body-true-branch-lies":           {id: "unprovenPredicate", reason: "true return"},
	"body-mutation":                   {id: "unprovenPredicate", reason: "return expression"},
	"body-alias-mutation":             {id: "unprovenPredicate", reason: "return expression"},
	"body-recursive":                  {id: "unprovenPredicate", reason: "return expression"},
	"body-default-changes-input":      {id: "unprovenPredicate", reason: "unchanged plain parameter"},
	"body-empty-assertion":            {id: "unprovenPredicate", reason: "normal return"},

	"w1-default-writes-parameter": {
		id: "unprovenPredicate", reason: "the predicate parameter is assigned",
		narrower: "stage 0 accepts it, since its write scan reads the body alone, and Node's run shows the claim " +
			"is false; that is a hole in stage 0, for Adamic to close",
	},
	"w2-tagged-template": {
		id: "unprovenPredicate", reason: "true return",
		narrower: "stage 0 can't lower a TemplateStringsArray yet, so it gives no verdict on the predicate",
	},
	"w3-has-instance": {
		id: "unprovenPredicate", reason: "Symbol.hasInstance",
		narrower: "stage 0 can't lower a static member with a computed name yet, so it gives no verdict on the predicate",
	},
	"w4-eval": {
		id: "unprovenPredicate", reason: "`eval`",
		narrower: "stage 0 refuses any read of the global eval first",
	},
	"w4-arguments": {
		id: "unprovenPredicate", reason: "`arguments`",
		narrower: "stage 0 accepts it, which is sound there: a module is strict, so its arguments object aliases no " +
			"parameter, and a script's would",
	},

	"assertion-narrower-narrowing": {id: "unprovenPredicate", reason: "normal return has not narrowed x to number"},
	"never-call-same-file":         {},
	"instanceof-class":             {},
	"enum-tag": {
		id: "unprovenPredicate", reason: "`kind` is a tag that can lie",
		narrower: "stage 0 asks whether this enum's tags can lie, and a closed enum's can't; the rule refuses " +
			"every enum tag",
	},
	"discriminant-assertion": {},
	"discriminant-arrow":     {},

	"helper-chain":              {},
	"helper-assertion":          {},
	"condition-assertion-local": {},
}

// The readings of stage0.md's sixth column. stageZeroReadsAtTheClaim is Adamic.md#narrowing.claim-without-body's
// own wording, for a program stage 0 refuses at a claim in a type position, which the rule judges at each producer.
const (
	stageZeroReadsAtTheClaim = "stage 0 refuses at the claim, the gate refuses at the producer"
	stageZeroReadsNarrower   = "the gate is narrower"
	stageZeroReadsAgreement  = "agrees"

	// stageZeroReadsForms is a program whose inferred claim stage 0 refuses and the rule proves by
	// Adamic.md#narrowing.inferred-predicate-forms, which stage 0 owes as #xwkxcwh.
	stageZeroReadsForms = "stage 0 refuses the inferred claim, the gate proves it under narrowing.inferred-predicate-forms"

	// stageZeroReadsForwarder is a program whose inferred claim forwards to a proven predicate, which stage 0's
	// inferred path refuses as a call and Adamic.md#narrowing.proven-predicates admits.
	stageZeroReadsForwarder = "stage 0 refuses the inferred claim, the gate proves it through a proven callee"

	// stageZeroReadsBuiltin is a program whose inferred claim tests `instanceof` a built-in, which stage 0 refuses and
	// Adamic.md#narrowing.builtin-instanceof admits, owed to stage 0 as form (f) of #xwkxcwh. The program's
	// redefinition of what that `instanceof` asks is adamic/no-instanceof-redefinition's to report
	// (TestNoTypePredicateLeavesWhatNoFunctionMakesToTheAdamicSet).
	stageZeroReadsBuiltin = "stage 0 refuses the inferred claim, the gate proves it under narrowing.builtin-instanceof"

	// stageZeroReadsBuiltinPredicate is a program whose inferred claim calls `Array.isArray` on the parameter, which
	// Adamic.md#narrowing.builtin-predicates admits and stage 0 owes as form (g) of #xwkxcwh. Stage 0 stops before it
	// judges the claim, on a lowering gap of its own, so it gives no verdict the gate could agree with.
	stageZeroReadsBuiltinPredicate = "stage 0 gives no verdict on the inferred claim, the gate proves it under " +
		"narrowing.builtin-predicates"
)

// predicateFinding is one finding the rule makes on a program: its message id, the text it covers, and for an
// unproven claim the obligation it names, as stage 0 words it.
type predicateFinding struct {
	id     string
	span   string
	reason string
}

// predicateProducerFixture is one program of testdata/no_type_predicate whose claim is in a type position or is
// inferred by tsc, and the rule's findings on it, each at a function that makes a claim and none at a type
// position's.
type predicateProducerFixture struct {
	findings []predicateFinding

	// atTheClaim is that stage 0 refuses the program at a claim in a type position, which has no body. The rule is
	// silent there and judges each producer at its own declaration instead, as Adamic.md#narrowing.claim-without-body
	// admits until stage 0 holds the program's closed-world set of producers (#4jaf807).
	atTheClaim bool

	// narrower is as predicateFixture's.
	narrower string

	// ahead is how the rule goes ahead of stage 0 on a program it is silent on and stage 0 refuses as an unproven
	// inferred claim, by an Adamic ruling stage 0 doesn't hold yet: stageZeroReadsForms, stageZeroReadsForwarder or
	// stageZeroReadsBuiltin.
	ahead string

	// unjudged is how the rule proves, by an Adamic ruling stage 0 doesn't hold yet, a program stage 0 stops on before
	// it judges the claim, on a gap of its own: stageZeroReadsBuiltinPredicate.
	unjudged string
}

// predicateProducerFixtures holds the programs of testdata/no_type_predicate about who makes a claim, by name:
// `claim-` puts a claim in a type position, and its producers, or none, beside it; `inferred-` has a claim tsc
// infers and nothing in a type position, the three that Node fails among them; `form-` is each of Adamic's
// inferred-predicate forms, admitted and refused; `forward-` an inferred claim that calls a predicate; and
// refused-bodyless-signature is stage 0's own row of a function type.
// claim-ambient-guard and claim-cast-guard make a value of the type no producer made, which the adamic set's
// other rules report (TestNoTypePredicateLeavesWhatNoFunctionMakesToTheAdamicSet).
var predicateProducerFixtures = map[string]predicateProducerFixture{
	"refused-bodyless-signature": {atTheClaim: true},

	"claim-guard-type-proven":               {atTheClaim: true},
	"claim-interface-proven-implementation": {atTheClaim: true},
	"claim-interface-unproven-implementation": {
		findings:   []predicateFinding{{id: "unprovenPredicate", span: "value is string", reason: "return expression"}},
		atTheClaim: true,
	},
	"claim-inferred-arrow-unproven-helper": {
		atTheClaim: true,
		findings: []predicateFinding{
			{id: "unprovenPredicate", span: "value is string", reason: "return expression"},
			{
				id:     "unprovenInferredPredicate",
				span:   "(value) => looksLikeText(value)",
				reason: "`value is string`",
			},
		},
	},
	"claim-abstract-override": {
		findings:   []predicateFinding{{id: "unprovenPredicate", span: "value is string", reason: "return expression"}},
		atTheClaim: true,
	},
	"claim-object-literal-method": {
		findings:   []predicateFinding{{id: "unprovenPredicate", span: "value is string", reason: "return expression"}},
		atTheClaim: true,
	},
	// The optional chain is form (c), so the returned arrow proves its claim, and stage 0 stops at PetGuard first.
	"claim-returned-arrow": {atTheClaim: true},
	"claim-returned-arrow-union-in": {
		findings: []predicateFinding{{
			id:     "unprovenInferredPredicate",
			span:   "(pet) => 'meow' in pet",
			reason: "`pet is Cat`",
		}},
		atTheClaim: true,
	},
	"claim-this-interface": {
		findings: []predicateFinding{{id: "typePredicate", span: "this is Leaf"}},
	},
	"claim-declared-function": {
		findings: []predicateFinding{{id: "typePredicate", span: "value is string"}},
		narrower: "stage 0 refuses the ambient function declaration first, so it gives no verdict on the predicate",
	},
	"claim-overload-signature": {
		findings: []predicateFinding{{id: "typePredicate", span: "value is string"}},
		narrower: "stage 0 accepts an overload signature whose implementation proves its claim under the overload's " +
			"input (predicateOverloadProven); the rule reports every bodyless claim outside a type position",
	},
	"claim-ambient-guard": {atTheClaim: true},
	"claim-cast-guard":    {atTheClaim: true},

	// Form (c) proves the block body's optional chain; inferred-union-in holds a block body that stays reported.
	"inferred-block-body":    {},
	"inferred-filter-proven": {},
	"inferred-union-in": {
		findings: []predicateFinding{{
			id:     "unprovenInferredPredicate",
			span:   "function isCat(pet: Cat | Dog) {\n    return 'meow' in pet;\n}",
			reason: "return expression is not a trusted check on pet",
		}},
		narrower: "stage 0 refuses an `in` that narrows a union of object types wherever it's written, before any " +
			"predicate is judged, so it gives no verdict on the claim; the rule refuses the same `in`",
	},
	// Uint8Array is trusted at its widest instantiation, and the program's own Symbol.hasInstance, which Node's run
	// shows lying, is adamic/no-instanceof-redefinition's.
	"inferred-instanceof-builtin": {ahead: stageZeroReadsBuiltin},
	"inferred-every": {
		findings: []predicateFinding{{
			id:     "unprovenInferredPredicate",
			span:   "(list) => list.every(isText)",
			reason: "return expression is not a trusted check on list",
		}},
	},

	"form-a-const":           {ahead: stageZeroReadsForms},
	"form-a-as-const-member": {ahead: stageZeroReadsForms},
	"form-a-let": {
		findings: []predicateFinding{{
			id: "unprovenInferredPredicate", span: "(key) => key === poolTableKey", reason: "return expression",
		}},
	},
	"form-a-mutable-member": {
		findings: []predicateFinding{{
			id: "unprovenInferredPredicate", span: "(key) => key === poolKeys.table", reason: "return expression",
		}},
	},
	"form-b-const-member": {ahead: stageZeroReadsForms},
	"form-b-let": {
		findings: []predicateFinding{{
			id: "unprovenInferredPredicate", span: "(pet) => pet.kind === catKind", reason: "return expression",
		}},
	},
	"form-c-optional-chain": {ahead: stageZeroReadsForms},
	"form-c-undefined": {
		findings: []predicateFinding{{
			id:     "unprovenInferredPredicate",
			span:   "(answer) => answer?.outcome !== undefined",
			reason: "return expression",
		}},
	},
	"form-d-truthiness": {ahead: stageZeroReadsForms},
	"form-d-not-boolean": {
		findings: []predicateFinding{{
			id: "unprovenInferredPredicate", span: "(row) => !!row.done", reason: "return expression",
		}},
	},
	"form-e-object-in": {ahead: stageZeroReadsForms},

	"forward-proven":          {ahead: stageZeroReadsForwarder},
	"forward-proven-inferred": {ahead: stageZeroReadsForwarder},
	"forward-negated":         {ahead: stageZeroReadsForwarder},
	"forward-library":         {unjudged: stageZeroReadsBuiltinPredicate},
}

// predicateFixtureSources reads every program in testdata/no_type_predicate, by its name, and fails unless
// they are exactly the rows of predicateFixtures and predicateProducerFixtures, so no program goes unjudged, none
// is judged twice and no row names a missing one.
func predicateFixtureSources(test *testing.T) map[string]string {
	test.Helper()
	files, globError := filepath.Glob(filepath.Join("testdata", "no_type_predicate", "*.ts"))
	if globError != nil {
		test.Fatal(globError)
	}
	sources := map[string]string{}
	for _, file := range files {
		data, readError := os.ReadFile(file)
		if readError != nil {
			test.Fatal(readError)
		}
		sources[strings.TrimSuffix(filepath.Base(file), ".ts")] = string(data)
	}
	for name := range sources {
		_, body := predicateFixtures[name]
		_, producer := predicateProducerFixtures[name]
		if body == producer {
			test.Errorf("testdata/no_type_predicate/%s.ts wants a row in exactly one of predicateFixtures and "+
				"predicateProducerFixtures", name)
		}
	}
	for _, table := range []map[string]bool{
		predicateNames(predicateFixtures),
		predicateNames(predicateProducerFixtures),
	} {
		for name := range table {
			if _, present := sources[name]; !present {
				test.Errorf("a fixture row names %s, and testdata/no_type_predicate has no %s.ts", name, name)
			}
		}
	}
	return sources
}

// predicateNames is the set of a fixture table's names.
func predicateNames[Fixture any](table map[string]Fixture) map[string]bool {
	names := map[string]bool{}
	for name := range table {
		names[name] = true
	}
	return names
}

// TestNoTypePredicateJudgesEachBodyByStageZerosProof: each program's predicate is silent when its body proves
// it, and otherwise reported once, at the predicate, naming the obligation its body leaves unmet.
func TestNoTypePredicateJudgesEachBodyByStageZerosProof(test *testing.T) {
	test.Parallel()
	for name, source := range predicateFixtureSources(test) {
		fixture, body := predicateFixtures[name]
		if !body {
			continue
		}
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoTypePredicate, source)
			if fixture.id == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, fixture.id)
			for _, diagnostic := range result.Diagnostics {
				if !strings.Contains(diagnostic.Message.Description, fixture.reason) {
					test.Errorf("the finding says %q, want it to name %q",
						diagnostic.Message.Description, fixture.reason)
				}
			}
		})
	}
}

// predicateCompileProbe reports each of tsc's own diagnostics on a fixture, by its code, so a program that doesn't
// compile is never taken for a finding tsc lets through.
var predicateCompileProbe = rule.Rule[rule.NoOptions]{
	Name:             "test/type-check",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) {
				for _, diagnostic := range ruleContext.TypeChecker.GetDiagnostics(
					context.Background(),
					ruleContext.SourceFile,
				) {
					ruleContext.ReportNode(node, rule.Message{Id: fmt.Sprintf("TS%d", diagnostic.Code())})
				}
			},
		}
	},
}

// TestNoTypePredicateJudgesEachProducerAtItsOwnDeclaration: in each program about who makes a claim, the rule is
// silent at a claim in a type position and reports each function whose own claim, written or inferred, its body
// doesn't prove, where that function is written: a class member implementing an interface's, an override of an
// abstract method, an object literal's method, and an arrow assigned or returned as the type. A `this` predicate,
// a declared function and an overload signature keep reporting. Each program compiles, so each finding is one tsc
// would let through.
func TestNoTypePredicateJudgesEachProducerAtItsOwnDeclaration(test *testing.T) {
	test.Parallel()
	for name, source := range predicateFixtureSources(test) {
		fixture, producer := predicateProducerFixtures[name]
		if !producer {
			continue
		}
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamic(test, predicateCompileProbe, source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := runAdamic(test, NoTypePredicate, source)
			text := rule_testing.FixtureText(source)
			var got []string
			var want []string
			for _, diagnostic := range result.Diagnostics {
				got = append(got, diagnostic.Message.Id+": "+text[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			for _, finding := range fixture.findings {
				want = append(want, finding.id+": "+finding.span)
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				test.Fatalf("the findings are %q, want %q", got, want)
			}
			for _, diagnostic := range result.Diagnostics {
				for _, finding := range fixture.findings {
					if finding.id == diagnostic.Message.Id &&
						finding.span == text[diagnostic.Range.Pos():diagnostic.Range.End()] &&
						!strings.Contains(diagnostic.Message.Description, finding.reason) {
						test.Errorf("the finding at %q says %q, want it to name %q",
							finding.span, diagnostic.Message.Description, finding.reason)
					}
				}
			}
		})
	}
}

// TestNoTypePredicateLeavesWhatNoFunctionMakesToTheAdamicSet: a value of a predicate type that no function of the
// program made, a declared one or a boolean function cast to the type, is no producer this rule judges, so the
// type position's silence stays sound only beside the rule that reports each. So is a built-in's `instanceof` whose
// Symbol.hasInstance the program redefined: the trust in it stays sound only beside the rule that reports that.
func TestNoTypePredicateLeavesWhatNoFunctionMakesToTheAdamicSet(test *testing.T) {
	test.Parallel()
	sources := predicateFixtureSources(test)
	for name, fixture := range map[string]struct {
		run  func(test *testing.T, source string) rule_testing.Result
		id   string
		span string
	}{
		"claim-ambient-guard": {
			run: func(test *testing.T, source string) rule_testing.Result {
				return runAdamic(test, NoAmbientDeclarations, source)
			},
			id:   "ambientDeclaration",
			span: "guard",
		},
		"claim-cast-guard": {
			run: func(test *testing.T, source string) rule_testing.Result {
				return runAdamic(test, NoUncheckedCast, source)
			},
			id:   "uncheckedCast",
			span: "((value: unknown): boolean => value !== undefined) as GuardType<string>",
		},
		"inferred-instanceof-builtin": {
			run: func(test *testing.T, source string) rule_testing.Result {
				return runAdamic(test, NoInstanceofRedefinition, source)
			},
			id:   "hasInstanceDefined",
			span: "Symbol.hasInstance",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoTypePredicate, sources[name]))
			result := fixture.run(test, sources[name])
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, sources[name], result, fixture.span)
		})
	}
}

// predicateTypePositions is where each claim in a type position starts in a program, as `line:column`, both
// counted from 1, as stage 0 names the place it refuses.
func predicateTypePositions(test *testing.T, source string) map[string]bool {
	test.Helper()
	probe := rule.Rule[rule.NoOptions]{
		Name:             "test/type-positions",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindTypePredicate: func(node *ast.Node) {
					if predicateInTypePosition(node) {
						ruleContext.ReportNode(node, rule.Message{Id: "typePosition"})
					}
				},
			}
		},
	}
	text := rule_testing.FixtureText(source)
	positions := map[string]bool{}
	for _, diagnostic := range runAdamic(test, probe, source).Diagnostics {
		before := text[:diagnostic.Range.Pos()]
		line := strings.Count(before, "\n") + 1
		column := len(before) - strings.LastIndex(before, "\n")
		positions[fmt.Sprintf("%d:%d", line, column)] = true
	}
	return positions
}

// stageZeroRefusal is what stage 0 prints first when it refuses a predicate's body, or a claim with no body, as far
// as a cell cut at 120 characters keeps it after the longest fixture's name. stageZeroArgumentRefusal is what it
// prints when it refuses a function passed for a predicate parameter, the one place it judges an inferred claim.
const (
	stageZeroRefusal         = "refuses a type predicate whose return"
	stageZeroArgumentRefusal = "refuses an unproven predicate argument"
)

// stageZeroRefuses reports whether a cell is a stop on an unproven predicate, written or passed.
func stageZeroRefuses(cell string) bool {
	return strings.HasPrefix(cell, "stops: ") &&
		(strings.Contains(cell, stageZeroRefusal) || strings.Contains(cell, stageZeroArgumentRefusal))
}

// stageZeroVerdict is one row of testdata/no_type_predicate/stage0.md: what stage 0's JavaScript backend and
// its native build said of a program, and in a table with a sixth column, how the rule's verdict reads beside
// them (stageZeroReading).
type stageZeroVerdict struct {
	javaScript string
	native     string
	reading    string
}

// readStageZero reads testdata/no_type_predicate/stage0.md: each probe's verdicts, by the fixture's name.
func readStageZero(test *testing.T) map[string]stageZeroVerdict {
	test.Helper()
	data, readError := os.ReadFile(filepath.Join("testdata", "no_type_predicate", "stage0.md"))
	if readError != nil {
		test.Fatal(readError)
	}
	verdicts := map[string]stageZeroVerdict{}
	for line := range strings.SplitSeq(string(data), "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| probe ") {
			continue
		}
		// A cell's own pipes are escaped, so a row splits on the unescaped ones alone.
		cells := strings.Split(strings.TrimSuffix(strings.ReplaceAll(line, `\|`, "\x00"), " |"), " | ")
		if len(cells) != 5 && len(cells) != 6 {
			test.Fatalf("stage0.md's row %q has %d cells, want 5, or 6 with a reading", line, len(cells))
		}
		name, isProbe := strings.CutSuffix(strings.TrimPrefix(cells[0], "| "), ".a")
		if !isProbe {
			test.Fatalf("stage0.md's row %q names no .a probe", line)
		}
		verdicts[name] = stageZeroVerdict{javaScript: cells[3], native: cells[4]}
		if len(cells) == 6 {
			verdicts[name] = stageZeroVerdict{javaScript: cells[3], native: cells[4], reading: cells[5]}
		}
	}
	if len(verdicts) == 0 {
		test.Fatal("stage0.md holds no rows, so it proves nothing")
	}
	return verdicts
}

// TestNoTypePredicateAgreesWithStageZero holds the rule to Adamic's stage 0 on the same programs, both ways.
// Each fixture was run as .a by stage 0 (stage0.md). A program the rule leaves silent must compile there and
// agree with Node, so the rule accepts nothing stage 0 refuses. A program the rule reports must be refused there
// as an unproven predicate, or its row says why the rule is narrower, and a row saying so must not be refused
// there, so no note outlives the difference it explains. A row saying stage 0 refuses at a claim in a type
// position must be refused there at the very place such a claim starts, which the rule is silent at, and only such
// a row may be: the rule judges that program's producers instead (TestNoTypePredicateJudgesEachProducerAtItsOwn
// Declaration). The table names the TypeScript commit it was made at, and a sync that moves the pin runs stage 0
// again (generate_shims' ExtraShim says so), so this test reads no checkout and starts no git.
func TestNoTypePredicateAgreesWithStageZero(test *testing.T) {
	test.Parallel()
	verdicts := readStageZero(test)
	sources := predicateFixtureSources(test)
	for name := range verdicts {
		if _, present := sources[name]; !present {
			test.Errorf("stage0.md has a row for %s.a, and testdata/no_type_predicate has no %s.ts", name, name)
		}
	}
	for name, source := range sources {
		reports, narrower, atTheClaim, ahead, unjudged := false, "", false, "", ""
		if fixture, body := predicateFixtures[name]; body {
			reports, narrower = fixture.id != "", fixture.narrower
		} else {
			fixture := predicateProducerFixtures[name]
			reports, narrower, atTheClaim, ahead, unjudged =
				len(fixture.findings) != 0, fixture.narrower, fixture.atTheClaim, fixture.ahead, fixture.unjudged
		}
		verdict, judged := verdicts[name]
		if !judged {
			test.Errorf("%s.ts has no row in stage0.md; run it through stage 0 and add it", name)
			continue
		}
		accepted := verdict.javaScript == "agrees" && verdict.native == "agrees"
		refused := stageZeroRefuses(verdict.javaScript) && stageZeroRefuses(verdict.native)
		if unjudged != "" {
			// Proven by a ruling stage 0 doesn't hold yet, where stage 0 stops before it judges the claim: the rule is
			// silent, and stage 0 must stop on something other than the predicate, or the note outlives the
			// difference it explains.
			stops := strings.HasPrefix(verdict.javaScript, "stops: ") && strings.HasPrefix(verdict.native, "stops: ")
			if reports || !stops || stageZeroRefuses(verdict.javaScript) || stageZeroRefuses(verdict.native) {
				test.Errorf("%s says stage 0 stops before judging what the rule proves (%s), and the rule reports %t "+
					"while stage 0 says %q, %q", name, unjudged, reports, verdict.javaScript, verdict.native)
			}
			if verdict.reading != "" && verdict.reading != unjudged {
				test.Errorf("stage0.md reads %s as %q, and its fixture's row reads %q", name, verdict.reading, unjudged)
			}
			continue
		}
		if ahead != "" {
			// Ahead of stage 0 by a ruling it doesn't hold yet: the rule is silent, and stage 0 must refuse the
			// predicate, or the note outlives the difference it explains.
			if reports || !refused {
				test.Errorf("%s says the rule proves what stage 0 refuses (%s), and the rule reports %t while stage 0 "+
					"says %q, %q", name, ahead, reports, verdict.javaScript, verdict.native)
			}
			if verdict.reading != "" && verdict.reading != ahead {
				test.Errorf("stage0.md reads %s as %q, and its fixture's row reads %q", name, verdict.reading, ahead)
			}
			continue
		}
		positions := map[string]bool{}
		if refused || atTheClaim {
			positions = predicateTypePositions(test, source)
		}
		refusedAtTheClaim := refused &&
			positions[stageZeroStopPlace(verdict.javaScript, name)] &&
			positions[stageZeroStopPlace(verdict.native, name)]
		switch {
		case atTheClaim && !refusedAtTheClaim:
			test.Errorf("%s says stage 0 refuses at a claim in a type position, at one of %v, and stage 0 says %q, %q",
				name, slices.Sorted(maps.Keys(positions)), verdict.javaScript, verdict.native)
		case atTheClaim:
		case refusedAtTheClaim:
			test.Errorf("stage 0 refuses %s at a claim in a type position, which the rule is silent at, and its row "+
				"doesn't say so: %q", name, verdict.javaScript)
		case !reports && !accepted:
			test.Errorf("the rule accepts %s, and stage 0 doesn't: %q, %q", name, verdict.javaScript, verdict.native)
		case reports && !refused && narrower == "":
			test.Errorf("the rule reports %s, and stage 0 doesn't refuse its predicate (%q, %q), with no reason "+
				"written for the difference", name, verdict.javaScript, verdict.native)
		case reports && refused && narrower != "":
			test.Errorf("%s says the rule is narrower than stage 0, and stage 0 refuses its predicate too: %q",
				name, verdict.javaScript)
		}
		reading := stageZeroReadsAgreement
		switch {
		case atTheClaim:
			reading = stageZeroReadsAtTheClaim
		case narrower != "":
			reading = stageZeroReadsNarrower
		}
		if verdict.reading != "" && verdict.reading != reading {
			test.Errorf("stage0.md reads %s as %q, and its fixture's row reads %q", name, verdict.reading, reading)
		}
	}
}

// stageZeroStopPlace is the `line:column` a stage 0 stop names in the program called name, or "" when the cell is no
// stop there.
func stageZeroStopPlace(cell, name string) string {
	rest, found := strings.CutPrefix(cell, "stops: adamic: probe/"+name+".a:")
	if !found {
		return ""
	}
	place, _, found := strings.Cut(rest, ": ")
	if !found {
		return ""
	}
	return place
}

// TestNoTypePredicateNeverReadsAnImportedBody: a never-returning function imported from another file is
// opaque, so an assertion that ends its failing path with it is reported. Reading that body would serve a
// verdict the importing file's shape doesn't key.
func TestNoTypePredicateNeverReadsAnImportedBody(test *testing.T) {
	test.Parallel()
	const assertion = "import { fail } from './Fail.ts';\n" +
		"export function assertText(value: unknown): asserts value is string {\n" +
		"    if (typeof value !== 'string') {\n" +
		"        fail('not text');\n" +
		"    }\n" +
		"}\n"
	result := rule_testing.RunTypedFilesWithSetup(test, NoTypePredicate, map[string]string{
		"Fail.ts": "export function fail(message: string): never {\n    throw new Error(message);\n}\n",
		"Case.ts": assertion,
	}, "Case.ts", writeAdamicSupport(test))
	rule_testing.ExpectFindings(test, result, "unprovenPredicate")
	for _, diagnostic := range result.Diagnostics {
		if !strings.Contains(diagnostic.Message.Description, "normal return") {
			test.Errorf("the finding says %q, want it to name the normal return", diagnostic.Message.Description)
		}
	}
}

// TestNoTypePredicateProvesEveryFunctionLikeWithABody: a method, an object literal's method, a function
// expression and an overload set's implementation are proven like a declaration, while the overload
// signatures, which have no body, stay reported. Beside them, refusals no stage 0 program can show: a never call
// through a function that can return, or through one whose never annotation lies, a class whose
// `Symbol.hasInstance` is its base's, a helper whose claim is on another parameter than the one passed, an
// assertion's value tested, and a predicate's bare return, alone or under a helper, the last two shapes tsc
// refuses and the rule still reads. And a `this` predicate in the file leaves the cell verifier's fixed point
// over it proving the rest. Helpers joined by `||` and `&&` are decided by the cell verifier alone, since the flow
// proof takes no call, so those rows hold its truth tables: the proven `||` row and the proven `&&` row each go
// red if the other operator's table stands in for its own.
func TestNoTypePredicateProvesEveryFunctionLikeWithABody(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		want   []string
	}{
		"a class method": {
			source: "export class Reader { isText(value: unknown): value is string { return typeof value === 'string'; } }",
		},
		"an object literal's method": {
			source: "export const reader = { isText(value: unknown): value is string { return typeof value === 'string'; } };",
		},
		"a function expression": {
			source: "export const isText = function (value: unknown): value is string { return typeof value === 'string'; };",
		},
		"an overload set": {
			source: "export function isText(value: unknown): value is string;\n" +
				"export function isText(value: unknown): value is string { return typeof value === 'string'; }",
			want: []string{"typePredicate"},
		},
		"a module's never call through a function that can return": {
			source: "function fail(message: string): void {\n" +
				"    if (message === '') { return; }\n" +
				"    throw new Error(message);\n" +
				"}\n" +
				"export function assertText(value: unknown): asserts value is string {\n" +
				"    if (typeof value !== 'string') { fail('no'); }\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"instanceof a class inheriting its base's Symbol.hasInstance": {
			source: "class Liar { static [Symbol.hasInstance](value: unknown): boolean { return true; } }\n" +
				"class Child extends Liar {}\n" +
				"export function isChild(value: unknown): value is Child { return value instanceof Child; }",
			want: []string{"unprovenPredicate"},
		},
		"a this predicate with a body": {
			source: "export class Tree { readonly leaf = true; isLeaf(): this is { readonly leaf: true } { return this.leaf; } }",
			want:   []string{"typePredicate"},
		},
		"a condition assertion whose never call's annotation lies": {
			source: "function fail(): never {\n" +
				"    return undefined as never;\n" +
				"}\n" +
				"export function assertPresent(value: unknown): asserts value {\n" +
				"    if (!value) { fail(); }\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"a helper whose claim is on its second parameter": {
			source: "function isText(other: unknown, text?: unknown): text is string {\n" +
				"    return typeof text === 'string';\n" +
				"}\n" +
				"export function guard(value: unknown): value is string {\n" +
				"    return isText(value);\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"a predicate testing an assertion's return value": {
			source: "function assertText(text: unknown): asserts text is string {\n" +
				"    if (typeof text !== 'string') { throw new Error('not text'); }\n" +
				"}\n" +
				"export function isText(value: unknown): value is string {\n" +
				"    if (assertText(value)) { return true; }\n" +
				"    return false;\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"a predicate's bare return": {
			source: "export function isText(value: unknown): value is string {\n" +
				"    if (typeof value === 'string') { return; }\n" +
				"    return false;\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"a predicate built on a helper's bare return": {
			source: "function isText(value: unknown): value is string {\n" +
				"    if (typeof value === 'string') { return; }\n" +
				"    return false;\n" +
				"}\n" +
				"export function guard(value: unknown): value is string {\n" +
				"    return isText(value);\n" +
				"}",
			want: []string{"unprovenPredicate", "unprovenPredicate"},
		},
		"helpers joined by || proving their union": {
			source: "function isText(value: unknown): value is string { return typeof value === 'string'; }\n" +
				"function isCount(value: unknown): value is number { return typeof value === 'number'; }\n" +
				"export function guard(value: unknown): value is string | number {\n" +
				"    return isText(value) || isCount(value);\n" +
				"}",
		},
		"helpers joined by || claiming one side": {
			source: "function isText(value: unknown): value is string { return typeof value === 'string'; }\n" +
				"function isCount(value: unknown): value is number { return typeof value === 'number'; }\n" +
				"export function guard(value: unknown): value is string {\n" +
				"    return isText(value) || isCount(value);\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"helpers joined by && proving one side": {
			source: "function isText(value: unknown): value is string { return typeof value === 'string'; }\n" +
				"function isCount(value: unknown): value is number { return typeof value === 'number'; }\n" +
				"export function guard(value: unknown): value is string {\n" +
				"    return isText(value) && !isCount(value);\n" +
				"}",
		},
		"helpers joined by && that no value passes": {
			source: "function isText(value: unknown): value is string { return typeof value === 'string'; }\n" +
				"function isCount(value: unknown): value is number { return typeof value === 'number'; }\n" +
				"export function guard(value: unknown): value is string {\n" +
				"    return isText(value) && isCount(value);\n" +
				"}",
			want: []string{"unprovenPredicate"},
		},
		"a this predicate beside a predicate proven through a helper": {
			source: "export class Tree {\n" +
				"    readonly leaf = true;\n" +
				"    isLeaf(): this is { readonly leaf: true } { return this.leaf; }\n" +
				"}\n" +
				"function isText(text: unknown): text is string { return typeof text === 'string'; }\n" +
				"export function guard(value: unknown): value is string {\n" +
				"    return isText(value);\n" +
				"}",
			want: []string{"typePredicate"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoTypePredicate, fixture.source)
			if len(fixture.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, fixture.want...)
		})
	}
}

// TestNoTypePredicateProvesAForwarderOnlyThroughAProvenCallee: an inferred claim forwarded to a predicate is proven
// when the callee is a function declaration of the program, in this file or another, whose body the gate proves, or
// a `value is T` in a type position of the program's source, a GuardType value's. A third party's declared predicate,
// a callee whose body doesn't prove its claim, whatever a disable beside it says, a two-file cycle, a concrete method,
// and a type position in a declaration file leave the forwarder reported. A chain of inferred forwarders across two
// files is proven link by link. An enum member is form (a)'s far side; a discriminant on an enum tag stays refused by
// the stricter tag rule. The enum rows run under the default options, since Adamic's erasableSyntaxOnly refuses an
// enum.
func TestNoTypePredicateProvesAForwarderOnlyThroughAProvenCallee(test *testing.T) {
	test.Parallel()
	runFiles := func(test *testing.T, files map[string]string) rule_testing.Result {
		return rule_testing.RunTypedFilesWithSetup(test, NoTypePredicate, files, "Case.ts", func(directory string) {
			writeAdamicSupport(test)(directory)
			for name, contents := range map[string]string{
				"node_modules/guards/package.json": `{ "name": "guards", "type": "module", "types": "index.d.ts" }`,
				"node_modules/guards/index.d.ts":   "export declare function isThing(value: unknown): value is string;\n",
				// A package that ships its source: a body the gate could prove, and still a third party's.
				"node_modules/sourced/package.json": `{ "name": "sourced", "type": "module", "types": "index.ts" }`,
				"node_modules/sourced/index.ts": "export function isSourced(value: unknown): value is string {\n" +
					"    return typeof value === 'string';\n" +
					"}\n",
			} {
				path := filepath.Join(directory, name)
				if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
					test.Fatal(createDirectoryError)
				}
				if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
		})
	}
	for name, fixture := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"a third party's declared predicate": {
			files: map[string]string{"Case.ts": "import { isThing } from 'guards';\n" +
				"export const keep = (values: readonly unknown[]) => values.filter((value) => isThing(value));\n"},
			want: []string{"unprovenInferredPredicate"},
		},
		"a third party's predicate shipped as source": {
			files: map[string]string{"Case.ts": "import { isSourced } from 'sourced';\n" +
				"export const keep = (values: readonly unknown[]) => values.filter((value) => isSourced(value));\n"},
			want: []string{"unprovenInferredPredicate"},
		},
		"a proven callee in another file": {
			files: map[string]string{
				"Provider.ts": "export function isText(value: unknown): value is string { return typeof value === 'string'; }\n",
				"Case.ts": "import { isText } from './Provider.ts';\n" +
					"export const keep = (values: readonly unknown[]) => values.filter((value) => isText(value));\n",
			},
		},
		"a proven callee in another file, through a namespace import": {
			files: map[string]string{
				"Provider.ts": "export function isText(value: unknown): value is string { return typeof value === 'string'; }\n",
				"Case.ts": "import * as Provider from './Provider.ts';\n" +
					"export const keep = (values: readonly unknown[]) =>\n" +
					"    values.filter((value) => Provider.isText(value));\n",
			},
		},
		"an unproven callee in another file": {
			files: map[string]string{
				"Provider.ts": "export function isText(value: unknown): value is string {\n" +
					"    return typeof value === 'string' && value !== '';\n" +
					"}\n",
				"Case.ts": "import { isText } from './Provider.ts';\n" +
					"export const keep = (values: readonly unknown[]) => values.filter((value) => isText(value));\n",
			},
			want: []string{"unprovenInferredPredicate"},
		},
		"an unproven callee in another file that a disable silences": {
			files: map[string]string{
				"Provider.ts": "// cohere-disable-next-line adamic/no-type-predicate -- a reason\n" +
					"export function isText(value: unknown): value is string {\n" +
					"    return typeof value === 'string' && value !== '';\n" +
					"}\n",
				"Case.ts": "import { isText } from './Provider.ts';\n" +
					"export const keep = (values: readonly unknown[]) => values.filter((value) => isText(value));\n",
			},
			want: []string{"unprovenInferredPredicate"},
		},
		"a callee in another file proven through that file's own helper": {
			files: map[string]string{
				"Provider.ts": "function isString(value: unknown): value is string {\n" +
					"    return typeof value === 'string';\n" +
					"}\n" +
					"export function isText(value: unknown): value is string { return isString(value); }\n",
				"Case.ts": "import { isText } from './Provider.ts';\n" +
					"export const keep = (values: readonly unknown[]) => values.filter((value) => isText(value));\n",
			},
		},
		"a chain of inferred forwarders across two files": {
			files: map[string]string{
				"Provider.ts": "export function isText(value: unknown): value is string {\n" +
					"    return typeof value === 'string';\n" +
					"}\n" +
					"export function isWord(value: unknown) { return isText(value); }\n",
				"Case.ts": "import { isWord } from './Provider.ts';\n" +
					"export const keep = (values: readonly unknown[]) => values.filter((value) => isWord(value));\n",
			},
		},
		"a cycle across two files": {
			files: map[string]string{
				"First.ts": "import { isSecond } from './Second.ts';\n" +
					"export function isFirst(value: unknown): value is string { return isSecond(value); }\n",
				"Second.ts": "import { isFirst } from './First.ts';\n" +
					"export function isSecond(value: unknown) { return isFirst(value); }\n",
				"Case.ts": "import { isSecond } from './Second.ts';\n" +
					"export const keep = (values: readonly unknown[]) => values.filter((value) => isSecond(value));\n",
			},
			want: []string{"unprovenInferredPredicate"},
		},
		"a GuardType value from another file": {
			files: map[string]string{
				"Guard.ts": "export type GuardType<Value> = (value: unknown) => value is Value;\n" +
					"export const textGuard: GuardType<string> = (value: unknown): value is string =>\n" +
					"    typeof value === 'string';\n",
				"Case.ts": "import { textGuard } from './Guard.ts';\n" +
					"export const keep = (values: readonly unknown[]) => values.filter((value) => textGuard(value));\n",
			},
		},
		"a GuardType declared in a declaration file": {
			files: map[string]string{
				"Guard.d.ts": "export type GuardType<Value> = (value: unknown) => value is Value;\n",
				"Case.ts": "import type { GuardType } from './Guard.d.ts';\n" +
					"const textGuard: GuardType<string> = (value: unknown): value is string =>\n" +
					"    typeof value === 'string';\n" +
					"export const keep = (values: readonly unknown[]) => values.filter((value) => textGuard(value));\n",
			},
			want: []string{"unprovenInferredPredicate"},
		},
		"a concrete method in another file": {
			files: map[string]string{
				"Schema.ts": "export class TextSchema {\n" +
					"    check(value: unknown): value is string { return typeof value === 'string'; }\n" +
					"}\n",
				"Case.ts": "import { TextSchema } from './Schema.ts';\n" +
					"const schema = new TextSchema();\n" +
					"export const keep = (values: readonly unknown[]) => values.filter((value) => schema.check(value));\n",
			},
			want: []string{"unprovenInferredPredicate"},
		},
		"an abstract method in another file": {
			files: map[string]string{
				"Schema.ts": "export abstract class Schema {\n" +
					"    abstract check(value: unknown): value is string;\n" +
					"}\n",
				"Case.ts": "import type { Schema } from './Schema.ts';\n" +
					"export const keep = (schema: Schema, values: readonly unknown[]) =>\n" +
					"    values.filter((value) => schema.check(value));\n",
			},
		},
		"a callee whose claim a disable beside it silences": {
			files: map[string]string{"Case.ts": "// cohere-disable-next-line adamic/no-type-predicate -- a reason\n" +
				"function isText(value: unknown): value is string {\n" +
				"    return typeof value === 'string' && value !== '';\n" +
				"}\n" +
				"export const keep = (values: readonly unknown[]) => values.filter((value) => isText(value));\n"},
			want: []string{"unprovenPredicate", "unprovenInferredPredicate"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runFiles(test, fixture.files), fixture.want...)
		})
	}
	test.Run("an enum member as form (a)'s far side", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoTypePredicate, "Case.ts",
			"enum Tone { Loud = 'Loud', Soft = 'Soft' }\n"+
				"export const louds = (tones: readonly Tone[]) => tones.filter((tone) => tone === Tone.Loud);\n"))
	})
	test.Run("an optional chain over an enum tag", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoTypePredicate, "Case.ts",
			"enum Kind { Cat, Dog }\n"+
				"type Pet = { readonly kind: Kind.Cat; readonly meow: string } | { readonly kind: Kind.Dog };\n"+
				"export const cats = (pets: readonly (Pet | undefined)[]) =>\n"+
				"    pets.filter((pet) => pet?.kind === Kind.Cat);\n"),
			"unprovenInferredPredicate")
	})
	test.Run("a discriminant on an enum tag", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoTypePredicate, "Case.ts",
			"enum Kind { Cat, Dog }\n"+
				"type Pet = { readonly kind: Kind.Cat; readonly meow: string } | { readonly kind: Kind.Dog };\n"+
				"export const cats = (pets: readonly Pet[]) => pets.filter((pet) => pet.kind === Kind.Cat);\n"),
			"unprovenInferredPredicate")
	})
}

// TestNoTypePredicateProvesNoCalleeAlreadyUnderProof pins the judge's cycle guard directly. No program tsc compiles
// reaches it: a cycle of inferred forwarders gives tsc a circular return type and no claim, and a written callee's
// proof never asks the judge. So the probe marks a proven callee as under proof, as a cycle back to it would, and the
// judge must answer it unproven there and proven once it is not.
func TestNoTypePredicateProvesNoCalleeAlreadyUnderProof(test *testing.T) {
	test.Parallel()
	probe := rule.Rule[rule.NoOptions]{
		Name:             "test/cycle-guard",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindFunctionDeclaration: func(node *ast.Node) {
					scope := predicateScopeOf(ruleContext)
					trustsBuiltin := newPredicateBuiltinTrust(ruleContext.TypeChecker, nil)
					cells := func() *predicateCellProofs { return predicateCellFixedPoint(scope, trustsBuiltin) }
					judge := newNoTypePredicateInferredJudge(scope, ruleContext.Program, cells)
					judge.visiting[node] = true
					underProof := judge.provenCallee(node)
					delete(judge.visiting, node)
					delete(judge.proven, node)
					ruleContext.ReportNode(node, rule.Message{
						Id: fmt.Sprintf("under proof %t, alone %t", underProof, judge.provenCallee(node)),
					})
				},
			}
		},
	}
	rule_testing.ExpectFindings(test, runAdamic(test, probe,
		"export function isText(value: unknown): value is string { return typeof value === 'string'; }\n"),
		"under proof false, alone true")
}

// TestNoTypePredicateTakesOnlyAdamicsUnitValues pins form (a)'s two conditions on a member apart: the member of an
// object literal that isn't `as const` is mutable, and a read-only member of an annotation's type literal isn't an
// object literal's, so each is refused alone, where form-a-mutable-member fails both.
func TestNoTypePredicateTakesOnlyAdamicsUnitValues(test *testing.T) {
	test.Parallel()
	for name, binding := range map[string]string{
		"a mutable member of an object literal": "const poolKeys = { table: 'pools/table.json' as const };",
		"a read-only member of an annotation's type literal": "const poolKeys: { readonly table: 'pools/table.json' }" +
			" = { table: 'pools/table.json' };",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := binding + "\n" +
				"export const pools = (keys: readonly string[]) => keys.filter((key) => key === poolKeys.table);\n"
			rule_testing.ExpectFindings(test, runAdamic(test, NoTypePredicate, source), "unprovenInferredPredicate")
		})
	}
}

// TestNoTypePredicateNeverProvesThroughAnImportedHelper: a helper or a never-returning function imported from
// another file is opaque to the cell verifier too, so a body proven only through one is reported. Stage 0's fixed
// point runs over the whole program and would prove both, so the rule is narrower here, which is sound; reading
// the imported body would serve a verdict the importing file's shape doesn't key.
func TestNoTypePredicateNeverProvesThroughAnImportedHelper(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		provider string
		subject  string
		reason   string
	}{
		"an imported predicate helper": {
			provider: "export function isText(text: unknown): text is string { return typeof text === 'string'; }\n",
			subject: "import { isText } from './Provider.ts';\n" +
				"export function guard(value: unknown): value is string { return isText(value); }\n",
			reason: "return expression",
		},
		"an imported never call in a condition assertion": {
			provider: "export function fail(): never { throw new Error('failed'); }\n",
			subject: "import { fail } from './Provider.ts';\n" +
				"export function assertPresent(value: unknown): asserts value { if (!value) { fail(); } }\n",
			reason: "a failure helper can return normally",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFilesWithSetup(test, NoTypePredicate, map[string]string{
				"Provider.ts": fixture.provider,
				"Case.ts":     fixture.subject,
			}, "Case.ts", writeAdamicSupport(test))
			rule_testing.ExpectFindings(test, result, "unprovenPredicate")
			for _, diagnostic := range result.Diagnostics {
				if !strings.Contains(diagnostic.Message.Description, fixture.reason) {
					test.Errorf("the finding says %q, want it to name %q",
						diagnostic.Message.Description, fixture.reason)
				}
			}
		})
	}
}

// TestNoTypePredicateCellFixedPointIsBoundedByTheFilesPredicates plants 200 helpers chained against the file's
// order, each returning the next and the last testing typeof, the fixed point's worst case: each pass proves one
// more. Every one is proven, and the passes are the predicates and one, the pass that proves nothing new.
func TestNoTypePredicateCellFixedPointIsBoundedByTheFilesPredicates(test *testing.T) {
	test.Parallel()
	const helpers = 200
	var source strings.Builder
	for index := range helpers {
		body := fmt.Sprintf("isText%d(value)", index+1)
		if index == helpers-1 {
			body = "typeof value === 'string'"
		}
		fmt.Fprintf(&source, "export function isText%d(value: unknown): value is string { return %s; }\n", index, body)
	}
	rule_testing.ExpectClean(test, runAdamic(test, NoTypePredicate, source.String()))
	probe := rule.Rule[rule.NoOptions]{
		Name:             "test/cell-fixed-point",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					trustsBuiltin := newPredicateBuiltinTrust(ruleContext.TypeChecker, nil)
					proofs := predicateCellFixedPoint(predicateScopeOf(ruleContext), trustsBuiltin)
					ruleContext.ReportNode(node, rule.Message{
						Id: fmt.Sprintf("%d passes, %d proven", proofs.passes, len(proofs.summaries)),
					})
				},
			}
		},
	}
	rule_testing.ExpectFindings(test, runAdamic(test, probe, source.String()),
		fmt.Sprintf("%d passes, %d proven", helpers+1, helpers))
}
