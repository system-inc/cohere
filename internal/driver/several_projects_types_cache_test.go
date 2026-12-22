package driver

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// At a root of two projects each is checked by a run of its own, a child that answers its parent and nobody else. A
// comment edit there replays every other file's type check, as it does in a repository of one project (#7xfewv7), and
// an edit that moves a type is judged as a cold run judges it.
//
// Each project holds two dozen files, since a check that would run again on more than half of them runs on them all.
func TestACommentEditInOneOfTwoProjectsReplaysTheOthersTypes(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root := test.TempDir()
	base := func(declaration string) map[string]string {
		return map[string]string{"apps/one/source/Base.ts": declaration + "\n"}
	}
	const importers = 24
	files := map[string]string{".gitignore": ".cache/\n", "apps/two/source/Base.ts": "export const base = 1;\n"}
	for _, project := range []string{"one", "two"} {
		files["apps/"+project+"/tsconfig.json"] = "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true, " +
			"\"module\": \"esnext\", \"moduleResolution\": \"bundler\" }, \"include\": [\"source\"] }\n"
		for index := range importers {
			files[fmt.Sprintf("apps/%s/source/Importer%d.ts", project, index)] = fmt.Sprintf(
				"import { base } from './Base';\n\nexport const doubled%d: number = base;\n", index)
		}
	}
	writeTree(test, root, files)
	writeTree(test, root, base("export const base = 1;"))
	run := func(arguments ...string) string {
		// In process, with the built binary as its children: a root of two projects starts a cohere child for each.
		output, _ := runInProcessAs(test, inProcessRun{children: binary}, root, nil,
			append([]string{"--no-fix", "--no-format", "--verbose"}, arguments...)...)
		return output
	}

	first := run()
	if strings.Count(first, "== apps/") < 2 {
		test.Fatalf("the root was not checked as two projects, so this proves nothing:\n%s", first)
	}
	writeTree(test, root, base("export const base = 1; // a note"))
	replayed := fmt.Sprintf("%d of %d files' semantic diagnostics replayed", importers, importers+1)
	if commented := run(); !strings.Contains(commented, replayed) {
		test.Errorf("a comment edit in one project did not replay the types of its %d other files:\n%s",
			importers, commented)
	}

	typeError := regexp.MustCompile(`(?m)^\S+:\d+:\d+ - error TS\d+: .*$`)
	writeTree(test, root, base("export const base = 'one';"))
	warm := typeError.FindAllString(run(), -1)
	cold := typeError.FindAllString(run("--no-cache"), -1)
	if len(cold) != importers {
		test.Fatalf("a cold run reports %d type errors, want one in each of the %d importers", len(cold), importers)
	}
	if strings.Join(warm, "\n") != strings.Join(cold, "\n") {
		test.Errorf("after an export moved, the warm run reports %d type errors and a cold one %d:\n%s",
			len(warm), len(cold), strings.Join(warm, "\n"))
	}
}
