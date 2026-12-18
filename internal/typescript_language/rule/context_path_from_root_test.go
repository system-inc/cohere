package rule

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// configuredProgram is a Program that answers only what ProjectRoot reads.
type configuredProgram struct {
	Program
	configurationFilePath string
	directory             string
}

func (program configuredProgram) Options() *core.CompilerOptions {
	return &core.CompilerOptions{ConfigFilePath: tspath.RootedFilePath(program.configurationFilePath)}
}

func (program configuredProgram) GetCurrentDirectory() string { return program.directory }

// A path from the root reads the same at any location, and a path outside the root reads as nothing a pattern
// matches, so no rule testing one can answer by where the checkout sits (#cqzwpnc).
func TestPathFromRootReadsTheSameAtAnyLocation(test *testing.T) {
	test.Parallel()

	rows := []struct {
		name string
		root string
		path string
		want string
	}{
		{"a file below the root", "/work/tests/project", "/work/tests/project/source/Thing.ts", "/source/Thing.ts"},
		{"a file in the root's own directory", "/work/project", "/work/project/Thing.ts", "/Thing.ts"},
		{"the root itself", "/work/project", "/work/project", "/"},
		{"a root spelled with a trailing slash", "/work/project/", "/work/project/source/Thing.ts", "/source/Thing.ts"},
		{"the file system's root", "/", "/source/Thing.ts", "/source/Thing.ts"},
		{"a package hoisted above the root", "/work/project", "/work/node_modules/package/index.d.ts", ""},
		{"a sibling whose name the root's begins", "/work/project", "/work/project-other/Thing.ts", ""},
		{"no path", "/work/project", "", ""},
		{"backslashes", `C:\work\project`, `C:\work\project\source\Thing.ts`, "/source/Thing.ts"},
		{"a drive root", "C:/", "C:/source/Thing.ts", "/source/Thing.ts"},
	}
	for _, row := range rows {
		if got := PathFromRoot(row.root, row.path); got != row.want {
			test.Errorf("%s: PathFromRoot(%q, %q) = %q, want %q", row.name, row.root, row.path, got, row.want)
		}
	}

	// The reviewer's case: one project at two locations, one of them under a directory named tests.
	for _, root := range []string{"/tmp/tests/project", "/tmp/elsewhere/project"} {
		if got := PathFromRoot(root, root+"/source/Thing.ts"); strings.Contains(got, "/tests/") {
			test.Errorf("PathFromRoot(%q, ...) = %q, which reads the directory above the root", root, got)
		}
	}
}

// A rule's own file reads from ProjectRoot, the config's directory rather than the directory cohere was run from,
// and a context with no program, a syntax-only harness's, reads the fixture's name as rooted at the project.
func TestFilePathFromRootReadsFromTheConfigsDirectory(test *testing.T) {
	test.Parallel()

	fileName := tspath.NormalizePath("/work/tests/project/source/Thing.ts")
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(fileName), PathKey: tspath.PathKey(fileName),
	}, "export {};", core.ScriptKindTS)
	if sourceFile == nil {
		test.Fatalf("could not parse %s", fileName)
	}

	rows := []struct {
		name    string
		program Program
		want    string
	}{
		{
			"a program with a config",
			configuredProgram{configurationFilePath: "/work/tests/project/tsconfig.json", directory: "/work"},
			"/source/Thing.ts",
		},
		{"a program with no config", configuredProgram{directory: "/work/tests/project"}, "/source/Thing.ts"},
		{"a config in another project", configuredProgram{configurationFilePath: "/work/other/tsconfig.json"}, ""},
		{"no program", nil, fileName},
	}
	for _, row := range rows {
		ruleContext := Context{SourceFile: sourceFile, Program: row.program}
		if got := ruleContext.FilePathFromRoot(); got != row.want {
			test.Errorf("%s: FilePathFromRoot() = %q, want %q", row.name, got, row.want)
		}
	}

	// With no program a fixture named on a drive is rooted at the drive, as a fixture named from "/" is at "/".
	driveName := tspath.NormalizePath(`C:\work\app\layout.tsx`)
	driveFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(driveName), PathKey: tspath.PathKey(driveName),
	}, "export {};", core.ScriptKindTS)
	if driveFile == nil {
		test.Fatalf("could not parse %s", driveName)
	}
	driveContext := Context{SourceFile: driveFile}
	if got := driveContext.FilePathFromRoot(); got != "/work/app/layout.tsx" {
		test.Errorf("no program, a drive: FilePathFromRoot() = %q, want /work/app/layout.tsx", got)
	}
	if got := driveContext.ProjectRoot(); got != "C:/" {
		test.Errorf("no program, a drive: ProjectRoot() = %q, want C:/", got)
	}
}

// A relative path from the root keeps a climb out of it, and names no folder above the root but the ones the path
// climbs back down through, so it too reads the same at any location (#cqzwpnc).
func TestRelativePathFromRootKeepsTheClimbOut(test *testing.T) {
	test.Parallel()

	rows := []struct {
		name string
		root string
		path string
		want string
	}{
		{"a file below the root", "/work/tests/project", "/work/tests/project/source/Thing.ts", "source/Thing.ts"},
		{"the root itself", "/work/project", "/work/project", "."},
		{"a root spelled with a trailing slash", "/work/project/", "/work/project/Thing.ts", "Thing.ts"},
		{"a sibling of the root", "/work/project", "/work/x/internal/Y", "../x/internal/Y"},
		{"a sibling whose name the root's begins", "/work/project", "/work/project-other/Thing.ts",
			"../project-other/Thing.ts"},
		{"a climb past the root's parent", "/work/tests/project", "/work/Thing.ts", "../../Thing.ts"},
		{"a path still holding its dots", "/work/project", "/work/project/source/../x/./Y.ts", "x/Y.ts"},
		{"the file system's root", "/", "/source/Thing.ts", "source/Thing.ts"},
		{"backslashes", `C:\work\project`, `C:\work\x\Y.ts`, "../x/Y.ts"},
		{"another drive", "C:/work", "D:/x/Y.ts", "../../D:/x/Y.ts"},
	}
	for _, row := range rows {
		if got := RelativePathFromRoot(row.root, row.path); got != row.want {
			test.Errorf("%s: RelativePathFromRoot(%q, %q) = %q, want %q", row.name, row.root, row.path, got, row.want)
		}
	}

	// One project at two locations, one under a folder named tests, its import climbing to the same sibling.
	for _, root := range []string{"/tmp/tests/project", "/tmp/elsewhere/project"} {
		parent := root[:strings.LastIndex(root, "/")]
		if got := RelativePathFromRoot(root, parent+"/x/internal/Y"); got != "../x/internal/Y" {
			test.Errorf("RelativePathFromRoot(%q, ...) = %q, want the climb alone, ../x/internal/Y", root, got)
		}
	}
}
