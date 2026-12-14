package adamic

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
// are where the port would have been wider than stage 0; the rest are the rule's own.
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
	"refused-assert-cond-nonboolean":      {id: "unprovenPredicate", reason: "boolean parameter"},
	"refused-bodyless-signature":          {id: "typePredicate"},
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

	"body-condition-assertion": {
		id: "unprovenPredicate", reason: "boolean parameter",
		narrower: "stage 0's cell verifier proves an asserts condition over unknown by truthiness, which is unit 2's",
	},
	"body-returning-fail":            {id: "unprovenPredicate", reason: "boolean parameter"},
	"body-empty-condition-assertion": {id: "unprovenPredicate", reason: "boolean parameter"},
	"body-condition-mutation":        {id: "unprovenPredicate", reason: "boolean parameter"},
	"body-diagnostic-work-on-failure": {
		id: "unprovenPredicate", reason: "boolean parameter",
		narrower: "stage 0's cell verifier proves an asserts condition over unknown by truthiness, which is unit 2's",
	},
	"body-typeof": {},
	"body-helper": {
		id: "unprovenPredicate", reason: "return expression",
		narrower: "stage 0's cell verifier proves a call to a proven helper, which is unit 2's",
	},
	"body-false-branch-lies":     {id: "unprovenPredicate", reason: "return expression"},
	"body-true-branch-lies":      {id: "unprovenPredicate", reason: "true return"},
	"body-mutation":              {id: "unprovenPredicate", reason: "return expression"},
	"body-alias-mutation":        {id: "unprovenPredicate", reason: "return expression"},
	"body-recursive":             {id: "unprovenPredicate", reason: "return expression"},
	"body-default-changes-input": {id: "unprovenPredicate", reason: "unchanged plain parameter"},
	"body-empty-assertion":       {id: "unprovenPredicate", reason: "normal return"},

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
}

// predicateFixtureSources reads every program in testdata/no_type_predicate, by its name, and fails unless
// they are exactly predicateFixtures' rows, so no program goes unjudged and no row names a missing one.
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
		if _, held := predicateFixtures[name]; !held {
			test.Errorf("testdata/no_type_predicate/%s.ts has no row in predicateFixtures", name)
		}
	}
	for name := range predicateFixtures {
		if _, present := sources[name]; !present {
			test.Errorf("predicateFixtures names %s, and testdata/no_type_predicate has no %s.ts", name, name)
		}
	}
	return sources
}

// TestNoTypePredicateJudgesEachBodyByStageZerosProof: each program's predicate is silent when its body proves
// it, and otherwise reported once, at the predicate, naming the obligation its body leaves unmet.
func TestNoTypePredicateJudgesEachBodyByStageZerosProof(test *testing.T) {
	test.Parallel()
	for name, source := range predicateFixtureSources(test) {
		fixture := predicateFixtures[name]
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

// stageZeroRefusal is what stage 0 prints first when it refuses a predicate's body, or a claim with no body.
const stageZeroRefusal = "refuses a type predicate whose return is not proven"

// stageZeroVerdict is one row of testdata/no_type_predicate/stage0.md: what stage 0's JavaScript backend and
// its native build said of a program.
type stageZeroVerdict struct {
	javaScript string
	native     string
}

// readStageZero reads testdata/no_type_predicate/stage0.md: each probe's verdicts, by the fixture's name, and
// the TypeScript commit the table was made at.
func readStageZero(test *testing.T) (map[string]stageZeroVerdict, string) {
	test.Helper()
	data, readError := os.ReadFile(filepath.Join("testdata", "no_type_predicate", "stage0.md"))
	if readError != nil {
		test.Fatal(readError)
	}
	verdicts := map[string]stageZeroVerdict{}
	typeScript := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		if commit, isPin := strings.CutPrefix(line, "- TypeScript: "); isPin {
			typeScript = commit
			continue
		}
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| probe ") {
			continue
		}
		// A cell's own pipes are escaped, so a row splits on the unescaped ones alone.
		cells := strings.Split(strings.ReplaceAll(line, `\|`, "\x00"), " | ")
		if len(cells) != 5 {
			test.Fatalf("stage0.md's row %q has %d cells, want 5", line, len(cells))
		}
		name, isProbe := strings.CutSuffix(strings.TrimPrefix(cells[0], "| "), ".a")
		if !isProbe {
			test.Fatalf("stage0.md's row %q names no .a probe", line)
		}
		verdicts[name] = stageZeroVerdict{
			javaScript: cells[3],
			native:     strings.TrimSuffix(cells[4], " |"),
		}
	}
	if typeScript == "" || len(verdicts) == 0 {
		test.Fatal("stage0.md holds no TypeScript commit or no rows, so it proves nothing")
	}
	return verdicts, typeScript
}

