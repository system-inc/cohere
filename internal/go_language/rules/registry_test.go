package rules

import (
	"fmt"
	"go/ast"
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"

	"github.com/system-inc/cohere/internal/go_language/intermediate_representation"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/dispatch"
)

// registry is All() built once, for every test in the package to read.
var registry = All()

// registryProblems is every reason a list of rules could not be the registry: a rule that does not
// validate, its listener included, or a name two rules share, which would make a finding's rule ambiguous and its
// config key configure two rules at once.
func registryProblems(registered []rule.Rule) []string {
	problems := []string{}
	seen := map[string]bool{}
	for _, registeredRule := range registered {
		if validateError := registeredRule.Validate(); validateError != nil {
			problems = append(problems, validateError.Error())
		}
		if seen[registeredRule.Name] {
			problems = append(problems, fmt.Sprintf("rule %q is registered twice", registeredRule.Name))
		}
		seen[registeredRule.Name] = true
	}
	return problems
}

// registeredRuleNamed finds a rule in the registry by the name a finding prints.
func registeredRuleNamed(name string) (rule.Rule, bool) {
	for _, registeredRule := range registry {
		if registeredRule.Name == name {
			return registeredRule, true
		}
	}
	return rule.Rule{}, false
}

// TestEveryRegisteredRuleValidatesAndHasItsOwnName holds the registry to well-formed, uniquely named
// rules. The check also runs over a planted list, to prove it can fail.
func TestEveryRegisteredRuleValidatesAndHasItsOwnName(test *testing.T) {
	test.Parallel()
	for _, problem := range registryProblems(registry) {
		test.Error(problem)
	}

	planted := &analysis.Analyzer{
		Name: "planted",
		Doc:  "planted finds nothing; it exists so a rule under test has an analyzer",
		Run: func(pass *analysis.Pass) (any, error) {
			return nil, nil
		},
	}
	plantedRegistry := []rule.Rule{
		{Name: "cohere-go/printf", Origin: rule.OriginVet, UpstreamName: "printf", Analyzer: planted},
		{Name: "cohere-go/consistency-no-long-line", Origin: rule.OriginHouse, UpstreamName: "lll", Analyzer: planted},
		{Name: "cohere-go/printf", Origin: rule.OriginVet, UpstreamName: "printf", Analyzer: planted},
		{Name: "cohere-go/U1000", Origin: rule.OriginStaticcheck, UpstreamName: "U1000", Analyzer: planted,
			Listener: &rule.Listener{FileEnter: plantedFileEnter, PackageExit: plantedPackageExit}},
		{Name: "cohere-go/SA4006", Origin: rule.OriginStaticcheck, UpstreamName: "SA4006", Analyzer: planted,
			Listener: &rule.Listener{FileEnter: plantedFileEnter,
				IntermediateRepresentation: &rule.IntermediateRepresentationListener{Function: plantedFunction}}},
		{Name: "cohere-go/nilness", Origin: rule.OriginTools, UpstreamName: "nilness", Analyzer: planted,
			Listener: &rule.Listener{Requires: []*analysis.Analyzer{planted}}},
		{Name: "cohere-go/unusedwrite", Origin: rule.OriginTools, UpstreamName: "unusedwrite", Analyzer: planted,
			Listener: &rule.Listener{PackageExit: plantedPackageExit}},
	}
	plantedProblems := registryProblems(plantedRegistry)
	expected := []string{
		"a house rule has no upstream", `rule "cohere-go/printf" is registered twice`,
		"declares both", "declares no callback", "PackageExit alone",
	}
	if len(plantedProblems) != len(expected) {
		test.Fatalf(
			"the planted registry has %d problems, expected %d: %q",
			len(plantedProblems), len(expected), plantedProblems,
		)
	}
	for index, saying := range expected {
		if !strings.Contains(plantedProblems[index], saying) {
			test.Errorf("planted problem %d is %q, expected it to say %q", index, plantedProblems[index], saying)
		}
	}
}

