//go:build unix

// It reuses the Go replay fixture's helpers (go_run_cache_end_to_end_test.go), which build on Unix.

package main

import (
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// TestEveryProjectOfAMixedRootReplays: at a root holding a Go module and a TypeScript project, each checked by a
// child of the run (`cohere --directory <project> ...`, see runProject), the second run replays both children, the
// Go one without starting the child. Before discovery's children were admitted every one of them ran cold, cohere's
// own root among them, since `--directory` admits no run.
func TestEveryProjectOfAMixedRootReplays(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root := newRepository(test, map[string]string{
		".gitignore": ".cache/\nnode_modules/\n",
		// Only the repository's root ignores .cache/, as a real repository does, so no project's section opens on a
		// note that its cache would be tracked.
		"service/go.mod": "module example.com/service\n\ngo 1.27\n",
		"service/go.sum": "",
		"service/a.go":   goReplaySource("service", "Greet"),
		"web/tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","incremental":true,"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo"},` +
			`"include":["source"]}`,
		"web/CohereSettings.json": `{"rules":{"nexus/consistency-no-ambiguous-identifier":"off",` +
			`"@typescript-eslint/no-inferrable-types":"off","no-debugger":"error"}}`,
		"web/package.json":            `{"name":"fixture","private":true,"type":"module"}`,
		"web/source/a.ts":             "export const a: number = 1;\n",
		"service/CohereSettings.json": `{"go":{"rules":{}}}`,
	})
	run := func() string {
		test.Helper()
		command := exec.Command(binary, "--no-fix", "--no-format", "--verbose")
		command.Dir = root
		command.Env = append(withoutVariable(os.Environ(), goChildVariable), "COHERE_VERDICT_FD=")
		output, runError := command.CombinedOutput()
		var exitError *exec.ExitError
		if runError != nil && !errors.As(runError, &exitError) {
			test.Fatalf("running cohere: %v\n%s", runError, output)
		}
		return string(output)
	}
	// Each project's section, by the child its heading names, from the merged report.
	sections := func(output string) map[string]string {
		found := map[string]string{}
		heading := regexp.MustCompile(`(?m)^== (\S+) \((Go|TypeScript)\) ==\n`)
		bounds := heading.FindAllStringSubmatchIndex(output, -1)
		for index, bound := range bounds {
			end := len(output)
			if index+1 < len(bounds) {
				end = bounds[index+1][0]
			}
			found[output[bound[4]:bound[5]]] = output[bound[1]:end]
		}
		return found
	}

	first := run()
	if len(sections(first)) != 2 {
		test.Fatalf("the root was not checked as two projects:\n%s", first)
	}
	second := sections(run())
	for _, kind := range []string{"Go", "TypeScript"} {
		section, found := second[kind]
		if !found {
			test.Fatalf("no %s section in the second run:\n%v", kind, second)
		}
		if !strings.HasPrefix(section, "cached: ") {
			test.Errorf("the %s project ran again rather than replaying:\n%s", kind, section)
		}
	}
	if regexp.MustCompile(`(?m)^module described in `).MatchString(second["Go"]) {
		test.Errorf("the Go project's child ran on the second run:\n%s", second["Go"])
	}
}

// TestAGoModuleAndItsFormatProjectEachReplay: at a Go module's root holding Markdown, discovery runs the module and
// the format project beside it, two children given the same arguments in one directory (#4wjhppw). Each records under
// its own child's name in the root's cache table, so the second run replays both. Under one name each run would
// replay neither, whichever recorded last having overwritten the other.
func TestAGoModuleAndItsFormatProjectEachReplay(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root := newRepository(test, map[string]string{
		".gitignore":          ".cache/\n",
		"go.mod":              "module example.com/formatted\n\ngo 1.27\n",
		"go.sum":              "",
		"a.go":                goReplaySource("formatted", "Greet"),
		"CohereSettings.json": "{ \"go\": { \"rules\": {} } }\n",
		"README.md":           "# formatted\n",
	})
	run := func() map[string]string {
		test.Helper()
		command := exec.Command(binary, "--no-fix", "--verbose")
		command.Dir = root
		command.Env = append(
			withoutVariable(os.Environ(), goChildVariable),
			"COHERE_VERDICT_FD=",
			"CGO_ENABLED=0",
		)
		output, runError := command.CombinedOutput()
		var exitError *exec.ExitError
		if runError != nil && !errors.As(runError, &exitError) {
			test.Fatalf("running cohere: %v\n%s", runError, output)
		}
		found := map[string]string{}
		heading := regexp.MustCompile(`(?m)^== (\S+) \((Go|Formats)\) ==\n`)
		bounds := heading.FindAllStringSubmatchIndex(string(output), -1)
		for index, bound := range bounds {
			end := len(output)
			if index+1 < len(bounds) {
				end = bounds[index+1][0]
			}
			found[string(output[bound[4]:bound[5]])] = string(output[bound[1]:end])
		}
		return found
	}

	if first := run(); len(first) != 2 {
		test.Fatalf("the root was not checked as the module and its format project:\n%v", first)
	}
	second := run()
	for _, kind := range []string{"Go", "Formats"} {
		if section := second[kind]; !strings.HasPrefix(section, "cached: ") {
			test.Errorf("the %s project ran again rather than replaying:\n%s", kind, section)
		}
	}
}
