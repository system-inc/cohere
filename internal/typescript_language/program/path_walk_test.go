package program

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// repointedTree is two folders that hold the same names with different texts, both written before a run begins, and the
// ways a path can lead to the first and then to the second.
type repointedTree struct {
	root string
}

func newRepointedTree(test *testing.T) repointedTree {
	test.Helper()
	// Its real path, which a step is named by, since a Mac's temporary directory is reached through a link.
	root, realPathError := filepath.EvalSymlinks(test.TempDir())
	if realPathError != nil {
		test.Fatal(realPathError)
	}
	tree := repointedTree{root: root}
	// Made ahead of the clock, as a run makes its cache directory, so the folder holding it stays as it was after.
	tree.write(test, "cache/.gitignore", "*\n")
	for _, version := range []string{"one", "two"} {
		tree.write(test, "versions/"+version+"/scope/package/index.ts", "export const version = '"+version+"';\n")
	}
	return tree
}

func (tree repointedTree) path(name string) string {
	return filepath.Join(tree.root, filepath.FromSlash(name))
}

func (tree repointedTree) write(test *testing.T, name string, text string) {
	test.Helper()
	if createDirectoryError := os.MkdirAll(filepath.Dir(tree.path(name)), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if writeError := os.WriteFile(tree.path(name), []byte(text), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// link points name at target, which is read from the folder holding name, in place of any link there.
func (tree repointedTree) link(test *testing.T, name string, target string) {
	test.Helper()
	if createDirectoryError := os.MkdirAll(filepath.Dir(tree.path(name)), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if removeError := os.Remove(tree.path(name)); removeError != nil && !os.IsNotExist(removeError) {
		test.Fatal(removeError)
	}
	if linkError := os.Symlink(target, tree.path(name)); linkError != nil {
		test.Fatal(linkError)
	}
}

func (tree repointedTree) move(test *testing.T, from string, to string) {
	test.Helper()
	if renameError := os.Rename(tree.path(from), tree.path(to)); renameError != nil {
		test.Fatal(renameError)
	}
}

// clock is the time a run beginning now holds its inputs to.
func (tree repointedTree) clock(test *testing.T) time.Time {
	test.Helper()
	clock, clockError := FilesystemClock(tree.path("cache"))
	if clockError != nil {
		test.Fatal(clockError)
	}
	return clock
}

// pathMoved is one way a path stops leading where it led while a run is going, or something near it that moves and
// leaves it leading there.
type pathMoved struct {
	// before lays the path out, ahead of the run, and during is what happens once the run has read it.
	before func(test *testing.T, tree repointedTree)
	during func(test *testing.T, tree repointedTree)
	// input is the path the run read, and moved the step a refusal names, empty when the path leads where it did.
	input string
	moved string
}

func pathsThatMove() map[string]pathMoved {
	const file = "/scope/package/index.ts"
	current := func(test *testing.T, tree repointedTree) { tree.link(test, "shared/current", "../versions/one") }
	installed := func(test *testing.T, tree repointedTree) {
		tree.move(test, "versions/one", "installed")
		tree.move(test, "versions/two", "waiting")
	}
	return map[string]pathMoved{
		"a link above it": {current, func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/current", "../versions/two")
		}, "shared/current" + file, "shared/current"},
		"a link above it, by a rename over it": {current, func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/next", "../versions/two")
			tree.move(test, "shared/next", "shared/current")
		}, "shared/current" + file, "shared/current"},
		"a link above it, pointed away and back": {current, func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/current", "../versions/two")
			tree.link(test, "shared/current", "../versions/one")
		}, "shared/current" + file, "shared/current"},
		"a link it is itself": {func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/index.ts", "../versions/one"+file)
		}, func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/index.ts", "../versions/two"+file)
		}, "shared/index.ts", "shared/index.ts"},
		"a link a link above it leads to": {func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/current", "../channels/stable")
			tree.link(test, "channels/stable", "../versions/one")
		}, func(test *testing.T, tree repointedTree) {
			tree.link(test, "channels/stable", "../versions/two")
		}, "shared/current" + file, "channels/stable"},
		"a link a whole path leads to": {func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/current", tree.path("channels/stable"))
			tree.link(test, "channels/stable", tree.path("versions/one"))
		}, func(test *testing.T, tree repointedTree) {
			tree.link(test, "channels/stable", tree.path("versions/two"))
		}, "shared/current" + file, "channels/stable"},
		"a link a target goes by way of and leaves": {func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/current", "../hop/../one")
			tree.link(test, "hop", "versions/one")
			tree.write(test, "others/one"+file, "export const other = 1;\n")
		}, func(test *testing.T, tree repointedTree) {
			tree.link(test, "hop", "others/one")
		}, "shared/current" + file, "hop"},
		// The low byte of this letter is that of a slash.
		"a link whose name isn't ASCII": {func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/current", "./../channels/stab\u012fe")
			tree.link(test, "channels/stab\u012fe", "../versions/one")
		}, func(test *testing.T, tree repointedTree) {
			tree.link(test, "channels/stab\u012fe", "../versions/two")
		}, "shared/current" + file, "channels/stab\u012fe"},
		// The target's ".." leaves versions/one, where the link really is, and not shared, where its path says it is.
		"a folder beside where a link really is": {func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/current", "../versions/one")
			tree.link(test, "versions/one/beside", "../extra/far")
			tree.write(test, "versions/extra/far/near/index.ts", "export const far = 1;\n")
			tree.write(test, "versions/waiting/far/near/index.ts", "export const far = 2;\n")
		}, func(test *testing.T, tree repointedTree) {
			tree.move(test, "versions/extra", "versions/gone")
			tree.move(test, "versions/waiting", "versions/extra")
		}, "shared/current/beside/near/index.ts", "versions/extra"},
		"a folder two above it": {installed, func(test *testing.T, tree repointedTree) {
			tree.move(test, "installed", "gone")
			tree.move(test, "waiting", "installed")
		}, "installed" + file, "installed"},
		"a folder two above it, that then gains a file": {installed, func(test *testing.T, tree repointedTree) {
			tree.move(test, "installed", "gone")
			tree.move(test, "waiting", "installed")
			tree.write(test, "installed/late.ts", "export const late = 1;\n")
		}, "installed" + file, "installed"},
		"nothing, by way of a link": {current, func(*testing.T, repointedTree) {
			// The path is read and left alone.
		}, "shared/current" + file, ""},
		"another link beside the one above it": {func(test *testing.T, tree repointedTree) {
			current(test, tree)
			tree.link(test, "shared/other", "../versions/one")
		}, func(test *testing.T, tree repointedTree) {
			tree.link(test, "shared/other", "../versions/two")
		}, "shared/current" + file, ""},
		// As a temporary directory above a project does all day.
		"a folder above it that gains a file": {installed, func(test *testing.T, tree repointedTree) {
			tree.write(test, "installed/late.ts", "export const late = 1;\n")
		}, "installed" + file, ""},
	}
}