// plantedFileEnter is a syntax callback for a planted listener, which the registry only validates.
func plantedFileEnter(*rule.Context, *ast.File) {
	// Never called: the registry reads only whether a callback is set.
}

// plantedFunction is an IR callback for a planted listener, which the registry only validates.
func plantedFunction(*rule.Context, *intermediate_representation.Function) {
	// Never called: the registry reads only whether a callback is set.
}

// plantedPackageExit is a planted listener's PackageExit, which the registry only validates.
func plantedPackageExit(*rule.Context) {
	// Never called: the registry reads only whether a callback is set.
}

// expectBlock holds the registry, from offset on, to one rule per analyzer in order, each named for its
// analyzer, of the given origin, and running that very analyzer rather than a copy that could drift.
func expectBlock(test *testing.T, offset int, analyzers []*analysis.Analyzer, origin rule.Origin) {
	test.Helper()
	if len(registry) < offset+len(analyzers) {
		test.Fatalf(
			"the registry has %d rules, too few to hold %d %s rules from rule %d",
			len(registry), len(analyzers), origin, offset,
		)
	}
	for position, analyzer := range analyzers {
		index := offset + position
		registeredRule := registry[index]
		if registeredRule.Analyzer != analyzer {
			test.Errorf("rule %d runs %q, expected %q", index, registeredRule.Analyzer.Name, analyzer.Name)
			continue
		}
		if registeredRule.Name != rule.Namespace+analyzer.Name || registeredRule.UpstreamName != analyzer.Name {
			test.Errorf(
				"%q is registered as %q with upstream %q",
				analyzer.Name, registeredRule.Name, registeredRule.UpstreamName,
			)
		}
		if registeredRule.Origin != origin {
			test.Errorf("%q has origin %q, expected %q", analyzer.Name, registeredRule.Origin, origin)
		}
	}
}

// TestEveryDispatchedRuleRequiresTheDispatcherHoldingItsListener holds every rule with a listener, over two calls to
// All as cohere-go, the docs and the tests make them, to the one shared dispatcher of its walk: its analyzer requires
// that dispatcher's, which holds its listener, every rule of a walk requires the same one, and both calls hand out
// the same analyzer, the one the settings set options on.
func TestEveryDispatchedRuleRequiresTheDispatcherHoldingItsListener(test *testing.T) {
	test.Parallel()
	first, second := All(), All()
	analyzerOf := map[string]*analysis.Analyzer{}
	dispatcherOf := map[string]*analysis.Analyzer{}
	for _, registered := range slices.Concat(first, second) {
		if registered.Listener == nil {
			continue
		}
		shared, holds := dispatch.Shared(registered.Listener)
		if !holds {
			test.Errorf("the shared dispatcher of %s's walk does not hold its listener, so its analyzer would read "+
				"no outcome", registered.Name)
		}
		if !slices.Contains(registered.Analyzer.Requires, shared) {
			test.Errorf("%s does not require the shared dispatcher of its walk, so another dispatcher would walk for "+
				"it", registered.Name)
		}
		walk := listenerWalk(registered.Listener)
		if earlier, seen := dispatcherOf[walk]; seen && earlier != shared {
			test.Errorf("%s's walk is shared by two dispatchers", registered.Name)
		}
		dispatcherOf[walk] = shared
		if earlier, seen := analyzerOf[registered.Name]; seen && earlier != registered.Analyzer {
			test.Errorf("two calls to All hand out two analyzers for %s, so options set on one miss the other",
				registered.Name)
		}
		analyzerOf[registered.Name] = registered.Analyzer
	}
	if len(dispatcherOf) != 2 {
		test.Errorf("the registry's dispatched rules hear %d walks, where cohere-go's own intermediate "+
			"representation's and the syntax's were expected", len(dispatcherOf))
	}
}

// listenerWalk names the walk listener hears, for a test that keys dispatchers by it: cohere-go's own intermediate
// representation and the syntax are two walks, each with its own shared dispatcher.
func listenerWalk(listener *rule.Listener) string {
	if listener.IsSyntax() {
		return "syntax"
	}
	return "cohere's own intermediate representation"
}

