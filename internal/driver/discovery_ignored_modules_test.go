package driver

import (
	"reflect"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// ignoredModuleSettings leaves out bench/game's vendored programs and nothing else of that module, as adamic's entry
// does, a brace list among them.
const ignoredModuleSettings = `{"ignorePatterns": [{"pattern": "bench/game/{nbody,fasta}/**", ` +
	`"reason": "Vendored byte for byte.", "kind": "ThirdParty"}], "rules": {}}`

// A Go module whose every Go file the ignorePatterns leave out is no Go project to check: discovery skips it and
// names it, with its count, in IgnoredGoModules and a note, so its run never reads red for checking nothing the project
// declared not its own (#en9z6vh). One Go file of its own left in scope makes it a project again, and a module whose
// every Go file git ignores is still one, whose run fails for checking nothing as before.
func TestDiscoverySkipsAGoModuleItsIgnorePatternsWhollyLeaveOut(test *testing.T) {
	test.Parallel()
	vendored := map[string]string{
		"go.mod":                    "module example.com/root\n\ngo 1.27\n",
		"root.go":                   "package root\n",
		"Cohere.ts":                 settings_fixture.CohereTypeScript(ignoredModuleSettings),
		"bench/game/go.mod":         "module example.com/game\n\ngo 1.27\n",
		"bench/game/nbody/nbody.go": "package main\n",
		"bench/game/fasta/fasta.go": "package main\n",
		"bench/game/programs.json":  "{}\n",
	}
	withHarness := map[string]string{"bench/game/harness/harness.go": "package harness\n"}
	gitIgnored := map[string]string{
		"go.mod":     "module example.com/root\n\ngo 1.27\n",
		"root.go":    "package root\n",
		".gitignore": "bench/game/nbody/\n",
		// An entry reaching into the module, matching none of its files, so the census runs there and git's ignore
		// rules are what leave its one file out.
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"ignorePatterns": ["bench/game/fasta/**"], "rules": {}}`,
		),
		"bench/game/go.mod":         "module example.com/game\n\ngo 1.27\n",
		"bench/game/nbody/nbody.go": "package main\n",
	}
	for _, row := range []struct {
		name        string
		files       map[string]string
		patterns    []string
		wantSkipped []ignoredGoModule
	}{
		{"every Go file left out by an entry", vendored, []string{"bench/game/{nbody,fasta}/**"},
			[]ignoredGoModule{{Directory: "bench/game", Files: 2}}},
		{"one Go file of its own left in", merged(vendored, withHarness), []string{"bench/game/{nbody,fasta}/**"},
			nil},
		{"every Go file ignored by git", gitIgnored, []string{"bench/game/fasta/**"}, nil},
	} {
		// Not parallel: each writes a repository of its own and walks it, a few milliseconds.
		test.Run(row.name, func(test *testing.T) {
			root := newRepository(test, row.files)
			found, discoverProjectsError := discoverProjects(root, row.patterns)
			if discoverProjectsError != nil {
				test.Fatal(discoverProjectsError)
			}
			if !reflect.DeepEqual(found.IgnoredGoModules, row.wantSkipped) {
				test.Errorf("skipped %+v, want %+v", found.IgnoredGoModules, row.wantSkipped)
			}
			discovered := slices.ContainsFunc(found.Projects, func(each discoveredProject) bool {
				return each.Directory == "bench/game" && each.Kind == projectKindGoModule
			})
			if discovered == (len(row.wantSkipped) > 0) {
				test.Errorf("bench/game discovered %t, projects %+v", discovered, found.Projects)
			}
			want := "bench/game not checked: excluded by ignorePatterns, every Go file (2 files)"
			for _, module := range found.IgnoredGoModules {
				if module.line() != want {
					test.Errorf("the line reads %q, want %q", module.line(), want)
				}
			}
		})
	}
}

// merged is every entry of each map, the later's winning.
func merged(maps ...map[string]string) map[string]string {
	all := map[string]string{}
	for _, each := range maps {
		for name, contents := range each {
			all[name] = contents
		}
	}
	return all
}