// A run whose input's path stops leading where it led while the run is going is not recorded, and neither is any file's
// text read by way of that path kept in the content pack. What the path leads to now was there before the run and
// hasn't changed since, so its own signature looks like one the run read, and the next run would replay a verdict over
// text nobody checked (#7khvvt6). A path something near it moved beside is recorded and kept as ever.
func TestNothingIsKeptOfAPathThatLedElsewhere(test *testing.T) {
	test.Parallel()
	for name, moved := range pathsThatMove() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			tree := newRepointedTree(test)
			moved.before(test, tree)
			readSince := tree.clock(test)
			pack, openError := OpenContentPack(tree.path("cache"), PathAnchor{})
			if openError != nil {
				test.Fatal(openError)
			}
			input := tree.path(moved.input)
			identity, isStatted := statIdentity(input)
			if !isStatted {
				test.Skip("this platform gives no change time, so nothing here can be told")
			}
			text, readError := os.ReadFile(input)
			if readError != nil {
				test.Fatal(readError)
			}
			pack.noteRead(input, identity, true, string(text))

			moved.during(test, tree)

			// With the folders holding inputs recorded, one of them may be what refuses the record. With none, as a Go
			// or Swift run records a file outside its roots, only the walk can.
			_, heldError := RecordRunCache("key", []string{input}, nil, nil, nil, nil, 0, readSince)
			if isRefused := heldError != nil; isRefused != (moved.moved != "") {
				test.Errorf("with the folders holding inputs, the record is refused: %t (%v)", isRefused, heldError)
			}
			_, recordError := RecordRunCacheWithin([]string{}, "key", []string{input}, nil, nil, nil, nil, 0,
				RunStart{Clock: readSince}, nil)
			switch {
			case moved.moved == "" && recordError != nil:
				test.Errorf("a run whose path leads where it did is not recorded: %v", recordError)
			case moved.moved != "" && (recordError == nil ||
				!strings.Contains(recordError.Error(), tree.path(moved.moved)+" was put there")):
				test.Errorf("the record is wanted refused for %s, and it is %v", moved.moved, recordError)
			}
			if saveError := pack.Save(); saveError != nil {
				test.Fatal(saveError)
			}
			kept, reopenError := OpenContentPack(tree.path("cache"), PathAnchor{})
			if reopenError != nil {
				test.Fatal(reopenError)
			}
			if _, isKept := kept.entries[input]; isKept != (moved.moved == "") {
				test.Errorf("the text read there is kept: %t", isKept)
			}
		})
	}
}

