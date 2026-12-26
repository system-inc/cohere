package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A run whose record would answer looks again once something it asked for above the project is written there, and says
// what a run with no cache says (#stm4f73). A project in no repository asks every folder up to the top of the disk. A
// Go module's other files are formatted by a run of their own, which has only its record to say what it asked. A file
// cohere never asks for changes nothing, and the record still answers.
func TestARunSeesWhatIsWrittenAboveItsProject(test *testing.T) {
	test.Parallel()
	const module = "module example.com/one\n\ngo 1.25\n"
	const source = "// Package one is one.\npackage one\n"
	project := map[string]string{
		"a/project/tsconfig.json": "{\n    \"compilerOptions\": {\n        \"strict\": true,\n" +
			"        \"noEmit\": true,\n        \"types\": []\n    },\n    \"include\": [\"source\"]\n}\n",
		"a/project/source/One.ts": "export function one(): number {\n    return 1;\n}\n",
	}
	goModule := map[string]string{
		".git/HEAD": "ref: refs/heads/main\n", "a/project/go.mod": module, "a/project/one.go": source,
		"a/project/settings.json": "{\n    \"one\": { \"two\": 2 }\n}\n",
	}
	narrow := settings_fixture.CohereTypeScript(`{"format": {"tabWidth": 2}}`)
	children := buildCohere(test)
	for _, row := range []struct {
		name  string
		files map[string]string
		// already is what stands above the project when it is recorded, and written what is written after, each by its
		// path from the top.
		already map[string]string
		written map[string]string
		// says is what the run after says, or nothing where the record still answers.
		says string
	}{
		{"a Prettier config", project, nil, map[string]string{".prettierrc": "{}\n"},
			".prettierrc: Prettier config remains"},
		{"a Prettier config of another name, in the folder between", project, nil,
			map[string]string{"a/prettier.config.mjs": "export default {};\n"},
			"prettier.config.mjs: Prettier config remains"},
		{"settings by a retired name", project, nil, map[string]string{"CohereSettings.json": "{}\n"},
			"CohereSettings.json"},
		{"a package.json that gains a prettier key", project,
			map[string]string{"package.json": "{ \"name\": \"top\" }\n"},
			map[string]string{"package.json": "{ \"prettier\": {} }\n"}, "its \"prettier\" key"},
		{"settings, above a Go module in a repository", goModule, nil, map[string]string{"Cohere.ts": narrow},
			"settings.json"},
		{"a Prettier config, above a Go module in a repository", goModule, nil,
			map[string]string{".prettierrc": "{}\n"}, ".prettierrc: Prettier config remains"},
		{"a package.json that gains a prettier key, above a Go module in a repository", goModule,
			map[string]string{"package.json": "{ \"name\": \"top\" }\n"},
			map[string]string{"package.json": "{ \"prettier\": {} }\n"}, "its \"prettier\" key"},
		{"a file cohere never asks for", project, nil, map[string]string{"notes.txt": "one\n"}, ""},
		{"a file cohere never asks for, above a Go module", goModule, nil, map[string]string{"notes.txt": "one\n"}, ""},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			top := realTemporaryDirectory(test)
			writeTree(test, top, row.files)
			writeTree(test, top, row.already)
			root := filepath.Join(top, "a", "project")
			run := func(arguments ...string) (string, int) {
				test.Helper()
				return runCohereInProcessAs(test, inProcessRun{children: children}, root,
					append([]string{"--no-fix"}, arguments...)...)
			}
			// The first run may format nothing and still leave its caches, so the second is the first to replay.
			run()
			if output, code := run(); code != 0 || strings.Contains(output, "not replayed whole") {
				test.Fatalf("exit %d, and the project isn't on record, so nothing below is shown:\n%s", code, output)
			}
			writeTree(test, top, row.written)
			output, code := run()
			cold, coldCode := run("--no-cache")
			if code != coldCode || strings.Contains(output, row.says) != strings.Contains(cold, row.says) {
				test.Errorf("exit %d where a run with no cache exits %d. It says\n%s\nand that one\n%s", code, coldCode,
					output, cold)
			}
			if row.says != "" && (code != 1 || !strings.Contains(output, row.says)) {
				test.Errorf("exit %d, want 1 and %q:\n%s", code, row.says, output)
			}
			if row.says == "" && strings.Contains(output, "not replayed whole") {
				test.Errorf("nothing cohere asks for was written, and the record didn't answer:\n%s", output)
			}
		})
	}
}
