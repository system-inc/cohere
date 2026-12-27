package driver

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// ownedDiscovery discovers a repository's projects and decides their ownership, as a bare run does.
func ownedDiscovery(test *testing.T, root string) discovery {
	test.Helper()
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	var resolveOwnershipError error
	if found.Ownership, resolveOwnershipError = resolveOwnership(&found); resolveOwnershipError != nil {
		test.Fatal(resolveOwnershipError)
	}
	return found
}

// labels are the projects that run, by label.
func (found discovery) labels() []string {
	labels := []string{}
	for _, project := range found.Projects {
		labels = append(labels, projectLabel(project))
	}
	return labels
}

const ownershipOptions = `"compilerOptions":{"strict":true,"noEmit":true}`

// A solution root, `files: []` with references, is not run, and what it references is, whatever the
// tsconfig is named: Vite's template references tsconfig.app.json and tsconfig.node.json beside it. Two
// tsconfigs in one directory share its cache table, so the second runs with the cache off and formats
// nothing, the first formatting the directory. Control: the same root with a file of its own is a project.
func TestASolutionRootIsNotRunAndWhatItReferencesIs(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"tsconfig.json":               `{"files":[],"references":[{"path":"./tsconfig.app.json"},{"path":"./tsconfig.node.json"},{"path":"./packages/core"}]}`,
		"tsconfig.app.json":           `{` + ownershipOptions + `,"include":["src"]}`,
		"tsconfig.node.json":          `{` + ownershipOptions + `,"include":["vite.config.ts"]}`,
		"src/main.ts":                 "export const main = 1;\n",
		"vite.config.ts":              "export default {};\n",
		"packages/core/tsconfig.json": `{` + ownershipOptions + `,"include":["**/*.ts"]}`,
		"packages/core/index.ts":      "export const core = 1;\n",
	}
	found := ownedDiscovery(test, newRepository(test, files))
	if want := []string{
		"tsconfig.app.json",
		"tsconfig.node.json",
		"packages/core",
	}; !reflect.DeepEqual(found.labels(), want) {
		test.Fatalf("ran %v, want %v", found.labels(), want)
	}
	if !reflect.DeepEqual(found.Ownership.Solutions, []string{"."}) {
		test.Errorf("solutions %v, want the root", found.Ownership.Solutions)
	}
	if !found.Ownership.SharedDirectory["tsconfig.node.json"] || found.Ownership.SharedDirectory["tsconfig.app.json"] {
		test.Errorf(
			"the second tsconfig in the root should run with the cache off, and only it: %v",
			found.Ownership.SharedDirectory,
		)
	}
	root := found.Root
	if got := found.Ownership.Yields["tsconfig.node.json"].Directories; !reflect.DeepEqual(got, []string{root}) {
		test.Errorf("the second tsconfig in the root formats %v away, want the root itself", got)
	}
	if got := found.Ownership.Yields["tsconfig.app.json"].Directories; !reflect.DeepEqual(
		got,
		[]string{filepath.Join(root, "packages", "core")},
	) {
		test.Errorf("the root's first tsconfig leaves %v to others' format walks, want packages/core", got)
	}

	files["tsconfig.json"] = `{"files":["vite.config.ts"],"references":[{"path":"./packages/core"}]}`
	found = ownedDiscovery(test, newRepository(test, files))
	if len(found.Ownership.Solutions) != 0 || found.labels()[0] != "." {
		test.Fatalf(
			"a root with a file of its own was taken for a solution: ran %v, solutions %v",
			found.labels(),
			found.Ownership.Solutions,
		)
	}
}

// A root whose tsconfig covers only config files (TanStack Query's), and a repository with no root
// tsconfig at all (prisma's), each find every project below; one .gitignore ignores is not among them.
func TestNestedProjectsAreFoundUnderAnyRoot(test *testing.T) {
	test.Parallel()
	nested := map[string]string{
		".gitignore":                   "legacy/\n",
		"packages/query/tsconfig.json": `{` + ownershipOptions + `,"include":["src"]}`,
		"packages/query/src/index.ts":  "export const query = 1;\n",
		"packages/react/tsconfig.json": `{` + ownershipOptions + `,"include":["src"]}`,
		"packages/react/src/index.ts":  "export const react = 1;\n",
		"legacy/tsconfig.json":         `{` + ownershipOptions + `,"include":["**/*.ts"]}`,
		"legacy/old.ts":                "export const old = 1;\n",
	}
	configurationOnly := map[string]string{
		"tsconfig.json":    `{` + ownershipOptions + `,"include":["*.config.ts"]}`,
		"eslint.config.ts": "export default [];\n",
	}
	for name, extra := range map[string]map[string]string{
		"a config-only root": configurationOnly,
		"no root tsconfig":   nil,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{}
			for path, contents := range nested {
				files[path] = contents
			}
			for path, contents := range extra {
				files[path] = contents
			}
			found := ownedDiscovery(test, newRepository(test, files))
			want := []string{"packages/query", "packages/react"}
			if extra != nil {
				want = append([]string{"."}, want...)
			}
			if !reflect.DeepEqual(found.labels(), want) {
				test.Fatalf("ran %v, want %v", found.labels(), want)
			}
			for label, yield := range found.Ownership.Yields {
				if len(yield.Files) > 0 {
					test.Errorf("%s yields %v, though no file is included twice", label, yield.Files)
				}
			}
		})
	}
}

