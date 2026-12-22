package cgo_translation

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

// shapes are testdata/shapes.txtar's two files: one that imports "C", as written, and its translation.
func shapes(test *testing.T) (written string, translation string) {
	test.Helper()
	archive, readError := txtar.ParseFile("testdata/shapes.txtar")
	if readError != nil {
		test.Fatal(readError)
	}
	if len(archive.Files) != 2 {
		test.Fatalf("the archive holds %d files, want two", len(archive.Files))
	}
	return string(archive.Files[0].Data), string(archive.Files[1].Data)
}

// parsedShapes are written and translation parsed, each in a range of fileSet's own.
func parsedShapes(test *testing.T, fileSet *token.FileSet, written string, translation string) (
	author *ast.File, translated *ast.File,
) {
	test.Helper()
	author, authorError := parser.ParseFile(fileSet, "/project/native.go", written, parser.ParseComments)
	translated, translatedError := parser.ParseFile(fileSet, "/cache/9bc80f83-d", translation, parser.ParseComments)
	if parseError := errors.Join(authorError, translatedError); parseError != nil {
		test.Fatal(parseError)
	}
	return author, translated
}

// nodesOf is every node of file in the order a walk meets them, each by its kind, its text where it is a name, a
// literal or an operator's, and where it starts and ends. A name of C's is one node, `C`, however the
// file spells it, and so is the import of "C".
func nodesOf(fileSet *token.FileSet, file *ast.File, edits *Edits) []string {
	place := func(position token.Pos) string {
		at := fileSet.PositionFor(position, false)
		return fmt.Sprintf("%s:%d:%d", at.Filename, at.Line, at.Column)
	}
	var nodes []string
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			return true
		}
		text := ""
		isOfC := false
		switch each := node.(type) {
		case *ast.ImportSpec:
			isOfC = each.Path.Value == importedPath || edits.StartAt(each.Pos())
		case *ast.SelectorExpr:
			_, isOfC = nameOfC(each)
		case *ast.ParenExpr:
			isOfC = IsNameOfC(each)
		case *ast.Ident:
			text = each.Name
		case *ast.BasicLit:
			text = each.Value
		case *ast.BinaryExpr:
			text = each.Op.String()
		case *ast.UnaryExpr:
			text = each.Op.String()
		}
		if isOfC {
			nodes = append(nodes, fmt.Sprintf("C %s-%s", place(node.Pos()), place(node.End())))
			return false
		}
		nodes = append(nodes, fmt.Sprintf("%T %s %s-%s", node, text, place(node.Pos()), place(node.End())))
		return true
	})
	return nodes
}

// A translation that took its file's place is that file node for node: every node of the one is a node of the other, of
// the same kind and text, starting and ending where its author's does, less what the tool made of each name of C's,
// which starts and ends where the name does. No literal, variable or check of the tool's is left, and the parentheses
// and the empty statements its printing dropped are back.
func TestATranslationIsItsFileNodeForNode(test *testing.T) {
	test.Parallel()
	source, translation := shapes(test)
	fileSet := token.NewFileSet()
	author, translated := parsedShapes(test, fileSet, source, translation)
	edits, pairError := Reposition(translated, author)
	if pairError != nil {
		test.Fatal(pairError)
	}
	want, found := nodesOf(fileSet, author, nil), nodesOf(fileSet, translated, edits)
	if len(want) < 150 {
		test.Fatalf("the file holds %d nodes, too few to be the shapes", len(want))
	}
	for index, node := range want {
		if index >= len(found) || found[index] != node {
			test.Fatalf("the translation's nodes part from the file's at %d, %q: %q", index, node,
				found[min(index, len(found)):min(index+3, len(found))])
		}
	}
	if len(found) != len(want) {
		test.Errorf("the translation holds %q past the file's last node", found[len(want):])
	}
	if translated.Doc != author.Doc || !slices.Equal(translated.Comments, author.Comments) ||
		translated.FileStart != author.FileStart || translated.FileEnd != author.FileEnd {
		test.Error("the translation keeps comments or an extent of its own")
	}
}

