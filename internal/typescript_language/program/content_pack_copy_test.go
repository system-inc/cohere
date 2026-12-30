//go:build darwin || linux

package program

import (
	"bytes"
	"hash/crc32"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// packText is the text of the fixture's file of that name, a line said over so its bytes outweigh an edit's.
func packText(name string) string { return strings.Repeat("export const "+name+" = 1;\n", 50) }

// newPackOriginal is a project of three files whose pack a run has written and a second was served from. The pack holds
// an earlier text of one of them too, as a project's own does once a file was edited.
func newPackOriginal(test *testing.T) *packFixture {
	test.Helper()
	original := newPackFixture(test)
	for _, name := range []string{"a.ts", "b.ts", "c.ts"} {
		original.write(name, "export const early = 0;\n")
	}
	original.write("a.ts", packText("a"))
	original.write("b.ts", packText("b"))
	original.runLater("a.ts", "b.ts", "c.ts")
	for _, name := range []string{"a", "b", "c"} {
		original.write(name+".ts", packText(name))
	}
	original.runLater("a.ts", "b.ts", "c.ts")
	if _, hits, _, _ := original.runLater("a.ts", "b.ts", "c.ts"); hits != 3 {
		test.Fatalf("the original's second run was served %d of 3 files, so its pack proves nothing", hits)
	}
	return original
}

// copied is the fixture's project and its cache in a folder of their own, as a worktree made with its main checkout's
// cache has them: the same bytes, under other stats.
func (fixture *packFixture) copied() *packFixture {
	fixture.test.Helper()
	root := filepath.Join(fixture.test.TempDir(), "copy")
	if copyError := os.CopyFS(root, os.DirFS(filepath.Dir(fixture.files))); copyError != nil {
		fixture.test.Fatal(copyError)
	}
	return &packFixture{test: fixture.test, files: filepath.Join(root, "files"), cache: filepath.Join(root, "cache")}
}

// runLater is run with the pack's clock moved on, so a file the test just wrote is old enough to keep.
func (fixture *packFixture) runLater(names ...string) (map[string]string, int, int, int) {
	fixture.test.Helper()
	pack, openError := OpenContentPack(fixture.cache, fixture.anchor())
	if openError != nil {
		fixture.test.Fatal(openError)
	}
	pack.clockNanoseconds += int64(1 << 40)
	disk := pack.wrap(osvfs.FS(), nil)
	read := map[string]string{}
	for _, name := range names {
		read[name], _ = disk.ReadFile(tspath.RootedFilePath(fixture.path(name)))
	}
	if saveError := pack.Save(); saveError != nil {
		fixture.test.Fatal(saveError)
	}
	hits, misses, damaged := pack.Counts()
	return read, hits, misses, damaged
}

// data is the data file's name and its bytes.
func (fixture *packFixture) data() (string, []byte) {
	fixture.test.Helper()
	file := fixture.dataFile()
	contents, readError := os.ReadFile(file)
	if readError != nil {
		fixture.test.Fatal(readError)
	}
	return filepath.Base(file), contents
}

// A copied project's first run reads every file from disk, since each has another stat, and leaves the data file as it
// was, so a clone of it goes on sharing its original's blocks (#zvyhsr5). The run after it is served every file.
func TestACopiedProjectsFirstRunLeavesTheDataFileAsItWas(test *testing.T) {
	test.Parallel()
	original := newPackOriginal(test)
	name, contents := original.data()
	clone := original.copied()
	if _, hits, misses, _ := clone.runLater("a.ts", "b.ts", "c.ts"); hits != 0 || misses != 3 {
		test.Fatalf("the copy's first run was served %d and read %d, want 0 and 3", hits, misses)
	}
	if after, now := clone.data(); after != name || !bytes.Equal(now, contents) {
		test.Errorf("the data file was %s of %d bytes and is %s of %d", name, len(contents), after, len(now))
	}
	read, hits, _, damaged := clone.runLater("a.ts", "b.ts", "c.ts")
	if hits != 3 || damaged != 0 {
		test.Errorf("the copy's second run was served %d files and found %d damaged, want 3 and 0", hits, damaged)
	}
	for _, file := range []string{"a", "b", "c"} {
		if read[file+".ts"] != packText(file) {
			test.Errorf("%s.ts was served as %q", file, read[file+".ts"])
		}
	}
}

// An edit in a copied project adds its own bytes to the end of the data file and nothing else, and every run reads it
// as the disk holds it, the original's too.
func TestAnEditInACopiedProjectAppendsItsOwnBytesAlone(test *testing.T) {
	test.Parallel()
	original := newPackOriginal(test)
	name, contents := original.data()
	clone := original.copied()
	const edited = "export const b = 2;\n"
	clone.write("b.ts", edited)
	for _, wantHits := range []int{0, 3} {
		read, hits, _, _ := clone.runLater("a.ts", "b.ts", "c.ts")
		if read["b.ts"] != edited || read["a.ts"] != packText("a") || hits != wantHits {
			test.Errorf("a run was served %d files, want %d, and read b.ts as %q", hits, wantHits, read["b.ts"])
		}
	}
	if after, now := clone.data(); after != name || string(now) != string(contents)+edited {
		test.Errorf("the data file was %s of %d bytes and is %s of %d, want the edit's %d more", name, len(contents),
			after, len(now), len(edited))
	}
	if read, hits, _, _ := original.runLater("a.ts", "b.ts", "c.ts"); hits != 3 || read["b.ts"] != packText("b") {
		test.Errorf("the original was served %d files, want 3, and read b.ts as %q", hits, read["b.ts"])
	}
}

// Every file is told held or not wherever it lies in the data file: past more than one reading's worth of others,
// larger than one reading, beside one that differs in its first byte alone or its last, and empty.
func TestAFilesBytesAreFoundWhereverTheyLie(test *testing.T) {
	test.Parallel()
	const large = 3<<20 + 7
	texts := map[string]string{
		"a.ts": strings.Repeat("a", large), "b.ts": "", "c.ts": strings.Repeat("c", 100),
		"d.ts": strings.Repeat("d", large), "e.ts": strings.Repeat("e", 100), "f.ts": strings.Repeat("f", large),
	}
	original := newPackFixture(test)
	names := []string{}
	for name, text := range texts {
		original.write(name, text)
		names = append(names, name)
	}
	original.runLater(names...)
	_, contents := original.data()
	for name, row := range map[string]struct {
		read   []string
		edited map[string]string
		grows  int
	}{
		"all of them":              {read: names},
		"the small ones":           {read: []string{"c.ts", "e.ts", "b.ts"}},
		"one's first byte differs": {names, map[string]string{"d.ts": "x" + texts["d.ts"][1:]}, large},
		"one's last byte differs":  {names, map[string]string{"d.ts": texts["d.ts"][1:] + "x"}, large},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			copied := (&packFixture{test: test, files: original.files, cache: original.cache}).copied()
			want := maps.Clone(texts)
			for edited, text := range row.edited {
				copied.write(edited, text)
				want[edited] = text
			}
			// A pack of which a run read less than half is written anew, so half is served from another run.
			pack := openPackLater(test, copied.cache, copied.anchor())
			for _, file := range names {
				pack.used[copied.path(file)] = true
			}
			disk := pack.wrap(osvfs.FS(), nil)
			for _, file := range row.read {
				disk.ReadFile(tspath.RootedFilePath(copied.path(file)))
			}
			if saveError := pack.Save(); saveError != nil {
				test.Fatal(saveError)
			}
			if _, now := copied.data(); len(now) != len(contents)+row.grows || !bytes.HasPrefix(now, contents) {
				test.Errorf("the data file went from %d bytes to %d, want %d more", len(contents), len(now), row.grows)
			}
			read, _, _, _ := copied.runLater(names...)
			if !maps.Equal(read, want) {
				test.Error("the next run read other texts than the disk holds")
			}
			if _, hits, _, _ := copied.runLater(names...); hits != len(names) {
				test.Errorf("the run after that was served %d files, want %d", hits, len(names))
			}
		})
	}
}

