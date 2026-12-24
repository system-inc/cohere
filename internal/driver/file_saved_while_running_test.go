package driver

import (
	"strings"
	"testing"
)

// A file saved while a run is going is checked by the next one, wherever it goes: beside a file the run read, in a
// folder that holds only folders, or in a folder made for it, whose names the run had listed before the save
// (#xnf5p6v).
func TestAFileSavedWhileARunIsGoingIsCheckedByTheNext(test *testing.T) {
	test.Parallel()
	for name, saved := range map[string]string{
		"beside one it read":             "source/part/New.ts",
		"in a folder of folders":         "source/New.ts",
		"in a folder made while it runs": "source/made/New.ts",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				"package.json": `{"name":"fixture","private":true}`,
				".gitignore":   ".cache/\n",
				"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"types":[]},` +
					`"include":["source/**/*.ts"]}`,
				"source/part/Kept.ts": "export const kept = 1;\n",
			})
			isSaved := false
			before, _ := runInProcessAs(test, inProcessRun{afterBuild: func(string) {
				if !isSaved {
					isSaved = true
					writeTree(test, root, map[string]string{saved: "export const wrong: number = 'text';\n"})
				}
			}}, root, nil, "--no-fix", "--json")
			if found := typeErrorsIn(test, root, before); !isSaved || len(found) > 0 {
				test.Fatalf("saved is %t and the run going then finds %v, so this proves nothing", isSaved, found)
			}
			for _, which := range []string{"next run", "run after it"} {
				output, _ := runInProcess(test, root, nil, "--no-fix", "--json")
				if len(typeErrorsIn(test, root, output)) != 1 {
					test.Errorf("the %s doesn't find the saved file's error:\n%s", which, output)
				}
				if which == "run after it" && !strings.Contains(output, `"replayed":true`) {
					test.Errorf("the %s isn't replayed whole, over a project nothing changed in:\n%s", which, output)
				}
			}
		})
	}
}
