package guard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// entersImportClosure marks a helper that hands its Program to package import_closure, itself or through another. It
// sits beside the reads programHelperReadsWith carries from callee to caller, above the last kind rule.ProgramRead
// names, and stands for none of them.
const entersImportClosure = readsFileLocation << 1

// A rule asking for an import closure reads types (#d7vh72f). The closure follows imports alone, and what a global or a
// module augmentation adds to a type has no import to follow: the type fingerprint holds those files, and only a rule
// declaring NeedsTypeChecker is keyed on it. A rule that read no types would replay a stale verdict after an edit to
// one, with nothing else to say so.
//
// It follows a rule's Program as TestRulesDeclareExactlyWhatTheyReadOfTheProgram does, through its fingerprint and
// every helper it is handed to, so a rule reaching the closure through mapped_module is held to it too.
func TestARuleReadingAnImportClosureReadsTypes(test *testing.T) {
	test.Parallel()
	ruleFiles := ruleSourceFiles(test)
	helpers := importClosureHelpers(test, ruleFiles)
	contextFields := contextFieldsByDirectory(test, ruleFiles)
	reading := 0
	for _, path := range ruleFiles {
		reads, declares := readsImportClosure(test, path, helpers, contextFields[filepath.Dir(path)])
		if !reads {
			continue
		}
		reading++
		if !declares {
			test.Errorf("%s reads an import closure and doesn't declare NeedsTypeChecker, so no key of its findings "+
				"holds the globals and augmentations the closure leaves to the type fingerprint; declare it", path)
		}
	}
	if reading == 0 {
		test.Fatal("no rule reads an import closure, so this looked at the wrong files or followed none of them")
	}
}

// The guard sees a rule however it reaches the closure, and leaves alone one that only asks which files a module's name
// maps to. Each source is planted beside the shelf's own helpers, so mapped_module is followed as it is written.
func TestTheImportClosureGuardRefusesARuleReadingNoTypes(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		source   string
		reads    bool
		declares bool
	}{
		{
			name: "through mapped_module, reading no types", reads: true,
			source: "package probe\nvar Probe = rule.Rule[rule.NoOptions]{ProgramFingerprint: fingerprint}\n" +
				"func fingerprint(program rule.Program, options rule.Given[rule.NoOptions]) [32]byte " +
				"{ return mapped_module.FilesContentFingerprint(program, nil) }\n",
		},
		{
			name: "directly, in what Run is handed", reads: true,
			source: "package probe\nvar Probe = rule.Rule[rule.NoOptions]{Run: func(ctx rule.Context) rule.Listeners " +
				"{ _ = import_closure.Reaches(ctx.Program, nil, nil); return nil }}\n",
		},
		{
			name: "declaring it reads none", reads: true,
			source: "package probe\nvar Probe = rule.Rule[rule.NoOptions]{NeedsTypeChecker: false, " +
				"Run: func(ctx rule.Context) rule.Listeners " +
				"{ _ = mapped_module.FilesContentFingerprint(ctx.Program, nil); return nil }}\n",
		},
		{
			name: "declaring it reads them", reads: true, declares: true,
			source: "package probe\nvar Probe = rule.Rule[rule.NoOptions]{NeedsTypeChecker: true, " +
				"Run: func(ctx rule.Context) rule.Listeners " +
				"{ _ = mapped_module.FilesContentFingerprint(ctx.Program, nil); return nil }}\n",
		},
		{
			name: "asking only which files a module maps to",
			source: "package probe\nvar Probe = rule.Rule[rule.NoOptions]{Run: func(ctx rule.Context) rule.Listeners " +
				"{ _ = mapped_module.FilesFingerprint(ctx.Program, nil); return nil }}\n",
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			path := filepath.Join(test.TempDir(), "probe.go")
			if writeError := os.WriteFile(path, []byte(row.source), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			reads, declares := readsImportClosure(test, path, importClosureHelpers(test, []string{path}), nil)
			if reads != row.reads || declares != row.declares {
				test.Errorf("reads a closure %t and declares NeedsTypeChecker %t, want %t and %t", reads, declares,
					row.reads, row.declares)
			}
		})
	}
}

// importClosureHelpers is programHelperReads over the rules and what they share, with every function of package
// import_closure taking a Program marked entersImportClosure, so each helper reaching one carries the mark.
func importClosureHelpers(test *testing.T, ruleFiles []string) map[string]programRead {
	test.Helper()
	paths := append(append(append([]string{}, ruleFiles...), checkingSourceFiles(test)...),
		ruleInterfaceSourceFiles(test)...)
	marks := map[string]programRead{}
	for name := range programHelperReads(test, paths) {
		if strings.HasPrefix(name, "import_closure.") {
			marks[name] = entersImportClosure
		}
	}
	if len(marks) == 0 {
		test.Fatal("package import_closure has no function taking a rule.Program, so this follows nothing")
	}
	return programHelperReadsWith(test, paths, marks)
}

// readsImportClosure is whether the file at path defines a rule whose Program reaches import_closure, by helpers
// (importClosureHelpers), and whether each rule in it declares NeedsTypeChecker.
func readsImportClosure(
	test *testing.T,
	path string,
	helpers map[string]programRead,
	contextFields map[string]bool,
) (reads bool, declares bool) {
	test.Helper()
	facts := readProgramFacts(test, path, helpers, contextFields)
	if !facts.definesRule || facts.reads&entersImportClosure == 0 {
		return false, false
	}
	file, parseError := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if parseError != nil {
		test.Fatalf("parsing %s: %v", path, parseError)
	}
	declares = true
	ast.Inspect(file, func(node ast.Node) bool {
		literal, isLiteral := node.(*ast.CompositeLit)
		if !isLiteral {
			return true
		}
		if selector, isRule := ruleLiteralSelector(literal.Type); !isRule || !isRuleSelector(selector, "Rule") {
			return true
		}
		declares = declares && ruleLiteralDeclaresTypes(literal)
		return true
	})
	return true, declares
}

// ruleLiteralDeclaresTypes is whether a rule's literal writes `NeedsTypeChecker: true`.
func ruleLiteralDeclaresTypes(literal *ast.CompositeLit) bool {
	for _, element := range literal.Elts {
		pair, isPair := element.(*ast.KeyValueExpr)
		if !isPair {
			continue
		}
		key, isKey := pair.Key.(*ast.Ident)
		value, isValue := pair.Value.(*ast.Ident)
		if isKey && key.Name == "NeedsTypeChecker" {
			return isValue && value.Name == "true"
		}
	}
	return false
}
