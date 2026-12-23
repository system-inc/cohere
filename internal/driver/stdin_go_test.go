package driver

import (
	goformat "go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goSaveFiles is a Go module whose value.go is on disk formatted, type-clean and unlike every buffer saved over it, so
// an answer computed from the disk rather than the buffer can never pass for one computed from the buffer.
var goSaveFiles = map[string]string{
	"go.mod":   "module example.com/probe\n\ngo 1.22\n",
	"value.go": "package probe\n\n// Value is on disk only.\nfunc Value() int { return 1 }\n",
}

// goLongLineBuffer holds a call past the long-line rule's limit of 120 columns, which the wrap breaks one argument
// per line, in a module that type-checks, as the wrap requires.
const goLongLineBuffer = "package probe\n\nfunc report(context string, description string, first int, second int, " +
	"third int) {\n}\n\nfunc Report() {\n\treport(\"context\", \"the description of what went wrong here, in a " +
	"sentence, a much much longer one than before\", 1, 2, 3333333333)\n}\n"

// goSave runs a save of buffer at name in root, with arguments or `--fix --format` when none are given, and returns
// stdout, stderr and the exit code. Every save is held to writing nothing: each file of goSaveFiles reads the same
// after it as before.
func goSave(test *testing.T, run inProcessRun, root string, name string, buffer string, arguments ...string) (
	string, string, int,
) {
	test.Helper()
	before := map[string]string{}
	for file := range goSaveFiles {
		before[file] = readForTest(test, filepath.Join(root, file))
	}
	// The path first, since the flag package stops at the first argument that is not a flag, so a case naming a path
	// beside it still names the save.
	commandLine := append([]string{"--stdin-filepath", name}, arguments...)
	if len(arguments) == 0 {
		commandLine = append(commandLine, "--fix", "--format")
	}
	saved, stderr, code := runCohereWithStdin(test, run, root, buffer, commandLine...)
	for file, contents := range before {
		if after := readForTest(test, filepath.Join(root, file)); after != contents {
			test.Fatalf("the save wrote %s:\n%s", file, after)
		}
	}
	return saved, stderr, code
}

// goGateWrites is what the gate, `cohere --fix --format <name>`, writes for buffer at name in root, which the save
// must answer byte for byte, or the editor and the gate disagree and every save leaves work for the next run.
func goGateWrites(test *testing.T, run inProcessRun, root string, name string, buffer string) string {
	test.Helper()
	writeTree(test, root, map[string]string{name: buffer})
	output, code := runCohereInProcessAs(test, run, root, "--fix", "--format", name)
	if code != 0 {
		test.Fatalf("the gate exited %d:\n%s", code, output)
	}
	return readForTest(test, filepath.Join(root, name))
}

// A Go save prints gofmt's output of the buffer, not of the file on disk, which it leaves as it was, and that output is
// what the gate writes for the same text. The disk's file differs from the buffer in its body and its comment, so an
// answer read from the disk, by any reader of the run, fails here.
func TestAGoSaveFormatsTheBufferNotTheFile(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	writeTree(test, root, goSaveFiles)
	buffer := "package probe\nfunc  Value( ) int {\n  return  2 }\n"
	want, formatError := goformat.Source([]byte(buffer))
	if formatError != nil {
		test.Fatal(formatError)
	}

	saved, stderr, code := goSave(test, withChildren, root, "value.go", buffer)
	if code != 0 || saved != string(want) {
		test.Fatalf("exit %d, want gofmt's output of the buffer:\n%s\ngot:\n%s\nstderr:\n%s", code, want, saved, stderr)
	}
	if written := goGateWrites(test, withChildren, root, "value.go", buffer); written != saved {
		test.Fatalf("the save and the gate disagree\n--- gate\n%s--- save\n%s", written, saved)
	}
}

// A Go save applies the fix a lone file can take, the long-line wrap, over a load of the buffer, and the gate
// writes the same.
func TestAGoSaveWrapsALongLine(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	writeTree(test, root, goSaveFiles)

	saved, stderr, code := goSave(test, withChildren, root, "value.go", goLongLineBuffer)
	wrapped := "\treport(\n\t\t\"context\",\n"
	if code != 0 || !strings.Contains(saved, wrapped) {
		test.Fatalf("exit %d, want the long call wrapped (%q) in:\n%s\nstderr:\n%s", code, wrapped, saved, stderr)
	}
	if written := goGateWrites(test, withChildren, root, "value.go", goLongLineBuffer); written != saved {
		test.Fatalf("the save and the gate disagree\n--- gate\n%s--- save\n%s", written, saved)
	}
}

// A rename spans every file that names what it renames, so a Go save never makes one: the names the naming rules ask
// to change come back as typed, and stderr names each rename, by its rule and both spellings, as left for a run over
// the module. The names stand where the disk's file holds other text, so a name spelled from the disk reads wrong.
func TestAGoSaveNamesARenameAndLeavesIt(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	writeTree(test, root, goSaveFiles)
	buffer := "package probe\n\nfunc parseURL() int { return 1 }\n\nfunc Value() int {\n\tmsg := parseURL()\n" +
		"\treturn msg\n}\n"

	saved, stderr, code := goSave(test, withChildren, root, "value.go", buffer)
	if code != 0 || saved != buffer {
		test.Fatalf("exit %d, want the buffer back with its names as typed:\n%s\nstderr:\n%s", code, saved, stderr)
	}
	for _, named := range []string{
		"value.go:3:6: left for a run over the module: `cohere-go/consistency-no-uppercase-initialism` asks " +
			"`parseURL` to be `parseUrl`",
		"value.go:6:2: left for a run over the module: `cohere-go/consistency-no-abbreviated-identifier` asks " +
			"`msg` to be `message`",
	} {
		if !strings.Contains(stderr, named) {
			test.Errorf("stderr does not name the rename %q:\n%s", named, stderr)
		}
	}
}

// The quiet answers of a Go save, each the buffer back as typed with exit 0, since a save is not where a file the run
// leaves alone is reported: a file git ignores, which says why on stderr in the words a run's footer uses (#08cv2mp); a
// file no package of the module holds, here one under testdata; and a buffer that does not parse.
func TestAGoSaveDeclinesWhatTheRunLeavesAlone(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	writeTree(test, root, goSaveFiles)
	writeTree(test, root, map[string]string{
		".gitignore":          "ignored.go\n",
		"ignored.go":          "package probe\n",
		"testdata/fixture.go": "package fixture\n",
	})
	// A repository, as the binary's fixture made one with git init, whose `.gitignore` decides ignored.go.
	markRepository(test, root)

	unformatted := "package probe\nfunc  Ignored( ) int { return 1 }\n"
	for _, testCase := range []struct {
		name   string
		buffer string
		says   string
	}{
		{name: "ignored.go", buffer: unformatted, says: "ignored by git (.gitignore:1)"},
		{name: "testdata/fixture.go", buffer: "package fixture\nfunc  Fixture( ) {}\n", says: "no package"},
		{name: "value.go", buffer: "package probe\n\nfunc Value( int {\n", says: "it does not parse"},
	} {
		saved, stderr, code := goSave(test, withChildren, root, testCase.name, testCase.buffer)
		if code != 0 || saved != testCase.buffer || !strings.Contains(stderr, testCase.says) {
			test.Errorf("%s: exit %d, want the buffer back unchanged and stderr saying %q:\n%s\nstderr:\n%s",
				testCase.name, code, testCase.says, saved, stderr)
		}
	}
	if after := readForTest(test, filepath.Join(root, "ignored.go")); after != "package probe\n" {
		test.Errorf("the save wrote the ignored file:\n%s", after)
	}
}

// A Go save answers what --fix writes, as a TypeScript one does, so without --fix, or with a path beside it, there is
// no question: refused on stderr, with nothing on stdout.
func TestAGoSaveNeedsFix(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	writeTree(test, root, goSaveFiles)
	for _, arguments := range [][]string{
		{"--format"},
		{"--fix", "--no-fix"},
		{"--fix", "--lint"},
		{"--fix", "other.go"},
	} {
		saved, stderr, code := goSave(test, withChildren, root, "value.go", "package probe\n", arguments...)
		if code == 0 || saved != "" || !strings.Contains(stderr, "--stdin-filepath answers what --fix writes") {
			test.Errorf("%v: exit %d, want the refusal on stderr and nothing on stdout:\n%s\nstderr:\n%s",
				arguments, code, saved, stderr)
		}
	}
}

// A save keeps what it checked in the findings cache under the buffer's bytes, never the disk's: here the buffer holds
// a self-assignment the file on disk does not, with the same imports, none, so only the file's bytes can key the two
// apart, and a check of the disk after the save reports nothing. Keyed by the disk's bytes, the save's entry would be
// restored by that check as the file's, a finding on a line the file on disk does not have.
func TestAGoSaveKeepsNothingUnderTheFileOnDisk(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	writeTree(test, root, goSaveFiles)
	buffer := "package probe\n\n// Value is the buffer's.\nfunc Value() int {\n\tvalue := 1\n\tvalue = value\n" +
		"\treturn value\n}\n"

	if saved, stderr, code := goSave(test, withChildren, root, "value.go", buffer); code != 0 || saved != buffer {
		test.Fatalf("exit %d, want the buffer back as typed:\n%s\nstderr:\n%s", code, saved, stderr)
	}
	if output, code := runCohereInProcessAs(test, withChildren, root, "--no-fix"); code != 0 ||
		strings.Contains(output, "assign") {
		test.Fatalf("a check of the file on disk after the save exited %d, want 0 and no self-assignment:\n%s",
			code, output)
	}
}

// A save judges its file generated by the buffer's marker, never the disk's, since it keeps what it found under the
// buffer's bytes and the next run over the file, once the editor writes it, answers from what was kept (#vam74sb). The
// buffer holds S1002, which staticcheck reports in no generated file. Deleting the marker and saving left plain runs
// clean over the finding for as long as the file stood, and adding one left them naming a finding the file no longer
// has, so each direction holds the plain run after the save to a run that reads no cache.
func TestAGoSaveJudgesTheBuffersGeneratedMarker(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	const marker = "// Code generated by hand. DO NOT EDIT.\n\n"
	const sound = "package probe\n\n// Ready is whether done.\nfunc Ready(done bool) bool {\n\treturn done\n}\n"
	found := strings.Replace(sound, "return done", "return done == true", 1)
	for _, testCase := range []struct {
		name   string
		disk   string
		buffer string
		named  bool
	}{
		{name: "no marker on either side", disk: sound, buffer: found, named: true},
		{name: "a marker the buffer takes away", disk: marker + sound, buffer: found, named: true},
		{name: "a marker the buffer adds", disk: sound, buffer: marker + found, named: false},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{"go.mod": goSaveFiles["go.mod"], "value.go": testCase.disk})
			saved, stderr, code := goSave(test, withChildren, root, "value.go", testCase.buffer)
			if code != 0 || saved != testCase.buffer {
				test.Fatalf("exit %d, want the buffer back as typed:\n%s\nstderr:\n%s", code, saved, stderr)
			}
			// As the editor writes what the save answered.
			writeTree(test, root, map[string]string{"value.go": saved})
			for _, run := range []struct {
				name      string
				arguments []string
			}{
				{name: "a plain run after the save", arguments: []string{"--no-fix"}},
				{name: "a run that reads no cache", arguments: []string{"--no-fix", "--no-cache"}},
			} {
				output, code := runCohereInProcessAs(test, withChildren, root, run.arguments...)
				named := strings.Contains(output, "S1002")
				if named != testCase.named || (code != 0) != testCase.named {
					test.Errorf("%s exited %d and named S1002 %t, want %t:\n%s", run.name, code, named, testCase.named,
						output)
				}
			}
		})
	}
}

