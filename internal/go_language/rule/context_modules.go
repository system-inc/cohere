package rule

import (
	"fmt"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// Modules keys, in a pass's ResultOf, which module each package of the pass's package's import closure belongs to, a
// ModuleLookup, which cohere-go's checker hands every pass when its checker.Options.Modules is this key (#jqmhr86). A
// rule reads it through Context.ModuleOf, which records each answer about another package, never the lookup itself.
// It lives beside Dependents, for Dependents' reasons.
//
// It is a key and never runs, as Dependents is: no analyzer requires it, so it is in no graph. One that required it
// would fail on every package, naming it.
var Modules = &analysis.Analyzer{
	Name: "modules",
	Doc:  "keys the module of each package of the pass's import closure, which the checker hands every pass, and never runs",
	Run: func(pass *analysis.Pass) (any, error) {
		return nil, fmt.Errorf("an analyzer on %s requires %s, which is the key of the modules the checker hands "+
			"every pass, never an analyzer to run", pass.Pkg.Path(), pass.Analyzer.Name)
	},
}

// ModuleLookup is the path of the module declaring belongs to, empty for a package in no module, the standard
// library's, and whether declaring is a package of the pass's package's import closure, itself included, whose module
// the checker can tell.
type ModuleLookup func(declaring *types.Package) (modulePath string, known bool)

// moduleReader is what records a module read: the run's fact resolver, which keeps it among the reading package's
// reads, so an entry restored by anything but its own first key holds only while each module still answers the same
// (fact_resolver.Resolver.ReadModule). It is an interface here since the resolver imports this package.
type moduleReader interface {
	ReadModule(reader *types.Package, owner *types.Package, module string, known bool)
}

// ModuleOf is the path of the module declaring belongs to, empty for a package in no module, the standard library's,
// and whether the checker could tell: declaring is the context's package or one of its import closure, which every
// package a type of the package names is. The answer about another package is recorded in the run's resolver, when
// the run has one, so a findings cache entry restored by its second key holds only while the answer does: a nested
// go.mod deleted moves its packages into the module around them with the same import paths, API and facts.
//
// It panics in a syntax-only run, which reads nothing of another package, and in a run whose checker hands no
// lookup, for ResultOf's reason: a rule that judges by module would otherwise fall silent on every package, which
// reads as a clean run.
func (context *Context) ModuleOf(declaring *types.Package) (string, bool) {
	if context.syntaxOnly {
		// Invariant: as in Reads.
		panic(fmt.Sprintf("rule %s asks the module of %s in a syntax-only run, which reads nothing of another "+
			"package; a listener that does is not SyntaxOnly", context.ruleName, declaring.Path()))
	}
	lookup, hasLookup := context.resultOf[Modules].(ModuleLookup)
	if !hasLookup {
		// Invariant: cohere-go's dispatch options and its fixture harness set checker.Options.Modules, so a run
		// without it is a caller built past them, and the dispatcher's recover makes it this rule's crash on the
		// package.
		panic(fmt.Sprintf("rule %s asks the module of %s in a run whose checker hands no modules; set "+
			"checker.Options.Modules to rule.Modules", context.ruleName, declaring.Path()))
	}
	modulePath, known := lookup(declaring)
	// A run with no resolver answers unrecorded. Only the fixture harness runs so (check/analysistest sets Modules
	// alone): it keeps no findings cache, so no entry it writes can be restored by a second key over a module it
	// never recorded. Every cohere-go run has one, DispatchOptions' fact_resolver.New(nil) or the cache's in its
	// place. A caller that keeps a store must set the resolver too, or a module read here goes unchecked.
	if reader, reads := context.resultOf[Resolved].(moduleReader); reads {
		reader.ReadModule(context.Package, declaring, modulePath, known)
	}
	return modulePath, known
}