// What starts at a name of C's is the tool's, a call of one among it, and what starts anywhere else is the author's,
// the text that opens an argument of a call the tool wrapped among it.
func TestAnEditIsToldByWhereItStarts(test *testing.T) {
	test.Parallel()
	source, translation := shapes(test)
	fileSet := token.NewFileSet()
	author, translated := parsedShapes(test, fileSet, source, translation)
	edits, pairError := Reposition(translated, author)
	if pairError != nil {
		test.Fatal(pairError)
	}
	start := func(text string) token.Pos {
		at := strings.Index(source, text)
		if at < 0 || strings.Count(source, text) != 1 {
			test.Fatalf("the file holds %q %d times, want once", text, strings.Count(source, text))
		}
		return author.FileStart + token.Pos(at)
	}
	for text, isTools := range map[string]bool{
		`"C"`: true, "C.check(pointer)": true, "C.WIDE": true, "C.total) ==": true, "C.LATE {": true,
		"C.total = 2": true,
		"C.char)":     true, "C.check\n": true, "(*C.char)": false, "unsafe.Pointer(&visitor{": false,
		"&numbers":      false,
		"value == int(": false, "failure == nil": false, `"unsafe"`: false, "package native\n": false,
	} {
		if edits.StartAt(start(text)) != isTools {
			test.Errorf("what starts at %q is the tool's: %v, want %v", text, !isTools, isTools)
		}
	}
	if (*Edits)(nil).StartAt(start(`"C"`)) {
		test.Error("a file without edits has one")
	}
}

// What the tool made of a name of C's is told from any other parentheses in the translation, the author's own around
// such a name among them, and there is one for each name of C's in the file.
func TestANameOfCsIsToldFromItsAuthorsParentheses(test *testing.T) {
	test.Parallel()
	source, translation := shapes(test)
	fileSet := token.NewFileSet()
	author, translated := parsedShapes(test, fileSet, source, translation)
	if _, pairError := Reposition(translated, author); pairError != nil {
		test.Fatal(pairError)
	}
	names, others := 0, 0
	ast.Inspect(translated, func(node ast.Node) bool {
		parenthesized, isParenthesized := node.(*ast.ParenExpr)
		if !isParenthesized {
			return true
		}
		text := source[fileSet.Position(node.Pos()).Offset:fileSet.Position(node.End()).Offset]
		if isOfC := strings.HasPrefix(text, "C."); IsNameOfC(parenthesized) != isOfC {
			test.Errorf("%q is a name of C's: %v, want %v", text, !isOfC, isOfC)
		}
		named := NamedOfC(parenthesized)
		if strings.HasPrefix(text, "C.") {
			names++
			if named == nil || "C."+AuthorsName(named.Name) != text {
				test.Errorf("%q is named by %v", text, named)
			}
		} else {
			others++
			if named != nil {
				test.Errorf("%q, the author's own parentheses, is named by %s", text, named.Name)
			}
		}
		return true
	})
	if want := strings.Count(source[strings.Index(source, "import"):], "C."); names != want || others == 0 {
		test.Errorf("%d names of C's and %d other parentheses are in the translation, want %d and some", names, others,
			want)
	}
}