// A folder that is a link is held to the clock as a link, whether the run listed it or only asked about it: where it
// really is may have been asked too, and that answer names the files read, so nothing else among the inputs goes by way
// of the link.
func TestALinkedFolderIsHeldToTheClock(test *testing.T) {
	test.Parallel()
	tree := newRepointedTree(test)
	tree.link(test, "shared/current", "../versions/one")
	readSince := tree.clock(test)
	tree.link(test, "shared/current", "../versions/two")
	link, file := []string{tree.path("shared/current")}, tree.path("versions/one/scope/package/index.ts")
	for name, folder := range map[string]struct{ read, walked, probed []string }{
		"listed by the build":   {read: link},
		"listed by a walk":      {walked: link},
		"only ever asked about": {read: link, probed: link},
	} {
		_, recordError := RecordRunCache("key", append(folder.read, file), folder.walked, nil, folder.probed, nil, 0,
			readSince)
		if recordError == nil || !strings.Contains(recordError.Error(), link[0]+" was put there") {
			test.Errorf("%s, the record is wanted refused for the link, and it is %v", name, recordError)
		}
	}
}

// A link the run only asked about, a real folder by the time the run is recorded, led elsewhere all the same.
func TestALinkedFolderThatBecomesARealOneIsHeldToTheClock(test *testing.T) {
	test.Parallel()
	tree := newRepointedTree(test)
	tree.link(test, "shared/current", "../versions/one")
	readSince := tree.clock(test)
	if removeError := os.Remove(tree.path("shared/current")); removeError != nil {
		test.Fatal(removeError)
	}
	tree.move(test, "versions/two", "shared/current")
	probed := []string{tree.path("shared/current")}
	files := append([]string{tree.path("versions/one/scope/package/index.ts")}, probed...)
	_, recordError := RecordRunCache("key", files, nil, nil, probed, nil, 0, readSince)
	if recordError == nil || !strings.Contains(recordError.Error(), probed[0]+" was put there") {
		test.Errorf("the record is wanted refused for the folder, and it is %v", recordError)
	}
}

// A folder recorded for its existence alone is held to no time of its own, so one moved into place above an input is
// told by the walk.
func TestAFolderOnlyAskedAboutIsReadByTheWalk(test *testing.T) {
	test.Parallel()
	tree := newRepointedTree(test)
	tree.move(test, "versions/one", "installed")
	readSince := tree.clock(test)
	tree.move(test, "installed", "gone")
	tree.move(test, "versions/two", "installed")
	probed := []string{tree.path("installed")}
	files := append([]string{tree.path("installed/scope/package/index.ts")}, probed...)
	_, recordError := RecordRunCache("key", files, nil, nil, probed, nil, 0, readSince)
	if recordError == nil || !strings.Contains(recordError.Error(), probed[0]+" was put there") {
		test.Errorf("the record is wanted refused for the folder, and it is %v", recordError)
	}
}

// Links that lead round to each other end the walk, and so does a path that is gone. Neither can be shown to lead where
// it did.
func TestAPathThatLeadsNowhereIsTakenAsPlaced(test *testing.T) {
	test.Parallel()
	tree := newRepointedTree(test)
	tree.link(test, "round/first", "second")
	tree.link(test, "round/second", "first")
	since := RunStart{Clock: tree.clock(test)}
	for _, name := range []string{"round/first/index.ts", "gone/index.ts"} {
		if placed := stepsPlacedSince([]string{tree.path(name)}, since, nil); placed[0] == "" {
			test.Errorf("%s is taken as leading where it did", name)
		}
	}
}

// A step put there in the clock's own tick is told, since a file system that stamps by ticks gives it the clock's time,
// and one put there just before it isn't. The folder holding it is stamped on its own, a moment apart on some disks.
func TestAStepAtTheClockIsTakenAsPlaced(test *testing.T) {
	test.Parallel()
	tree := newRepointedTree(test)
	tree.link(test, "shared/current", "../versions/one")
	link := tree.path("shared/current")
	var changed []int64
	for _, path := range []string{link, filepath.Dir(link)} {
		information, statError := os.Lstat(path)
		if statError != nil {
			test.Fatal(statError)
		}
		nanoseconds, _ := changeTimeAndInode(path, information)
		changed = append(changed, nanoseconds)
	}
	at := func(nanoseconds int64) string {
		return stepsPlacedSince([]string{link}, RunStart{Clock: time.Unix(0, nanoseconds)}, nil)[0]
	}
	if at(slices.Min(changed)) == "" {
		test.Error("a link made at the clock is taken as there before it")
	}
	if placed := at(slices.Max(changed) + 1); placed != "" {
		test.Errorf("a link made before the clock is answered %q", placed)
	}
}

