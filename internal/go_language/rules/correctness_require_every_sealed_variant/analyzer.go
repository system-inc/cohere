// Package correctness_require_every_sealed_variant is cohere-go's rule that a type switch over a sealed interface
// names every type that implements it, or ends in a default.
//
// An interface with an unexported method is sealed: only the package that declares the method can declare a type
// implementing it, so those types are a closed list, the sum type Go has no word for. A type switch over one reads as
// handling each, and Go checks nothing of the kind, so a variant the switch leaves out, or one the package adds later,
// falls through it without a word. That is how a raw kind added to postcss's rawEntry would have fallen through
// toEstree's switch. A switch that handles a subset says so with a default, whatever the default does.
//
// Sealing is read off the types alone, never a list of names: a named interface whose method set holds an unexported
// method, sealed by the package that declares the method. Its variants are the types that package declares at package
// level, not interfaces, whose value or pointer implements it, each written as that package writes it. A case naming
// a variant's value or pointer type covers it, and a case naming an interface covers every variant that implements
// that interface. nil is never asked for.
//
// A switch is asked only for what it can write. A type of another package that embeds a variant implements the
// interface too, and an unexported variant of another package is one, as go/types' *object is a types.Object, but the
// switching package can write neither in a case, so the rule never asks for them: naming every variant it asks for is
// always possible by naming alone.
//
// Unknown falls to silence. A generic interface is left alone, and so is one a generic type of its package may
// implement, since whether an instance does cannot be read off the type. So is an interface sealed by two packages,
// which only a type embedding a variant of one can implement.
package correctness_require_every_sealed_variant

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/dispatch"
	"github.com/system-inc/cohere/policy"
)

// Name is what a finding of this rule prints.
const Name = "cohere-go/correctness-require-every-sealed-variant"

// listener hears every type switch of the syntax dispatcher's walk. A switch is judged by its own clauses and the
// types, and the variants of each interface are read once for the load (sealingPackagesByLoad), so it keeps nothing
// across a package's files.
var listener = rule.Listener{FileLocal: true, Nodes: []ast.Node{(*ast.TypeSwitchStmt)(nil)}, Node: judgeSwitch}

// Analyzer runs the rule over one package, reporting what the syntax dispatcher's walk found for it.
var Analyzer = dispatch.RuleAnalyzer(Name, "correctness_require_every_sealed_variant", "Flags a type switch over "+
	"a sealed interface, a named interface with an unexported method, that neither names every type the sealing "+
	"package declares to implement it nor ends in a default, since Go checks no type switch for covering them and a "+
	"variant left out or added later falls through it without a word. A case naming a variant or its pointer covers "+
	"it, and a case naming an interface covers every variant that implements it. An unexported variant of another "+
	"package, which the switch cannot name, is never asked for. A generic interface, one a generic "+
	"type of its package may implement, and one sealed by two packages are left alone, as is a switch over any "+
	"other type.", &listener)

// Rule is this rule's entry in cohere-go's registry. It asks implementation and identity of the variants' types.
var Rule = rule.Rule{Name: Name, Origin: rule.OriginHouse, TypeAware: true, Analyzer: Analyzer, Listener: &listener}

var missingVariantMessage = policy.MessageOf(Name, "missingVariant")

// judgeSwitch reports node when it is a type switch with no default over a sealed interface, naming the variants no
// case covers.
func judgeSwitch(context *rule.Context, node ast.Node, _ []ast.Node) {
	typeSwitch, isTypeSwitch := node.(*ast.TypeSwitchStmt)
	if !isTypeSwitch || hasDefault(typeSwitch) {
		return
	}
	subject := subjectOf(typeSwitch)
	if subject == nil {
		return
	}
	sealed, sealing := sealedInterface(context.TypesInfo.TypeOf(subject))
	if sealed == nil || !sealedInOwnModule(context, sealing) {
		return
	}
	// The variants are every type the sealing package declares that implements the interface. Read off another
	// package, that is a read of its whole scope, which no recorded read names: a build where a file only it compiles
	// declares another variant would judge the switch otherwise, so no build may restore this package over it.
	if reads := context.Reads(); sealing != context.Package && reads != nil {
		reads.MarkNever("its rule " + context.RuleName() + " reads every type " + sealing.Path() + " declares, " +
			"which no read names")
	}
	variants, judged := sealingPackagesByLoad.Load(context.FileSet).Of(sealing).variantsOf(sealed)
	if !judged {
		return
	}
	caseTypes := caseTypesOf(context, typeSwitch)
	missing := []string{}
	for _, each := range variants {
		if each.isNameableIn(context.Package) && !each.coveredBy(caseTypes) {
			missing = append(missing, "`"+each.written()+"`")
		}
	}
	if len(missing) == 0 {
		return
	}
	context.Report(analysis.Diagnostic{
		Pos:      typeSwitch.Switch,
		End:      typeSwitch.Switch + token.Pos(len(token.SWITCH.String())),
		Category: missingVariantMessage.Id,
		Message: missingVariantMessage.Render(map[string]string{
			"interface": types.TypeString(sealed, types.RelativeTo(context.Package)),
			"variants":  strings.Join(missing, ", "),
		}),
	})
}