// TestNoTypePredicateAgreesWithStageZero holds the rule to Adamic's stage 0 on the same programs, both ways.
// Each fixture was run as .a by stage 0 (stage0.md). A program the rule leaves silent must compile there and
// agree with Node, so the rule accepts nothing stage 0 refuses. A program the rule reports must be refused there
// as an unproven predicate, or its row says why the rule is narrower, and a row saying so must not be refused
// there, so no note outlives the difference it explains. The table was made against one TypeScript commit, and
// the rule asks the checker what stage 0's asks, so cohere must build that same commit: a bump fails this until
// the table is made again.
func TestNoTypePredicateAgreesWithStageZero(test *testing.T) {
	test.Parallel()
	verdicts, typeScript := readStageZero(test)
	sources := predicateFixtureSources(test)
	for name := range verdicts {
		if _, present := sources[name]; !present {
			test.Errorf("stage0.md has a row for %s.a, and testdata/no_type_predicate has no %s.ts", name, name)
		}
	}
	for name := range sources {
		fixture := predicateFixtures[name]
		verdict, judged := verdicts[name]
		if !judged {
			test.Errorf("%s.ts has no row in stage0.md; run it through stage 0 and add it", name)
			continue
		}
		accepted := verdict.javaScript == "agrees" && verdict.native == "agrees"
		refused := strings.HasPrefix(verdict.javaScript, "stops: ") &&
			strings.Contains(verdict.javaScript, stageZeroRefusal) &&
			strings.HasPrefix(verdict.native, "stops: ") &&
			strings.Contains(verdict.native, stageZeroRefusal)
		switch {
		case fixture.id == "" && !accepted:
			test.Errorf("the rule accepts %s, and stage 0 doesn't: %q, %q", name, verdict.javaScript, verdict.native)
		case fixture.id != "" && !refused && fixture.narrower == "":
			test.Errorf("the rule reports %s, and stage 0 doesn't refuse its predicate (%q, %q), with no reason "+
				"written for the difference", name, verdict.javaScript, verdict.native)
		case fixture.id != "" && refused && fixture.narrower != "":
			test.Errorf("%s says the rule is narrower than stage 0, and stage 0 refuses its predicate too: %q",
				name, verdict.javaScript)
		}
	}

	command := exec.Command("git", "-C", filepath.Join("..", "..", "..", "..", "libraries", "typescript_go"),
		"rev-parse", "HEAD")
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	built, gitError := command.Output()
	if gitError != nil {
		test.Fatalf("reading the commit cohere builds TypeScript from: %v", gitError)
	}
	if strings.TrimSpace(string(built)) != typeScript {
		test.Errorf("cohere builds TypeScript %s, and stage0.md was made at %s; run the fixtures through stage 0 "+
			"again at the new checker", strings.TrimSpace(string(built)), typeScript)
	}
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
// signatures, which have no body, stay reported. Beside them, two refusals no stage 0 program can show: a
// never call through a function that can return, and a class whose `Symbol.hasInstance` is its base's.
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