// heldTwice is a test-only rule whose listener is registered on the shared dispatchers of both walks, as a listener
// changed after it registered would leave it: on IntermediateRepresentation while it declared only that walk, then on
// Syntax once it declared the syntax's too. It is registered as the package initializes, before any test reads the
// shared dispatchers, and its callbacks do nothing, so a dispatcher that ever started it would find nothing.
var heldTwice = func() rule.Rule {
	listener := &rule.Listener{IntermediateRepresentation: &rule.IntermediateRepresentationListener{
		Function: func(*rule.Context, *intermediate_representation.Function) {
			// Never judges anything: the listener exists to be held by two dispatchers.
		},
	}}
	analyzer := dispatch.RuleAnalyzer(rule.Namespace+"test-held-twice-own", "test_held_twice_own",
		"a test-only rule on cohere-go's own walk", listener)
	listener.FileEnter = func(*rule.Context, *ast.File) {
		// Never judges anything: the listener exists to be held by two dispatchers.
	}
	dispatch.RuleAnalyzer(rule.Namespace+"test-held-twice-syntax", "test_held_twice_syntax",
		"the same test-only rule on the syntax walk", listener)
	return rule.Rule{Name: rule.Namespace + "test-held-twice", Origin: rule.OriginHouse, Analyzer: analyzer,
		Listener: listener}
}()

// TestEveryDispatchedRuleIsHeldByOneDispatcher holds every rule with a listener to exactly one shared dispatcher, the
// one its walk goes to: one left registered on both would be walked twice, while its analyzer read one outcome and
// the other went unread. The check also runs over heldTwice, a test-only rule whose
// listener is on both, to prove it can fail.
func TestEveryDispatchedRuleIsHeldByOneDispatcher(test *testing.T) {
	test.Parallel()
	for _, problem := range heldByOneProblems(registry) {
		test.Error(problem)
	}
	planted := heldByOneProblems([]rule.Rule{heldTwice})
	if len(planted) != 1 ||
		!strings.Contains(planted[0], `held by ["dispatch_intermediate_representation" "dispatch_syntax"]`) {
		test.Errorf("the rule held by both walks' dispatchers read as %q, where one problem naming both was expected",
			planted)
	}
}

// heldByOneProblems is, for each of registered with a listener not held by exactly the shared dispatcher of its walk,
// what holds it.
func heldByOneProblems(registered []rule.Rule) []string {
	problems := []string{}
	for _, held := range registered {
		if held.Listener == nil {
			continue
		}
		holders := dispatch.HeldBy(held.Listener)
		shared, _ := dispatch.Shared(held.Listener)
		if len(holders) == 1 && holders[0] == shared {
			continue
		}
		names := []string{}
		for _, holder := range holders {
			names = append(names, holder.Name)
		}
		problems = append(problems, fmt.Sprintf("%s's listener is held by %q, where only %s, the dispatcher of its "+
			"walk, was expected", held.Name, names, shared.Name))
	}
	return problems
}

// TestEveryRuleRequiringADispatcherCarriesItsListener holds every registered rule whose analyzer reads a dispatcher's
// outcome to carrying its listener, a port from the ports table as much as a house rule, so rule.Validate checks the
// listener and the test above holds the rule to the dispatcher that walks for it. A rule that required a dispatcher
// with no listener would run, reading its outcome from a dispatcher no check ties it to, so a port whose listener
// was left out of the table would pass every other test.
func TestEveryRuleRequiringADispatcherCarriesItsListener(test *testing.T) {
	test.Parallel()
	dispatched := 0
	for _, registered := range All() {
		if !slices.ContainsFunc(registered.Analyzer.Requires, dispatch.IsDispatcher) {
			continue
		}
		dispatched++
		if registered.Listener == nil {
			test.Errorf("%s's analyzer requires a dispatcher, and the rule carries no listener", registered.Name)
		}
	}
	if dispatched == 0 {
		test.Fatal("no registered rule requires a dispatcher, so nothing here was checked")
	}
}

