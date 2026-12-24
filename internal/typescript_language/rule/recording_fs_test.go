package rule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
)

// A recording file system notes every path it is asked about, present or absent, and refuses to write.
// The absences are the half a cache most easily forgets: a design system that looked for an entry
// point and missed it changes when that file is created (#pyhm2t2).
func TestARecordingFileSystemNotesEveryPathAndRefusesWrites(test *testing.T) {
	test.Parallel()
	root, resolveSymlinksError := filepath.EvalSymlinks(test.TempDir())
	if resolveSymlinksError != nil {
		test.Fatal(resolveSymlinksError)
	}
	project := filepath.ToSlash(filepath.Join(root, "project"))
	if createDirectoryError := os.MkdirAll(project+"/source", 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if writeError := os.WriteFile(
		project+"/source/theme.css",
		[]byte("@import 'tailwindcss';"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	recording := NewRecordingFileSystem(osvfs.FS())

	recording.FileExists(tspath.RootedFilePath(project + "/source/theme.css"))
	recording.FileExists(tspath.RootedFilePath(project + "/app/globals.css"))
	recording.ReadFile(tspath.RootedFilePath(project + "/source/theme.css"))
	recording.Stat(tspath.RootedPath(project + "/missing.css"))
	recording.DirectoryExists(tspath.RootedDirectoryPath(project + "/source"))

	got := []string{}
	for _, read := range recording.Reads() {
		state := map[PathKinds]string{
			0:                             "no one thing",
			FileThere:                     "a file",
			DirectoryThere:                "a directory",
			NothingThere | DirectoryThere: "no file",
		}[read.Kinds]
		got = append(got, strings.TrimPrefix(read.Path, root)+" "+state)
	}
	want := []string{
		"/project/app/globals.css no file",
		"/project/missing.css no one thing",
		"/project/source a directory",
		"/project/source/theme.css a file",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		test.Errorf("recorded:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	for name, write := range map[string]func(){
		// Ignored: the call panics before returning an error, which the deferred recover below checks.
		"WriteFile": func() { recording.WriteFile(tspath.RootedFilePath(project+"/out.css"), "") },
		// Ignored: the call panics before returning an error.
		"AppendFile": func() { recording.AppendFile(tspath.RootedFilePath(project+"/out.css"), "") },
		// Ignored: the call panics before returning an error.
		"Remove": func() { recording.Remove(tspath.RootedPath(project + "/source/theme.css")) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					test.Errorf("%s was allowed through a recording file system", name)
				}
			}()
			write()
		}()
	}
}

// changingDisk is the real disk, where each read of a file is followed at once by a save of it.
type changingDisk struct {
	vfs.FS
	saves []string
	fail  func(problem error)
}

func (disk *changingDisk) ReadFile(path tspath.RootedFilePath) (string, bool) {
	text, isRead := disk.FS.ReadFile(path)
	if len(disk.saves) > 0 {
		if writeError := os.WriteFile(path.AsString(), []byte(disk.saves[0]), 0o644); writeError != nil {
			disk.fail(writeError)
		}
		disk.saves = disk.saves[1:]
	}
	return text, isRead
}

// A file is noted with the text its reader was given, whatever is saved over it the moment after, and one that gives a
// second reader another text is noted as no one thing (#nc01k2q).
func TestARecordingFileSystemNotesWhatItsReaderWasGiven(test *testing.T) {
	test.Parallel()
	path := filepath.ToSlash(filepath.Join(test.TempDir(), "theme.css"))
	const first = "first"
	if writeError := os.WriteFile(path, []byte(first), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	disk := &changingDisk{
		FS:    osvfs.FS(),
		saves: []string{"the second"},
		fail:  func(problem error) { test.Error(problem) },
	}
	recording := NewRecordingFileSystem(disk)

	recording.ReadFile(tspath.RootedFilePath(path))
	if read := recording.Reads()[0]; read.Text != HashReadText(first) || read.Kinds != FileThere {
		test.Errorf("a file saved as it was read is noted as %+v, want the text of %q", read, first)
	}
	recording.ReadFile(tspath.RootedFilePath(path))
	if read := recording.Reads()[0]; read.Kinds != 0 {
		test.Errorf("two reads were given two texts, and the file is noted as %+v", read)
	}
}

// Every answer about a path narrows what was there, and two that can't both be true leave nothing it was, whichever
// question each answered: a path that came or went while it was asked about has no one state to key on (#nc01k2q). So
// has one that was asked a question whose answer isn't kept.
func TestARecordingFileSystemJoinsEveryAnswerAboutAPath(test *testing.T) {
	test.Parallel()
	type question func(recording *RecordingFileSystem, path string)
	isFile := question(func(recording *RecordingFileSystem, path string) {
		recording.FileExists(tspath.RootedFilePath(path))
	})
	isDirectory := question(func(recording *RecordingFileSystem, path string) {
		recording.DirectoryExists(tspath.RootedDirectoryPath(path))
	})
	read := question(func(recording *RecordingFileSystem, path string) {
		recording.ReadFile(tspath.RootedFilePath(path))
	})
	leadsTo := question(func(recording *RecordingFileSystem, path string) {
		recording.Realpath(tspath.RootedPath(path))
	})
	hasSize := question(func(recording *RecordingFileSystem, path string) { recording.Stat(tspath.RootedPath(path)) })
	holds := question(func(recording *RecordingFileSystem, path string) {
		recording.GetAccessibleEntries(tspath.RootedDirectoryPath(path))
	})
	const nothing = "nothing"
	const file = "a file"
	const directory = "a directory"
	type state struct {
		is    string
		asked []question
	}
	for name, row := range map[string]struct {
		states []state
		want   PathKinds
	}{
		"a directory is no file": {
			states: []state{{directory, []question{isFile}}}, want: NothingThere | DirectoryThere,
		},
		"a file is no directory": {
			states: []state{{file, []question{isDirectory}}}, want: NothingThere | FileThere,
		},
		"neither a file nor a directory": {
			states: []state{{nothing, []question{isFile, isDirectory}}}, want: NothingThere,
		},
		"a file read, then looked for": {states: []state{{file, []question{read, isFile}}}, want: FileThere},
		"a file asked where it leads":  {states: []state{{file, []question{isFile, leadsTo}}}},
		"a file asked its size":        {states: []state{{file, []question{isFile, hasSize}}}},
		"a directory asked what it holds": {
			states: []state{{directory, []question{isDirectory, holds}}},
		},
		"a file read twice":         {states: []state{{file, []question{isFile, read, read}}}, want: FileThere},
		"nothing read says no more": {states: []state{{nothing, []question{read}}}, want: anythingThere},
		"a file that came": {
			states: []state{{nothing, []question{isFile}}, {file, []question{read}}},
		},
		"a file that came between reads": {
			states: []state{{nothing, []question{read}}, {file, []question{read}}},
		},
		"a file that went": {
			states: []state{{file, []question{isFile}}, {nothing, []question{isFile}}},
		},
		"a file that went between reads": {
			states: []state{{file, []question{read}}, {nothing, []question{read}}},
		},
		"a file that became a directory": {
			states: []state{{file, []question{isFile}}, {directory, []question{isDirectory}}},
		},
		"a directory that went": {
			states: []state{{directory, []question{isDirectory}}, {nothing, []question{isDirectory}}},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			path := filepath.ToSlash(filepath.Join(test.TempDir(), "path"))
			recording := NewRecordingFileSystem(osvfs.FS())
			for _, now := range row.states {
				// Ignored: nothing is there to remove the first time.
				_ = os.Remove(path)
				var problem error
				switch now.is {
				case file:
					problem = os.WriteFile(path, []byte("text"), 0o644)
				case directory:
					problem = os.Mkdir(path, 0o755)
				}
				if problem != nil {
					test.Fatal(problem)
				}
				for _, ask := range now.asked {
					ask(recording, path)
				}
			}
			if got := recording.Reads()[0].Kinds; got != row.want {
				test.Errorf("the path is noted as %03b, want %03b", got, row.want)
			}
		})
	}
}
