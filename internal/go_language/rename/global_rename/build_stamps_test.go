package global_rename

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// The linker says nothing of a name it is given and can't find, so a rename no build file follows loses the version it
// stamps. It is refused, naming the file, wherever in the repository that file is and however it spells the flag.
func TestAStringABuildStampsKeepsItsName(test *testing.T) {
	test.Parallel()
	const stamped = "var srcName = \"unset\"\n\nfunc Name() string { return srcName }\n"
	for name, row := range map[string]struct {
		declares string
		files    map[string]string
		// file is the one the refusal names, or "" where the name is renamed.
		file string
	}{
		"a Makefile": {
			files: map[string]string{"Makefile": "build:\n\tgo build -ldflags \"-X main.srcName=1.2\"\n"},
			file:  "Makefile",
		},
		"a workflow, its path a variable": {
			files: map[string]string{
				".github/workflows/release.yml": "run: go build -ldflags='-X ${PACKAGE}.srcName=$TAG'\n",
			},
			file: ".github/workflows/release.yml",
		},
		"a script no build holds": {
			files: map[string]string{"tools/release.go": "//go:build ignore\n\npackage main\n\n" +
				"func main() { println(\"-X fixture/internal/a.srcName=\" + \"1.2\") }\n"},
			file: "tools/release.go",
		},
		"a Go file of the workspace": {
			files: map[string]string{
				"internal/b/b.go": "package b\n\nvar Flags = \"-X fixture/internal/a.srcName=1.2\"\n",
			},
			file: "internal/b/b.go",
		},
		"a Bazel rule": {
			files: map[string]string{
				"BUILD.bazel": "go_binary(\n    x_defs = {\"fixture/internal/a.srcName\": \"1.2\"},\n)\n",
			},
			file: "BUILD.bazel",
		},
		"a Bazel rule of the package's own": {
			files: map[string]string{"internal/a/BUILD": "go_library(\n    x_defs = {'srcName': \"1.2\"},\n)\n"},
			file:  "internal/a/BUILD",
		},
		"a file above the project's root": {
			files: map[string]string{"../Makefile": "\tgo build -ldflags \"-X main.srcName=1.2\"\n"},
			file:  "../Makefile",
		},
		"the new name": {
			files: map[string]string{"Makefile": "\tgo build -ldflags \"-X main.sourceName=1.2\"\n"}, file: "Makefile",
		},
		"another name, and this one in another command": {
			files: map[string]string{
				"Makefile": "\tcurl -X POST host/a.srcName -s\n\tgo build -ldflags \"-X main.srcNames=1\"\n",
			},
		},
		"a variable of the build's own": {
			files: map[string]string{"Makefile": "\nsrcName=1.2\n\tgo build -ldflags \"-X main.other=$(srcName)\"\n"},
		},
		"no flag": {files: map[string]string{"settings.conf": "a.srcName=1.2\n"}},
		"a repository nested in this one": {
			files: map[string]string{"other/.git/HEAD": "", "other/Makefile": "\t-X main.srcName=1.2\n"},
		},
		"a file larger than any build file": {
			files: map[string]string{"data.txt": strings.Repeat(" ", largestStampingFile) + "-X main.srcName=1.2\n"},
		},
		"an archive": {files: map[string]string{"data.zip": "PK\x00\x00-X main.srcName=1.2\n"}},
		"a file git ignores": {
			files: map[string]string{"build.log": "-X main.srcName=1.2\n", ".gitignore": "*.log\n"},
		},
		"a variable that is no string": {
			declares: "var srcName = 1\n\nfunc Name() int { return srcName }\n",
			files:    map[string]string{"Makefile": "\tgo build -ldflags \"-X main.srcName=1.2\"\n"},
		},
	} {
		declares := row.declares
		if declares == "" {
			declares = stamped
		}
		// The `.git` above it makes the folder that holds the project the repository.
		files := map[string]string{"internal/a/a.go": "package a\n\n" + declares, "../.git/HEAD": ""}
		maps.Copy(files, row.files)
		fixture := newFixtureAt(test, filepath.Join(test.TempDir(), "project"), files)
		loaded := fixture.load(test)
		result := Plan(loaded, propose(test, loaded,
			target{PackageSuffix: "internal/a", Name: "srcName", Kind: KindVariable, NewName: "sourceName"}), Options{})
		if row.file == "" {
			if len(result.Accepted) != 1 {
				test.Errorf("%s: refused %+v, want it renamed", name, result.Rejections)
			}
			continue
		}
		if len(result.Rejections) != 1 || !strings.Contains(result.Rejections[0].Reason, " in "+row.file+" stamps ") {
			test.Errorf("%s: %+v, want it refused naming %s", name, result, row.file)
		}
		if len(result.KeptBy) != 1 || result.KeptBy[0] != filepath.Join(loaded.Root, row.file) {
			test.Errorf("%s: kept by %v, want %s", name, result.KeptBy, row.file)
		}
	}
}

// A repository at a person's home folder holds their settings, so nothing there is read for a program below it.
func TestAStampIsLookedForInTheProgramsRepository(test *testing.T) {
	test.Parallel()
	home := newFixtureAt(test, test.TempDir(), map[string]string{
		".git/HEAD": "", "alone/go.mod": "", "cloned/.git/HEAD": "", "cloned/project/go.mod": "",
	}).root
	for _, row := range []struct{ root, home, want string }{
		{root: "alone", home: home, want: "alone"},
		{root: "alone", home: "", want: "."},
		{root: "cloned/project", home: home, want: "cloned"},
	} {
		if found := stampingRoot(filepath.Join(home, row.root), row.home); found != filepath.Join(home, row.want) {
			test.Errorf("%s, home at %q: looked in %s, want %s", row.root, row.home, found, row.want)
		}
	}
}
