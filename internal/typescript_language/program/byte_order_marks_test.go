package program

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// wideText is text as a little endian UTF-16 file of it, for text of ASCII and U+4E00 alone, one unit each.
func wideText(text string) string {
	contents := "\xff\xfe"
	for _, character := range text {
		contents += string([]byte{byte(character), byte(character >> 8)})
	}
	return contents
}

// Every form of file reads the same, text and mark, from the disk, from a pack a run before wrote, and from one that
// was written over a second time. Only a UTF-16 file whose length would name it another form is read from the disk
// again.
func TestThePackServesEachFileWithItsMark(test *testing.T) {
	test.Parallel()
	const plain = "export const a = 1;\n"
	for _, testCase := range []struct {
		name, contents, text string
		mark                 rule.ByteOrderMark
		isRead               bool
	}{
		{name: "none", contents: plain, text: plain},
		{name: "empty", contents: "", text: ""},
		{name: "UTF-8", contents: rule.ByteOrderMarkText + plain, text: plain, mark: rule.ByteOrderMarkUtf8},
		{name: "a mark alone", contents: rule.ByteOrderMarkText, text: "", mark: rule.ByteOrderMarkUtf8},
		{
			name: "UTF-8, twice", contents: rule.ByteOrderMarkText + rule.ByteOrderMarkText + plain,
			text: rule.ByteOrderMarkText + plain, mark: rule.ByteOrderMarkUtf8,
		},
		{name: "UTF-16", contents: wideText(plain), text: plain, mark: rule.ByteOrderMarkUtf16},
		{
			// Six bytes of file and six of text.
			name: "UTF-16 as long as its text", contents: wideText("一一"), text: "一一",
			mark: rule.ByteOrderMarkUtf16, isRead: true,
		},
		{
			// Four bytes of file and one of text.
			name: "UTF-16 three bytes longer than its text", contents: wideText(";"), text: ";",
			mark: rule.ByteOrderMarkUtf16, isRead: true,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			cache, file := filepath.Join(directory, "cache"), filepath.Join(directory, "a.ts")
			// A pack of an empty file alone has nothing to map, so there is always another in it.
			beside := filepath.Join(directory, "beside.ts")
			for path, contents := range map[string]string{file: testCase.contents, beside: plain} {
				if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			for index, run := range []string{"the first", "the second", "the third"} {
				pack := openPackLater(test, cache, PathAnchor{})
				marks := &byteOrderMarks{}
				disk := pack.wrap(&byteOrderMarkFileSystem{FS: osvfs.FS(), marks: marks}, marks)
				text, ok := disk.ReadFile(tspath.RootedFilePath(file))
				if mark := marks.of(file); !ok || text != testCase.text || mark != testCase.mark {
					test.Errorf("%s run read %q behind %q, want %q behind %q",
						run, text, mark, testCase.text, testCase.mark)
				}
				if hits, _, damaged := pack.Counts(); hits == 1 != (index > 0 && !testCase.isRead) || damaged != 0 {
					test.Errorf("%s run was served %d files, %d damaged", run, hits, damaged)
				}
				disk.ReadFile(tspath.RootedFilePath(beside))
				if saveError := pack.Save(); saveError != nil {
					test.Fatal(saveError)
				}
			}
		})
	}
}

// openPackLater opens the pack in directory with its clock moved on, so a file the test just wrote is old enough to
// keep.
func openPackLater(test *testing.T, directory string, anchor PathAnchor) *ContentPack {
	test.Helper()
	pack, openError := OpenContentPack(directory, anchor)
	if openError != nil {
		test.Fatal(openError)
	}
	pack.clockNanoseconds += int64(1 << 40)
	return pack
}