// TestEverythingTheSyntaxDispatcherRequiresRunsDespiteErrors holds the syntax dispatcher's own walk to running despite
// errors, and every listener's requirement that does not to its rule's own analyzer. The syntax dispatcher runs
// despite errors, so on a package with errors each syntax rule is skipped for the errors, as it was when it walked on
// its own. That holds while everything the walk itself reads, transitively, runs despite errors too: a requirement of
// the walk that did not would fail the dispatcher, and every syntax rule with it, on every package with errors. A
// dispatcher made here, with no listener registered, requires exactly what the shared one's walk requires.
//
// A listener's own requirement is not held to running despite errors: the dispatcher runs past one skipped or failed
// on a package (rule.Failed), starting every other listener there. It is held instead to being required by its rule's
// own analyzer, on either dispatcher, so the checker fails the rule's action on that package with the sentence the
// rule gives walking by itself, "failed prerequisites" naming the requirement, as staticcheck's SA1019 did requiring
// its deprecated facts. check's TestAListenersRequirementSkippedForErrorsFailsOnlyItsOwnRule holds that sentence.
func TestEverythingTheSyntaxDispatcherRequiresRunsDespiteErrors(test *testing.T) {
	test.Parallel()
	visited := map[*analysis.Analyzer]bool{}
	var visit func(analyzer *analysis.Analyzer)
	visit = func(analyzer *analysis.Analyzer) {
		if visited[analyzer] {
			return
		}
		visited[analyzer] = true
		if !analyzer.RunDespiteErrors {
			test.Errorf("the syntax dispatcher's walk requires %s, which does not run despite errors", analyzer.Name)
		}
		for _, required := range analyzer.Requires {
			visit(required)
		}
	}
	visit(dispatch.NewSyntax().Analyzer())
	if len(visited) < 3 {
		test.Fatalf("the walk's requirements reached %d analyzers, where the dispatcher, inspect and staticcheck's "+
			"generated pass at least were expected", len(visited))
	}
	syntaxListeners := 0
	for _, registered := range All() {
		if registered.Listener == nil {
			continue
		}
		if registered.Listener.IsSyntax() {
			syntaxListeners++
			if _, held := dispatch.Shared(registered.Listener); !held {
				test.Fatalf("rule %s's listener is not held by the shared syntax dispatcher", registered.Name)
			}
		}
		for _, required := range registered.Listener.Requires {
			if runsDespiteErrorsThroughout(required) || slices.Contains(registered.Analyzer.Requires, required) {
				continue
			}
			test.Errorf("rule %s's listener requires %s, which does not run despite errors, and the rule's own "+
				"analyzer does not require it", registered.Name, required.Name)
		}
	}
	if syntaxListeners == 0 {
		test.Fatal("no registered rule listens to the syntax, so nothing here was checked")
	}
}

// runsDespiteErrorsThroughout is whether analyzer and everything it requires, transitively, run despite errors, so
// it finishes on a package with errors.
func runsDespiteErrorsThroughout(analyzer *analysis.Analyzer) bool {
	if !analyzer.RunDespiteErrors {
		return false
	}
	for _, required := range analyzer.Requires {
		if !runsDespiteErrorsThroughout(required) {
			return false
		}
	}
	return true
}

// TestNoRuleRequiresXToolsSingleAssignmentForm holds the run to one program form: no registered rule, nor
// anything it requires, needs x/tools' buildssa, which cost 1.2 to 1.7 CPU-s a cold run on cohere for two passes
// whose ports read the form staticcheck's checks already build (#pn1xvnd).
func TestNoRuleRequiresXToolsSingleAssignmentForm(test *testing.T) {
	test.Parallel()
	seen := map[*analysis.Analyzer]bool{}
	var visit func(analyzer *analysis.Analyzer, ruleName string)
	visit = func(analyzer *analysis.Analyzer, ruleName string) {
		if seen[analyzer] {
			return
		}
		seen[analyzer] = true
		if analyzer == buildssa.Analyzer {
			test.Errorf("%s requires x/tools' buildssa, so the run builds a second program form", ruleName)
		}
		for _, required := range analyzer.Requires {
			visit(required, ruleName)
		}
	}
	for _, registeredRule := range registry {
		visit(registeredRule.Analyzer, registeredRule.Name)
	}
	if len(seen) <= len(registry) {
		test.Errorf("the walk saw %d analyzers over %d rules, so it never reached what they require", len(seen),
			len(registry))
	}
}

