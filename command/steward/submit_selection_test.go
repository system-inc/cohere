//go:build unix

package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	estree_tree_tests "github.com/system-inc/cohere/internal/format/estree/tree_tests"
	native_tree_tests "github.com/system-inc/cohere/internal/format/native/tree_tests"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// submit tests every package of the module but the fast tier's integrate-only packages and the heavy whole-tree
// readers, which it leaves to the job, saying them, and runs the light whole-tree readers among the rest: a package no
// import of the change reaches, as one whose test reads a changed file by path, is still tested, and Go's cache replays
// it when nothing it reads moved (the Go Square's cure on #3ckdkby).
func TestSubmitTestsEveryPackageButTheJobsOwn(test *testing.T) {
	test.Parallel()
	tested, left := submitTested([]string{".", "./internal/edit", "./internal/driver",
		"./internal/go_language/load", "./internal/release/changelog", "./internal/testing/guard",
		"./internal/testing/guard/file_size"})
	want := []string{".", "./internal/edit", "./internal/release/changelog", "./internal/testing/guard",
		"./internal/testing/guard/file_size"}
	if !slices.Equal(tested, want) {
		test.Errorf("submit tests %q, want %q", tested, want)
	}
	if want := []string{"./internal/driver", "./internal/go_language/load"}; !slices.Equal(left, want) {
		test.Errorf("submit left %q to the job, want %q", left, want)
	}
}

// submit's tests run with the fast tier's variable and the gates of estree and native open, the two gated readers of
// submitLightReaders, so their proofs over every TypeScript fixture run before a change queues, and with every other
// reader's gate shut, since submit leaves those readers to the job. What the caller's environment holds stands before
// them.
func TestSubmitsTestsOpenTheGatesOfItsLightReadersAlone(test *testing.T) {
	test.Parallel()
	environment := submitTestsEnvironment([]string{"HOME=/home", "PWD=/tree"})
	want := []string{"HOME=/home", "PWD=/tree", fastTierVariable + "=1", estree_tree_tests.Gate + "=1",
		native_tree_tests.Gate + "=1"}
	if !slices.Equal(environment, want) {
		test.Errorf("submit's tests run in %q, want %q", environment, want)
	}
	shut := 0
	for _, reader := range whole_tree_readers.Readers {
		if reader.Gate == "" || slices.Contains(submitLightReaders, reader.Directory) {
			continue
		}
		shut++
		if slices.Contains(environment, reader.Gate+"=1") {
			test.Errorf("submit opens %s, the gate of %s, which it leaves to the job", reader.Gate, reader.Directory)
		}
	}
	if shut == 0 {
		test.Error("no reader left to the job has a gate, so nothing shows submit keeps one shut")
	}
}

// submit's cohere checks the package of each Go file the change touches, a deleted one's included, so a sibling the
// change never touched is judged too, and each other file still in the tree that cohere formats: TypeScript, Adamic's
// `.a`, and the formats, Markdown, JSON, YAML, CSS and GraphQL, so a README.md change is refused here rather than by
// the integration a queue cycle later (#715); never a file cohere has no formatter for, a testdata folder or the
// compiler's submodule; and it leaves the Swift files to the job, named.
func TestSubmitsCohereChecksThePackagesTheChangeTouches(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for _, path := range []string{"alpha/alpha.go", "alpha/sibling.go", "beta/beta.go", "web/page.tsx", "web/dog.a",
		"alpha/testdata/input.go", "alpha/testdata/input.md", "swift/Rule.swift", "README.md", "notes.txt",
		"settings.jsonc", ".github/workflows/release.yml", "web/site.css", "web/schema.graphql", "root.go"} {
		writeFixtureFile(test, filepath.Join(root, filepath.FromSlash(path)), "x\n")
	}
	targets, swift, targetsError := submitCohereTargets(root, []string{"alpha/alpha.go", "beta/gone.go", "web/page.tsx",
		"web/dog.a", "alpha/testdata/input.go", "alpha/testdata/input.md", "swift/Rule.swift", "README.md",
		"notes.txt", "settings.jsonc", ".github/workflows/release.yml", "web/site.css", "web/schema.graphql",
		"root.go", "web/gone.ts", "gone.md", "vanished/vanished.go", typescript_submodule.Path + "/tsc/x.go",
		typescript_submodule.Path + "/README.md"})
	if targetsError != nil {
		test.Fatal(targetsError)
	}
	if want := []string{".", ".github/workflows/release.yml", "README.md", "alpha", "beta", "settings.jsonc",
		"web/dog.a", "web/page.tsx", "web/schema.graphql", "web/site.css"}; !slices.Equal(targets, want) {
		test.Errorf("cohere checks %q, want %q", targets, want)
	}
	if want := []string{"swift/Rule.swift"}; !slices.Equal(swift, want) {
		test.Errorf("cohere leaves %q to the job, want %q", swift, want)
	}
}

// submit's cohere leaves out a file the root's Cohere.ts ignores, as the job's run over the whole tree does: cohere
// checks a file named by itself whatever its ignores say, so naming one refused a change the job passes. A file the
// ignore doesn't reach, beside it, is still checked.
func TestSubmitsCohereLeavesOutWhatTheConfigurationIgnores(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixtureFile(test, filepath.Join(root, "Cohere.ts"), settings_fixture.CohereTypeScript(`{
    "ignorePatterns": [
        {
            "pattern": "port/**/gaps/**",
            "reason": "Each gap's program is its bytes, so no rewrite may touch it.",
            "kind": "Input",
        },
    ],
}`))
	for _, path := range []string{"port/json/gaps/broken.json", "port/json/print.ts", "port/json/gaps/case.ts"} {
		writeFixtureFile(test, filepath.Join(root, filepath.FromSlash(path)), "x\n")
	}
	targets, _, targetsError := submitCohereTargets(root, []string{"port/json/gaps/broken.json", "port/json/print.ts",
		"port/json/gaps/case.ts"})
	if targetsError != nil {
		test.Fatal(targetsError)
	}
	if want := []string{"port/json/print.ts"}; !slices.Equal(targets, want) {
		test.Errorf("cohere checks %q, want %q", targets, want)
	}
}

// A root settings file that extends a rule set is refused by submit, naming the set and saying none were installed:
// steward installs no set, so it can't read the set's ignorePatterns, and a guess would check files the job's run
// leaves out, or the other way round (#fhsb5ay). cohere's own Cohere.ts extends none.
func TestSubmitRefusesARootSettingsFileThatExtendsASet(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixtureFile(test, filepath.Join(root, "Cohere.ts"),
		settings_fixture.CohereTypeScript(`{"extends": "cohere:system-inc/base"}`))
	writeFixtureFile(test, filepath.Join(root, "web/page.ts"), "x\n")
	targets, _, targetsError := submitCohereTargets(root, []string{"web/page.ts"})
	if !errors.Is(targetsError, settings_chain.ErrorNoSetsInstalled) ||
		!strings.Contains(targetsError.Error(), "cohere:system-inc/base") {
		test.Errorf("submit over a settings file extending a set chose %q and answered %v, want a refusal naming "+
			"cohere:system-inc/base and saying no sets were installed", targets, targetsError)
	}
}