// What the tool's printing drops of an argument is put back, and the import of unsafe it adds for its own use is gone,
// so the tree is the author's again.
func TestWhatPrintingDropsIsPutBack(test *testing.T) {
	test.Parallel()
	const importOfC = "package native\n\nimport \"C\"\n\n"
	const translatedImport = "package native\n\nimport _ \"unsafe\"\n\n"
	for _, each := range []struct{ name, written, translation string }{
		{"empty statements", importOfC + "func Done() { ; done(); ; }\n",
			translatedImport + "func Done() { done() }\n"},
		{"a statement list of empty statements", importOfC + "func Done() { ; ; }\n",
			translatedImport + "func Done() { }\n"},
		{"an empty statement of a case", importOfC + "func Done() { switch { case ready: ; done() } }\n",
			translatedImport + "func Done() { switch { case ready: done() } }\n"},
		{"parentheses around a condition", importOfC + "func Done() { if ((ready)) { done() } }\n",
			translatedImport + "func Done() { if ready { done() } }\n"},
		{"parentheses around a result", importOfC + "func Done() (bool) { return done }\n",
			translatedImport + "func Done() bool { return done }\n"},
		{"parentheses around no result", importOfC + "func Done() () { done() }\n",
			translatedImport + "func Done() { done() }\n"},
		{"an import of unsafe for the tool's own use", importOfC + "var done = true\n",
			"package native; import _cgo_unsafe \"unsafe\"\n\nimport _ \"unsafe\"\n\nvar done = true\n"},
	} {
		fileSet := token.NewFileSet()
		author, translated := parsedShapes(test, fileSet, each.written, each.translation)
		edits, pairError := Reposition(translated, author)
		if pairError != nil {
			test.Errorf("%s: %v", each.name, pairError)
			continue
		}
		want, found := nodesOf(fileSet, author, nil), nodesOf(fileSet, translated, edits)
		if !slices.Equal(found, want) {
			test.Errorf("%s: the translation is %q, want %q", each.name, found, want)
		}
		if len(translated.Imports) != 1 {
			test.Errorf("%s: the translation imports %d packages, want what stands for C alone", each.name,
				len(translated.Imports))
		}
	}
}

// A translation that differs from the file by anything but an edit this package knows is refused, naming where, and
// keeps every position and comment it had.
func TestATranslationThatIsNotTheFileIsRefused(test *testing.T) {
	test.Parallel()
	source, translation := shapes(test)
	for _, each := range []struct{ name, from, to, reason string }{
		{"another literal", "return 1", "return 2", "holds 2 where the file holds 1"},
		{"another operator", "value > 0", "value < 0", "holds < where the file holds >"},
		{"another node", "failure == nil", "!failure == nil",
			"holds a ast.UnaryExpr where the file holds a ast.Ident"},
		{"another statement", "free := (", "value++; free := (", "holds 8 of a ast.Stmt where the file holds 7"},
		{"another name of C's", "_Ciconst_WIDE", "_Ciconst_WIDER", "no name of its own for C.WIDE"},
		{"more than a name of C's", "_Ciconst_WIDE ", "_Ciconst_WIDE + 1", "no name of its own for C.WIDE"},
		{"no name of C's", "_Cgo_ptr(_Cfpvar_fp_check)", "_Cgo_ptr()", "no name of its own for C.check"},
		{"a wrapped call of another function", "return /*line :33:78*/_Cfunc_pair", "return _Cfunc_other",
			"no name of its own for C.pair"},
		{"a wrapped call without an argument", "var _cgo1 *_Ctype_char", "var _cgo7 *_Ctype_char",
			"keeps no argument 2 of a call it wraps"},
		{"a piece of no argument", "_cgo0 := /*line :24:10*/unsafe.Pointer(_cgoBase0,",
			"_cgo0 := unsafe.Pointer(value,",
			"holds a ast.Ident where the file holds a ast.UnaryExpr"},
		{"a variable that is part of nothing", "_cgo0 := /*line :19:16*/pointer", "_cgo0 := pointer; _cgo9 := pointer",
			"keeps _cgo9, which is part of no argument"},
		{"another import", `import _ "unsafe"`, `import _ "embed"`, `imports "embed" in place of "C"`},
		{"a result the file has not", "then func() (int) }", "then func() (named int) }",
			"holds 1 of a *ast.Ident where the file holds 0"},
		{"a wrapped call that does more", "_cgoCheckPointer(_cgo0, nil);",
			"println(_cgo0); _cgoCheckPointer(_cgo0, nil);",
			"a literal that does more than check and call it"},
		{"a wrapped call of too many arguments", "_Cfunc_pair(_cgo0, _cgo1)", "_Cfunc_pair(_cgo0, _cgo1, nil)",
			"wraps a call of 3 arguments where the file's has 2"},
		{"arguments handed in another order", "_Cfunc_pair(_cgo0, _cgo1)", "_Cfunc_pair(_cgo1, _cgo0)",
			"keeps no argument 1 of a call it wraps"},
		{"an alias where the file declares a type", "type visitor struct", "type visitor = struct",
			"differ in whether a ast.TypeSpec has a Assign"},
	} {
		if strings.Count(translation, each.from) != 1 {
			test.Fatalf("%s: the translation holds %q %d times, want once", each.name, each.from,
				strings.Count(translation, each.from))
		}
		fileSet := token.NewFileSet()
		author, translated := parsedShapes(test, fileSet, source, strings.Replace(translation, each.from, each.to, 1))
		before, comments := nodesOf(fileSet, translated, nil), slices.Clone(translated.Comments)
		edits, pairError := Reposition(translated, author)
		mismatch, isMismatch := errors.AsType[*Mismatch](pairError)
		if edits != nil || !isMismatch || !strings.Contains(mismatch.Reason, each.reason) {
			test.Errorf("%s: it is read as the file, %v, with %v; want %q", each.name, edits != nil, pairError,
				each.reason)
			continue
		}
		if fileSet.File(mismatch.At) != fileSet.File(author.Package) {
			test.Errorf("%s: the mismatch is at %v, outside the file", each.name, fileSet.Position(mismatch.At))
		}
		if !slices.Equal(before, nodesOf(fileSet, translated, nil)) || !slices.Equal(comments, translated.Comments) {
			test.Errorf("%s: a refused translation was moved", each.name)
		}
	}
}

