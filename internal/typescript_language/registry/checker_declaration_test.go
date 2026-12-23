package registry

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// A rule that reads the checker must say so, and this is what checks that it did.
//
// A file is walked with a checker only when a rule that applies to it declares `Rule.NeedsTypeChecker`,
// so the walk takes each rule's word for it. A rule that declares false and then reads
// `ctx.TypeChecker` receives nil, and nil does not announce itself: the rule either panics into a lost
// file with a coverage note, or takes a nil-guarded path and reports a wrong answer quietly. The second
// is worse and is the likelier of the two, because most checker helpers guard nil internally.
//
// So the declaration is only as good as something checking it, which is the same argument as the
// fixture-pair guard. This reads each rule's source for a `ctx.TypeChecker` reference and requires
// the declaration to match.
func TestRulesDeclareTheirCheckerUse(test *testing.T) {
	test.Parallel()
	declarations := checkerDeclarationsOnDisk(test)
	if len(declarations) == 0 {
		// A sweep with nothing to check passes for the wrong reason, which is the defect it guards.
		test.Fatal("found no rule declarations, so this test proved nothing")
	}

	registered := make(map[string]bool, len(All()))
	for _, registration := range ruleRegistrationsByName() {
		registered[registration.name] = registration.needsChecker
	}

	// Which packages read the checker anywhere, so a rule reaching it through a sibling file's
	// helper is not reported as over-declaring.
	packageReadsChecker := map[string]bool{}
	for _, declaration := range declarations {
		if declaration.readsChecker {
			packageReadsChecker[filepath.Dir(declaration.file)] = true
		}
	}

	for _, declaration := range declarations {
		needs, known := registered[declaration.ruleName]
		if !known {
			// Registration is a different guard's job, and failing here too would report one defect
			// twice under two names.
			continue
		}

		switch {
		case declaration.readsChecker && !needs:
			test.Errorf("rule %q reads ctx.TypeChecker in %s and declares NeedsTypeChecker false, so it "+
				"will be handed nil; a nil checker does not announce itself, it either panics into a "+
				"lost file or takes a nil-guarded path and answers wrongly in silence",
				declaration.ruleName, declaration.file)
		case !declaration.readsChecker && needs && !packageReadsChecker[filepath.Dir(declaration.file)]:
			// The safe direction, and still worth reporting. A rule that declares a need it does not
			// have gives every file it applies to a checker nothing asks.
			//
			// The package-level escape exists because this scan is per file and a rule may reach the
			// checker through a helper its own file does not spell. `no-eval` declares the need and
			// asks `resolvesToAGlobal`, which lives beside it in `no_new_native_nonconstructor.go`,
			// so the per-file answer was a false positive that two porters reported independently
			// before it was fixed. Reporting a correct declaration as an over-declaration is worse
			// than missing one: it teaches the next porter that the guard is noise.
			test.Errorf("rule %q declares NeedsTypeChecker and no file in %s reads ctx.TypeChecker, so "+
				"every file it applies to is given a checker nothing asks",
				declaration.ruleName, filepath.Dir(declaration.file))
		}
	}
}

// ruleRegistration is one registered rule's name and what it declared.
type ruleRegistration struct {
	name         string
	needsChecker bool
}

// ruleRegistrationsByName reads the live catalog rather than any file's text.
func ruleRegistrationsByName() []ruleRegistration {
	registrations := make([]ruleRegistration, 0)
	for _, registration := range All() {
		registrations = append(registrations, ruleRegistration{
			name:         registration.Name,
			needsChecker: registration.NeedsTypeChecker,
		})
	}
	return registrations
}

// checkerDeclaration is one rule file and whether its source touches the checker.
type checkerDeclaration struct {
	file         string
	ruleName     string
	readsChecker bool
}

// checkerDeclarationsOnDisk parses every rule file for its declared name and its checker use.
//
// Parsing rather than grepping, because `ctx.TypeChecker` appears in comments discussing the checker
// in several files here, and a text match would report those as reads.
func checkerDeclarationsOnDisk(test *testing.T) []checkerDeclaration {
	test.Helper()

	paths, globError := filepath.Glob("../rules/*/*.go")
	if globError != nil {
		test.Fatalf("globbing rule files: %v", globError)
	}

	var found []checkerDeclaration
	for _, path := range paths {
		base := filepath.Base(path)
		if strings.HasSuffix(base, "_test.go") || base == "register.go" {
			continue
		}

		parsed, parseError := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if parseError != nil {
			test.Fatalf("parsing %s: %v", path, parseError)
		}

		name, named := ruleNameDeclaredIn(parsed)
		if !named {
			continue
		}

		found = append(found, checkerDeclaration{
			file:         filepath.Join(filepath.Base(filepath.Dir(path)), base),
			ruleName:     name,
			readsChecker: fileReadsTypeChecker(parsed),
		})
	}
	return found
}

// ruleNameDeclaredIn returns the Name of the first `rule.Rule[Options]{...}` literal in a file.
func ruleNameDeclaredIn(parsed *ast.File) (string, bool) {
	name := ""
	ast.Inspect(parsed, func(node ast.Node) bool {
		if name != "" {
			return false
		}
		composite, isComposite := node.(*ast.CompositeLit)
		if !isComposite || !isRuleLiteral(composite) {
			return true
		}
		for _, element := range composite.Elts {
			keyed, isKeyed := element.(*ast.KeyValueExpr)
			if !isKeyed {
				continue
			}
			key, isKey := keyed.Key.(*ast.Ident)
			if !isKey || key.Name != "Name" {
				continue
			}
			if literal, isLiteral := keyed.Value.(*ast.BasicLit); isLiteral && literal.Kind == token.STRING {
				name = strings.Trim(literal.Value, `"`)
			}
		}
		return true
	})
	return name, name != ""
}

// fileReadsTypeChecker reports whether a file selects `.TypeChecker` off anything.
//
// The receiver is not checked, because a rule reaches the checker through its context by whatever
// name the closure parameter has, and several files here spell it `ctx` while others spell it
// `context`. Selecting `.TypeChecker` off anything in a rule file is the read this cares about.
func fileReadsTypeChecker(parsed *ast.File) bool {
	found := false
	ast.Inspect(parsed, func(node ast.Node) bool {
		if found {
			return false
		}
		if selector, isSelector := node.(*ast.SelectorExpr); isSelector && selector.Sel.Name == "TypeChecker" {
			found = true
			return false
		}
		return true
	})
	return found
}