// A data file cut short holds nothing past the cut, though an entry there has the very bytes that are left before it:
// the reading ends at the first file it can't read whole. What lies before the cut is held as ever, past an entry that
// lies inside another too, as only a damaged index has one.
func TestADataFileCutShortHoldsNothingPastTheCut(test *testing.T) {
	test.Parallel()
	dataFile := filepath.Join(test.TempDir(), "contents-cut.pack")
	if writeError := os.WriteFile(dataFile, []byte("firstlaterxxxxx"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	entries, read := map[string]contentPackEntry{}, map[string]readContent{}
	for path, row := range map[string]struct {
		offset   int64
		contents string
	}{
		"before":         {0, "first"},
		"inside another": {2, "rst"},
		"right after it": {5, "later"},
		"across":         {10, "xxxxxxxxxx"},
		"past":           {22, "x"},
	} {
		entries[path] = contentPackEntry{offset: row.offset, length: int64(len(row.contents))}
		read[path] = readContent{addedContent: addedContent{contents: row.contents}}
	}
	markHeld(dataFile, entries, read)
	for path, added := range read {
		if want := path == "before" || path == "right after it"; added.isHeld != want {
			test.Errorf("the file that lies %s is held: %t, want %t", path, added.isHeld, want)
		}
	}
}

// A file with other bytes of the same length and the same checksum is a changed file: the bytes decide.
func TestAFileWithItsEntrysChecksumAndOtherBytesIsWrittenAnew(test *testing.T) {
	test.Parallel()
	first, second := sameChecksum(test)
	fixture := newPackFixture(test)
	fixture.write("a.ts", first)
	fixture.runLater("a.ts")
	fixture.write("a.ts", second)
	for _, run := range []string{"the first", "the second"} {
		if read, _, _, _ := fixture.runLater("a.ts"); read["a.ts"] != second {
			test.Errorf("%s run over the changed file read %q, want %q", run, read["a.ts"], second)
		}
	}
}

// sameChecksum is two texts of one length with one CRC-32C.
func sameChecksum(test *testing.T) (string, string) {
	test.Helper()
	seen := map[uint32]string{}
	for number := range 2_000_000 {
		text := "export const a = " + strconv.Itoa(10_000_000+number*37) + ";\n"
		checksum := crc32.Checksum([]byte(text), castagnoli)
		if other, isSeen := seen[checksum]; isSeen {
			return other, text
		}
		seen[checksum] = text
	}
	test.Skip("no two texts tried have one checksum")
	return "", ""
}

// A copied file saved again as UTF-16 has the text its entry holds, so nothing is written, and it is served behind its
// new mark, which only its size tells.
func TestACopiedFileSavedInAnotherEncodingIsServedBehindItsMark(test *testing.T) {
	test.Parallel()
	original := newPackOriginal(test)
	_, contents := original.data()
	clone := original.copied()
	clone.write("a.ts", wideText(packText("a")))
	for _, wantHits := range []int{0, 1} {
		pack := openPackLater(test, clone.cache, clone.anchor())
		marks := &byteOrderMarks{}
		disk := pack.wrap(&byteOrderMarkFileSystem{FS: osvfs.FS(), marks: marks}, marks)
		text, _ := disk.ReadFile(tspath.RootedFilePath(clone.path("a.ts")))
		mark := marks.of(clone.path("a.ts"))
		if hits, _, _ := pack.Counts(); text != packText("a") || mark != rule.ByteOrderMarkUtf16 || hits != wantHits {
			test.Errorf("a run was served %d files, want %d, and read %q behind %q", hits, wantHits, text, mark)
		}
		disk.ReadFile(tspath.RootedFilePath(clone.path("b.ts")))
		if saveError := pack.Save(); saveError != nil {
			test.Fatal(saveError)
		}
	}
	if _, now := clone.data(); !bytes.Equal(now, contents) {
		test.Errorf("the data file was %d bytes and is %d", len(contents), len(now))
	}
}

// A copy of a damaged pack keeps the entries whose bytes are whole and writes the damaged one's anew, whether its bytes
// changed before the run began or its data file was cut short or deleted while the run had it mapped.
func TestACopyOfADamagedPackWritesTheDamagedFileAnew(test *testing.T) {
	test.Parallel()
	// The bytes of all three lie on several pages of any machine, so a cut leaves some mapped and some not.
	big := func(name string) string { return strings.Repeat(packText(name), 100) }
	names := []string{"a.ts", "b.ts", "c.ts"}
	for name, damage := range map[string]func(test *testing.T, clone *packFixture) *ContentPack{
		"a byte flipped before the run": func(test *testing.T, clone *packFixture) *ContentPack {
			_, contents := clone.data()
			contents[3] ^= 0xff
			if writeError := os.WriteFile(clone.dataFile(), contents, 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			return openPackLater(test, clone.cache, clone.anchor())
		},
		"deleted under the run": func(test *testing.T, clone *packFixture) *ContentPack {
			pack := openPackLater(test, clone.cache, clone.anchor())
			if removeError := os.Remove(clone.dataFile()); removeError != nil {
				test.Fatal(removeError)
			}
			return pack
		},
		"cut short under the run": func(test *testing.T, clone *packFixture) *ContentPack {
			pack := openPackLater(test, clone.cache, clone.anchor())
			_, contents := clone.data()
			if truncateError := os.Truncate(clone.dataFile(), int64(len(contents)/2)); truncateError != nil {
				test.Fatal(truncateError)
			}
			return pack
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			original := newPackFixture(test)
			for _, file := range names {
				original.write(file, big(file[:1]))
			}
			original.runLater(names...)
			clone := original.copied()
			pack := damage(test, clone)
			disk := pack.wrap(osvfs.FS(), nil)
			for _, file := range names {
				disk.ReadFile(tspath.RootedFilePath(clone.path(file)))
			}
			if saveError := pack.Save(); saveError != nil {
				test.Fatal(saveError)
			}
			for run := range 2 {
				read, hits, _, damaged := clone.runLater(names...)
				for _, file := range names {
					if read[file] != big(file[:1]) {
						test.Errorf("%s was read as %d other bytes", file, len(read[file]))
					}
				}
				if hits != 3 || damaged != 0 {
					test.Errorf("run %d was served %d files and found %d damaged, want 3 and 0", run, hits, damaged)
				}
			}
		})
	}
}

// A pack written anew for one damaged file holds what the run was served from the old one beside it, so the next run is
// served every file.
func TestAPackWrittenAnewServesWhatTheOldOneDid(test *testing.T) {
	test.Parallel()
	fixture := newPackOriginal(test)
	name, contents := fixture.data()
	contents[bytes.Index(contents, []byte(packText("b")))] ^= 0xff
	if writeError := os.WriteFile(fixture.dataFile(), contents, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if _, hits, _, damaged := fixture.runLater("a.ts", "b.ts", "c.ts"); hits != 2 || damaged != 1 {
		test.Fatalf("the run was served %d files and found %d damaged, want 2 and 1", hits, damaged)
	}
	if after, _ := fixture.data(); after == name {
		test.Fatal("the pack was not written anew, so this proves nothing")
	}
	read, hits, _, _ := fixture.runLater("a.ts", "b.ts", "c.ts")
	if hits != 3 || read["a.ts"] != packText("a") || read["b.ts"] != packText("b") {
		test.Errorf("the next run was served %d files, want 3", hits)
	}
}

// A run that saves after another has written the pack anew leaves a pack that serves every file, though the data file
// it was opened over is gone and the index names another.
func TestARunBesideOneThatWritesThePackAnewLeavesItSound(test *testing.T) {
	test.Parallel()
	fixture := newPackOriginal(test)
	names := []string{"a.ts", "b.ts", "c.ts"}
	for _, name := range []string{"a", "b"} {
		// The same text under another stat, as a checkout leaves it.
		fixture.write(name+".ts", packText(name))
	}
	slow := openPackLater(test, fixture.cache, fixture.anchor())
	disk := slow.wrap(osvfs.FS(), nil)
	for _, name := range names {
		disk.ReadFile(tspath.RootedFilePath(fixture.path(name)))
	}
	older, _ := fixture.data()
	quick := openPackLater(test, fixture.cache, fixture.anchor())
	quick.wrap(osvfs.FS(), nil).ReadFile(tspath.RootedFilePath(fixture.path("c.ts")))
	// A damaged entry is what has a run write the pack anew whatever it holds.
	quick.damaged++
	if saveError := quick.Save(); saveError != nil {
		test.Fatal(saveError)
	}
	if now, _ := fixture.data(); now == older {
		test.Fatal("the other run wrote no new data file, so this proves nothing")
	}
	if saveError := slow.Save(); saveError != nil {
		test.Fatal(saveError)
	}
	read, hits, _, damaged := fixture.runLater(names...)
	if hits != 3 || damaged != 0 || read["a.ts"] != packText("a") {
		test.Errorf("the next run was served %d files and found %d damaged, want 3 and 0", hits, damaged)
	}
}

// A pack written anew holds each file the run was served once, by however many spellings of the root it was asked for.
func TestAPackWrittenAnewHoldsAFileOfTwoSpellingsOnce(test *testing.T) {
	test.Parallel()
	fixture := newPackOriginal(test)
	link := filepath.Join(test.TempDir(), "link")
	if linkError := os.Symlink(fixture.files, link); linkError != nil {
		test.Fatal(linkError)
	}
	pack := openPackLater(test, fixture.cache, NewPathAnchor(link))
	disk := pack.wrap(osvfs.FS(), nil)
	want := 0
	for _, name := range []string{"a.ts", "b.ts", "c.ts"} {
		text, _ := disk.ReadFile(tspath.RootedFilePath(filepath.Join(link, name)))
		want += len(text)
		disk.ReadFile(tspath.RootedFilePath(pack.anchor.Resolved() + "/" + name))
	}
	if hits, _, _ := pack.Counts(); hits != 6 {
		test.Fatalf("the run was served %d files, want each by both spellings, so this proves nothing", hits)
	}
	// A damaged entry is what has a run write the pack anew whatever it holds.
	pack.damaged++
	if saveError := pack.Save(); saveError != nil {
		test.Fatal(saveError)
	}
	if _, contents := fixture.data(); len(contents) != want {
		test.Errorf("the new data file is %d bytes, want the files' %d", len(contents), want)
	}
	if _, hits, _, _ := fixture.runLater("a.ts", "b.ts", "c.ts"); hits != 3 {
		test.Errorf("the next run was served %d files, want 3", hits)
	}
}

// A project moved whole keeps its files' stats, so its next run is served every one, and one reached by a link to its
// root is served what a run by its real path kept.
func TestAMovedProjectAndOneReachedByALinkAreServedFromThePack(test *testing.T) {
	test.Parallel()
	original := newPackOriginal(test)
	root := filepath.Dir(original.files)
	link := filepath.Join(test.TempDir(), "link")
	if linkError := os.Symlink(root, link); linkError != nil {
		test.Fatal(linkError)
	}
	linked := &packFixture{test: test, files: filepath.Join(link, "files"), cache: filepath.Join(link, "cache")}
	if _, hits, _, _ := linked.runLater("a.ts", "b.ts", "c.ts"); hits != 3 {
		test.Errorf("a run by the link was served %d files, want 3", hits)
	}
	away := filepath.Join(test.TempDir(), "away")
	if renameError := os.Rename(root, away); renameError != nil {
		test.Fatal(renameError)
	}
	moved := &packFixture{test: test, files: filepath.Join(away, "files"), cache: filepath.Join(away, "cache")}
	if read, hits, _, _ := moved.runLater("a.ts", "b.ts", "c.ts"); hits != 3 || read["a.ts"] != packText("a") {
		test.Errorf("a run of the moved project was served %d files, want 3", hits)
	}
}

// One file read by two spellings of the root in one run, and written in between, answers for each reading with its own
// stat, never the second's for the first's text, and what is kept is one of the two whole.
func TestTwoSpellingsOfOneFileEachKeepTheirOwnStat(test *testing.T) {
	test.Parallel()
	original := newPackOriginal(test)
	link := filepath.Join(test.TempDir(), "link")
	if linkError := os.Symlink(original.files, link); linkError != nil {
		test.Fatal(linkError)
	}
	pack := openPackLater(test, original.cache, NewPathAnchor(link))
	disk := pack.wrap(osvfs.FS(), nil)
	spelled, resolved := filepath.Join(link, "a.ts"), pack.anchor.Resolved()+"/a.ts"
	asRead, _ := statIdentity(spelled)
	before, _ := disk.ReadFile(tspath.RootedFilePath(spelled))
	original.write("a.ts", "export const a = 2;\n")
	after, _ := disk.ReadFile(tspath.RootedFilePath(resolved))
	if before == after {
		test.Fatal("both readings are one text, so this proves nothing")
	}
	first, _ := pack.readIdentity(spelled)
	second, _ := pack.readIdentity(resolved)
	if now, _ := statIdentity(spelled); first != asRead || asRead == now || second != now {
		test.Errorf("the first reading's stat is %v, want %v, and the second's %v, want %v", first, asRead, second, now)
	}
	disk.ReadFile(tspath.RootedFilePath(filepath.Join(link, "b.ts")))
	disk.ReadFile(tspath.RootedFilePath(filepath.Join(link, "c.ts")))
	if saveError := pack.Save(); saveError != nil {
		test.Fatal(saveError)
	}
	if read, _, _, _ := original.runLater("a.ts", "b.ts", "c.ts"); read["a.ts"] != after {
		test.Errorf("the next run read %q, and the disk holds %q", read["a.ts"], after)
	}
}
