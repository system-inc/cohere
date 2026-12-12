package driver

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every flag the run asks whether it was given, `given["<name>"]` or a name in a list of flags, is a flag the run
// defines. A name the run no longer defines is never in the map, so the branch it guards goes dead without a word: a
// rename of `--lint-config` to `--lint-configuration` left one such read behind (#g93b5p1). The defined flags are read
// from the run's own usage, the list a person sees, the literal reads from this package's source, and the lists from
// the package itself.
func TestEveryFlagTheRunAsksAboutIsOneItDefines(test *testing.T) {
	test.Parallel()
	_, usage, _ := runInProcessApart(test, test.TempDir(), nil, "-help")
	defined := map[string]bool{}
	for _, match := range regexp.MustCompile(`(?m)^  -([a-z][a-z0-9-]*)`).FindAllStringSubmatch(usage, -1) {
		defined[match[1]] = true
	}
	if !defined["directory"] || !defined["lint-configuration"] {
		test.Fatalf("the usage named no flags this test can read, so it checks nothing:\n%s", usage)
	}

	entries, readError := os.ReadDir(".")
	if readError != nil {
		test.Fatal(readError)
	}
	files := token.NewFileSet()
	asked := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseError := parser.ParseFile(files, name, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			index, isIndex := node.(*ast.IndexExpr)
			if !isIndex {
				return true
			}
			if identifier, isIdentifier := index.X.(*ast.Ident); !isIdentifier || identifier.Name != "given" {
				return true
			}
			literal, isLiteral := index.Index.(*ast.BasicLit)
			if !isLiteral || literal.Kind != token.STRING {
				return true
			}
			flagName, unquoteError := strconv.Unquote(literal.Value)
			if unquoteError != nil {
				test.Fatal(unquoteError)
			}
			asked++
			if !defined[flagName] {
				test.Errorf("%s asks whether --%s was given, and the run defines no such flag",
					files.Position(literal.Pos()), flagName)
			}
			return true
		})
	}
	if asked == 0 {
		test.Fatal("no `given[...]` read was found, so this test checks nothing")
	}

	// The lists the run asks about through a variable, rather than a literal key: each name in them is a flag too.
	for list, names := range map[string][]string{
		"narrowingFlags":                  narrowingFlags,
		"answerOnlyFlags":                 answerOnlyFlags,
		"goFlags.PassThroughSwitches":     goFlags.PassThroughSwitches,
		"goFlags.DriverFlags":             goFlags.DriverFlags,
		"swiftFlags.PassThroughSwitches":  swiftFlags.PassThroughSwitches,
		"swiftFlags.DriverFlags":          swiftFlags.DriverFlags,
		"the language choice's two flags": {languagesFlagName, formatsFlagName},
	} {
		for _, flagName := range names {
			if !defined[flagName] {
				test.Errorf("%s names --%s, and the run defines no such flag", list, flagName)
			}
		}
	}
}