// A save loads its file's package and what that imports, never a package that imports it: here b imports a and holds a
// type error, and a save of a's file with a long line comes back wrapped. A load of the whole module would find b's
// error and hold the wrap, as a run over the module does, and type-check every importer of the buffer again on each
// edit, for a save that judges one file.
func TestAGoSaveLoadsNoPackageThatImportsIt(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	writeTree(test, root, goSaveFiles)
	writeTree(test, root, map[string]string{
		"a/a.go": "package a\n",
		"b/b.go": "package b\n\nimport \"example.com/probe/a\"\n\nvar _ = a.Report\n\n// Broken is no int.\n" +
			"var Broken int = \"text\"\n",
	})
	buffer := strings.Replace(goLongLineBuffer, "package probe", "package a", 1)

	saved, stderr, code := goSave(test, withChildren, root, "a/a.go", buffer)
	wrapped := "\treport(\n\t\t\"context\",\n"
	if code != 0 || !strings.Contains(saved, wrapped) {
		test.Fatalf("exit %d, want the long call wrapped (%q), which only b's type error would hold, in:\n%s\n"+
			"stderr:\n%s", code, wrapped, saved, stderr)
	}
}

// A save writes no file by design, so the save's refusal decides before the root's check (#hwz114g): a file reached
// through a link outside the root is answered on stdout like any other, gofmt's text at exit 0, and never named as a
// file not written, which only a run that would write it can be short of. The file outside is the same after.
func TestAGoSaveThroughALinkOutsideTheRootAnswers(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	root, shared := filepath.Join(base, "project"), filepath.Join(base, "shared")
	writeTree(test, root, map[string]string{
		"go.work":   "go 1.24\n\nuse (\n\t.\n\t./shared/module\n)\n",
		"go.mod":    "module example.com/project\n\ngo 1.24\n",
		"inside.go": "package project\n\n// Count is how many there are.\nvar Count = 1\n",
	})
	unformatted := "package shared\n\n// Total is how many there are.\nvar  Total = 2\n"
	writeTree(test, shared, map[string]string{
		"module/go.mod":         "module example.com/shared\n\ngo 1.24\n",
		"module/unformatted.go": unformatted,
	})
	if linkError := os.Symlink(shared, filepath.Join(root, "shared")); linkError != nil {
		test.Fatal(linkError)
	}

	saved, stderr, code := runCohereWithStdin(test, withChildren, root, unformatted, "--stdin-filepath",
		"shared/module/unformatted.go", "--fix", "--format")
	formatted := "package shared\n\n// Total is how many there are.\nvar Total = 2\n"
	if code != 0 || saved != formatted {
		test.Fatalf("exit %d, want gofmt's text at exit 0:\n%s\ngot:\n%s\nstderr:\n%s", code, formatted, saved, stderr)
	}
	if strings.Contains(stderr, "not written") {
		test.Errorf("a save named a file not written, though it writes none:\n%s", stderr)
	}
	if outside := readForTest(test, filepath.Join(shared, "module", "unformatted.go")); outside != unformatted {
		test.Errorf("the file outside the root changed under a save:\n%s", outside)
	}
}

// A save writes what a run would write for its file once the rest of the workspace type-checks: a sound package beside
// one with a type error, which neither imports the other, wraps its long line on save, where a run over the
// workspace holds the wrap for the other package's error. The save is ahead of the gate there, never against it.
func TestAGoSaveWrapsBesideABrokenPackage(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	writeTree(test, root, goSaveFiles)
	writeTree(test, root, map[string]string{
		"a/a.go":           "package a\n",
		"broken/broken.go": "package broken\n\n// Broken is no int.\nvar Broken int = \"text\"\n",
	})
	buffer := strings.Replace(goLongLineBuffer, "package probe", "package a", 1)

	saved, stderr, code := goSave(test, withChildren, root, "a/a.go", buffer)
	wrapped := "\treport(\n\t\t\"context\",\n"
	if code != 0 || !strings.Contains(saved, wrapped) {
		test.Fatalf("exit %d, want the long call wrapped (%q) beside broken's type error, in:\n%s\nstderr:\n%s",
			code, wrapped, saved, stderr)
	}
}
