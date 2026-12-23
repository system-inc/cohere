package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
)

// classSitesGuard is the rule that reports a class instance seen as another class, or as its own with other type
// arguments, where the rules that walk through classSites leave it.
const classSitesGuard = "adamic/nominal-class"

// classSites walks the sites of one file for a rule that judges what a value holds, and says which class instances the
// walk goes into and which it leaves to nominal-class. A judge that walks through it asks goesInto before it goes on
// into a pair.
type classSites struct {
	typeChecker *checker.Checker
	walker      *flow.Walker

	// options is how the rule walks a site.
	options flow.WalkOptions

	// leaves is whether a pair nominal-class would report is left to it: where that rule is on for the file and at
	// least as severe there, until a second walk of one site takes it over (walk).
	leaves bool

	// left is whether the walk in progress has left a pair.
	left bool
}

// classSitesOf is the sites of ruleContext's file as the rule named subject walks them, with options. The severity is
// asked here, once per file, so the asking rule names classSitesGuard among its Guards, and subject when it's another
// rule.
func classSitesOf(
	ruleContext rule.Context,
	walker *flow.Walker,
	subject string,
	options flow.WalkOptions,
) *classSites {
	return &classSites{
		typeChecker: ruleContext.TypeChecker,
		walker:      walker,
		options:     options,
		leaves:      ruleContext.RuleAsSevereFor(classSitesGuard, subject),
	}
}

// goesInto is whether the walk goes on into a pair's parts: into any but a class instance, and of those never one
// nominal-class accepts, and one it reports (nominalReports) only where that isn't left to it. A union it hasn't
// decided is gone on into, since the walk then asks of its members one by one, as that rule's own does. It sets left
// where it leaves the pair.
//
// A value made in place is a gap: going into a `new`, the walk spares its own slots (flow.Site.NewContainer), and it
// never goes past the top of a literal (flow.Site.Fresh).
func (sites *classSites) goesInto(pair flow.Pair) bool {
	if !flow.IsClassInstance(pair.Target) {
		return true
	}
	verdict := nominalVerdict(sites.typeChecker, pair.Source, pair.Target)
	if sites.leaves && isReported(verdict) {
		sites.left = true
		return false
	}
	return verdict != nominalAccepted
}

/*
 * walk walks one site with judge, and a second time where the first found nothing wrong but left nominal-class a pair,
 * and that rule finds nothing wrong at the site either (#cnyj0tx). Then nobody would report it: a value seen as
 * `Kennel<Animal> | { pets: Animal[] }` is cleared by each rule for the member only the other finds wrong, and that
 * rule's walk never goes to a class a method hands back, or one in an object intersection or a spread, where
 * invariant-mutable's does. So the second walk leaves nothing, and judges the pair as the first does where
 * nominal-class is off.
 *
 * What the first walk finds stands, and so does a site nominal-class finds wrong, so one hole stays one finding.
 */
func (sites *classSites) walk(site flow.Site, judge flow.Judge) (flow.Pair, bool) {
	sites.left = false
	found, wrong := sites.walker.WalkWith(site, judge, sites.options)
	if wrong || !sites.left || nominalFinds(sites.walker, sites.typeChecker, site) {
		return found, wrong
	}
	sites.leaves = false
	found, wrong = sites.walker.WalkWith(site, judge, sites.options)
	sites.leaves = true
	return found, wrong
}
