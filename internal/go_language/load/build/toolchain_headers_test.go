package build

import (
	"go/build"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A run reads the header of each Go file of the Go installation it does not hold through the test process's headers
// (#s3c3fwf), once for every run, and of a file it holds through its own, so the process's never hold a header
// read from one run's bytes.
func TestARunReadsOnlyUnheldHeadersThroughTheToolchains(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	files := map[string]string{"disk.go": "package disk\n\nimport \"os\"\n\nvar _ = os.Args\n",
		"held.go": "package disk\n\nimport \"io\"\n\nvar _ = io.EOF\n"}
	for name, contents := range files {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	heldFile := filepath.Join(directory, "held.go")
	held := func(path string) ([]byte, bool) { return []byte(files["held.go"]), path == heldFile }
	var readFromDisk []string
	toolchain := NewToolchainHeaders(func(name string) { readFromDisk = append(readFromDisk, name) })
	context := build.Default
	context.CgoEnabled = false
	for range 2 {
		// Each run's own headers, over the one process's.
		headers := NewHeadersOver(toolchain, func(string) bool { return true })
		built, importError := ImportDirectory(context, directory, held, headers)
		if importError != nil {
			test.Fatal(importError)
		}
		if !slices.Equal(built.Imports, []string{"io", "os"}) {
			test.Fatalf("the package imports %v, want io and os", built.Imports)
		}
		if headers.Parsed() != 1 {
			test.Errorf("the run read %d headers itself, want the held file's alone", headers.Parsed())
		}
	}
	if disk := filepath.Join(directory, "disk.go"); !slices.Equal(readFromDisk, []string{disk}) {
		test.Errorf("the toolchain's headers read %v from the disk, want %s once", readFromDisk, disk)
	}
}