// Translations gives the edits of a file it placed, and says of one it could not where and why, by the translation's
// path. One of no file, and none at all, know nothing.
func TestTranslationsKeepWhatTheyCouldNotPlace(test *testing.T) {
	test.Parallel()
	source, translation := shapes(test)
	translations := NewTranslations()
	fileSet := token.NewFileSet()
	author, translated := parsedShapes(test, fileSet, source, translation)
	authorsFile := fileSet.File(author.Package)
	if !translations.Place(translated, "/cache/one-d", author, authorsFile) {
		test.Fatal("the translation is not placed")
	}
	if edits, isTranslated := translations.EditsOf(authorsFile); !isTranslated || edits == nil {
		test.Error("the placed file has no edits")
	}
	if !IsTranslation(translated) || IsTranslation(author) {
		test.Error("a placed translation is not told from the file it translates")
	}
	author, translated = parsedShapes(test, fileSet, source, strings.Replace(translation, "return 1", "return 2", 1))
	if translations.Place(translated, "/cache/two-d", author, fileSet.File(author.Package)) {
		test.Fatal("a translation of another file is placed")
	}
	if IsTranslation(translated) {
		test.Error("a refused translation reads as placed")
	}
	want := []Unplaced{{Translation: "/cache/two-d", Written: "/project/native.go",
		Reason: "at 30:12 cgo's translation holds 2 where the file holds 1"}}
	if found := translations.UnplacedAmong([]string{"/cache/one-d", "/cache/two-d"}); !slices.Equal(found, want) {
		test.Errorf("the translations not placed are %+v, want %+v", found, want)
	}
	if found := translations.UnplacedAmong([]string{"/cache/one-d"}); found != nil {
		test.Errorf("a placed translation is among those not placed: %+v", found)
	}
	var none *Translations
	if edits, isTranslated := none.EditsOf(authorsFile); edits != nil || isTranslated ||
		none.UnplacedAmong([]string{"/cache/two-d"}) != nil {
		test.Error("no translations at all hold one")
	}
}

