package checker

import (
	"maps"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/load"
)

// folderPackageKey stands in for cohere-go's key (rule.FolderPackage), an analyzer that is never run.
var folderPackageKey = &analysis.Analyzer{
	Name: "folder_package_key",
	Doc:  "keys whether an external test package's own package has files and never runs",
	Run: func(pass *analysis.Pass) (any, error) {
		pass.Reportf(pass.Files[0].Package, "the key ran")
		return nil, nil
	},
}

// heardFolderPackage is what one pass found under folderPackageKey: whether ResultOf held it, and the bit it held.
type heardFolderPackage struct {
	present  bool
	hasFiles bool
}

// Under Options.FolderPackages, a pass on an external test package holds, under Options.FolderPackage, whether the
// package it tests has files in the build, read from the load's table: true beside a package with a file, false beside
// one whose only file the build constraints leave out. A pass on any other package holds nothing there, and unset, no
// pass does (#zmryat5).
func TestAnExternalTestsPassHoldsWhetherItsFolderPackageHasFiles(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	for name, contents := range map[string]string{
		"go.mod":       "module example.com/folders\n\ngo 1.21\n",
		"full/full.go": "package full\n\nfunc Full() {}\n",
		"full/full_external_test.go": "package full_test\n\nimport \"example.com/folders/full\"\n\n" +
			"func useFull() { full.Full() }\n",
		"alone/ignored.go":       "//go:build ignore\n\npackage alone\n",
		"alone/external_test.go": "package alone_test\n\nfunc alone() {}\n",
	} {
		path := filepath.Join(directory, name)
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatalf("making the directory of %s: %v", name, makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatalf("writing %s: %v", name, writeError)
		}
	}
	loaded, loadError := load.Packages(directory, []string{"./..."}, []string{"GOWORK=off"}, nil)
	if loadError != nil {
		test.Fatalf("loading the fixture: %v", loadError)
	}

	for _, handed := range []bool{true, false} {
		var mutex sync.Mutex
		heard := map[string]heardFolderPackage{}
		recorder := &analysis.Analyzer{
			Name: "folder_package_recorder",
			Doc:  "records what each pass holds under the folder package key",
			Run: func(pass *analysis.Pass) (any, error) {
				value, present := pass.ResultOf[folderPackageKey]
				hasFiles, isBit := value.(bool)
				mutex.Lock()
				defer mutex.Unlock()
				heard[pass.Pkg.Path()+" "+pass.Pkg.Name()] = heardFolderPackage{present: present && isBit,
					hasFiles: hasFiles}
				return nil, nil
			},
		}
		options := &Options{}
		if handed {
			options.FolderPackages, options.FolderPackage = loaded.FolderPackages.HasFiles, folderPackageKey
		}
		graph, analyzeError := Analyze([]*analysis.Analyzer{recorder}, loaded.Roots, options)
		if analyzeError != nil {
			test.Fatalf("analyzing: %v", analyzeError)
		}
		for _, root := range graph.Roots {
			if root.Err != nil || len(root.Diagnostics) > 0 {
				test.Fatalf("%s: %v %+v", root, root.Err, root.Diagnostics)
			}
		}
		wanted := map[string]heardFolderPackage{
			"example.com/folders/full full":             {},
			"example.com/folders/full_test full_test":   {present: handed, hasFiles: handed},
			"example.com/folders/alone alone":           {},
			"example.com/folders/alone_test alone_test": {present: handed},
		}
		if !maps.Equal(heard, wanted) {
			test.Errorf("handed %t, the passes heard %+v, want %+v", handed, heard, wanted)
		}
	}
}
