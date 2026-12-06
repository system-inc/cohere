package adamic

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
)

// offeredSites is a rule that reports every site the file's walker offers, at the site's value, so a test
// can see which targets the walk is handed at all. The three relation rules judge only what this sees.
var offeredSites = rule.Rule[rule.NoOptions]{
	Name:             "adamic/offered-sites",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		return flow.WalkerFor(ruleContext).Listeners(func(site flow.Site) {
			ruleContext.ReportNode(
				site.Node,
				rule.Message{Id: "offered", Description: ruleContext.TypeChecker.TypeToString(site.Target)},
			)
		})
	},
}

// offeredTargets is the target of every site offered in source, by the value's text.
func offeredTargets(test *testing.T, source string) map[string]string {
	test.Helper()
	result := runAdamic(test, offeredSites, source)
	text := rule_testing.FixtureText(source)
	targets := map[string]string{}
	for _, diagnostic := range result.Diagnostics {
		targets[text[diagnostic.Range.Pos():diagnostic.Range.End()]] = diagnostic.Message.Description
	}
	return targets
}

// typeErrorCount is how many errors tsc reports in source under Adamic's options.
func typeErrorCount(test *testing.T, source string) int {
	test.Helper()
	directory := test.TempDir()
	writeAdamicSupport(test)(directory)
	if writeError := os.WriteFile(filepath.Join(directory, "Case.ts"), []byte(source), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	graph, buildError := program.Build(
		program.Options{
			ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
			CurrentDirectory:      directory,
		},
	)
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	return len(graph.Program.GetSemanticDiagnostics(context.Background(), nil))
}

// TestTheWalkOffersEveryEdgeTargetWithAnObjectPart pins the prune from #m6tyg79 from the offered side:
// a target with an object part anywhere in it is still handed to the rules and judged. `{}` is an
// object type with no slots, and a union of a primitive and an array has one member to write through.
func TestTheWalkOffersEveryEdgeTargetWithAnObjectPart(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		value  string
		target string
	}{
		"the empty object type": {animals + `
const dogs: Dog[] = [rex];
const anything: {} = dogs;`, "dogs", "{}"},
		"a union of a primitive and an array": {animals + `
const dogs: Dog[] = [rex];
const either: string | Animal[] = dogs;`, "dogs", "string | Animal[]"},
		// #53w68gt: offered once the walk reaches them, and fired in invariant-mutable's own fixtures.
		"a type parameter whose constraint is an array": {animals + `
function admit<Pack extends Animal[], Narrow extends Pack>(narrow: Narrow): Pack {
	const pack: Pack = narrow;
	return pack;
}`, "narrow", "Pack"},
		"an intersection with an array": {animals + `
declare const tagged: Dog[] & { tag: string };
const wide: Animal[] & { tag: string } = tagged;`, "tagged", "Animal[] & { tag: string; }"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			targets := offeredTargets(test, fixture.source)
			if got, offered := targets[fixture.value]; !offered || got != fixture.target {
				test.Errorf("%s offered as %q (offered: %v), want %q; every site offered: %v", fixture.value, got,
					offered, fixture.target, targets)
			}
		})
	}

	// And judged: the union's array member is a hole, and the empty object type has no slot to write.
	union := animals + `
const dogs: Dog[] = [rex];
const either: string | Animal[] = dogs;`
	result := runAdamic(test, InvariantMutable, union)
	rule_testing.ExpectFindings(test, result, "mutableWidening")
	expectSpans(test, union, result, "dogs")
	rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, animals+`
const dogs: Dog[] = [rex];
const anything: {} = dogs;`))
}

// TestTheWalkSkipsTargetsNothingCanBeWrittenThrough pins the prune from the skipped side. An unconstrained
// type parameter, `object` and `unknown` have no object part, so a site whose target is one is never
// offered. That is sound only because no write reaches the original through such a name: each probe below
// tries one and tsc refuses it, so a lie there needs a cast, which is no-unchecked-cast's to see.
func TestTheWalkSkipsTargetsNothingCanBeWrittenThrough(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		value  string
		write  string
	}{
		// Inside the generic code, where the type parameter is the target: at a call it is instantiated, and a
		// site whose source is the instantiation is the same type, dropped before the prune is reached.
		"an unconstrained type parameter": {
			`function hold<Item, Other extends Item>(other: Other): Item {
	const held: Item = other;
	return held;
}`,
			"other",
			`function hold<Item, Other extends Item>(other: Other, extra: Item): void {
	const held: Item = other;
	held.push(extra);
}`,
		},
		"object": {
			animals + `const dogs: Dog[] = [rex];
const thing: object = dogs;`,
			"dogs",
			animals + `const dogs: Dog[] = [rex];
const thing: object = dogs;
thing.push({ name: 'Tom' });`,
		},
		"unknown": {
			animals + `const dogs: Dog[] = [rex];
const thing: unknown = dogs;`,
			"dogs",
			animals + `const dogs: Dog[] = [rex];
const thing: unknown = dogs;
thing.push({ name: 'Tom' });`,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			targets := offeredTargets(test, fixture.source)
			if target, offered := targets[fixture.value]; offered {
				test.Errorf("%s was offered as %q, so the prune no longer skips this target", fixture.value, target)
			}
			if typeErrorCount(test, fixture.source) != 0 {
				test.Fatalf("the skipped site is not a program tsc accepts, so it proves nothing")
			}
			if typeErrorCount(test, fixture.write) == 0 {
				test.Errorf("tsc accepts a write through the skipped target, so skipping it can hide a hole")
			}
		})
	}
}