// A file two tsconfigs include belongs to the nearer, the deepest whose directory holds it, and the other
// yields it; a file under that directory the nearer one leaves out stays the outer one's. A tsconfig left
// with no file of its own is not run.
func TestAFileIncludedTwiceBelongsToTheNearerTsconfig(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"tsconfig.json":             `{` + ownershipOptions + `,"include":["**/*.ts"]}`,
		"index.ts":                  "export const index = 1;\n",
		"packages/a/tsconfig.json":  `{` + ownershipOptions + `,"include":["src"]}`,
		"packages/a/src/inner.ts":   "export const inner = 1;\n",
		"packages/a/scripts/run.ts": "export const run = 1;\n",
	})
	found := ownedDiscovery(test, root)
	if want := []string{".", "packages/a"}; !reflect.DeepEqual(found.labels(), want) {
		test.Fatalf("ran %v, want %v", found.labels(), want)
	}
	if got, want := found.Ownership.Yields["."].Files, []string{
		filepath.Join(root, "packages", "a", "src", "inner.ts"),
	}; !reflect.DeepEqual(got, want) {
		test.Fatalf(
			"the root yields %v, want %v: run.ts is outside packages/a's include, so it stays the root's",
			got,
			want,
		)
	}
	if yield, yields := found.Ownership.Yields["packages/a"]; yields {
		test.Errorf("the nearer tsconfig yields %+v, want nothing", yield)
	}

	// The outer tsconfig includes nothing the inner ones do not own.
	writeTree(test, root, map[string]string{"tsconfig.json": `{` + ownershipOptions + `,"include":["packages/a/src"]}`})
	if removeError := os.Remove(filepath.Join(root, "index.ts")); removeError != nil {
		test.Fatal(removeError)
	}
	found = ownedDiscovery(test, root)
	if want := []string{
		"packages/a",
	}; !reflect.DeepEqual(found.labels(), want) || !reflect.DeepEqual(found.Ownership.Yielding, []string{"."}) {
		test.Fatalf(
			"ran %v, yielding %v; want packages/a alone, the root yielding everything",
			found.labels(),
			found.Ownership.Yielding,
		)
	}
}

// Two sibling tsconfigs that include one shared directory: neither holds it, so it goes to the one whose
// directory shares the longest path with it, and on a tie to the first in discovery order.
func TestASharedFileNeitherHoldsGoesByPathThenOrder(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"apps/web/tsconfig.json": `{` + ownershipOptions + `,"include":["*.ts","../shared/*.ts"]}`,
		"apps/web/index.ts":      "export const web = 1;\n",
		"apps/shared/types.ts":   "export type Shared = number;\n",
		"tools/tsconfig.json":    `{` + ownershipOptions + `,"include":["*.ts","../apps/shared/*.ts"]}`,
		"tools/index.ts":         "export const tools = 1;\n",
		"apps/api/tsconfig.json": `{` + ownershipOptions + `,"include":["*.ts","../shared/*.ts"]}`,
		"apps/api/index.ts":      "export const api = 1;\n",
	})
	found := ownedDiscovery(test, root)
	shared := filepath.Join(root, "apps", "shared", "types.ts")
	for label, want := range map[string]bool{"apps/api": false, "apps/web": true, "tools": true} {
		yield := found.Ownership.Yields[label]
		if got := len(yield.Files) == 1 && yield.Files[0] == shared; got != want {
			test.Errorf("%s yields the shared file: %t, want %t (yields %v)", label, got, want, yield.Files)
		}
	}
}

