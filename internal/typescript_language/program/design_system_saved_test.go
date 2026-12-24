package program_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

// watchedDisk is the real disk, telling after each question what it was, so a test can change a file at that moment.
type watchedDisk struct {
	vfs.FS
	mutex sync.Mutex
	after func(question string, path string, answer bool)
}

const (
	askedForItsText   = "read"
	askedWhetherThere = "exists"
)

func (disk *watchedDisk) tell(question string, path string, answer bool) {
	disk.mutex.Lock()
	defer disk.mutex.Unlock()
	if disk.after != nil {
		disk.after(question, path, answer)
	}
}

func (disk *watchedDisk) ReadFile(path tspath.RootedFilePath) (string, bool) {
	text, isRead := disk.FS.ReadFile(path)
	disk.tell(askedForItsText, path.AsString(), isRead)
	return text, isRead
}

func (disk *watchedDisk) FileExists(path tspath.RootedFilePath) bool {
	exists := disk.FS.FileExists(path)
	disk.tell(askedWhetherThere, path.AsString(), exists)
	return exists
}

// tailwindProject writes files as a project with the real tailwindcss installed.
func tailwindProject(test *testing.T, files map[string]string) string {
	test.Helper()
	root, resolveError := filepath.EvalSymlinks(writeProject(test, files))
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if makeError := os.MkdirAll(filepath.Join(root, "node_modules"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if linkError := os.Symlink(vendored.TailwindPackageRootForTest(test),
		filepath.Join(root, "node_modules", "tailwindcss")); linkError != nil {
		test.Fatal(linkError)
	}
	return root
}

// assertNothingStaleAfter walks the project while meanwhile changes it, after each question the design system asks of
// the disk, and holds a run that replays what the walk recorded to an uncached one. settled runs before the walk is
// recorded, as a file put back before the run ends is, and may be nil.
func assertNothingStaleAfter(
	test *testing.T,
	root string,
	rules []rule.Entry,
	meanwhile func(question string, path string, answer bool),
	settled func(),
) {
	test.Helper()
	disk := &watchedDisk{FS: osvfs.FS()}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
		FileSystem:            disk,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	// Only from here, since the build reads the tsconfig's chain too.
	disk.after = meanwhile
	reuse := program.NewFindingsReuse(program.HashRuleSet([]string{"fixture"}), nil, program.PathAnchor{})
	graph.FindingsReuse = reuse
	during, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	if settled != nil {
		settled()
	}
	cached, _ := walkAndRecord(test, root, rules, reuse.Recorded())
	cold := diagnosticKeys(plainWalk(test, root, rules).Diagnostics)
	if reflect.DeepEqual(diagnosticKeys(during.Diagnostics), cold) {
		test.Fatalf("the change moved no finding, so a replay would show nothing: %v", cold)
	}
	if got := diagnosticKeys(cached.Diagnostics); !reflect.DeepEqual(got, cold) {
		test.Errorf("a stale replay:\n cached %v\n cold   %v", got, cold)
	}
}

// A file the design system is made of, saved after the loader read it and before the run hashes it, leaves no
// finding of its old text under its new one (#nc01k2q). The saves keep the file's size, and half of them its time
// too, where only the text the loader was given can tell. It is Tailwind's own loader, over the real package, for
// each kind of file it reads, found where a project keeps its stylesheet by default and where the rule's options
// name it.
func TestAFileSavedAsTheDesignSystemReadsItLeavesNothingStale(test *testing.T) {
	test.Parallel()
	const declares = "@utility shopfront { color: red }\n"
	const declaresNot = "@utility warehouse { color: red }\n"
	const manifest = `{"name": "card", "exports": {"./theme.css": "./SHEET.css"}}`
	const base = `{"compilerOptions": {"paths": {"@theme/*": ["./FOLDER/*"]}}}`
	files := map[string]string{
		"tsconfig.json": strings.Replace(
			minimalConfiguration, "{", `{"extends": "./tsconfig.base.json",`, 1),
		"tsconfig.base.json":             strings.Replace(base, "FOLDER", "first", 1),
		"app/globals.css":                "@import \"tailwindcss\";\n",
		"app/imported.css":               declares,
		"app/anothers.css":               declaresNot,
		"first/mapped.css":               declares,
		"other/mapped.css":               declaresNot,
		"node_modules/card/package.json": strings.Replace(manifest, "SHEET", "first", 1),
		"node_modules/card/first.css":    declares,
		"node_modules/card/other.css":    declaresNot,
		"Classes.ts": "declare function cn(...classes: string[]): string;\n" +
			"export const classes = cn('shopfront');\n",
	}
	const entry = "@import \"tailwindcss\";\n@import \"IMPORTED\";\n"
	for name, row := range map[string]struct{ options, imported, saved, contents string }{
		"an imported sheet": {imported: "./imported.css", saved: "app/imported.css", contents: declaresNot},
		"a sheet a configured entry point imports": {
			options:  `{"entryPoint": "app/globals.css"}`,
			imported: "./imported.css", saved: "app/imported.css", contents: declaresNot,
		},
		"a package's manifest": {
			imported: "card/theme.css", saved: "node_modules/card/package.json",
			contents: strings.Replace(manifest, "SHEET", "other", 1),
		},
		"a config the tsconfig extends": {
			imported: "@theme/mapped.css", saved: "tsconfig.base.json",
			contents: strings.Replace(base, "FOLDER", "other", 1),
		},
		"the entry point": {
			imported: "./imported.css", saved: "app/globals.css",
			contents: strings.Replace(entry, "IMPORTED", "./anothers.css", 1),
		},
	} {
		for timing, keepsTime := range map[string]bool{"at a new time": false, "at the time it had": true} {
			test.Run(name+"/"+timing, func(test *testing.T) {
				test.Parallel()
				root := tailwindProject(test, files)
				write := func(path string, contents string) {
					if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
						test.Error(writeError)
					}
				}
				write(filepath.Join(root, "app", "globals.css"), strings.Replace(entry, "IMPORTED", row.imported, 1))
				subject := registeredRule(test, "better-tailwindcss/no-unknown-classes")
				if row.options != "" {
					bound, bindError := subject.Bind([]byte(row.options), rule.OptionsBase{
						ConfigurationDirectory: root,
						ProjectRoot:            root,
					})
					if bindError != nil {
						test.Fatal(bindError)
					}
					subject.Unconfigured = bound
				}

				path := filepath.Join(root, row.saved)
				before, statError := os.Stat(path)
				if statError != nil {
					test.Fatal(statError)
				}
				isSaved := false
				assertNothingStaleAfter(test, root, []rule.Entry{subject},
					func(question string, asked string, _ bool) {
						if isSaved || question != askedForItsText || asked != path {
							return
						}
						isSaved = true
						write(path, row.contents)
						if !keepsTime {
							return
						}
						if timeError := os.Chtimes(path, before.ModTime(), before.ModTime()); timeError != nil {
							test.Error(timeError)
						}
					}, nil)
				after, statError := os.Stat(path)
				if statError != nil {
					test.Fatal(statError)
				}
				if !isSaved || after.Size() != before.Size() {
					test.Fatal("the file was never saved, or not at its own size, so this shows nothing")
				}
			})
		}
	}
}

// A file that comes or goes while the design system is loading leaves no finding of either state under the other
// (#nc01k2q): each answer the loader was given has to be true of what the key hashes, and a file put back as it was
// makes the answer that it was missing no truer.
func TestAFileThatComesOrGoesDuringALoadLeavesNothingStale(test *testing.T) {
	test.Parallel()
	const declares = "@utility shopfront { color: red }\n"
	for name, row := range map[string]struct {
		files map[string]string
		// at is the first question whose answer the change follows, asked of the path of that name.
		at, question string
		answer       bool
		change       func(test *testing.T, root string)
		settled      func(test *testing.T, root string)
	}{
		"an entry point looked for first comes, and is imported": {
			files: map[string]string{
				"app/_theme/styles/theme.css": "@import \"tailwindcss\";\n" +
					"@import \"../../../source/theme/styles/theme.css\";\n" + declares,
			},
			at: "app/_theme/styles/theme.css", question: askedWhetherThere, answer: true,
			change: func(test *testing.T, root string) {
				folder := filepath.Join(root, "source", "theme", "styles")
				if makeError := os.MkdirAll(folder, 0o755); makeError != nil {
					test.Error(makeError)
				}
				sheet := []byte("@import \"tailwindcss\";\n")
				if writeError := os.WriteFile(filepath.Join(folder, "theme.css"), sheet, 0o644); writeError != nil {
					test.Error(writeError)
				}
			},
		},
		"the entry point goes and comes back": {
			files: map[string]string{"app/globals.css": "@import \"tailwindcss\";\n"},
			at:    "node_modules/tailwindcss/index.css", question: askedWhetherThere, answer: true,
			change:  func(test *testing.T, root string) { move(test, root, "app/globals.css", "app/away") },
			settled: func(test *testing.T, root string) { move(test, root, "app/away", "app/globals.css") },
		},
		"a sheet goes between two reads and comes back": {
			files: map[string]string{
				"app/globals.css": "@import \"tailwindcss\";\n@import \"./one.css\";\n@import \"./one.css\";\n",
				"app/one.css":     "@import \"./leaf.css\";\n",
				"app/leaf.css":    declares,
			},
			at: "app/leaf.css", question: askedForItsText, answer: true,
			change:  func(test *testing.T, root string) { move(test, root, "app/leaf.css", "app/away") },
			settled: func(test *testing.T, root string) { move(test, root, "app/away", "app/leaf.css") },
		},
		"a manifest comes between two reads": {
			files: map[string]string{
				"app/globals.css": "@import \"tailwindcss\";\n@import \"card/first.css\";\n" +
					"@import \"card/second.css\";\n",
				"node_modules/card/first.css":       declares,
				"node_modules/card/second.css":      "",
				"node_modules/card/dist/first.css":  "",
				"node_modules/card/dist/second.css": "",
			},
			at: "node_modules/card/package.json", question: askedForItsText,
			change: func(test *testing.T, root string) {
				manifest := []byte(`{"name": "card", "exports": {"./*.css": "./dist/*.css"}}`)
				path := filepath.Join(root, "node_modules", "card", "package.json")
				if writeError := os.WriteFile(path, manifest, 0o644); writeError != nil {
					test.Error(writeError)
				}
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			row.files["tsconfig.json"] = minimalConfiguration
			row.files["Classes.ts"] = "declare function cn(...classes: string[]): string;\n" +
				"export const classes = cn('shopfront flex');\n"
			root := tailwindProject(test, row.files)
			isChanged := false
			settled := func() {
				if row.settled != nil {
					row.settled(test, root)
				}
			}
			assertNothingStaleAfter(test, root,
				[]rule.Entry{registeredRule(test, "better-tailwindcss/no-unknown-classes")},
				func(question string, path string, answer bool) {
					if isChanged || question != row.question || answer != row.answer ||
						path != filepath.Join(root, filepath.FromSlash(row.at)) {
						return
					}
					isChanged = true
					row.change(test, root)
				}, settled)
			if !isChanged {
				test.Fatal("nothing came or went during the load, so this shows nothing")
			}
		})
	}
}

func move(test *testing.T, root string, from string, to string) {
	test.Helper()
	if moveError := os.Rename(filepath.Join(root, from), filepath.Join(root, to)); moveError != nil {
		test.Error(moveError)
	}
}

// A project whose files don't change makes a key and replays its design-system findings, whatever its stylesheets
// are, a load that fails among them, and notices when what made it fail is mended. A key that can't be made costs
// every edit a full lint by those rules, and nothing says so. A run of cohere judges a failed load again even so,
// since its finding names the project's root and FindingsReuse.keep keeps none that does. No root is anchored here,
// so these are kept.
func TestAnUntouchedProjectReplaysItsDesignSystemFindings(test *testing.T) {
	test.Parallel()
	const declares = "@utility shopfront { color: red }\n"
	const imports = "@import \"tailwindcss\";\n@import \"./x.css\";\n"
	const importsUnderneath = "@import \"tailwindcss\";\n@import \"./x/y.css\";\n"
	const importsPackage = "@import \"tailwindcss\";\n@import \"card/a.css\";\n"
	must := func(test *testing.T, problem error) {
		test.Helper()
		if problem != nil {
			test.Fatal(problem)
		}
	}
	for name, row := range map[string]struct {
		files map[string]string
		// prepare is what files can't say of the project.
		prepare func(test *testing.T, root string)
		// says is in the finding of a load that fails, and mend makes that load work.
		says string
		mend func(test *testing.T, root string)
	}{
		"a sheet imported twice": {
			files: map[string]string{"app/globals.css": imports + "@import \"./x.css\";\n", "app/x.css": declares},
		},
		"a mapped sheet imported twice": {
			files: map[string]string{
				"tsconfig.json": strings.Replace(minimalConfiguration, "\"strict\"",
					"\"paths\": {\"@theme/*\": [\"./app/*\"]}, \"strict\"", 1),
				"app/globals.css": "@import \"tailwindcss\";\n@import \"@theme/x.css\";\n@import \"@theme/x.css\";\n",
				"app/x.css":       declares,
			},
		},
		"a sheet with a byte order mark": {
			files: map[string]string{"app/globals.css": imports, "app/x.css": "\ufeff" + declares},
		},
		"a package beside a folder of its name": {
			files: map[string]string{
				"app/globals.css": importsPackage, "card/a.css/readme.md": "text",
				"node_modules/card/package.json": "{}", "node_modules/card/a.css": declares,
			},
		},
		"a package beside a file of its name": {
			files: map[string]string{
				"app/globals.css": importsPackage, "card": "text",
				"node_modules/card/package.json": "{}", "node_modules/card/a.css": declares,
			},
		},
		"a missing sheet": {
			files: map[string]string{"app/globals.css": imports},
			says:  "no such file or directory",
			mend: func(test *testing.T, root string) {
				must(test, os.WriteFile(filepath.Join(root, "app", "x.css"), []byte(declares), 0o644))
			},
		},
		"a sheet that can't be read": {
			files: map[string]string{"app/globals.css": imports, "app/x.css": declares},
			prepare: func(test *testing.T, root string) {
				if os.Getuid() == 0 {
					test.Skip("the root account can read any file")
				}
				must(test, os.Chmod(filepath.Join(root, "app", "x.css"), 0))
			},
			says: "the file is there and can't be read",
			mend: func(test *testing.T, root string) {
				must(test, os.Chmod(filepath.Join(root, "app", "x.css"), 0o644))
			},
		},
		"a folder where a sheet should be": {
			files: map[string]string{"app/globals.css": imports, "app/x.css/kept": ""},
			says:  "is a directory",
			mend: func(test *testing.T, root string) {
				must(test, os.Remove(filepath.Join(root, "app", "x.css", "kept")))
				must(test, os.Remove(filepath.Join(root, "app", "x.css")))
				must(test, os.WriteFile(filepath.Join(root, "app", "x.css"), []byte(declares), 0o644))
			},
		},
		"a sheet linked to nothing": {
			files: map[string]string{"app/globals.css": imports},
			prepare: func(test *testing.T, root string) {
				must(test, os.Symlink(filepath.Join(root, "later.css"), filepath.Join(root, "app", "x.css")))
			},
			says: "no such file or directory",
			mend: func(test *testing.T, root string) {
				must(test, os.WriteFile(filepath.Join(root, "later.css"), []byte(declares), 0o644))
			},
		},
		"a sheet beneath a file": {
			files: map[string]string{"app/globals.css": importsUnderneath, "app/x": "text"},
			says:  "no such file or directory",
			mend: func(test *testing.T, root string) {
				must(test, os.Remove(filepath.Join(root, "app", "x")))
				must(test, os.Mkdir(filepath.Join(root, "app", "x"), 0o755))
				must(test, os.WriteFile(filepath.Join(root, "app", "x", "y.css"), []byte(declares), 0o644))
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if _, isWritten := row.files["tsconfig.json"]; !isWritten {
				row.files["tsconfig.json"] = minimalConfiguration
			}
			row.files["Classes.ts"] = "declare function cn(...classes: string[]): string;\n" +
				"export const classes = cn('shopfront flex');\n"
			root := tailwindProject(test, row.files)
			if row.prepare != nil {
				row.prepare(test, root)
			}
			rules := []rule.Entry{registeredRule(test, "better-tailwindcss/no-unknown-classes")}
			first, recorded := walkAndRecord(test, root, rules, nil)
			second, recorded := walkAndRecord(test, root, rules, recorded)
			if first.DesignSystemRerun != 0 || second.DesignSystemRerun != 0 || recorded.DesignSystem == nil {
				test.Errorf("nothing changed, and the design-system rules ran again on %d files, with a key: %t",
					second.DesignSystemRerun, recorded.DesignSystem != nil)
			}
			before := diagnosticKeys(first.Diagnostics)
			if got := diagnosticKeys(second.Diagnostics); !reflect.DeepEqual(got, before) {
				test.Errorf("the replay found %v, want %v", got, before)
			}
			found := strings.Join(before, "\n")
			if !strings.Contains(found, row.says) || (row.says == "") != (found == "") {
				test.Errorf("the first run found %q, want it to say %q", found, row.says)
			}
			if row.mend == nil {
				return
			}
			row.mend(test, root)
			mended, _ := walkAndRecord(test, root, rules, recorded)
			cold := plainWalk(test, root, rules)
			if len(cold.Diagnostics) != 0 {
				test.Fatalf("the mended project still has findings: %v", diagnosticKeys(cold.Diagnostics))
			}
			if len(mended.Diagnostics) != 0 {
				test.Errorf("the mend went unnoticed: %v", diagnosticKeys(mended.Diagnostics))
			}
		})
	}
}

// A sheet a failed load read is in what its failure rests on, so mending that sheet is noticed, rather than the failure
// replayed over it.
func TestAMendedSheetIsReadAgainAfterALoadThatFailed(test *testing.T) {
	test.Parallel()
	root := tailwindProject(test, map[string]string{
		"tsconfig.json":    minimalConfiguration,
		"app/globals.css":  "@import \"tailwindcss\";\n@import \"./imported.css\";\n",
		"app/imported.css": "@import \"./imported.css\";\n",
		"Classes.ts": "declare function cn(...classes: string[]): string;\n" +
			"export const classes = cn('flex');\n",
	})
	rules := []rule.Entry{registeredRule(test, "better-tailwindcss/no-unknown-classes")}
	failed, recorded := walkAndRecord(test, root, rules, nil)
	if writeError := os.WriteFile(filepath.Join(root, "app", "imported.css"), nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	cached, _ := walkAndRecord(test, root, rules, recorded)
	cold := diagnosticKeys(plainWalk(test, root, rules).Diagnostics)
	if reflect.DeepEqual(diagnosticKeys(failed.Diagnostics), cold) {
		test.Fatalf("the mend changed no finding, so a replay would show nothing: %v", cold)
	}
	if got := diagnosticKeys(cached.Diagnostics); !reflect.DeepEqual(got, cold) {
		test.Errorf("a stale replay:\n cached %v\n cold   %v", got, cold)
	}
}