// TestNoRuleRequiresStaticchecksIntermediateRepresentation holds the run to cohere-go's own intermediate
// representation alone (#kk4864m): no registered rule, nor anything it requires, needs staticcheck's buildir, which
// built a second program form beside ours on every package. The check also runs over planted rules, to prove it can
// fail and that it blames the rule that brings buildir in, not every rule sharing its dispatcher.
func TestNoRuleRequiresStaticchecksIntermediateRepresentation(test *testing.T) {
	test.Parallel()
	for _, problem := range buildirProblems(registry) {
		test.Error(problem)
	}

	run := func(pass *analysis.Pass) (any, error) {
		return nil, nil
	}
	plantedBuildir := &analysis.Analyzer{Name: "buildir", Doc: "planted stands in for staticcheck's buildir", Run: run}
	plantedRead := &analysis.Analyzer{Name: "planted_read", Doc: "planted reads buildir's result", Run: run,
		Requires: []*analysis.Analyzer{plantedBuildir}}
	plantedRequiring := &analysis.Analyzer{Name: "planted_requiring", Doc: "planted requires buildir", Run: run,
		Requires: []*analysis.Analyzer{plantedRead}}
	plantedClean := &analysis.Analyzer{Name: "planted_clean", Doc: "planted requires nothing", Run: run}
	// Two syntax rules on a dispatcher of their own: the first's listener requires buildir, which the dispatcher then
	// requires too, and the second's does not, so only the first is to blame.
	syntax := dispatch.NewSyntax()
	readingListener := &rule.Listener{FileEnter: plantedFileEnter, Requires: []*analysis.Analyzer{plantedRead}}
	cleanListener := &rule.Listener{FileEnter: plantedFileEnter}
	planted := buildirProblems([]rule.Rule{
		{Name: "cohere-go/planted-requiring", Analyzer: plantedRequiring},
		{Name: "cohere-go/planted-reading", Listener: readingListener, Analyzer: syntax.RuleAnalyzer(
			"cohere-go/planted-reading", "planted_reading", "planted listener reads buildir", readingListener)},
		{Name: "cohere-go/planted-sharing", Listener: cleanListener, Analyzer: syntax.RuleAnalyzer(
			"cohere-go/planted-sharing", "planted_sharing", "planted listener shares the dispatcher", cleanListener)},
		{Name: "cohere-go/planted-clean", Analyzer: plantedClean},
	})
	expected := []string{
		"cohere-go/planted-requiring requires buildir through planted_requiring -> planted_read -> buildir",
		"cohere-go/planted-reading requires buildir through planted_reading -> planted_read -> buildir",
	}
	if len(planted) != len(expected) {
		test.Fatalf("the planted rules have %d problems, expected %d: %q", len(planted), len(expected), planted)
	}
	for index, saying := range expected {
		if !strings.Contains(planted[index], saying) {
			test.Errorf("planted problem %d is %q, expected it to say %q", index, planted[index], saying)
		}
	}
}

// buildirProblems is, for each of registered that requires staticcheck's buildir, the path its requirements take to
// it.
func buildirProblems(registered []rule.Rule) []string {
	problems := []string{}
	for _, checked := range registered {
		if path := pathToBuildir(checked.Analyzer); path != nil {
			problems = append(problems, fmt.Sprintf("%s requires buildir through %s", checked.Name,
				strings.Join(path, " -> ")))
		}
	}
	return problems
}

