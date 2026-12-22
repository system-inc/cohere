package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rule"
)

// analyzerNameIn is the name an analysis.Analyzer literal of parsed is given, as `buildtag`, and empty when parsed
// holds none, or one named by anything but a string.
func analyzerNameIn(parsed *ast.File) string {
	name := ""
	ast.Inspect(parsed, func(node ast.Node) bool {
		literal, isLiteral := node.(*ast.CompositeLit)
		if !isLiteral {
			return true
		}
		if selector, isSelector := literal.Type.(*ast.SelectorExpr); !isSelector || selector.Sel.Name != "Analyzer" {
			return true
		}
		for _, element := range literal.Elts {
			entry, isEntry := element.(*ast.KeyValueExpr)
			if !isEntry {
				continue
			}
			key, isKey := entry.Key.(*ast.Ident)
			spelled, isSpelled := entry.Value.(*ast.BasicLit)
			if !isKey || key.Name != "Name" || !isSpelled {
				continue
			}
			if unquoted, unquoteError := strconv.Unquote(spelled.Value); unquoteError == nil {
				name = unquoted
			}
		}
		return true
	})
	return name
}

// The rules named as judging the files a build leaves out are those whose own package reads a pass's IgnoredFiles, both
// ways. One that reads them unnamed would have its //cohere:ignore comments there read by no build that leaves the file
// out, so its finding would be printed over the comment, and one named that never reads them would have each such
// comment called unused.
func TestTheRulesThatReadLeftOutFilesAreNamed(test *testing.T) {
	test.Parallel()
	reads := map[string]bool{}
	analyzerNames := map[string]string{}
	walkError := filepath.WalkDir(".", func(file string, entry fs.DirEntry, entryError error) error {
		if entryError != nil {
			return entryError
		}
		if entry.IsDir() && entry.Name() == "testdata" {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return nil
		}
		parsed, parseError := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return parseError
		}
		directory := filepath.Dir(file)
		if name := analyzerNameIn(parsed); name != "" {
			analyzerNames[directory] = name
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if selector, isSelector := node.(*ast.SelectorExpr); isSelector && selector.Sel.Name == "IgnoredFiles" {
				reads[directory] = true
			}
			return true
		})
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}

	var reading []string
	for directory := range reads {
		if analyzerNames[directory] == "" {
			test.Errorf("%s reads a pass's IgnoredFiles, and no analyzer is named there, so its rule cannot be told",
				directory)
			continue
		}
		reading = append(reading, rule.Namespace+analyzerNames[directory])
	}
	slices.Sort(reading)
	named := slices.Sorted(maps.Keys(judgesLeftOutFiles))
	if !slices.Equal(reading, named) {
		test.Errorf("the rules whose packages read a pass's IgnoredFiles are %q, and judgesLeftOutFiles names %q",
			reading, named)
	}
	for _, ruleName := range named {
		if !slices.ContainsFunc(All(), func(registered rule.Rule) bool { return registered.Name == ruleName }) {
			test.Errorf("judgesLeftOutFiles names %s, which is no registered rule", ruleName)
		}
	}
}
