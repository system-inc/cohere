package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repointedWhileRunning is a project that reads something by way of a path leading to one folder, and then to another
// that was there all along.
type repointedWhileRunning struct {
	files map[string]string
	// links is each link the project begins with and its target.
	links map[string]string
	// repoint makes the path lead to the other folder.
	repoint func(test *testing.T, root string)
}

func pathsRepointedWhileRunning() map[string]repointedWhileRunning {
	const compilerOptions = `"compilerOptions":{"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler","types":[]`
	const strict = `{` + compilerOptions + `,"strict":true},"include":["*.ts"]}`
	reading := func(specifier string) string {
		return "import { version } from '" + specifier + "';\n\nexport const read: string = version;\n"
	}
	const text = "export const version: string = 'one';\n"
	const number = "export const version: number = 2;\n"
	relink := func(name string, target string) func(test *testing.T, root string) {
		return func(test *testing.T, root string) {
			test.Helper()
			link := filepath.Join(root, filepath.FromSlash(name))
			if removeError := os.Remove(link); removeError != nil {
				test.Fatal(removeError)
			}
			if linkError := os.Symlink(target, link); linkError != nil {
				test.Fatal(linkError)
			}
		}
	}
	return map[string]repointedWhileRunning{
		"a tsconfig extended by way of a link": {
			files: map[string]string{
				"tsconfig.json": `{"extends":"./shared/current/base.json",` + compilerOptions +
					`},"include":["*.ts"]}`,
				"shared/one/base.json": `{"compilerOptions":{"strict":false}}`,
				"shared/two/base.json": `{"compilerOptions":{"strict":true}}`,
				"Untyped.ts":           "export function untyped(value) {\n    return value;\n}\n",
			},
			links:   map[string]string{"shared/current": "one"},
			repoint: relink("shared/current", "two"),
		},
		"a source file by way of a link": {
			files: map[string]string{
				"tsconfig.json": strict, "Read.ts": reading("./shared/current/index"),
				"shared/one/index.ts": text, "shared/two/index.ts": number,
			},
			links:   map[string]string{"shared/current": "one"},
			repoint: relink("shared/current", "two"),
		},
		// The compiler reads a package by where it really is, so of the link it only asks whether it is there.
		"an installed package that is a link": {
			files: map[string]string{
				"tsconfig.json": strict, "Read.ts": reading("library"),
				"packages/one/package.json": `{"name":"library","types":"index.d.ts"}`,
				"packages/one/index.d.ts":   "export declare const version: string;\n",
				"packages/two/package.json": `{"name":"library","types":"index.d.ts"}`,
				"packages/two/index.d.ts":   "export declare const version: number;\n",
				"node_modules/.keep":        "",
			},
			links:   map[string]string{"node_modules/library": "../packages/one"},
			repoint: relink("node_modules/library", "../packages/two"),
		},
		"a folder two above a source file": {
			files: map[string]string{
				"tsconfig.json": strict, "Read.ts": reading("./held/scope/library/index"),
				"held/scope/library/index.ts": text, "held/waiting/library/index.ts": number,
			},
			repoint: func(test *testing.T, root string) {
				test.Helper()
				for _, names := range [][2]string{{"scope", "gone"}, {"waiting", "scope"}} {
					if renameError := os.Rename(
						filepath.Join(root, "held", names[0]),
						filepath.Join(root, "held", names[1]),
					); renameError != nil {
						test.Fatal(renameError)
					}
				}
			},
		},
	}
}

// A path that leads to another folder once a run has read by way of it leaves none of the run's answers for the next,
// though everything in that folder was there before the run and hasn't changed since (#7khvvt6). The next cached run
// finds what a cold one does, and so does the one after it, replayed whole.
func TestAPathRepointedWhileARunIsGoingLeavesNoOldAnswers(test *testing.T) {
	test.Parallel()
	for name, project := range pathsRepointedWhileRunning() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				"package.json": `{"name":"fixture","private":true}`, ".gitignore": ".cache/\n",
			})
			writeTree(test, root, project.files)
			for link, target := range project.links {
				if linkError := os.Symlink(target, filepath.Join(root, filepath.FromSlash(link))); linkError != nil {
					test.Fatal(linkError)
				}
			}
			typeErrors := func(run inProcessRun, arguments ...string) (count int, output string) {
				test.Helper()
				printed, _ := runInProcessAs(test, run, root, nil,
					append([]string{"--no-fix", "--no-format", "--json"}, arguments...)...)
				return len(typeErrorsIn(test, root, printed)), printed
			}
			isRepointed := false
			before, _ := typeErrors(inProcessRun{afterBuild: func(string) {
				if !isRepointed {
					isRepointed = true
					project.repoint(test, root)
				}
			}})
			first, _ := typeErrors(inProcessRun{})
			second, output := typeErrors(inProcessRun{})
			cold, _ := typeErrors(inProcessRun{}, "--no-cache")
			if !isRepointed || before != 0 || cold == 0 {
				test.Fatalf("repointed is %t, the run it happened in finds %d type errors and a cold one %d, so this "+
					"proves nothing", isRepointed, before, cold)
			}
			if !strings.Contains(output, `"replayed":true`) {
				test.Errorf("the run after the next isn't replayed whole:\n%s", output)
			}
			if first != cold || second != cold {
				test.Errorf("the next runs find %d and %d type errors, and a cold one %d", first, second, cold)
			}
		})
	}
}

// A run is kept for the next though the folders above its project gain files the whole time, as a temporary folder does
// (#d8er4m1). The project is reached by its own path and through a link, since the folders are noted where they really
// are.
func TestARunUnderBusyFoldersIsReplayed(test *testing.T) {
	test.Parallel()
	for name, start := range map[string]string{"by its own path": "busy/temporary/project", "through a link": "link"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				"busy/temporary/project/package.json":  `{"name":"fixture","private":true}`,
				"busy/temporary/project/.gitignore":    ".cache/\n",
				"busy/temporary/project/tsconfig.json": `{"compilerOptions":{"noEmit":true},"include":["*.ts"]}`,
				"busy/temporary/project/Index.ts":      "export const index = 1;\n",
			})
			if linkError := os.Symlink("busy/temporary/project", filepath.Join(root, "link")); linkError != nil {
				test.Fatal(linkError)
			}
			run := func(run inProcessRun) string {
				test.Helper()
				printed, _ := runInProcessAs(test, run, filepath.Join(root, filepath.FromSlash(start)), nil,
					"--no-fix", "--no-format", "--json")
				return printed
			}
			isBusy := false
			first := run(inProcessRun{afterBuild: func(string) {
				isBusy = true
				writeTree(test, root, map[string]string{
					"busy/beside.txt": "beside\n", "busy/temporary/another/file.txt": "another\n",
				})
			}})
			if !isBusy {
				test.Fatalf("nothing was written while the run went, so this proves nothing:\n%s", first)
			}
			if second := run(inProcessRun{}); !strings.Contains(second, `"replayed":true`) {
				test.Errorf("the next run isn't replayed:\n%s\nafter one that said:\n%s", second, first)
			}
		})
	}
}
