package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// testMaterialSupportNames are the names a product file could write a support file's path with, each with the files
// it names, the extensions they end in, so a text is searched only where an extension stands, and the longest, so a
// segment is never read back further than a name runs.
type testMaterialSupportNames struct {
	files      map[string][]string
	extensions []string
	longest    int
}

// testMaterialSupportNamesOf indexes the support files' names: each file's own, and its stem with `.js`.
func testMaterialSupportNamesOf(support map[string]bool) testMaterialSupportNames {
	names := testMaterialSupportNames{files: map[string][]string{}}
	extensions := map[string]bool{}
	for fileName := range support {
		base := tspath.GetBaseFileName(fileName)
		dot := strings.LastIndexByte(base, '.')
		if dot <= 0 {
			continue
		}
		for _, extension := range []string{base[dot:], ".js"} {
			name := base[:dot] + extension
			if !slices.Contains(names.files[name], fileName) {
				names.files[name] = append(names.files[name], fileName)
			}
			extensions[extension] = true
			names.longest = max(names.longest, len(name))
		}
	}
	for extension := range extensions {
		names.extensions = append(names.extensions, extension)
	}
	slices.Sort(names.extensions)
	return names
}

// namedInLiterals is the support files a file's strings and template pieces name, each read as a whole literal, so
// its own start and end bound a segment as its quotes do.
func (names testMaterialSupportNames) namedInLiterals(sourceFile *ast.SourceFile) []string {
	var named []string
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindTemplateHead,
			ast.KindTemplateMiddle, ast.KindTemplateTail:
			named = append(named, names.namedIn("'"+node.Text()+"'")...)
			return false
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return named
}

// namedIn is the support files a text names as a whole path segment. Each extension is found by a byte search, and
// only where one ends a segment is the segment read back to its start, no further than the longest name, so a text
// naming no script's path costs a search per extension.
func (names testMaterialSupportNames) namedIn(text string) []string {
	var named []string
	for _, extension := range names.extensions {
		for offset := 0; ; {
			found := strings.Index(text[offset:], extension)
			if found < 0 {
				break
			}
			end := offset + found + len(extension)
			offset = offset + found + 1
			if end >= len(text) || !testMaterialPathBoundaries[text[end]] {
				continue
			}
			start := offset - 1
			for start > 0 && end-start < names.longest && !testMaterialPathBoundaries[text[start-1]] {
				start--
			}
			if start == 0 || !testMaterialPathBoundaries[text[start-1]] {
				continue
			}
			named = append(named, names.files[text[start:end]]...)
		}
	}
	return named
}
