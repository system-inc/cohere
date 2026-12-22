//go:build unix

// It runs on goReplayFixture, whose file builds on Unix.

package driver

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/temporary_links"
)

// unnamedInput is one input a Go verdict depends on that sits where a list of what was read could leave it out.
type unnamedInput struct {
	name string

	// files is every file of the scenario, by its path below the directory holding `root`, which cohere runs in.
	files map[string]string

	// environment is added to every run's, before and after the change alike, `{parent}` in it the directory holding
	// the root.
	environment []string

	// links are symbolic links, each by its path to the path it leads to, both below the directory holding the root.
	links map[string]string

	// prepare, when there is one, shapes the tree further before its first run, an index among it.
	prepare func(fixture *goReplayFixture)

	// change makes the one edit, moving no directory's time the run listed but where its row says so.
	change func(fixture *goReplayFixture)

	// finding is what a cold run says after the change and not before it, and stopsShort whether it is an error that
	// ends the run before it checked everything, which no run records.
	finding    string
	stopsShort bool
}

// unnamedInputGoMod is the go.mod of a module of its own that requires nothing.
func unnamedInputGoMod(path string) string {
	return "module " + path + "\n\ngo 1.27\n"
}

// unnamedInputCaller calls dep.Old, which unnamedInputDependency declares in both of its versions.
const unnamedInputCaller = "package module\n\nimport \"example.com/dep\"\n\n// Call calls Old.\n" +
	"func Call() int {\n\treturn dep.Old()\n}\n"

// unnamedInputDependency are dep's two versions, a directory each, Old deprecated in dep13 alone.
var unnamedInputDependency = map[string]string{
	"dep12/go.mod": unnamedInputGoMod("example.com/dep"),
	"dep12/dep.go": "// Package dep is a dependency.\npackage dep\n\n// Old is one.\n" +
		"func Old() int {\n\treturn 1\n}\n",
	"dep13/go.mod": unnamedInputGoMod("example.com/dep"),
	"dep13/dep.go": "// Package dep is a dependency.\npackage dep\n\n// Old is one.\n//\n" +
		"// Deprecated: Use New.\nfunc Old() int {\n\treturn 1\n}\n",
}

// unnamedInputVersions is a workspace whose go.work uses what use says, module among it, which calls dep.Old. The two
// versions of dep are a directory each, and only v1.3.0 marks Old deprecated, so SA1019 says which one go chose.
func unnamedInputVersions(use string, moduleRequires string, more map[string]string) map[string]string {
	files := map[string]string{
		"root/go.work": "go 1.27\n\nuse (\n" + use + ")\n\nreplace (\n\texample.com/dep v1.2.0 => ../dep12\n" +
			"\texample.com/dep v1.3.0 => ../dep13\n)\n",
		"root/Cohere.ts": settings_fixture.CohereTypeScript(goReplaySettings),
		"root/module/go.mod": unnamedInputGoMod("example.com/module") + "\nrequire example.com/dep v1.2.0\n" +
			moduleRequires,
		"root/module/a.go": unnamedInputCaller,
	}
	maps.Copy(files, unnamedInputDependency)
	maps.Copy(files, more)
	return files
}

// unnamedInputNamedMod is a go.mod for the file `-modfile` names, replacing dep by directory.
func unnamedInputNamedMod(directory string) string {
	return unnamedInputGoMod("example.com/module") +
		"\nrequire example.com/dep v1.2.0\n\nreplace example.com/dep => " + directory + "\n"
}

// unnamedInputModFile is a module go reads from other.mod in its go.mod's place, as `-modfile` spelled spelling says.
func unnamedInputModFile(name string, spelling string) unnamedInput {
	files := map[string]string{
		"root/go.mod":    unnamedInputGoMod("example.com/module"),
		"root/other.mod": unnamedInputNamedMod("../dep12"),
		"root/Cohere.ts": settings_fixture.CohereTypeScript(goReplaySettings),
		"root/a.go":      unnamedInputCaller,
	}
	maps.Copy(files, unnamedInputDependency)
	return unnamedInput{
		name:        name,
		files:       files,
		environment: []string{"GOFLAGS=-modfile=" + spelling},
		change: func(fixture *goReplayFixture) {
			fixture.write("other.mod", unnamedInputNamedMod("../dep13"))
		},
		finding: "SA1019",
	}
}