// Every path is answered for itself, whichever worker goes to it, and none at all are no trouble.
func TestEachPathIsAnsweredForItself(test *testing.T) {
	test.Parallel()
	tree := newRepointedTree(test)
	const count = 40
	paths := make([]string, count)
	for index := range count {
		name := fmt.Sprintf("links/%02d", index)
		// Many links that lead through one, which each worker goes through more than once.
		tree.link(test, name, "../common")
		paths[index] = tree.path(name + "/scope")
	}
	tree.link(test, "common", "versions/one")
	since := RunStart{Clock: tree.clock(test)}
	for index := 0; index < count; index += 3 {
		tree.link(test, fmt.Sprintf("links/%02d", index), "../versions/two")
	}
	for index, placed := range stepsPlacedSince(paths, since, nil) {
		want := ""
		if index%3 == 0 {
			want = filepath.Dir(paths[index])
		}
		if placed != want {
			test.Errorf("%s is said to be reached by way of %q, want %q", paths[index], placed, want)
		}
	}
	if placed := stepsPlacedSince(nil, since, nil); len(placed) != 0 {
		test.Errorf("no paths are answered %q", placed)
	}
}

// Folders above a project gain things all day: a landing's tests each make one in a folder where something else is
// written too. A run under them is recorded, and one whose folder is another by the end is still refused, whatever that
// one gains. Before a run knew what its folders were as it began, every one here was refused (#d8er4m1).
func TestABusyFolderIsToldFromOnePutThere(test *testing.T) {
	test.Parallel()
	const input = "work/temporary/one/project/index.ts"
	isBusy := func(test *testing.T, tree repointedTree) {
		tree.write(test, "work/beside.txt", "beside\n")
		tree.write(test, "work/temporary/another/file.ts", "export const another = 1;\n")
	}
	swap := func(test *testing.T, tree repointedTree) {
		tree.move(test, "work/temporary", "work/gone")
		tree.move(test, "work/waiting", "work/temporary")
	}
	awayAndBack := func(test *testing.T, tree repointedTree) {
		tree.move(test, "work/temporary", "work/gone")
		tree.move(test, "work/gone", "work/temporary")
	}
	both := func(first, second func(*testing.T, repointedTree)) func(*testing.T, repointedTree) {
		return func(test *testing.T, tree repointedTree) {
			first(test, tree)
			second(test, tree)
		}
	}
	for name, row := range map[string]struct {
		during func(test *testing.T, tree repointedTree)
		moved  string
	}{
		"nothing moves": {func(*testing.T, repointedTree) {
			// The run reads and leaves everything alone.
		}, ""},
		"both folders gain":                  {isBusy, ""},
		"the project's folder is swapped":    {swap, "work/temporary"},
		"it is swapped, and both gain after": {both(swap, isBusy), "work/temporary"},
		"both gain, and it is swapped after": {both(isBusy, swap), "work/temporary"},
		"it is moved away and back":          {awayAndBack, "work/temporary"},
		"both gain, and it is moved away and back after": {both(isBusy, func(test *testing.T, tree repointedTree) {
			// Past the tick the gain was stamped in, on a file system that stamps by ticks.
			time.Sleep(20 * time.Millisecond)
			awayAndBack(test, tree)
		}), "work/temporary"},
		"a folder unknown at the start gains under one that does": {func(test *testing.T, tree repointedTree) {
			tree.write(test, "outside/beside.txt", "beside\n")
			tree.write(test, "outside/library/late.ts", "export const late = 1;\n")
		}, "outside/library"},
		// A move nothing tells: the folder is the one that was there, and what it gained hides its move.
		"it is moved away and back, and then gains": {func(test *testing.T, tree repointedTree) {
			awayAndBack(test, tree)
			// Past the tick the move was stamped in, on a file system that stamps by ticks.
			time.Sleep(20 * time.Millisecond)
			isBusy(test, tree)
		}, ""},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			tree := newRepointedTree(test)
			tree.write(test, input, "export const index = 1;\n")
			tree.write(test, "work/waiting/one/project/index.ts", "export const index = 2;\n")
			tree.write(test, "outside/library/folder/library.ts", "export const library = 1;\n")
			start := NewRunStart(tree.clock(test), tree.path("work/temporary/one/project"))
			row.during(test, tree)
			_, recordError := RecordRunCacheWithin([]string{}, "key",
				[]string{tree.path(input), tree.path("outside/library/folder/library.ts")}, nil, nil, nil, nil, 0,
				start, nil)
			switch {
			case row.moved == "" && recordError != nil:
				test.Errorf("a run whose folders are the ones it began under is not recorded: %v", recordError)
			case row.moved != "" && (recordError == nil ||
				!strings.Contains(recordError.Error(), tree.path(row.moved)+" was put there")):
				test.Errorf("the record is wanted refused for %s, and it is %v", row.moved, recordError)
			}
		})
	}
}

