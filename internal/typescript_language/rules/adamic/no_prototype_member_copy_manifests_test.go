package adamic

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// copyManifestFiles is a program that loads an installed package three ways: direct, which its source imports; inner,
// which only direct's declarations import; and twice, installed for the program and again inside direct, at two
// versions, since the compiler loads one file for two copies of one version. unread is installed and no file of it is
// loaded.
var copyManifestFiles = map[string]string{
	"tsconfig.json": `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "ESNext",
		"moduleResolution": "bundler",
		"noEmit": true,
		"types": []
	},
	"files": ["Case.ts"]
}`,
	"Case.ts": "import type { Direct } from 'direct';\nimport type { Twice } from 'twice';\n" +
		"export type Held = [Direct, Twice];\n",
	"node_modules/direct/package.json": copyManifest("direct", "1.0.0", ""),
	"node_modules/direct/index.d.ts": "import type { Inner } from 'inner';\nimport type { Twice } from 'twice';\n" +
		"export interface Direct { inner: Inner; twice: Twice }\n",
	"node_modules/direct/node_modules/twice/package.json": copyManifest("twice", "2.0.0", ""),
	"node_modules/direct/node_modules/twice/index.d.ts":   "export interface Twice { second: string }\n",
	"node_modules/inner/package.json":                     copyManifest("inner", "1.0.0", ""),
	"node_modules/inner/index.d.ts":                       "export interface Inner { inner: string }\n",
	"node_modules/twice/package.json":                     copyManifest("twice", "1.0.0", ""),
	"node_modules/twice/index.d.ts":                       "export interface Twice { first: string }\n",
	"node_modules/unread/package.json":                    copyManifest("unread", "1.0.0", ""),
	"node_modules/unread/index.d.ts":                      "export interface Unread { unread: string }\n",
}

// copyManifest is the package.json of a package called name, depending on dependency where that isn't empty.
func copyManifest(name string, version string, dependency string) string {
	dependencies := ""
	if dependency != "" {
		dependencies = `"` + dependency + `": "1.0.0"`
	}
	return `{ "name": "` + name + `", "version": "` + version + `", "types": "index.d.ts", "dependencies": {` +
		dependencies + `} }`
}

// copyManifestReading is what one build of the program at root gives: the rule's fingerprint, the manifests' own part
// of it, and each installed package's directories, named from node_modules.
type copyManifestReading struct {
	rule        [sha256.Size]byte
	manifests   [sha256.Size]byte
	directories map[string][]string
}

func readCopyManifests(test *testing.T, root string) copyManifestReading {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	bound := rule.Bind(NoPrototypeMemberCopy, rule.Given[rule.NoOptions]{})
	view := rule.ViewProgramToFingerprint(graph.Program, func(string) string { return "" }, bound.Traits)
	directories := map[string][]string{}
	for name, each := range rule.InstalledPackageDirectories(view) {
		for _, directory := range each {
			_, below, _ := strings.Cut(directory, "/node_modules/")
			directories[name] = append(directories[name], below)
		}
	}
	return copyManifestReading{
		rule:        bound.ProgramFingerprint(view),
		manifests:   rule.InstalledPackageManifestsFingerprint(view),
		directories: directories,
	}
}

// TestTheCopyRuleRunsAgainWhenAnyManifestItMayReadChanges: adamic/no-prototype-member-copy reads the package.json of an
// installed package to say which packages it depends on (packageReach.dependencyClosure), and no import closure or
// shape holds one. So one more dependency in the manifest of any package the program loads a file of moves the rule's
// fingerprint, however the package came to be loaded, and one it loads nothing of moves nothing.
func TestTheCopyRuleRunsAgainWhenAnyManifestItMayReadChanges(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		directory string
		manifest  string
		holds     bool
	}{
		"a package the program imports": {
			directory: "direct",
			manifest:  copyManifest("direct", "1.0.0", "unread"),
		},
		"a package only another package imports": {
			directory: "inner",
			manifest:  copyManifest("inner", "1.0.0", "unread"),
		},
		"a package installed twice, the program's copy": {
			directory: "twice",
			manifest:  copyManifest("twice", "1.0.0", "unread"),
		},
		"a package installed twice, the other package's copy": {
			directory: "direct/node_modules/twice",
			manifest:  copyManifest("twice", "2.0.0", "unread"),
		},
		"a package no file of which is loaded": {
			directory: "unread",
			manifest:  copyManifest("unread", "1.0.0", "direct"),
			holds:     true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			write := func(name string, text string) {
				path := filepath.Join(root, filepath.FromSlash(name))
				if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
					test.Fatal(createDirectoryError)
				}
				if writeError := os.WriteFile(path, []byte(text), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			for name, text := range copyManifestFiles {
				write(name, text)
			}
			before := readCopyManifests(test, root)
			if again := readCopyManifests(test, root); !reflect.DeepEqual(again, before) {
				test.Fatal("two builds of one tree read differently, so a move below would prove nothing")
			}
			want := map[string][]string{
				"direct": {"direct"},
				"inner":  {"inner"},
				"twice":  {"direct/node_modules/twice", "twice"},
			}
			if !reflect.DeepEqual(before.directories, want) {
				test.Fatalf("the program loads installed packages from %v, want %v", before.directories, want)
			}

			write("node_modules/"+fixture.directory+"/package.json", fixture.manifest)
			after := readCopyManifests(test, root)
			if held := after.manifests == before.manifests; held != fixture.holds {
				test.Errorf("the manifests' fingerprint held still: %t, want %t", held, fixture.holds)
			}
			if held := after.rule == before.rule; held != fixture.holds {
				test.Errorf("the rule's fingerprint held still: %t, want %t", held, fixture.holds)
			}
		})
	}
}
