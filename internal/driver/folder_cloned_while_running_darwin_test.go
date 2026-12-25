package driver

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// A folder cloned into the project while a run is going is checked by the next one. macOS clones a whole folder in one
// call, as Bun installs a package, and the folder it lands in keeps both of its times, so its size alone says that the
// run listed it before the clone (#0k1pdvn). Held for a first run and for one with a record it couldn't replay, and
// whether discovery listed the folder or the compiler did.
func TestAFolderClonedWhileARunIsGoingIsCheckedByTheNext(test *testing.T) {
	test.Parallel()
	arguments := []string{"--no-fix", "--json"}
	for name, environment := range map[string][]string{
		"listed by discovery": nil,
		// A project's run that discovery started lists nothing before its build.
		"listed by the compiler": {
			projectKindVariable + "=" + string(projectKindTypeScriptProgram),
			projectLabelVariable + "=.",
			runDepthVariable + "=1",
		},
	} {
		for _, isRecorded := range []bool{false, true} {
			which := ", a first run"
			if isRecorded {
				which = ", a run after another"
			}
			test.Run(name+which, func(test *testing.T) {
				test.Parallel()
				above := test.TempDir()
				root := filepath.Join(above, "project")
				writeTree(test, above, map[string]string{
					"from/New.ts":          "export const wrong: number = 'text';\n",
					"project/package.json": `{"name":"fixture","private":true}`,
					"project/.gitignore":   ".cache/\n",
					"project/tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"types":[],` +
						`"lib":["ES2022"]},"include":["source/**/*.ts"]}`,
					"project/source/part/Kept.ts": "export const kept = 1;\n",
				})
				if isRecorded {
					runInProcess(test, root, environment, arguments...)
					writeTree(test, root, map[string]string{"source/part/Kept.ts": "export const kept = 2;\n"})
				}
				into := filepath.Join(root, "source")
				isCloned, timesHeld := false, false
				before, _ := runInProcessAs(test, inProcessRun{afterBuild: func(string) {
					if !isCloned {
						isCloned = true
						timesHeld = cloneHoldingTimes(test, filepath.Join(above, "from"), into)
					}
				}}, root, environment, arguments...)
				if found := typeErrorsIn(test, root, before); !isCloned || len(found) > 0 {
					test.Fatalf("cloned is %t and the run going then finds %v, so this proves nothing", isCloned, found)
				}
				if !timesHeld {
					test.Log("the clone moved its folder's times here, so the size alone was not what told")
				}
				for _, following := range []string{"next run", "run after it"} {
					output, _ := runInProcess(test, root, environment, arguments...)
					if len(typeErrorsIn(test, root, output)) != 1 {
						test.Errorf("the %s doesn't find the cloned file's error:\n%s", following, output)
					}
					if following == "run after it" && !strings.Contains(output, `"replayed":true`) {
						test.Errorf("the %s isn't replayed, over a project nothing changed in:\n%s", following, output)
					}
				}
			})
		}
	}
}

// cloneHoldingTimes clones the folder at from into the folder at into, and says whether into kept its modification
// time. It skips the test where nothing can be cloned.
func cloneHoldingTimes(test *testing.T, from string, into string) bool {
	test.Helper()
	before, statError := os.Stat(into)
	if statError != nil {
		test.Fatal(statError)
	}
	cloneError := unix.Clonefile(from, filepath.Join(into, "cloned"), unix.CLONE_NOFOLLOW)
	// A landing runs its tests in a sandbox that refuses a clone.
	if errors.Is(cloneError, unix.ENOTSUP) || errors.Is(cloneError, unix.EPERM) {
		test.Skipf("nothing can be cloned here: %v", cloneError)
	}
	if cloneError != nil {
		test.Fatal(cloneError)
	}
	after, statError := os.Stat(into)
	if statError != nil {
		test.Fatal(statError)
	}
	return after.ModTime().Equal(before.ModTime())
}
