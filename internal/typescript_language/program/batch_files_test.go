package program_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// countingFileSystem is a memory file system that counts what reaches it, and can be changed after a first read.
type countingFileSystem struct {
	*program.MemoryFileSystem
	reads, exists, directories, listings, stats, realpaths atomic.Int64
	mutex                                                  sync.Mutex
	replaced                                               map[string]string
}

func (counting *countingFileSystem) ReadFile(path tspath.RootedFilePath) (string, bool) {
	counting.reads.Add(1)
	counting.mutex.Lock()
	replacement, replaced := counting.replaced[path.AsString()]
	counting.mutex.Unlock()
	if replaced {
		return replacement, true
	}
	return counting.MemoryFileSystem.ReadFile(path)
}

func (counting *countingFileSystem) FileExists(path tspath.RootedFilePath) bool {
	counting.exists.Add(1)
	return counting.MemoryFileSystem.FileExists(path)
}

func (counting *countingFileSystem) DirectoryExists(path tspath.RootedDirectoryPath) bool {
	counting.directories.Add(1)
	return counting.MemoryFileSystem.DirectoryExists(path)
}

func (counting *countingFileSystem) GetAccessibleEntries(path tspath.RootedDirectoryPath) vfs.Entries {
	counting.listings.Add(1)
	return counting.MemoryFileSystem.GetAccessibleEntries(path)
}

func (counting *countingFileSystem) Stat(path tspath.RootedPath) vfs.FileInfo {
	counting.stats.Add(1)
	return counting.MemoryFileSystem.Stat(path)
}

func (counting *countingFileSystem) Realpath(path tspath.RootedPath) tspath.RootedPath {
	counting.realpaths.Add(1)
	return counting.MemoryFileSystem.Realpath(path)
}

func newCountingFileSystem() *countingFileSystem {
	return &countingFileSystem{
		MemoryFileSystem: program.NewMemoryFileSystem(map[string]string{"/p/a.ts": "export const a = 1;\n"}),
		replaced:         map[string]string{},
	}
}

// Each question reaches the base once, however many ask and however often, and a missing file stays missing.
func TestBatchFilesAskTheBaseOncePerQuestion(test *testing.T) {
	test.Parallel()
	base := newCountingFileSystem()
	batch := program.NewBatchFiles(base)

	var group sync.WaitGroup
	for range 16 {
		group.Go(func() {
			for range 3 {
				if text, ok := batch.ReadFile("/p/a.ts"); !ok || text != "export const a = 1;\n" {
					test.Errorf("read %q, %v", text, ok)
				}
				if _, ok := batch.ReadFile("/p/missing.ts"); ok {
					test.Error("a missing file was read")
				}
				if !batch.FileExists("/p/a.ts") || batch.FileExists("/p/missing.ts") {
					test.Error("existence changed between asks")
				}
				if !batch.DirectoryExists("/p") || batch.DirectoryExists("/q") {
					test.Error("directory existence changed between asks")
				}
				if entries := batch.GetAccessibleEntries("/p"); len(entries.Files) != 1 {
					test.Errorf("listing %v", entries.Files)
				}
				if batch.Stat("/p/a.ts") == nil || batch.Stat("/p/missing.ts") != nil {
					test.Error("stat changed between asks")
				}
				batch.Realpath("/p/a.ts")
			}
		})
	}
	group.Wait()

	// Two paths read, two checked for existence, two directories, one listing, two stats, one realpath.
	for name, got := range map[string][2]int64{
		"reads":       {base.reads.Load(), 2},
		"exists":      {base.exists.Load(), 2},
		"directories": {base.directories.Load(), 2},
		"listings":    {base.listings.Load(), 1},
		"stats":       {base.stats.Load(), 2},
		"realpaths":   {base.realpaths.Load(), 1},
	} {
		if got[0] != got[1] {
			test.Errorf("%s reached the base %d times, want %d", name, got[0], got[1])
		}
	}
}

// The batch is a read-only snapshot: every write is refused, and a file changed beneath it after its first read is
// still answered as it was read. That is the contract the batch's callers are told, pinned here.
func TestBatchFilesAreAReadOnlySnapshot(test *testing.T) {
	test.Parallel()
	base := newCountingFileSystem()
	batch := program.NewBatchFiles(base)

	if writeError := batch.WriteFile("/p/a.ts", "x"); writeError == nil {
		test.Error("a write was accepted")
	}
	if appendError := batch.AppendFile("/p/a.ts", "x"); appendError == nil {
		test.Error("an append was accepted")
	}
	if removeError := batch.Remove("/p/a.ts"); removeError == nil {
		test.Error("a removal was accepted")
	}
	if text, _ := base.ReadFile("/p/a.ts"); text != "export const a = 1;\n" {
		test.Fatalf("a refused write reached the base: %q", text)
	}

	first, _ := batch.ReadFile("/p/a.ts")
	base.mutex.Lock()
	base.replaced["/p/a.ts"] = "export const a = 2;\n"
	base.mutex.Unlock()
	if later, _ := batch.ReadFile("/p/a.ts"); later != first {
		test.Errorf("a change after the first read was seen: %q", later)
	}
	if fresh, _ := program.NewBatchFiles(base).ReadFile("/p/a.ts"); fresh != "export const a = 2;\n" {
		test.Errorf("a new batch missed the change: %q", fresh)
	}
}

// Options.Batch is refused beside each other disk, and a parse cache is refused without batch files and beside an
// input recorder, which reads above the batch and would not see a file the cache serves.
func TestBatchOptionsAreRefusedBesideOtherDisks(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"/p/tsconfig.json": `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"]}`,
		"/p/a.ts":          "export const a = 1;\n",
	}
	memory := program.NewMemoryFileSystem(files)
	for name, options := range map[string]program.Options{
		"file system":    {FileSystem: memory, Batch: program.NewBatchFiles(memory)},
		"content pack":   {ContentPack: &program.ContentPack{}, Batch: program.NewBatchFiles(memory)},
		"checked stats":  {CheckedStats: program.NewStatSnapshot(), Batch: program.NewBatchFiles(memory)},
		"parses without": {BatchParses: program.NewBatchParses()},
		"parses recorded": {
			Batch:       program.NewBatchFiles(memory),
			BatchParses: program.NewBatchParses(),
			Inputs:      program.NewInputRecorder(),
		},
	} {
		options.ConfigurationFileName = "/p/tsconfig.json"
		options.CurrentDirectory = "/p"
		if _, buildError := program.Build(options); buildError == nil {
			test.Errorf("%s: the build was accepted", name)
		}
	}
	accepted := program.Options{
		ConfigurationFileName: "/p/tsconfig.json",
		CurrentDirectory:      "/p",
		Batch:                 program.NewBatchFiles(memory),
		BatchParses:           program.NewBatchParses(),
	}
	if _, buildError := program.Build(accepted); buildError != nil {
		test.Errorf("batch files with a parse cache were refused: %v", buildError)
	}
}