// unnamedInputs are one edit to each such input.
var unnamedInputs = []unnamedInput{
	// go/build reads the build line of a C file too, and with cgo on go refuses a package that builds one beside no
	// cgo file. The file is an input, so the run is made again, over the listing the last one kept.
	{
		name: "the build line of a C file removed",
		files: map[string]string{
			"root/go.mod":    unnamedInputGoMod("example.com/module"),
			"root/Cohere.ts": settings_fixture.CohereTypeScript(goReplaySettings),
			"root/a.go":      "package module\n\n// Answer answers.\nfunc Answer() int {\n\treturn 42\n}\n",
			"root/helper.c":  "//go:build ignore\n\nint helper(void) { return 1; }\n",
		},
		environment: []string{"CGO_ENABLED=1"},
		change: func(fixture *goReplayFixture) {
			fixture.write("helper.c", "int helper(void) { return 1; }\n")
		},
		finding:    "C source files not allowed",
		stopsShort: true,
	},
	// Go builds a workspace against the highest version any of its modules requires, a module with no listed package
	// among them.
	{
		name: "the version a tools module requires raised",
		files: unnamedInputVersions("\t./module\n\t./tools\n", "", map[string]string{
			"root/tools/go.mod":   unnamedInputGoMod("example.com/tools") + "\nrequire example.com/dep v1.2.0\n",
			"root/tools/tools.go": "//go:build tools\n\npackage tools\n\nimport _ \"example.com/dep\"\n",
		}),
		change: func(fixture *goReplayFixture) {
			fixture.write("tools/go.mod",
				unnamedInputGoMod("example.com/tools")+"\nrequire example.com/dep v1.3.0\n")
		},
		finding: "SA1019",
	},
	// A module replaced by a directory decides versions too, though no package of it is listed and it is in no module
	// root, so only the replace itself says where its go.mod is.
	{
		name: "the version a replaced module with no listed package requires raised",
		files: unnamedInputVersions("\t./module\n",
			"\nrequire example.com/middle v0.0.0\n\nreplace example.com/middle => ../../middle\n", map[string]string{
				"middle/go.mod":    unnamedInputGoMod("example.com/middle") + "\nrequire example.com/dep v1.2.0\n",
				"middle/middle.go": "package middle\n\nimport _ \"example.com/dep\"\n",
			}),
		change: func(fixture *goReplayFixture) {
			fixture.writeParent("middle/go.mod",
				unnamedInputGoMod("example.com/middle")+"\nrequire example.com/dep v1.3.0\n")
		},
		finding: "SA1019",
	},
	// `-modfile` names the go.mod go reads in place of the module's, by a path that never moves here.
	unnamedInputModFile("a replace changed in the file -modfile names", "{parent}/root/other.mod"),
	unnamedInputModFile("a replace changed in the file a relative -modfile names", "other.mod"),
}

// An input that sits where a list of what was read could leave it out is still an input: a module that replays is
// edited in that input alone, and the next run says what a cold run says. Each scenario is held to its own claim
// first, on runs that keep nothing: the cold run says nothing of its finding before the edit and says it after, so a
// warm run without it is a stale clean and never a fixture that lost its finding.
func TestAnInputOutsideWhatTheRunListedIsNoticed(test *testing.T) {
	test.Parallel()
	for _, scenario := range slices.Concat(unnamedInputs, reportedInputs) {
		test.Run(scenario.name, func(test *testing.T) {
			test.Parallel()
			parent := resolvedTemporaryDirectory(test)
			fixture := &goReplayFixture{test: test, children: buildCohere(test), parent: parent,
				root:        filepath.Join(parent, "root"),
				environment: []string{"CGO_ENABLED=0", "GOENV=" + filepath.Join(parent, "go.env")}}
			for _, variable := range scenario.environment {
				fixture.environment = append(fixture.environment, strings.ReplaceAll(variable, "{parent}", parent))
			}
			writeTree(test, parent, scenario.files)
			for link, target := range scenario.links {
				temporary_links.Make(test, filepath.Join(parent, target), filepath.Join(parent, link))
			}
			if scenario.prepare != nil {
				scenario.prepare(fixture)
			}
			change := func(fixture *goReplayFixture) {
				before := fixture.run(false, staleInputArguments...)
				if before.exitCode != 0 || strings.Contains(before.stdout, scenario.finding) {
					test.Fatalf("want a clean cold run before the change, got exit %d:\n%s%s", before.exitCode,
						before.stdout, before.stderr)
				}
				scenario.change(fixture)
				after := fixture.run(false, staleInputArguments...)
				if after.exitCode == 0 || !strings.Contains(after.stdout, scenario.finding) {
					test.Fatalf("the edit proves nothing: want %q in a cold run after it, got exit %d:\n%s%s",
						scenario.finding, after.exitCode, after.stdout, after.stderr)
				}
			}
			if scenario.stopsShort {
				requireStaleInputSaid(fixture, change)
				return
			}
			requireStaleInputNoticed(fixture, change)
		})
	}
}
