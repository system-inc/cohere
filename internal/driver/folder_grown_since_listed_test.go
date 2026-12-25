package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// A run isn't recorded when a folder it listed has another size by the end, whichever of its readers knew the size the
// folder had: discovery's listings, the compiler's, or the check of the run before, for a folder another process
// listed. A listing read again after the folder grew doesn't hide it. The clock is off here, so the size alone can
// tell, as it alone does of a folder cloned in on a Mac (#0k1pdvn).
func TestARunWhoseFolderGrewAfterItsListingIsNotRecorded(test *testing.T) {
	test.Parallel()
	list := func(test *testing.T, listings *program.DirectoryListings, folder string) {
		test.Helper()
		if _, readError := listings.Read(folder); readError != nil {
			test.Fatal(readError)
		}
	}
	build := func(test *testing.T, recorder *program.InputRecorder, folder string) {
		test.Helper()
		if _, buildError := program.Build(program.Options{
			ConfigurationFileName: "tsconfig.json",
			CurrentDirectory:      folder,
			Inputs:                recorder,
		}); buildError != nil {
			test.Fatal(buildError)
		}
	}
	// Each reads folder into session as its reader does, before the folder grows and, where again is set, after.
	type reading func(test *testing.T, session *runCacheSession, folder string)
	for _, row := range []struct {
		name  string
		read  reading
		again reading
	}{
		{name: "nobody knew its size"},
		{name: "discovery", read: func(test *testing.T, session *runCacheSession, folder string) {
			session.invocation.discoveredListings = program.NewDirectoryListings()
			list(test, session.invocation.discoveredListings, folder)
		}, again: func(test *testing.T, session *runCacheSession, folder string) {
			list(test, session.invocation.discoveredListings, folder)
		}},
		{name: "the compiler", read: func(test *testing.T, session *runCacheSession, folder string) {
			build(test, session.recorder, folder)
		}, again: func(test *testing.T, session *runCacheSession, folder string) {
			build(test, session.recorder, folder)
		}},
		{name: "the check", read: func(test *testing.T, session *runCacheSession, folder string) {
			before, recordError := program.RecordRunCacheWithin(nil, "key", nil, []string{folder}, nil, nil, nil, 0,
				program.RunStart{}, nil)
			if recordError != nil {
				test.Fatal(recordError)
			}
			session.invocation.runCacheCheckStats = program.NewStatSnapshot()
			if checkError := before.CheckNoting("key", session.invocation.runCacheCheckStats, nil); checkError != nil {
				test.Fatal(checkError)
			}
		}},
	} {
		for _, isGrown := range []bool{false, true} {
			test.Run(fmt.Sprintf("%s, grown %t", row.name, isGrown), func(test *testing.T) {
				test.Parallel()
				folder := test.TempDir()
				writeTree(test, folder, map[string]string{
					"tsconfig.json": `{"compilerOptions":{"noEmit":true,"types":[],"lib":["ES2022"]},"include":["*.ts"]}`,
					"Kept.ts":       "export const kept = 1;\n",
				})
				session := &runCacheSession{
					invocation:       isolatedInvocation(),
					directory:        test.TempDir(),
					recorder:         program.NewInputRecorder(),
					extraDirectories: []string{folder},
					summary:          []byte("{}"),
				}
				if row.read != nil {
					row.read(test, session, folder)
				}
				if isGrown {
					growFolder(test, folder)
				}
				if row.again != nil {
					row.again(test, session, folder)
				}
				isWanted := row.read == nil || !isGrown
				if isRecorded := session.record(0) != nil; isRecorded != isWanted {
					test.Errorf("recorded is %t, want %t", isRecorded, isWanted)
				}
			})
		}
	}
}

// Every listing discovery and the submodule scan read has its size kept, so a folder that grows between them and the
// build, which lists from them, is told too: the walk's own, those of a repository nested in it that ignorePatterns are
// counted in, and those the scan reads itself.
func TestEveryListingReadBeforeTheBuildKeepsItsFoldersSize(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"source/Kept.ts":      "export const kept = 1;\n",
		"nested/.git/HEAD":    "ref: refs/heads/main\n",
		"nested/part/Kept.ts": "export const kept = 1;\n",
	})
	found, walkError := walkProjects(root, []string{"**/*.generated.ts"}, nil)
	if walkError != nil {
		test.Fatal(walkError)
	}
	scanned := program.NewDirectoryListings()
	if _, isListed := readDirectoryListing(scanned)(filepath.Join(root, "source")); !isListed {
		test.Fatal("the scan listed nothing")
	}
	for name, row := range map[string]struct {
		listings *program.DirectoryListings
		folder   string
	}{
		"the walk":            {found.Listings, "source"},
		"a nested repository": {found.Listings, "nested/part"},
		"the submodule scan":  {scanned, "source"},
	} {
		folder := filepath.Join(root, filepath.FromSlash(row.folder))
		information, statError := os.Stat(folder)
		if statError != nil {
			test.Fatal(statError)
		}
		size, isKnown := row.listings.SizeListed(folder)
		if want := information.Size(); !isKnown || size != want {
			test.Errorf("%s listed %s and knows its size is %t, %d, want %d", name, row.folder, isKnown, size, want)
		}
	}
}

// A folder the run only asked about keeps no run from being recorded, whatever comes and goes in it: the folders above
// a project are such, and a temporary one never stops moving.
func TestAFolderOnlyAskedAboutMayGrow(test *testing.T) {
	test.Parallel()
	folder := test.TempDir()
	session := &runCacheSession{
		invocation:  isolatedInvocation(),
		directory:   test.TempDir(),
		recorder:    program.NewInputRecorder(),
		extraProbed: []string{folder},
		summary:     []byte("{}"),
	}
	session.invocation.discoveredListings = program.NewDirectoryListings()
	if _, readError := session.invocation.discoveredListings.Read(folder); readError != nil {
		test.Fatal(readError)
	}
	growFolder(test, folder)
	if session.record(0) == nil {
		test.Error("a folder the run only asked about grew, and the run was not recorded")
	}
}

// growFolder adds enough files to folder that its size moves on every disk, one that counts in whole blocks among them.
func growFolder(test *testing.T, folder string) {
	test.Helper()
	before, statError := os.Stat(folder)
	if statError != nil {
		test.Fatal(statError)
	}
	for index := range 200 {
		name := fmt.Sprintf("%s%d.txt", strings.Repeat("Long", 25), index)
		if writeError := os.WriteFile(filepath.Join(folder, name), nil, 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	after, statError := os.Stat(folder)
	if statError != nil {
		test.Fatal(statError)
	}
	if after.Size() == before.Size() {
		test.Skip("a folder's size says nothing on this disk")
	}
}
