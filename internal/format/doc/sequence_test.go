package doc

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestASequenceIsTheConcatOfItsParts builds each random spec twice, once with every array a Concat and once
// with every array a *Sequence, and asks every walk the same question of both: printing, cleaning, mapping,
// stripping and the break predicates must not be able to tell them apart (#fyw36kf).
func TestASequenceIsTheConcatOfItsParts(test *testing.T) {
	test.Parallel()
	random := rand.New(rand.NewSource(20261005))
	withArrays := 0
	for index := range 3000 {
		generator := &specGenerator{random: random}
		spec := generator.node()
		options := Options{PrintWidth: 8 + random.Intn(40), TabWidth: 2}
		concats := func() Doc { return buildSpecAs(spec, false) }
		sequences := func() Doc { return buildSpecAs(spec, true) }
		if showDoc(concats()) != showDoc(sequences()) {
			test.Fatalf("case %d: the two builds show differently", index)
		}
		if holdsConcat(spec) {
			withArrays++
		}

		questions := []struct {
			name string
			ask  func(Doc) string
		}{
			{"Print", func(document Doc) string { return Print(document, options) }},
			{"CleanDoc", func(document Doc) string { return showDoc(CleanDoc(document)) }},
			{"MapDoc", func(document Doc) string { return showDoc(MapDoc(document, cleanDoc)) }},
			{"StripTrailingHardline", func(document Doc) string { return showDoc(StripTrailingHardline(document)) }},
			{"RemoveLines", func(document Doc) string { return showDoc(RemoveLines(document)) }},
			{"WillBreak", func(document Doc) string { return boolText(WillBreak(document)) }},
			{"CanBreak", func(document Doc) string { return boolText(CanBreak(document)) }},
			{"IsEmptyDoc", func(document Doc) string { return boolText(IsEmptyDoc(document)) }},
		}
		for _, question := range questions {
			if got, want := question.ask(sequences()), question.ask(concats()); got != want {
				test.Fatalf(
					"case %d: %s of the sequences is\n%s\nand of the concats\n%s",
					index,
					question.name,
					got,
					want,
				)
			}
		}
	}
	// The comparison can only fail if the specs hold arrays to build as sequences.
	if withArrays < 1000 {
		test.Fatalf("only %d of 3000 specs held an array", withArrays)
	}
}

// holdsConcat is whether a spec builds at least one array of its own, which buildSpecAs can make a
// *Sequence.
func holdsConcat(node *spec) bool {
	if node.Kind == "concat" {
		return true
	}
	for _, child := range node.Children {
		if holdsConcat(child) {
			return true
		}
	}
	return false
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// TestOnlyPartsAsksWhetherADocIsAnArray walks every Go file under internal/format and fails on a type
// assertion naming Concat or Sequence anywhere but Parts, and on a type switch naming one without the
// other. A walk that asks for one and not the other would treat a *Sequence as some other doc on exactly
// the path no test may reach, so a walk asks Parts, which knows both. A type switch naming both Concat and
// *Sequence is allowed: it knows both, and cohere's sealed-variant rule flags a doc switch that names
// Concat but not *Sequence with no default, so only an assertion or a one-sided switch is left to refuse.
func TestOnlyPartsAsksWhetherADocIsAnArray(test *testing.T) {
	test.Parallel()

	planted := `package javascript

func f(d doc.Doc) {
	_, _ = d.(doc.Concat)
	switch d.(type) {
	case *doc.Sequence:
	}
	switch d.(type) {
	case doc.Concat:
	case *doc.Group, *doc.Sequence:
	}
}
`
	// The assertion on line 4 and the one-sided switch on line 6 are found, and the switch naming both is not.
	plantedFound := arrayTypeChecks(test, "planted.go", planted)
	if len(plantedFound) != 2 ||
		!strings.HasPrefix(plantedFound[0], "planted.go:4:") ||
		!strings.HasPrefix(plantedFound[1], "planted.go:6:") {
		test.Fatalf("the check found %v, not the assertion on line 4 and the switch case on line 6", plantedFound)
	}

	// The test runs in internal/format/doc, so its parent is internal/format.
	var found []string
	walkError := filepath.WalkDir("..", func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		source, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		found = append(found, arrayTypeChecks(test, path, string(source))...)
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	if len(found) > 0 {
		test.Fatalf("ask doc.Parts instead of naming Concat or Sequence:\n%s", strings.Join(found, "\n"))
	}
}

// arrayTypeChecks is the positions in source, outside the function Parts, where a type assertion names
// Concat or Sequence, or a type switch case does in a switch whose cases do not name both Concat and
// *Sequence.
func arrayTypeChecks(test *testing.T, path string, source string) []string {
	test.Helper()
	files := token.NewFileSet()
	file, parseFileError := parser.ParseFile(files, path, source, 0)
	if parseFileError != nil {
		test.Fatalf("%s: %v", path, parseFileError)
	}
	var found []string
	report := func(expression ast.Expr) {
		found = append(found, files.Position(expression.Pos()).String())
	}
	for _, declaration := range file.Decls {
		if function, isFunction := declaration.(*ast.FuncDecl); isFunction &&
			function.Recv == nil &&
			function.Name.Name == "Parts" &&
			file.Name.Name == "doc" {
			continue
		}
		ast.Inspect(declaration, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.TypeAssertExpr:
				// A type switch's own d.(type) has no Type, so only a real assertion is read here.
				if typed.Type != nil && arrayTypeName(typed.Type) != "" {
					report(typed.Type)
				}
			case *ast.TypeSwitchStmt:
				var arrayCases []ast.Expr
				namesConcat, namesSequencePointer := false, false
				for _, statement := range typed.Body.List {
					clause, isClause := statement.(*ast.CaseClause)
					if !isClause {
						// Invariant: go/ast gives a type switch's body only case clauses, one per case.
						panic(fmt.Sprintf("%s: a type switch body holds a %T", path, statement))
					}
					for _, listed := range clause.List {
						switch arrayTypeName(listed) {
						case "":
							continue
						case "Concat":
							namesConcat = true
						case "*Sequence":
							namesSequencePointer = true
						}
						arrayCases = append(arrayCases, listed)
					}
				}
				if !namesConcat || !namesSequencePointer {
					for _, listed := range arrayCases {
						report(listed)
					}
				}
			}
			return true
		})
	}
	return found
}

// arrayTypeName is how expression names Concat or Sequence, bare or as doc.Concat: "Concat", "*Concat",
// "Sequence" or "*Sequence", and "" when it names neither.
func arrayTypeName(expression ast.Expr) string {
	peeledExpression := expression
	pointer := ""
	if star, isStar := expression.(*ast.StarExpr); isStar {
		peeledExpression = star.X
		pointer = "*"
	}
	var name string
	switch typed := peeledExpression.(type) {
	case *ast.Ident:
		name = typed.Name
	case *ast.SelectorExpr:
		if packageName, isIdent := typed.X.(*ast.Ident); isIdent && packageName.Name == "doc" {
			name = typed.Sel.Name
		}
	}
	if name != "Concat" && name != "Sequence" {
		return ""
	}
	return pointer + name
}
