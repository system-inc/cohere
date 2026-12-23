package driver

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// goIgnoreLinesSaid is each `ignore` line discovery accounts for in root, as `file:line pattern matched`.
func goIgnoreLinesSaid(test *testing.T, root string) []string {
	test.Helper()
	found, discoverError := discoverProjects(root, nil)
	if discoverError != nil {
		test.Fatal(discoverError)
	}
	var said []string
	for _, account := range found.goIgnoreLineAccounts() {
		if ignoreIsUnused(account) {
			test.Errorf("%s:%d is a finding, and go allows the line", account.shownFile, account.GoIgnoreLine)
		}
		said = append(said, account.shownFile+":"+strconv.Itoa(account.GoIgnoreLine)+" "+account.Pattern+" "+
			strconv.Itoa(account.Matched))
	}
	return said
}

// Every `ignore` line of every module the run checks is accounted for with the folders it names (#626rtme): one
// anchored at the module's root by its `./`, one that names a folder at any depth, one that names none, and one that
// names a folder nothing enters, as node_modules. A folder is counted where it starts and not again below, and never
// one of a module of its own or one go's walk leaves out for its name.
func TestEveryGoIgnoreLineSaysHowManyFoldersItNames(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"one module", map[string]string{
			"go.mod": "module example.com/one\n\ngo 1.25\n\nignore ./a/skip\n\nignore (\n\tgenerated\n\t./missing\n" +
				"\tnode_modules\n)\n",
			"one.go":                       "package one\n",
			"a/skip/skip.go":               "package skip\n",
			"b/skip/skip.go":               "package skip\n",
			"generated/one.go":             "package generated\n",
			"generated/generated/two.go":   "package generated\n",
			"b/generated/three.go":         "package generated\n",
			"testdata/generated/four.go":   "package generated\n",
			"other/go.mod":                 "module example.com/other\n\ngo 1.25\n",
			"other/generated/five.go":      "package generated\n",
			"node_modules/left/index.js":   "0;\n",
			"b/node_modules/left/index.js": "0;\n",
		}, []string{"go.mod:5 ./a/skip 1", "go.mod:8 generated 2", "go.mod:9 ./missing 0", "go.mod:10 node_modules 2"}},
		{"a workspace, whose unused module runs on its own", map[string]string{
			"go.work":          "go 1.25\n\nuse (\n\t./first\n\t./second\n)\n",
			"first/go.mod":     "module example.com/first\n\ngo 1.25\n\nignore ./skip\n",
			"first/skip/a.go":  "package skip\n",
			"second/go.mod":    "module example.com/second\n\ngo 1.25\n",
			"second/skip/b.go": "package skip\n",
			"third/go.mod":     "module example.com/third\n\ngo 1.25\nignore ./skip\n",
		}, []string{"first/go.mod:5 ./skip 1", "third/go.mod:4 ./skip 0"}},
		{"a submodule's module", map[string]string{
			"go.work":          "go 1.25\n\nuse (\n\t.\n\t./theirs\n)\n",
			"go.mod":           "module example.com/ours\n\ngo 1.25\n",
			"theirs/.git":      "gitdir: ../.git/modules/theirs\n",
			"theirs/go.mod":    "module example.com/theirs\n\ngo 1.25\n\nignore ./skip\n",
			"theirs/skip/a.go": "package skip\n",
		}, nil},
		{"a go.mod that doesn't parse", map[string]string{"go.mod": "module example.com/one\n\nignore (\n"}, nil},
	} {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			if said := goIgnoreLinesSaid(test, newRepository(test, each.files)); !slices.Equal(said, each.want) {
				test.Errorf("the lines are %q, want %q", said, each.want)
			}
		})
	}
}

// A run says the line under --verbose and on --json's summary, on a replayed run as on the first, and stays clean and
// exits 0 (#626rtme). The mistake below the folder is go's to leave out, and nothing in the footer names it.
func TestARunSaysTheGoIgnoreLineAndStaysClean(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := newRepository(test, map[string]string{
		"go.mod":         "module example.com/quiet\n\ngo 1.25\n\nignore ./skip\n",
		"quiet.go":       "// Package quiet is one.\npackage quiet\n",
		"skip/broken.go": "package skip\n\nfunc broken() int { return \"text\" }\n",
		".gitignore":     ".cache/\n",
	})
	want := `ignore: "./skip" in go.mod:5, matched 1 path: ` + goIgnoreLineReason
	for _, run := range []string{"first", "replayed"} {
		output, code := runCohereInProcessAs(test, withChildren, root, "--no-fix")
		if code != 0 || !strings.Contains(output, want) {
			test.Errorf("%s: exit %d, want 0 and %q:\n%s", run, code, want, output)
		}
	}
	output, code := runCohereInProcessAs(test, withChildren, root, "--no-fix", "--json")
	if code != 0 {
		test.Fatalf("exit %d under --json, want 0:\n%s", code, output)
	}
	var lines []ignoreAccount
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		var summary summaryJson
		if json.Unmarshal([]byte(line), &summary) != nil {
			continue
		}
		for _, account := range summary.IgnorePatterns {
			if account.GoIgnoreLine > 0 {
				lines = append(lines, account)
			}
		}
	}
	said := ignoreAccount{Pattern: "./skip", Reason: goIgnoreLineReason, File: filepath.Join(root, "go.mod"),
		Matched: 1, GoIgnoreLine: 5}
	if !slices.Equal(lines, []ignoreAccount{said}) {
		test.Errorf("--json says %+v, want %+v once:\n%s", lines, said, output)
	}
}
