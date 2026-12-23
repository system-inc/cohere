package go_language

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/edit/write_root"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/format"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_abbreviated_identifier"
)

// savingRules is the registry with the abbreviated-identifier rule, before it judges a package that declares name,
// calling save, once. Over the tree as the run found it that is before the rename is planned, and over a proven
// rewrite, which the naming rules judge before it is written, it is between the proof and the write, so save does what
// a person's save at that moment does.
func savingRules(name string, save func()) []rule.Rule {
	var once sync.Once
	naming := consistency_no_abbreviated_identifier.NewAnalyzer()
	judge := naming.Run
	naming.Run = func(pass *analysis.Pass) (any, error) {
		for _, file := range pass.Files {
			ast.Inspect(file, func(node ast.Node) bool {
				if identifier, isIdentifier := node.(*ast.Ident); isIdentifier && identifier.Name == name {
					once.Do(save)
				}
				return true
			})
		}
		return judge(pass)
	}
	registered := slices.Clone(rules.All())
	for index, each := range registered {
		if each.Name == consistency_no_abbreviated_identifier.Name {
			// Without its listener the rule runs as the analyzer it is given, not in the walk the rules share.
			registered[index].Analyzer, registered[index].Listener = naming, nil
		}
	}
	return registered
}

// runOverSaves runs a renaming run over the module at root, with registered in place of the registry, and returns the
// fix record, how many findings the abbreviated-identifier rule was left with, and what the run said.
func runOverSaves(
	test *testing.T, root string, registered []rule.Rule,
) (record contract.FixRecord, left int, said string) {
	test.Helper()
	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	exitCode := runIsolated(test, []string{"--contract", fmt.Sprint(contract.Version), "--root", root, "--no-cache"},
		&standardOutput, &standardError, registered, nil)
	if exitCode != exitClean && exitCode != exitFindings {
		test.Fatalf("exit %d, want %d or %d; stderr:\n%s", exitCode, exitClean, exitFindings, standardError.String())
	}
	for line := range strings.Lines(standardOutput.String()) {
		if strings.HasPrefix(line, `{"kind":"fix"`) {
			if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
				test.Fatalf("reading the fix record %s: %v", line, decodeError)
			}
		}
		if strings.HasPrefix(line, `{"kind":"finding"`) &&
			strings.Contains(line, consistency_no_abbreviated_identifier.Name) {
			left++
		}
	}
	return record, left, standardError.String()
}

// layPackage writes a module whose one package, internal/a, holds files, and returns its root and the package's
// directory.
func layPackage(test *testing.T, files map[string]string) (root string, directory string) {
	test.Helper()
	root = test.TempDir()
	directory = filepath.Join(root, "internal", "a")
	if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	writeTo(test, filepath.Join(root, "go.mod"), "module example.com/saved\n\ngo 1.21\n")
	for name, contents := range files {
		writeTo(test, filepath.Join(directory, name), contents)
	}
	return root, directory
}

func writeTo(test *testing.T, file string, contents string) {
	test.Helper()
	if writeError := os.WriteFile(file, []byte(contents), 0o644); writeError != nil {
		test.Error(writeError)
	}
}

func requireHolds(test *testing.T, file string, want string) {
	test.Helper()
	if held, readError := os.ReadFile(file); readError != nil || string(held) != want {
		test.Errorf("%s holds %q (%v), want %q", file, held, readError, want)
	}
}

// A line saved in a file while a rename of it is being proven is kept (#tryfbc4): the rename is refused by the name of
// the file that changed, its other file is left as it was, and the finding stands. The save lands in one of the two
// files the rename rewrites, after the proof and before the write. Without the comparison the save is written over and
// nothing is said.
func TestARenameKeepsALineSavedWhileItWasProven(test *testing.T) {
	test.Parallel()

	const declares = "// Package a is a.\npackage a\n\nvar srcName = \"x\"\n"
	const uses = "package a\n\n// Name is the name.\nfunc Name() string { return srcName }\n"
	const saved = uses + "\n// Mine is a line a person added while the run was on.\n"
	root, directory := layPackage(test, map[string]string{"declares.go": declares, "uses.go": uses})
	file := filepath.Join(directory, "uses.go")
	record, left, said := runOverSaves(test, root,
		savingRules("sourceName", func() { writeTo(test, file, saved) }))

	requireHolds(test, file, saved)
	requireHolds(test, filepath.Join(directory, "declares.go"), declares)
	if record.FilesRewritten != 0 || record.RefusalsByReason[refusedChanged] != 1 || left != 1 {
		test.Errorf("want nothing rewritten, one rename refused as %q and its finding left, got %+v and %d findings",
			refusedChanged, record, left)
	}
	if !strings.Contains(said, "srcName was not renamed to sourceName, "+refusedChanged) ||
		!strings.Contains(said, file+" changed while this run was on") {
		test.Errorf("want stderr to name the rename and the file that changed, got:\n%s", said)
	}
}

