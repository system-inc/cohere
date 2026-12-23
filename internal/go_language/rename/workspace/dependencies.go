package workspace

import (
	"fmt"
	"strings"

	"golang.org/x/tools/go/packages"
)

// Dependencies is every package workspace's roots import, directly or through others, by path, the workspace's own
// among them, each with its files, its imports and its module. cohere-go's load gives a package's whole graph;
// go/packages gives a load that keeps no types of its dependencies the names of its imports alone, and there the graph
// is listed again.
func Dependencies(workspace *Workspace) (map[string]*packages.Package, error) {
	if reached, isWhole := reachedFrom(workspace.Roots); isWhole {
		return reached, nil
	}
	patterns, patternsError := Patterns(workspace.Root)
	if patternsError != nil {
		return nil, patternsError
	}
	listed, listError := packages.Load(&packages.Config{
		Dir:   workspace.Root,
		Tests: true,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedImports | packages.NeedDeps |
			packages.NeedModule,
	}, patterns...)
	if listError != nil {
		return nil, listError
	}
	var problems []string
	packages.Visit(listed, nil, func(each *packages.Package) {
		for _, problem := range each.Errors {
			problems = append(problems, problem.Error())
		}
	})
	reached, isWhole := reachedFrom(listed)
	if len(problems) > 0 || !isWhole {
		return nil, fmt.Errorf("the packages could not all be listed: %s", strings.Join(problems, "; "))
	}
	return reached, nil
}

// reachedFrom is every package roots import, directly or through others, by path, and whether each is more than the
// name of an import.
func reachedFrom(roots []*packages.Package) (map[string]*packages.Package, bool) {
	reached := map[string]*packages.Package{}
	isWhole := true
	visited := map[*packages.Package]bool{}
	pending := append([]*packages.Package(nil), roots...)
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if visited[current] {
			continue
		}
		visited[current] = true
		if current.Name == "" {
			isWhole = false
			continue
		}
		for _, imported := range current.Imports {
			reached[imported.PkgPath] = imported
			pending = append(pending, imported)
		}
	}
	return reached, isWhole
}
