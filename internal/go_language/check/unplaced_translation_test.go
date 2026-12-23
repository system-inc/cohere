package check

import (
	"errors"
	"go/ast"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/cgo_testing"
	"github.com/system-inc/cohere/internal/go_language/findings_account"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// A file that imports "C" whose translation is not read as the file, here since the bytes held of it are not the ones
// the cgo tool read, gives no finding a place by a guess: the run says so of the file, as it says a rule did not
// finish, counts what the rules found there as withheld, and stores no entry of the package, whose next run would say
// nothing. The same package read whole says nothing and is stored.
func TestATranslationThatIsNotReadAsItsFileIsSaid(test *testing.T) {
	test.Parallel()
	cgo_testing.RequireTranslation(test)
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	const native = "package native\n\n// static int one(void) { return 1; }\nimport \"C\"\n\n" +
		"// One is one.\nfunc One() int { return int(C.one()) }\n"
	writeFiles(test, directory, map[string]string{
		"go.mod": "module example.com/native\n\ngo 1.27\n", "native.go": native,
	})
	reportsFunctions := rule.Rule{Name: "cohere-go/planted", Origin: rule.OriginVet, UpstreamName: "planted",
		Analyzer: &analysis.Analyzer{Name: "planted", Doc: "Flags each function.",
			Run: func(pass *analysis.Pass) (any, error) {
				for _, file := range pass.Files {
					for _, declaration := range file.Decls {
						if strings.Contains(pass.Fset.PositionFor(declaration.Pos(), false).Filename, "gotypes") {
							continue
						}
						if name := pass.TypesInfo.Defs[functionName(declaration)]; name != nil && name.Name() == "One" {
							pass.Reportf(declaration.Pos(), "planted")
						}
					}
				}
				return nil, nil
			}}}
	path := filepath.Join(directory, "native.go")
	for _, each := range []struct {
		name     string
		held     map[string][]byte
		isPlaced bool
	}{
		{"the file the tool read", nil, true},
		{"another", map[string][]byte{path: []byte(strings.Replace(native, "int(C.one())", "2 + int(C.one())", 1))},
			false},
	} {
		loaded, loadError := load.PackagesCached(directory, []string{"./..."},
			[]string{"GOWORK=off", "CGO_ENABLED=1"}, nil, load.Caching{Held: func(file string) ([]byte, bool) {
				contents, isHeld := each.held[file]
				return contents, isHeld
			}})
		if loadError != nil {
			test.Fatal(loadError)
		}
		result, checkError := Run(loaded.Packages, []rule.Rule{reportsFunctions},
			Options{Withheld: loaded.Withheld, Bodiless: loaded.Bodiless, Translations: loaded.Translations})
		if checkError != nil {
			test.Fatal(checkError)
		}
		_, encodeError := encodeEntry(&cacheAnalyzers{}, nil, loaded.Translations, loaded.Packages[0], nil,
			load.PackageWithheld{}, entryDemand{}, nil, nil, nil, false)
		withheld := result.WithheldAsGenerated[reportsFunctions.Name]
		if each.isPlaced {
			if len(result.Crashes) != 0 || withheld != 0 || len(result.Findings) != 1 ||
				result.Findings[0].File != path || result.Findings[0].Line != 7 || encodeError != nil {
				test.Errorf("%s: the run found %+v, withheld %d and said %+v, and storing it gave %v", each.name,
					result.Findings, withheld, result.Crashes, encodeError)
			}
			continue
		}
		if len(result.Crashes) != 1 || result.Crashes[0].File != path ||
			!strings.Contains(result.Crashes[0].Error, "holds a ast.CallExpr where the file holds a ast.BinaryExpr") {
			test.Errorf("%s: the run says %+v, want native.go named with where", each.name, result.Crashes)
		}
		if withheld != 1 || len(result.Findings) != 0 {
			test.Errorf("%s: the run found %+v and withheld %d, want the one withheld", each.name, result.Findings,
				withheld)
		}
		// The finding made in the translation is in a file no census holds, which the crash the run records explains.
		settled := result.Account.Settle(func(string) bool { return false })
		if settled.Dropped[findings_account.Crashed] != 1 || len(settled.Unaccounted) != 0 {
			test.Errorf("%s: the account settled as %+v, want the one finding explained by the crash", each.name,
				settled)
		}
		if !errors.Is(encodeError, errorUnstorable) {
			test.Errorf("%s: storing the package gave %v, want it refused", each.name, encodeError)
		}
	}
}

// functionName is the name declaration gives a function, or nil.
func functionName(declaration ast.Decl) *ast.Ident {
	if function, isFunction := declaration.(*ast.FuncDecl); isFunction {
		return function.Name
	}
	return nil
}
