//go:build unix

package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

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
