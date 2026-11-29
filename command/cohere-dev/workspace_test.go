//go:build unix

package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// A run says what it covers, so a module it missed shows as missing from its output: a go.work's modules by count and
// directory, and the modules inside a submodule as not gated, whose tests are their upstream's. A lone module says
// nothing, since the module is all there is.
func TestAWorkspaceRunSaysWhichModulesItCovers(test *testing.T) {
	test.Parallel()
	said := func(covered project.Workspace) string {
		var written bytes.Buffer
		output := bufio.NewWriter(&written)
		reportWorkspace(covered, output)
		// Ignored: a buffer's write never fails, so neither does the flush into it.
		_ = output.Flush()
		return written.String()
	}
	if lone := said(project.Workspace{Modules: []project.Module{{Directory: "."}}}); lone != "" {
		test.Errorf("a lone module's run said %q, want nothing", lone)
	}
	workspace := project.Workspace{
		FromWorkspace: true,
		Modules:       []project.Module{{Directory: "."}, {Directory: "inner"}, {Directory: "shims/typescript"}},
		InSubmodule:   []string{"library/mod", "vendor/other"},
	}
	want := "cohere-dev: gating 3 modules from go.work: ., inner, shims/typescript\n" +
		"cohere-dev: not gated, inside a submodule: library/mod, vendor/other\n"
	if got := said(workspace); got != want {
		test.Errorf("a workspace's run said:\n%s\nwant:\n%s", got, want)
	}
	workspace.InSubmodule = nil
	if got, want := said(workspace), "cohere-dev: gating 3 modules from go.work: ., inner, shims/typescript\n"; got !=
		want {
		test.Errorf("a workspace with no module in a submodule said:\n%s\nwant:\n%s", got, want)
	}
}

// The gate refuses a go.mod go.work doesn't use, by path and with the use line to add, rather than leave it
// ungated, which is how the shims went untested. Reading the workspace itself refuses nothing, since the Go
// cohere-go takes such a module for a project of its own (internal/go_language/project), so the refusal is the
// gate's.
func TestReadGatedWorkspaceRefusesAModuleGoWorkDoesNotUse(test *testing.T) {
	test.Parallel()
	// In no repository, so reading the workspace asks git for no index and starts no git: the refusal is read from
	// the files alone.
	root := test.TempDir()
	if holding := gitignore.RepositoryOf(root); holding != "" {
		test.Fatalf("the temporary directory is inside the repository at %s, whose index git would be asked", holding)
	}
	files := map[string]string{
		"go.work":         "go 1.21\n\nuse .\n",
		"go.mod":          "module example.com/root\n\ngo 1.21\n",
		"unlisted/go.mod": "module example.com/root/unlisted\n\ngo 1.21\n",
	}
	for name, contents := range files {
		path := filepath.Join(root, name)
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}

	_, refusal := readGatedWorkspace(root)
	if refusal == nil || !strings.Contains(refusal.Error(), "unlisted/go.mod: add `./unlisted` to go.work's use") {
		test.Fatalf("an unlisted module was not refused by path: %v", refusal)
	}

	listed := []byte("go 1.21\n\nuse (\n\t.\n\t./unlisted\n)\n")
	if writeError := os.WriteFile(filepath.Join(root, "go.work"), listed, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if _, readError := readGatedWorkspace(root); readError != nil {
		test.Errorf("with the module used, reading the workspace still failed: %v", readError)
	}
}
