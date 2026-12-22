package load

import (
	"path/filepath"
	"slices"
	"testing"
)

// moduleGraphFiles are a workspace of two modules, one in a directory below the go.work and one beside it, each
// replacing a module by a directory and by a version, and a module of its own with a go.mod `-modfile` can name.
var moduleGraphFiles = map[string]string{
	"workspace/go.work": "go 1.24\n\nuse (\n\t./inside\n\t../beside\n)\n\nreplace (\n" +
		"\texample.com/directory => ../by_work\n\texample.com/version => example.com/version v1.2.3\n)\n",
	"workspace/inside/go.mod": "module example.com/inside\n\ngo 1.24\n\nreplace example.com/one => ../../by_inside\n",
	"beside/go.mod":           "module example.com/beside\n\ngo 1.24\n\nreplace example.com/two => ./by_beside\n",
	"single/go.mod":           "module example.com/single\n\ngo 1.24\n\nreplace example.com/one => ../by_single\n",
	"named/other.mod":         "module example.com/single\n\ngo 1.24\n\nreplace example.com/one => ../by_named\n",
}

// The module graph names every file go chooses versions by, from the go.work and the go.mod files alone, so a module
// with no listed package is in it as any other. A go.work's replace is a path from its own directory, a go.mod's from
// its module's, and one read through `-modfile` from the module's too, never from the named file's directory. A
// replace by a version names nothing, and with neither a go.work nor a go.mod there is no graph.
func TestTheModuleGraphNamesEveryFileThatChoosesAVersion(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeListingFiles(test, root, moduleGraphFiles)
	inRoot := func(names ...string) []string {
		paths := make([]string, 0, len(names))
		for _, name := range names {
			paths = append(paths, filepath.Join(root, filepath.FromSlash(name)))
		}
		slices.Sort(paths)
		return paths
	}
	single := filepath.Join(root, "single", "go.mod")
	singleFiles := []string{"single/go.mod", "single/go.sum", "single/vendor/modules.txt"}
	throughNamed := slices.Concat(singleFiles, []string{"named/other.mod", "named/other.sum", "by_named/go.mod"})
	for _, each := range []struct {
		name     string
		reported reportedEnvironment
		mains    []string
		files    []string
	}{
		{
			name: "a go.work",
			reported: reportedEnvironment{moduleFile: single,
				workspaceFile: filepath.Join(root, "workspace", "go.work")},
			mains: inRoot("workspace/inside", "beside"),
			files: inRoot("workspace/go.work", "workspace/go.work.sum", "workspace/vendor/modules.txt",
				"by_work/go.mod", "workspace/inside/go.mod", "workspace/inside/go.sum",
				"workspace/inside/vendor/modules.txt", "by_inside/go.mod", "beside/go.mod", "beside/go.sum",
				"beside/vendor/modules.txt", "beside/by_beside/go.mod"),
		},
		{
			name:     "a go.mod with no go.work in use",
			reported: reportedEnvironment{workspaceFile: "off", moduleFile: single},
			mains:    inRoot("single"),
			files:    inRoot(append(singleFiles, "by_single/go.mod")...),
		},
		{
			name: "a relative -modfile, from the workspace",
			reported: reportedEnvironment{moduleFile: single,
				goFlags: []string{"-modfile=first.mod", "--modfile=../named/other.mod", "-pgo=off"}},
			mains: inRoot("single"),
			files: inRoot(throughNamed...),
		},
		{
			name: "an absolute -modfile",
			reported: reportedEnvironment{moduleFile: single,
				goFlags: []string{"-modfile=" + filepath.Join(root, "named", "other.mod")}},
			mains: inRoot("single"),
			files: inRoot(throughNamed...),
		},
		{name: "no module", reported: reportedEnvironment{moduleFile: "/dev/null"}},
	} {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			graph := readModuleGraph(filepath.Join(root, "single"), each.reported)
			slices.Sort(graph.mains)
			if !slices.Equal(graph.mains, each.mains) {
				test.Errorf("the main modules are\n%q\nwant\n%q", graph.mains, each.mains)
			}
			if !slices.Equal(graph.files, each.files) {
				test.Errorf("the files are\n%q\nwant\n%q", graph.files, each.files)
			}
		})
	}
}

// A go.work's sums are read again at every ask, since a go command of the run can rewrite them, whatever name `GOWORK`
// gives the go.work. No other module file is, since no go command of a load writes one.
func TestTheSumsOfAnyGoWorkAreRewritable(test *testing.T) {
	test.Parallel()

	for name, want := range map[string]bool{"go.work.sum": true, "other.work.sum": true, "go.work": false,
		"go.mod": false, "go.sum": false, "other.sum": false, "vendor/modules.txt": false} {
		if got := rewritableByGo(filepath.Join("/workspace", filepath.FromSlash(name))); got != want {
			test.Errorf("%s is rewritable %t, want %t", name, got, want)
		}
	}
}
