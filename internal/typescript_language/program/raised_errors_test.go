package program

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// parsedFiles is count files that hold nothing.
func parsedFiles(test *testing.T, count int) []*ast.SourceFile {
	test.Helper()
	files := map[string]string{"/project/tsconfig.json": `{"files": ["file0.ts"], "include": ["*.ts"]}`}
	for index := range count {
		files[fmt.Sprintf("/project/file%d.ts", index)] = "export {};\n"
	}
	graph, buildError := Build(Options{
		ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project",
		FileSystem: NewMemoryFileSystem(files), Checkers: 1,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	return graph.ProjectFiles()
}

// raise adds an error with code at position in sourceFile, nil for one in no file.
func raise(errors *ast.DiagnosticsCollection, sourceFile *ast.SourceFile, position int, code int32) {
	stored := StoredDiagnostic{Start: position, End: position, Code: code, MessageText: "said"}
	stored.NoFile = sourceFile == nil
	errors.Add(stored.diagnostic(sourceFile))
}

// Every error that says the checker gave up is counted once, wherever it is and in whatever order files are asked
// about: in the file being asked about, in another, in none, and in one whose errors the compiler has sorted since.
func TestEachErrorThatGaveUpIsCountedOnceWhereverItIs(test *testing.T) {
	test.Parallel()
	files := parsedFiles(test, 3)
	errors := &ast.DiagnosticsCollection{}
	raised := &raisedErrors{byFile: map[tspath.PathKey]raisedInFile{}}
	for index, step := range []struct {
		raise    func()
		asked    int
		want     int
		wantHere int
	}{
		{func() { raise(errors, files[0], 5, 2322) }, 0, 0, 0},
		{func() { raise(errors, files[0], 9, 2589) }, 0, 1, 1},
		{func() { raise(errors, files[1], 1, 2590) }, 0, 2, 1},
		{func() { raise(errors, nil, 0, 2589) }, 2, 3, 0},
		{func() { raise(errors, nil, 0, 2322) }, 2, 3, 0},
		{func() { raise(errors, files[2], 1, 2322) }, 0, 3, 1},
		{func() {
			raise(errors, files[0], 1, 2859)
			errors.GetDiagnosticsForFile(files[0])
			raise(errors, files[1], 0, 2322)
		}, 2, 4, 0},
		{func() { raise(errors, files[0], 9, 2589) }, 0, 4, 2},
		{func() {
			raise(errors, files[1], 7, 2589)
			raise(errors, files[2], 7, 2589)
			raise(errors, nil, 0, 2590)
		}, 1, 7, 2},
	} {
		step.raise()
		raised.readFrom(errors, files[step.asked].PathKey())
		here := raised.byFile[files[step.asked].PathKey()].givenUp
		held := ast.CountOfDiagnosticsCollection(errors)
		if raised.givenUp != step.want || here != step.wantHere || raised.held != held {
			test.Errorf("after step %d, %d gave up, %d of them in file%d, of %d read, want %d and %d, of %d", index,
				raised.givenUp, here, step.asked, raised.held, step.want, step.wantHere, held)
		}
	}
	if all := givenUpOf(errors); len(all) != 7 {
		test.Errorf("%d errors gave up in all, want 7", len(all))
	}
}

// Reading one new error costs the same however many a checker holds: the rest are neither copied nor sorted. Told by
// the bytes it allocates, since a copy of them all is one allocation.
//
// Not parallel: it reads what the whole process allocates
func TestReadingANewErrorCopiesNoneOfTheRest(test *testing.T) {
	const files = 40
	const inEach = 100
	const readings = 50
	parsed := parsedFiles(test, files)
	errors := &ast.DiagnosticsCollection{}
	raised := &raisedErrors{byFile: map[tspath.PathKey]raisedInFile{}}
	for _, sourceFile := range parsed {
		for position := range inEach {
			raise(errors, sourceFile, position, 2322)
		}
		raised.readFrom(errors, sourceFile.PathKey())
	}
	allocated := uint64(0)
	for reading := range readings {
		raise(errors, parsed[reading%files], inEach+reading, 2322)
		var before runtime.MemStats
		var after runtime.MemStats
		runtime.ReadMemStats(&before)
		raised.readFrom(errors, parsed[0].PathKey())
		runtime.ReadMemStats(&after)
		allocated += after.TotalAlloc - before.TotalAlloc
	}
	// A pointer for each error held is what one copy takes.
	if copied := uint64(files * inEach * 8); allocated/readings > copied/10 {
		test.Errorf("a reading allocates %d bytes over %d errors, whose copy is %d", allocated/readings, files*inEach,
			copied)
	}
	if held := ast.CountOfDiagnosticsCollection(errors); raised.held != held {
		test.Errorf("%d errors were read of %d", raised.held, held)
	}
}
