package parity

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// foundByBoth opens the doc comment of a fixture's case that both sides are expected to find.
const foundByBoth = "Found by both"

// caseFolder is a folder whose Go files requireFoundByBoth reads for cases, and whether it reads the folders below it
// too, each but one holding a go.mod, which is a module of its own.
type caseFolder struct {
	directory string
	recursive bool
}

// caseFolders are the folders the patterns of fixtures name, read as the go command reads them: a module a pattern
// named is its whole folder, as `./...` lists it, and otherwise each pattern is a package of the tree under the root,
// testdata's src or a testdata that is itself a module, `/...` taking the packages below it too. A pattern that names
// no folder there, as an import path in a module does, `example.com/nonconst`, or a package of the standard library,
// is read by the folders of the root packages the load found, each that lies below the root.
func caseFolders(fixtures loadedFixtures) []caseFolder {
	if fixtures.module != "" {
		return []caseFolder{{directory: fixtures.directory, recursive: true}}
	}
	root := fixtures.directory
	if !isModule(root) {
		root = filepath.Join(root, "src")
	}
	folders := []caseFolder{}
	for _, pattern := range fixtures.patterns {
		directory := filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(pattern, "/...")))
		if information, statError := os.Stat(directory); statError != nil || !information.IsDir() {
			continue
		}
		folders = append(folders, caseFolder{directory: directory, recursive: strings.HasSuffix(pattern, "/...")})
	}
	for _, loaded := range fixtures.roots {
		for _, file := range slices.Concat(loaded.GoFiles, loaded.IgnoredFiles) {
			below, relativeError := filepath.Rel(root, filepath.Dir(file))
			if relativeError != nil || below == ".." || strings.HasPrefix(below, ".."+string(filepath.Separator)) {
				continue
			}
			folder := caseFolder{directory: filepath.Dir(file)}
			if !slices.Contains(folders, folder) {
				folders = append(folders, folder)
			}
		}
	}
	return folders
}

// requireFoundByBoth fails, naming the case, for each case the fixtures loads loaded mark with a comment opening
// foundByBoth within whose lines either side finds nothing, with both counts (see markedCases). Two sides that find
// nothing there agree, so a comparison passes them, and the case proves nothing, as every case of a fixture read at a
// Go version past the one its check needs would: a package in no module is checked at the go command's own version.
// It reads every Go file of the folders the patterns name (see caseFolders), whichever the target builds, since a case
// in a file the load left out is found by neither.
func requireFoundByBoth(
	test testing.TB,
	loads []loadedFixtures,
	originalFindings []Finding,
	portFindings []Finding,
) {
	test.Helper()
	cases := 0
	// read is every file already read, since two patterns can name one folder, or one a folder below another's.
	read := map[string]bool{}
	for _, fixtures := range loads {
		for _, folder := range caseFolders(fixtures) {
			visit := func(name string, entry fs.DirEntry, visitError error) error {
				if visitError != nil {
					return visitError
				}
				if entry.IsDir() {
					if name == folder.directory {
						return nil
					}
					if isModule(name) || !folder.recursive {
						return filepath.SkipDir
					}
					return nil
				}
				if filepath.Ext(name) != ".go" || read[name] {
					return nil
				}
				read[name] = true
				fileSet := token.NewFileSet()
				// A file that does not parse is read as far as it does: the load has held its parse errors already,
				// failing one unless the call lists it, as RequireIdenticalDespiteLoadErrors lists a fixture that does
				// not parse on purpose. Only a file that cannot be read at all comes back with none.
				file, parseError := parser.ParseFile(fileSet, name, nil,
					parser.ParseComments|parser.SkipObjectResolution)
				if file == nil {
					return parseError
				}
				marked, markError := markedCases(fileSet, file)
				if markError != nil {
					return markError
				}
				for _, each := range marked {
					cases++
					caseFile := fixtures.fileName(each.file)
					foundBy := func(findings []Finding) int {
						count := 0
						for _, finding := range findings {
							if finding.File == caseFile && each.firstLine <= finding.Line &&
								finding.Line <= each.lastLine {
								count++
							}
						}
						return count
					}
					original, port := foundBy(originalFindings), foundBy(portFindings)
					if original == 0 || port == 0 {
						test.Errorf("%s:%d is marked found by both, and the original found %d there, the port %d, so "+
							"it proves nothing", caseFile, each.line, original, port)
					}
				}
				return nil
			}
			if walkError := filepath.WalkDir(folder.directory, visit); walkError != nil {
				test.Fatalf("reading the cases of %s: %v", fixtures.described(), walkError)
			}
		}
	}
	if cases > 0 {
		test.Logf("cases marked found by both: %d", cases)
	}
}

// markedCase is one case a fixture marks found by both: the file and the lines it reaches, by adjusted position, as a
// finding is placed, and the line it is named by, where its marker opens.
type markedCase struct {
	file      string
	line      int
	firstLine int
	lastLine  int
}

