package parity

import (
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

// requireFoundByBoth fails, naming the case, for each declaration in the fixtures loads loaded whose doc comment opens
// with foundByBoth and within whose lines, its doc's among them, either side finds nothing, with both counts. Two
// sides that find nothing there agree, so the comparison passes them, and the case proves nothing, as every case of a
// fixture read at a Go version past the one its check needs would: a package in no module is checked at the go
// command's own version. It reads every Go file of the folders the patterns name (see caseFolders), whichever the
// target builds, since a case in a file the load left out is found by neither, and places each case by its adjusted
// position, as a finding is placed, so one under a `//line` directive is in the file the directive names.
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
				for _, declaration := range file.Decls {
					var documentation *ast.CommentGroup
					switch typed := declaration.(type) {
					case *ast.FuncDecl:
						documentation = typed.Doc
					case *ast.GenDecl:
						documentation = typed.Doc
					}
					if documentation == nil || !strings.HasPrefix(documentation.Text(), foundByBoth) {
						continue
					}
					cases++
					start := fileSet.Position(declaration.Pos())
					end := fileSet.Position(declaration.End())
					// The case opens with its doc comment, where a check of comments finds it, unless a `//line`
					// directive in the doc moves the declaration, to another file or other lines, where the doc's lines
					// are not.
					opening := fileSet.Position(documentation.Pos())
					if opening.Filename == start.Filename && opening.Line <= start.Line {
						start = opening
					}
					caseFile := fixtures.fileName(start.Filename)
					foundBy := func(findings []Finding) int {
						count := 0
						for _, finding := range findings {
							if finding.File == caseFile && start.Line <= finding.Line && finding.Line <= end.Line {
								count++
							}
						}
						return count
					}
					original, port := foundBy(originalFindings), foundBy(portFindings)
					if original == 0 || port == 0 {
						test.Errorf("%s:%d is marked found by both, and the original found %d there, the port %d, so "+
							"it proves nothing", caseFile, start.Line, original, port)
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