// A pack written by a build that kept a marked file's text and no word of its mark serves no such file, so the first
// run over it reads the file and keeps it with its mark. A file without one is served from it as ever.
func TestAPackThatLostAMarkIsReadOnceMore(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	cache := filepath.Join(directory, "cache")
	const text = "export const a = 1;\n"
	files := map[string]string{
		filepath.Join(directory, "marked.ts"): rule.ByteOrderMarkText + text,
		filepath.Join(directory, "plain.ts"):  text,
	}
	older := openPackLater(test, cache, PathAnchor{})
	for file, contents := range files {
		if writeError := os.WriteFile(file, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		identity, _ := statIdentity(file)
		older.noteRead(file, identity, true, text)
	}
	if saveError := older.Save(); saveError != nil {
		test.Fatal(saveError)
	}
	for _, wantHits := range []int{1, 2} {
		pack := openPackLater(test, cache, PathAnchor{})
		marks := &byteOrderMarks{}
		disk := pack.wrap(&byteOrderMarkFileSystem{FS: osvfs.FS(), marks: marks}, marks)
		for file, contents := range files {
			read, _ := disk.ReadFile(tspath.RootedFilePath(file))
			wantMark := rule.ByteOrderMarkNone
			if strings.HasPrefix(contents, rule.ByteOrderMarkText) {
				wantMark = rule.ByteOrderMarkUtf8
			}
			if read != text || marks.of(file) != wantMark {
				test.Errorf("%s read %q behind %q, want %q", filepath.Base(file), read, marks.of(file), wantMark)
			}
		}
		if hits, _, _ := pack.Counts(); hits != wantHits {
			test.Errorf("%d files were served, want %d", hits, wantHits)
		}
		if saveError := pack.Save(); saveError != nil {
			test.Fatal(saveError)
		}
	}
}

// A file read again without its mark has none, and one the build was given in place of the disk's has its own.
func TestAMarkIsThatOfTheLastRead(test *testing.T) {
	test.Parallel()
	marks := &byteOrderMarks{}
	marks.note("/a.ts", rule.ByteOrderMarkUtf8)
	marks.note("/b.ts", rule.ByteOrderMarkUtf16)
	marks.note("/a.ts", rule.ByteOrderMarkNone)
	if marks.of("/a.ts") != rule.ByteOrderMarkNone || marks.of("/b.ts") != rule.ByteOrderMarkUtf16 {
		test.Errorf("the marks are %v", marks.byPath)
	}
	files := map[string]string{
		"/project/tsconfig.json": `{"compilerOptions":{"noEmit":true,"types":[]},"include":["*.ts"]}`,
		"/project/Disk.ts":       rule.ByteOrderMarkText + "export const a = 1;\n",
		"/project/Given.ts":      "export const b = 2;\n",
		"/project/Taken.ts":      rule.ByteOrderMarkText + "export const c = 3;\n",
	}
	graph, buildError := Build(Options{
		ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project",
		FileSystem: NewMemoryFileSystem(files),
		Overlay: map[string]string{
			"/project/Given.ts": rule.ByteOrderMarkText + "export const b = 2;\n",
			"/project/Taken.ts": "export const c = 3;\n",
		},
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	for _, asked := range []*Graph{graph, graph.overOneChecker(graph.Program)} {
		got := map[string]rule.ByteOrderMark{}
		for _, sourceFile := range asked.ProjectFiles() {
			got[filepath.Base(sourceFile.FileName().AsString())] = asked.ByteOrderMarkOf(sourceFile)
			if strings.Contains(sourceFile.Text(), rule.ByteOrderMarkText) {
				test.Errorf("%s holds its mark in its text", sourceFile.FileName())
			}
		}
		want := map[string]rule.ByteOrderMark{
			"Disk.ts": rule.ByteOrderMarkUtf8, "Given.ts": rule.ByteOrderMarkUtf8, "Taken.ts": rule.ByteOrderMarkNone,
		}
		if !reflect.DeepEqual(got, want) {
			test.Errorf("the marks are %v, want %v", got, want)
		}
	}
}

// A file with no mark is kept under the hash of its text alone, and one with a mark under another for each kind.
func TestTheMarkIsInAFilesKeyOnlyWhenItHasOne(test *testing.T) {
	test.Parallel()
	const text = "export const a = 1;\n"
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath("/a.ts"), PathKey: tspath.PathKey("/a.ts"),
	}, text, core.ScriptKindTS)
	if parsedContentHash(sourceFile, rule.ByteOrderMarkNone) != sha256.Sum256([]byte(text)) {
		test.Error("a file with no mark is not kept under the hash of its text")
	}
	keys := map[[sha256.Size]byte]bool{}
	for _, mark := range []rule.ByteOrderMark{
		rule.ByteOrderMarkNone, rule.ByteOrderMarkUtf8, rule.ByteOrderMarkUtf16,
	} {
		keys[parsedContentHash(sourceFile, mark)] = true
	}
	if len(keys) != 3 {
		test.Errorf("three kinds of mark have %d keys", len(keys))
	}
}

// A kept finding gives back the fixes its rule proposed, those of the mark and those of the text around it.
func TestAKeptFixOfTheMarkComesBackAsItWas(test *testing.T) {
	test.Parallel()
	fixes := []rule.Fix{
		rule.InsertByteOrderMark(), rule.RemoveByteOrderMark(),
		rule.ReplaceRange(core.NewTextRange(0, 0), rule.ByteOrderMarkText), rule.RemoveRange(core.NewTextRange(0, 3)),
	}
	if back := proposedFixes(cachedEdits(fixes)); !reflect.DeepEqual(back, fixes) {
		test.Errorf("came back as %+v, want %+v", back, fixes)
	}
}

// Only a path the compiler's reader would open by its name alone is opened here.
func TestAPathTheCompilersReaderRefusesIsLeftToIt(test *testing.T) {
	test.Parallel()
	for path, want := range map[string]bool{
		"/project/a.ts": true, "//server/share/a.ts": false, "/project/../a.ts": false, "a.ts": false, "/": false,
	} {
		if got := isPlainDiskPath(path); got != want {
			test.Errorf("%s is plain: %v, want %v", path, got, want)
		}
	}
}