// markedCases is every case file marks with a comment group opening foundByBoth, each reaching by where its marker
// sits:
//   - A declaration's doc comment reaches from the doc's first line through the declaration's last, unless a `//line`
//     directive in the doc moves the declaration, to another file or to earlier lines, where it reaches from the
//     declaration's first line instead.
//   - A marker in a list of statements, a block or a case of a switch or select, reaches from its first line
//     through the line before the next comment group that opens "Found by", whatever outcome it names, or through
//     the block's closing brace or the clause's last line, whichever comes first. A marker trailing a statement is on
//     that statement's line, so it reaches the statement too.
//   - Any other marker, at file level or in a parenthesized declaration's list of specifications, as an import's
//     trailing comment, or a doc split from its declaration by a blank line, reaches the declaration or
//     specification it sits on or above, the first in its list whose last line is the marker's line or after it: from
//     the earlier of the two's first lines through the declaration's or specification's last. A marker with none
//     after it reaches only its own lines.
//
// A marker opens at its first comment that is no directive (see markerOpening), and a reach that a `//line` directive
// splits across two files cannot be placed by lines, so it fails, named.
func markedCases(fileSet *token.FileSet, file *ast.File) ([]markedCase, error) {
	marked := []markedCase{}
	documentations := map[*ast.CommentGroup]bool{}
	for _, declaration := range file.Decls {
		var documentation *ast.CommentGroup
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			documentation = typed.Doc
		case *ast.GenDecl:
			documentation = typed.Doc
		}
		if documentation == nil {
			continue
		}
		documentations[documentation] = true
		if !strings.HasPrefix(documentation.Text(), foundByBoth) {
			continue
		}
		start := fileSet.Position(declaration.Pos())
		end := fileSet.Position(declaration.End())
		opening := fileSet.Position(documentation.Pos())
		if opening.Filename == start.Filename && opening.Line <= start.Line {
			start = opening
		}
		marked = append(marked, markedCase{file: start.Filename, line: start.Line, firstLine: start.Line,
			lastLine: end.Line})
	}
	for index, group := range file.Comments {
		if documentations[group] || !strings.HasPrefix(group.Text(), foundByBoth) {
			continue
		}
		opening := markerOpening(group)
		start := fileSet.Position(opening)
		end := fileSet.Position(group.End())
		if statements := enclosingStatements(file, group); statements != nil {
			end = fileSet.Position(statements.End())
			for _, next := range file.Comments[index+1:] {
				if !strings.HasPrefix(next.Text(), "Found by") {
					continue
				}
				if next.Pos() < statements.End() {
					// The line before the next marker's, which a `//line` directive may still put in another file,
					// as the check below names.
					end = fileSet.Position(next.Pos())
					end.Line--
				}
				break
			}
		} else if reached := reachedDeclaration(fileSet, file, group); reached != nil {
			end = fileSet.Position(reached.End())
			if reached.Pos() < group.Pos() {
				start = fileSet.Position(reached.Pos())
			}
		}
		if start.Filename != end.Filename {
			return nil, fmt.Errorf("the case marked found by both at %s:%d reaches into %s, past a `//line` "+
				"directive, so its lines cannot be placed", start.Filename, start.Line, end.Filename)
		}
		marked = append(marked, markedCase{file: start.Filename, line: fileSet.Position(opening).Line,
			firstLine: start.Line, lastLine: end.Line})
	}
	return marked, nil
}

// markerOpening is where a marker opens: its group's first comment that is no directive, since a `//line` directive
// the group opens with, as `//line moved.go:20:9` directly above the marker, moves the marker itself and is no part of
// it.
func markerOpening(group *ast.CommentGroup) token.Pos {
	for _, comment := range group.List {
		isDirective := slices.ContainsFunc(directivePrefixes, func(prefix string) bool {
			return strings.HasPrefix(comment.Text, prefix)
		})
		if !isDirective {
			return comment.Pos()
		}
	}
	return group.Pos()
}

// enclosingStatements is the innermost block, or case of a switch or select, that holds group among its statements,
// or nil where group sits in none, at file level or among a declaration's specifications.
func enclosingStatements(file *ast.File, group *ast.CommentGroup) ast.Node {
	var innermost ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil || node.End() < group.Pos() || group.End() < node.Pos() {
			return false
		}
		switch typed := node.(type) {
		case *ast.BlockStmt:
			if typed.Lbrace < group.Pos() && group.End() <= typed.Rbrace {
				innermost = typed
			}
		case *ast.CaseClause:
			if typed.Colon < group.Pos() && group.End() <= typed.End() {
				innermost = typed
			}
		case *ast.CommClause:
			if typed.Colon < group.Pos() && group.End() <= typed.End() {
				innermost = typed
			}
		case *ast.GenDecl:
			// A parenthesized declaration's specifications are no statements, even in a function's body.
			if typed.Lparen.IsValid() && typed.Lparen < group.Pos() && group.End() <= typed.Rparen {
				innermost = nil
			}
		}
		return true
	})
	return innermost
}

// reachedDeclaration is the declaration or specification group sits on or above, among the specifications of the
// innermost parenthesized declaration that holds it, or else the file's declarations: the first whose last line,
// unmoved by any `//line` directive, is group's first line or after it, or nil where none is.
func reachedDeclaration(fileSet *token.FileSet, file *ast.File, group *ast.CommentGroup) ast.Node {
	candidates := []ast.Node{}
	for _, declaration := range file.Decls {
		candidates = append(candidates, declaration)
	}
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil || node.End() < group.Pos() || group.End() < node.Pos() {
			return false
		}
		if typed, isGeneral := node.(*ast.GenDecl); isGeneral && typed.Lparen.IsValid() &&
			typed.Lparen < group.Pos() && group.End() <= typed.Rparen {
			candidates = []ast.Node{}
			for _, specification := range typed.Specs {
				candidates = append(candidates, specification)
			}
		}
		return true
	})
	line := fileSet.PositionFor(group.Pos(), false).Line
	for _, candidate := range candidates {
		if fileSet.PositionFor(candidate.End(), false).Line >= line {
			return candidate
		}
	}
	return nil
}