// hasDefault is whether typeSwitch has a default clause, which says the cases it names are the ones it handles.
func hasDefault(typeSwitch *ast.TypeSwitchStmt) bool {
	for _, statement := range typeSwitch.Body.List {
		// A clause with no expressions is the default; `case:` with nothing after it does not parse.
		if clause, isClause := statement.(*ast.CaseClause); isClause && clause.List == nil {
			return true
		}
	}
	return false
}

// subjectOf is the expression a type switch switches on, `value` in `switch value.(type)` and in
// `switch typed := value.(type)`, or nil for a guard of another shape, which a well-typed package never holds.
func subjectOf(typeSwitch *ast.TypeSwitchStmt) ast.Expr {
	var guard ast.Expr
	switch statement := typeSwitch.Assign.(type) {
	case *ast.ExprStmt:
		guard = statement.X
	case *ast.AssignStmt:
		// A bound switch's guard is `typed := value.(type)`, which go/types accepts only with one name and one value.
		if len(statement.Rhs) == 1 {
			guard = statement.Rhs[0]
		}
	}
	typeGuard, isTypeGuard := ast.Unparen(guard).(*ast.TypeAssertExpr)
	if !isTypeGuard {
		return nil
	}
	return typeGuard.X
}

// sealedInterface is the named interface subjectType is, through any alias, and the package that seals it, the one
// package declaring every unexported method of its method set. It is nil for any other type: one not a named
// interface, a generic interface or an instance of one, an interface with only exported methods, and one sealed by
// two packages.
func sealedInterface(subjectType types.Type) (*types.Named, *types.Package) {
	named, isNamed := types.Unalias(subjectType).(*types.Named)
	if !isNamed || named.TypeParams().Len() > 0 || named.TypeArgs().Len() > 0 {
		return nil, nil
	}
	interfaceType, isInterface := named.Underlying().(*types.Interface)
	if !isInterface {
		return nil, nil
	}
	var sealing *types.Package
	for index := range interfaceType.NumMethods() {
		method := interfaceType.Method(index)
		if method.Exported() {
			continue
		}
		if sealing != nil && sealing != method.Pkg() {
			return nil, nil
		}
		sealing = method.Pkg()
	}
	if sealing == nil {
		return nil, nil
	}
	return named, sealing
}

// sealedInOwnModule is whether sealing, the package that seals a switch's interface, belongs to the switching
// package's own module, the only sum types the rule asks a switch to cover: a module's own are the ones it adds
// variants to, while another module's, as go/ast's and go/types' are to cohere, are kept stable by their owners, and a
// default at every switch over them would guard nothing. A package in no module, the standard library's, belongs to
// none, so neither a switch in it nor one over its interfaces is judged. The module is read off the load, never a
// path's prefix, which would misjudge a module nested under another's path.
func sealedInOwnModule(context *rule.Context, sealing *types.Package) bool {
	ownModule, ownKnown := context.ModuleOf(context.Package)
	if !ownKnown || ownModule == "" {
		return false
	}
	sealingModule, sealingKnown := context.ModuleOf(sealing)
	return sealingKnown && sealingModule == ownModule
}

// caseTypesOf are the types the case clauses of typeSwitch name, a `nil` left out, since nil is no variant.
func caseTypesOf(context *rule.Context, typeSwitch *ast.TypeSwitchStmt) []types.Type {
	named := []types.Type{}
	for _, statement := range typeSwitch.Body.List {
		clause, isClause := statement.(*ast.CaseClause)
		if !isClause {
			continue
		}
		for _, expression := range clause.List {
			recorded, isRecorded := context.TypesInfo.Types[expression]
			// A package that fails to type-check is never run, so every case is recorded. One that somehow is not
			// names nothing the rule can read.
			if isRecorded && !recorded.IsNil() {
				named = append(named, recorded.Type)
			}
		}
	}
	return named
}