// The preamble is the comment right above an import of "C", on the import inside a group and on the declaration of one
// alone, and no other comment, in the file as written and in its translation alike. The rest are the author's words.
func TestThePreambleIsTheCommentAboveTheImportOfC(test *testing.T) {
	test.Parallel()
	const written = "// Package native.\npackage native\n\n" +
		"// Group.\nimport (\n\t// int first;\n\t\"C\"\n\t// Not C.\n" +
		"\t\"fmt\"\n)\n\n// int second;\nimport \"C\"\n\n// Detached.\n\nimport \"C\"\n\n// Prints.\nimport \"os\"\n"
	author, translated := parsedShapes(test, token.NewFileSet(), written,
		strings.ReplaceAll(written, `"C"`, `_ "unsafe"`))
	if _, pairError := Reposition(translated, author); pairError != nil {
		test.Fatal(pairError)
	}
	texts := func(groups []*ast.CommentGroup) []string {
		found := []string{}
		for _, group := range groups {
			found = append(found, strings.TrimSpace(group.Text()))
		}
		return found
	}
	for name, file := range map[string]*ast.File{"as written": author, "translated": translated} {
		if found, want := texts(Preambles(file)), []string{"int first;", "int second;"}; !slices.Equal(found, want) {
			test.Errorf("%s the preambles are %q, want %q", name, found, want)
		}
		want := []string{"Package native.", "Group.", "Not C.", "Detached.", "Prints."}
		if found := texts(CommentsInGo(file)); !slices.Equal(found, want) {
			test.Errorf("%s the author's comments are %q, want %q", name, found, want)
		}
	}
	plain, parseError := parser.ParseFile(token.NewFileSet(), "", "// Plain.\npackage plain\n\nimport _ \"unsafe\"\n",
		parser.ParseComments)
	if parseError != nil {
		test.Fatal(parseError)
	}
	if IsTranslation(plain) || len(Preambles(plain)) != 0 || len(CommentsInGo(plain)) != 1 {
		test.Error("a file that imports unsafe under a blank name reads as a translation")
	}
}

// The tool's name for one of C's reads as its author spells it, less the `C.`, and any other name as itself.
func TestANameOfTheToolsReadsAsItsAuthors(test *testing.T) {
	test.Parallel()
	for declared, want := range map[string]string{
		"_Ciconst_SQLITE_OK": "SQLITE_OK", "_C2func_check": "check", "_Cfpvar_fp_check": "check",
		"_Cfunc_fp_open":  "fp_open",
		"_Cfunc__CMalloc": "malloc", "_Ctype_struct_pair": "struct_pair", "check": "check", "_Cgo_ptr": "_Cgo_ptr",
	} {
		if found := AuthorsName(declared); found != want {
			test.Errorf("%s reads %q, want %q", declared, found, want)
		}
	}
}

// A message names C's names as the author wrote them: a type, qualified by its package or not, one that is not ASCII,
// and malloc and a function used as a value, which the tool names its own way. Printed syntax loses the parentheses,
// the dereference and the call the tool puts a name in, and none of its author's. A name of C's that opens as the
// tool's name of a function used as a value does keeps its own.
func TestAMessageNamesCsNamesAsTheirAuthorDoes(test *testing.T) {
	test.Parallel()
	for _, each := range [][2]string{
		{"value of type _Ctype_int", "value of type C.int"},
		{"has type example.com/native._Ctype_struct_pair", "has type C.struct_pair"},
		{"_Cfunc__CMalloc(1) and _Cfpvar_fp_free", "C.malloc(1) and C.free"},
		{"_C2func_check, _Cvar_total, _Cmacro_LATE()", "C.check, C.total, C.LATE()"},
		{"though my_Ctype_int is one", "though my_Ctype_int is one"},
		{"no name", "no name"},
		{"func() _Ctype_int { return 1 }()", "func() C.int { return 1 }()"},
		{"_Ciconst_größe of naïve._Ctype_maß", "C.größe of C.maß"},
		{"_Cfunc_fp_open(1), _Ctype_fp_state", "C.fp_open(1), C.fp_state"},
		{"value == int((_Ciconst_WIDE))", "value == int(C.WIDE)"},
		{"((*_Cvar_total)) + (_Cmacro_LATE())", "(C.total) + C.LATE"},
		{"(_Cgo_ptr(_Cfpvar_fp_check)) != nil", "C.check != nil"},
		{"(_Cfunc_abs)((_Ctype_int)(value))", "C.abs(C.int(value))"},
		{"[](_Ctype_int){}", "[]C.int{}"},
		{"has type func(_Ctype_int) (_Ctype_int, error)", "has type func(C.int) (C.int, error)"},
	} {
		message, want := each[0], each[1]
		if found := AuthorsNames(message); found != want {
			test.Errorf("%q reads %q, want %q", message, found, want)
		}
	}
}