// The folders a run begins under are found by where they really are, since a step is named so, whether or not the
// project is reached through a link.
func TestARunsFoldersAreThoseItsProjectIsReallyIn(test *testing.T) {
	test.Parallel()
	tree := newRepointedTree(test)
	tree.link(test, "shared/current", "../versions/one")
	// Before any of the folders was made, as a folder's times may be when it gained something as the run began.
	clock := time.Unix(1, 0)
	direct := NewRunStart(clock, tree.path("versions/one/scope"))
	linked := NewRunStart(clock, tree.path("shared/current/scope"))
	for _, name := range []string{"versions", "versions/one", "versions/one/scope"} {
		if _, isKept := direct.folders[tree.path(name)]; !isKept {
			test.Errorf("%s isn't among the folders of a project in it: %v", name, direct.folders)
		}
	}
	for path, identity := range direct.folders {
		if linked.folders[path] != identity {
			test.Errorf("reached through a link, %s is %v, want %v", path, linked.folders[path], identity)
		}
	}
	if _, isKept := linked.folders[tree.path("shared/current")]; isKept {
		test.Error("a link is kept as a folder")
	}
}

// Which folder is at a path is its inode on its device. A folder on another device has the inode of the one it hides
// whenever both are the top of their file systems, and one nobody noted, or whose inode the system doesn't give, is not
// known to be any.
func TestAFolderIsKnownByItsInodeOnItsDevice(test *testing.T) {
	test.Parallel()
	tree := newRepointedTree(test)
	tree.write(test, "work/index.ts", "export const index = 1;\n")
	path := tree.path("work")
	information, statError := os.Lstat(path)
	if statError != nil {
		test.Fatal(statError)
	}
	changed, inode := changeTimeAndInode(path, information)
	identity := folderIdentityOf(information, inode)
	stat, isGiven := identityFromInformation(information)
	if isGiven && (stat.device == 0 || stat.device != identity.device) {
		test.Errorf("a folder on device %d is noted on %d", stat.device, identity.device)
	}
	for name, row := range map[string]struct {
		folders map[string]folderIdentity
		inode   uint64
		holding uint64
		is      bool
	}{
		"the folder it was": {map[string]folderIdentity{path: identity}, inode, identity.device, true},
		// It may be of a file system mounted since, with the device number of one that left.
		"the top of a mounted file system": {
			map[string]folderIdentity{path: identity}, inode, identity.device + 1, false,
		},
		"another inode": {map[string]folderIdentity{
			path: {device: identity.device, inode: inode + 1},
		}, inode, identity.device, false},
		"another device": {map[string]folderIdentity{
			path: {device: identity.device + 1, inode: inode},
		}, inode, identity.device, false},
		"nobody noted it": {map[string]folderIdentity{}, inode, identity.device, false},
		"no inode at either end": {
			map[string]folderIdentity{path: {device: identity.device}}, 0, identity.device, false,
		},
	} {
		start := RunStart{folders: row.folders}
		if is := start.onlyGained(path, information, changed, row.inode, row.holding); is != row.is {
			test.Errorf("%s: taken as the one that was there: %t", name, is)
		}
	}
}

// A link is never the folder that was there, though a file system may give one made where a folder was deleted the
// folder's own inode, and what it leads to can have been there all along.
func TestALinkWithAFoldersInodeIsNotThatFolder(test *testing.T) {
	test.Parallel()
	tree := newRepointedTree(test)
	tree.link(test, "current", "versions/one")
	path := tree.path("current")
	information, statError := os.Lstat(path)
	if statError != nil {
		test.Fatal(statError)
	}
	_, inode := changeTimeAndInode(path, information)
	identity := folderIdentityOf(information, inode)
	start := RunStart{folders: map[string]folderIdentity{path: identity}}
	if start.onlyGained(path, information, information.ModTime().UnixNano(), inode, identity.device) {
		test.Error("a link is taken as the folder that was there")
	}
}