// pathToBuildir is the names of the analyzers from start to staticcheck's buildir along its requirements, both ends
// included, or nil when none reaches it. Of a dispatcher's requirements it follows only its walk's own: what a
// listener requires, the dispatcher requires after them (dispatch.ListenerRequirement), and the listener's rule's own
// analyzer requires it too, so the path that blames the rule is the one through its own analyzer, and the checker runs
// it only where that rule runs.
func pathToBuildir(start *analysis.Analyzer) []string {
	visited := map[*analysis.Analyzer]bool{}
	var walk func(analyzer *analysis.Analyzer) []string
	walk = func(analyzer *analysis.Analyzer) []string {
		if visited[analyzer] {
			return nil
		}
		visited[analyzer] = true
		// By name, the name staticcheck gives it, since its package is internal to staticcheck's module and cohere
		// cannot import it to compare the analyzer itself.
		if analyzer.Name == "buildir" {
			return []string{analyzer.Name}
		}
		for _, required := range analyzer.Requires {
			if dispatch.ListenerRequirement(analyzer, required) {
				continue
			}
			if rest := walk(required); rest != nil {
				return append([]string{analyzer.Name}, rest...)
			}
		}
		return nil
	}
	return walk(start)
}

// TestTheRegisteredAnalyzersValidateTogether runs x/tools' own check over the whole set, which refuses a
// cycle in the Requires graph and a fact type an analyzer uses without declaring, either of which would
// fail cohere-go's run rather than one rule.
func TestTheRegisteredAnalyzersValidateTogether(test *testing.T) {
	test.Parallel()
	analyzers := []*analysis.Analyzer{}
	for _, registeredRule := range registry {
		analyzers = append(analyzers, registeredRule.Analyzer)
	}
	if validateError := analysis.Validate(analyzers); validateError != nil {
		test.Error(validateError)
	}
}

// TestTypeAwareFollowsTheTypeFreeTable proves the table is read the right way round, with one pass
// from each side of it, and that no entry names a pass the registry does not hold, which would mean a
// rename upstream left a decision about nothing.
func TestTypeAwareFollowsTheTypeFreeTable(test *testing.T) {
	test.Parallel()
	expected := map[string]bool{
		"cohere-go/printf":   true,
		"cohere-go/buildtag": false,
		"cohere-go/SA4006":   true,
		"cohere-go/SA9009":   false,
		"cohere-go/ST1008":   true,
		"cohere-go/ST1018":   false,
	}
	for name, typeAware := range expected {
		registeredRule, found := registeredRuleNamed(name)
		if !found {
			test.Errorf("%s is not registered", name)
			continue
		}
		if registeredRule.TypeAware != typeAware {
			test.Errorf("%s has TypeAware %t, expected %t", name, registeredRule.TypeAware, typeAware)
		}
	}
	for upstreamName := range typeFree {
		if _, found := registeredRuleNamed(rule.Namespace + upstreamName); !found {
			test.Errorf("the type-free table names %q, which is not a registered rule", upstreamName)
		}
	}
}

// TestEveryRulePackageIsInHouse holds the registry to the rule packages on disk: each directory under rules/, but
// testdata, the shared readers and the ported passes, is one house rule named for it, and House lists it. A rule
// package nobody registered would build, pass its own fixtures and run on nothing.
func TestEveryRulePackageIsInHouse(test *testing.T) {
	test.Parallel()
	entries, readError := os.ReadDir(".")
	if readError != nil {
		test.Fatalf("reading the rules directory: %v", readError)
	}
	registeredHouse := map[string]bool{}
	for _, houseRule := range House() {
		registeredHouse[houseRule.Name] = true
	}
	packages := 0
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "testdata" || slices.Contains(sharedReaders, entry.Name()) ||
			slices.Contains(portedPasses, entry.Name()) {
			continue
		}
		packages++
		name := rule.Namespace + strings.ReplaceAll(entry.Name(), "_", "-")
		if !registeredHouse[name] {
			test.Errorf("rules/%s holds a rule, and House does not list %s", entry.Name(), name)
		}
	}
	if packages != len(House()) {
		test.Errorf("rules/ holds %d rule packages, and House lists %d rules", packages, len(House()))
	}
}