// One TypeScript project is never read: nothing is shared, so a run there keeps its cost. Proved by a
// tsconfig that cannot be read leaving no trace; with a second project beside it, the same tsconfig is read
// and its failure leaves it running, for its own run to report.
func TestOneProjectIsNotRead(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{"tsconfig.json": `{not json`, "index.ts": "export const x = 1;\n"})
	found := ownedDiscovery(test, root)
	if !reflect.DeepEqual(found.labels(), []string{"."}) || len(found.Ownership.Yields) != 0 {
		test.Fatalf("one project changed: ran %v, yields %v", found.labels(), found.Ownership.Yields)
	}
	if mentionsReferences(filepath.Join(root, "tsconfig.json")) {
		test.Fatal("the byte search found references in a tsconfig without them")
	}
	writeTree(test, root, map[string]string{
		"packages/a/tsconfig.json": `{` + ownershipOptions + `}`,
		"packages/a/a.ts":          "export const a = 1;\n",
	})
	found = ownedDiscovery(test, root)
	if !reflect.DeepEqual(found.labels(), []string{".", "packages/a"}) {
		test.Fatalf("an unreadable tsconfig beside another project was dropped: ran %v", found.labels())
	}
}

// A named lint config is passed to every project's run made absolute, whichever way it was spelled, and
// nothing else in the arguments moves.
func TestChildArgumentsCarryTheLintConfigurationAbsolute(test *testing.T) {
	test.Parallel()
	for _, arguments := range [][]string{
		{"--no-fix", "--lint-configuration", "settings/Cohere.json", "--json"},
		{"--no-fix", "-lint-configuration=settings/Cohere.json", "--json"},
		{"--no-fix", "--lint-configuration=settings/Cohere.json", "--json"},
	} {
		got := childArguments(arguments, "/work/settings/Cohere.json", false)
		if want := []string{
			"--no-fix",
			"--json",
			"--lint-configuration",
			"/work/settings/Cohere.json",
		}; !reflect.DeepEqual(got, want) {
			test.Errorf("%v became %v, want %v", arguments, got, want)
		}
	}
	if got := childArguments([]string{"--no-fix"}, "", false); !reflect.DeepEqual(got, []string{"--no-fix"}) {
		test.Errorf("no lint config named changed the arguments: %v", got)
	}
}

// A tsconfig that cannot be read claims the files under its directory, so an enclosing tsconfig that
// includes them yields them rather than judging them in its own program, where their imports and options
// are not theirs (#0xg4y8w). A file outside it stays the enclosing one's, a readable tsconfig nested inside
// it keeps its own, and the unreadable one still runs, for its own run to fail naming why.
func TestAnUnreadableTsconfigClaimsTheFilesUnderIt(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"tsconfig.json":                  `{` + ownershipOptions + `,"include":["**/*.ts"]}`,
		"index.ts":                       "export const index = 1;\n",
		"wire/tsconfig.json":             `{"extends":"./missing/TypeScriptConfiguration.json"}`,
		"wire/source/a.ts":               "export const a = 1;\n",
		"wire/source/deep/b.ts":          "export const b = 1;\n",
		"wire/tools/inner/tsconfig.json": `{` + ownershipOptions + `,"include":["*.ts"]}`,
		"wire/tools/inner/c.ts":          "export const c = 1;\n",
	})
	found := ownedDiscovery(test, root)
	if want := []string{".", "wire", "wire/tools/inner"}; !reflect.DeepEqual(found.labels(), want) {
		test.Fatalf("ran %v, want %v: an unreadable tsconfig still runs, to fail naming why", found.labels(), want)
	}
	want := []string{
		filepath.Join(root, "wire", "source", "a.ts"),
		filepath.Join(root, "wire", "source", "deep", "b.ts"),
		filepath.Join(root, "wire", "tools", "inner", "c.ts"),
	}
	if got := found.Ownership.Yields["."].Files; !reflect.DeepEqual(got, want) {
		test.Fatalf("the root yields %v, want %v: index.ts stays the root's, everything under wire is not", got, want)
	}
	if got := found.Ownership.Unloaded; !reflect.DeepEqual(got, map[string]int{"wire": 2}) {
		test.Errorf(
			"unloaded %v, want wire claiming a.ts and b.ts, and c.ts left to the readable tsconfig nearer it",
			got,
		)
	}
	if yield := found.Ownership.Yields["wire/tools/inner"]; len(yield.Files) != 0 {
		test.Errorf("the readable tsconfig inside the unreadable one yields %v, want nothing", yield.Files)
	}
	var notes []string
	for _, note := range found.notes() {
		if strings.HasPrefix(note, "wire: its tsconfig did not load") {
			notes = append(notes, note)
		}
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "the 2 files under it") {
		test.Errorf("the notes do not say once what the unreadable tsconfig left unjudged: %v", found.notes())
	}
}