// The same run with nobody saving renames both files, so the refusal above is the save's and no other.
func TestARenameNobodySavesOverIsWritten(test *testing.T) {
	test.Parallel()

	root, directory := layPackage(test, map[string]string{
		"declares.go": "// Package a is a.\npackage a\n\nvar srcName = \"x\"\n",
		"uses.go":     "package a\n\n// Name is the name.\nfunc Name() string { return srcName }\n",
	})
	saves := 0
	record, left, said := runOverSaves(test, root, savingRules("sourceName", func() { saves++ }))
	if saves != 1 || record.FilesRewritten != 2 || record.FixesRefused != 0 || left != 0 {
		test.Fatalf("want both files rewritten, no finding left and the moment of the save reached once, got %d, %d "+
			"findings and %+v\n%s", saves, left, record, said)
	}
	requireHolds(test, filepath.Join(directory, "uses.go"),
		"package a\n\n// Name is the name.\nfunc Name() string { return sourceName }\n")
}

// A finding names a declaration by its place, and a file saved between the finding and the plan can hold another name
// there (#tryfbc4). That name is one nobody asked to rename: the rename is refused, and the save is kept. Without the
// comparison dayName, which stands where srcName stood, is renamed to sourceName.
func TestARenameIsRefusedWhereAnotherNameStandsNow(test *testing.T) {
	test.Parallel()

	const found = "// Package a is a.\npackage a\n\nvar srcName = \"x\"\n\n// Name is the name.\n" +
		"func Name() string { return srcName }\n"
	const saved = "// Package a is a.\npackage a\n\nvar dayName = \"x\"\n\n// Name is the name.\n" +
		"func Name() string { return dayName }\n"
	root, directory := layPackage(test, map[string]string{"a.go": found})
	file := filepath.Join(directory, "a.go")
	record, _, said := runOverSaves(test, root, savingRules("srcName", func() { writeTo(test, file, saved) }))

	requireHolds(test, file, saved)
	if record.FilesRewritten != 0 || record.RefusalsByReason[refusedChanged] != 1 {
		test.Errorf("want nothing rewritten and one rename refused as %q, got %+v", refusedChanged, record)
	}
	if !strings.Contains(said, file+" changed while this run was on") {
		test.Errorf("want stderr to name the file that changed, got:\n%s", said)
	}
}

// A rename refused since a file changed leaves the run holding the bytes it read, neither the rewrite a round put in
// their place nor the save: the findings that stand are at lines of those bytes, and so are the //cohere:ignore
// comments read beside them. A line saved above a comment would otherwise move it off the finding it excuses.
func TestARefusedRenameLeavesTheRunHoldingWhatItRead(test *testing.T) {
	test.Parallel()

	const found = "package a\n\nvar srcName = 1\n"
	const rewritten = "package a\n\nvar sourceName = 1\n"
	const saved = "// A line a person added.\n\n" + found
	_, directory := layPackage(test, map[string]string{"a.go": saved})
	file := filepath.Join(directory, "a.go")
	writeRoot, rootError := write_root.New(directory)
	if rootError != nil {
		test.Fatal(rootError)
	}
	pipeline := &pipeline{
		described:     &describedProject{contents: map[string][]byte{file: []byte(rewritten)}},
		writeRoot:     writeRoot,
		standardError: io.Discard,
		fix:           &heldFix{record: contract.FixRecord{RefusalsByReason: map[string]int{}}},
	}
	written, leftChanged := pipeline.writeRenamed(
		map[string]format.Rewrite{file: {From: []byte(found), To: []byte(rewritten)}},
		map[string][]byte{file: []byte(found)}, nil, nil, nil)
	if written || leftChanged {
		test.Fatalf("a rename of a file somebody saved was written %t, and left a file changed %t", written,
			leftChanged)
	}
	if held := string(pipeline.described.contents[file]); held != found {
		test.Errorf("the run holds %q, want what it read, %q", held, found)
	}
	requireHolds(test, file, saved)
}

// A rename is planned over the disk and judged by the bytes the run holds, so it is refused where a file was saved
// since the run read it (#2w1kt0r), and written where the save came after its proof. Either way the run judges the tree
// as it read it, says so whole, and finds no error that isn't there. Without the refusal the first save, which takes
// out a use of the name, leaves the run saying the old name is undefined on a line that is gone, and the second, which
// uses a file added beside it, that the new one is.
func TestASaveBesideARenameLeavesNoFalseFinding(test *testing.T) {
	test.Parallel()
	const before = "package a\n\n// Held is held.\nfunc Held() string { return held }\n\nvar held = \"z\"\n"
	const moved = "package a\n\n// Moved is moved.\nvar Moved = \"m\"\n"
	for name, row := range map[string]struct {
		// at is the name whose judgment the save comes before: srcName before the plan, sourceName after the proof.
		at      string
		saves   map[string]string
		renames bool
	}{
		"nobody saves": {at: "srcName", renames: true},
		"a use taken out before the plan": {
			at: "srcName", saves: map[string]string{
				"uses.go": "package a\n\n// Name is the name.\nfunc Name() string { return \"y\" }\n",
			},
		},
		"a file added before the plan, and used": {
			at: "srcName", saves: map[string]string{
				"moved.go": moved, "other.go": strings.Replace(before, "return held", "return held + Moved", 1),
			},
		},
		"a file added before the plan, and unused": {
			at: "srcName", saves: map[string]string{"moved.go": moved}, renames: true,
		},
		"another file saved after the proof": {
			at: "sourceName", saves: map[string]string{
				"other.go": strings.Replace(before, "return held", "return held + held", 1),
			}, renames: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root, directory := layPackage(test, map[string]string{
				"declares.go": "// Package a is a.\npackage a\n\nvar srcName = \"x\"\n",
				"uses.go":     "package a\n\n// Name is the name.\nfunc Name() string { return srcName }\n",
				"other.go":    before,
			})
			saved := false
			registered := savingRules(row.at, func() {
				saved = true
				for file, contents := range row.saves {
					writeTo(test, filepath.Join(directory, file), contents)
				}
			})
			pipeline, stream, said, _ := runOverExiting(test, root, registered, nil, "--no-cache")
			if !saved || pipeline.renamed != row.renames {
				test.Fatalf(
					"saved %t and renamed %t, want a save and renamed %t:\n%s",
					saved,
					pipeline.renamed,
					row.renames,
					said,
				)
			}
			if strings.Contains(stream, `"source":"compiler"`) || !strings.Contains(stream, `"complete":true`) {
				test.Errorf("want no compile error and a whole run, got\n%s", stream)
			}
			if refused := strings.Contains(said, "changed while this run was on"); refused == row.renames {
				test.Errorf("the run renamed %t and said a file changed %t:\n%s", row.renames, refused, said)
			}
			for file, contents := range row.saves {
				requireHolds(test, filepath.Join(directory, file), contents)
			}
		})
	}
}

// A rename left half written is judged as the disk holds it (#2w1kt0r): one file has the new name and the other the
// old, so the run loads the tree again and says what doesn't compile. Judged from the load before, an extra build would
// check the new bytes and keep what it found under the digest of the old.
func TestARenameLeftHalfWrittenIsLoadedAgain(test *testing.T) {
	test.Parallel()
	root, _ := layPackage(test, map[string]string{
		"declares.go": "// Package a is a.\npackage a\n\nvar srcName = \"x\"\n",
		"uses.go":     "package a\n\n// Name is the name.\nfunc Name() string { return srcName }\n",
	})
	pipeline, stream, said, _ := runOverExiting(test, root, rules.All(), func(pipeline *pipeline) {
		pipeline.writesRenamed = func(_ write_root.WriteRoot, rewrites map[string]format.Rewrite) ([]string, error) {
			for file, rewrite := range rewrites {
				if filepath.Base(file) == "declares.go" {
					writeTo(test, file, string(rewrite.To))
					return []string{file}, errors.New("the disk is full")
				}
			}
			return nil, errors.New("the set holds no declares.go")
		}
	}, "--no-cache")
	if pipeline.renamed || !strings.Contains(said, "half renamed") {
		test.Fatalf("want the rename refused and left half written, renamed %t:\n%s", pipeline.renamed, said)
	}
	if !strings.Contains(stream, "undefined: srcName") || !strings.Contains(stream, `"complete":false`) {
		test.Errorf("want the run to say the half-written tree doesn't compile, got\n%s", stream)
	}
}
