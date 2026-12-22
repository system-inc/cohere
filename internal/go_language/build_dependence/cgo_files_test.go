package build_dependence

import (
	"testing"

	"golang.org/x/tools/go/packages"
)

// In a package the cgo tool translated, its cgo file, whose translation goes by the file's own name, and the file the
// tool generated hang on the C side, and its plain file does not. In one with no cgo file nothing does, and in one
// checked as written everything does.
func TestACgoFileHangsOnTheCSideByItsOwnName(test *testing.T) {
	test.Parallel()
	const native = "/project/native.go"
	const plain = "/project/plain.go"
	const generated = "/cache/1a/1a2b-d"
	translated := &packages.Package{GoFiles: []string{plain, native},
		CompiledGoFiles: []string{plain, generated, "/cache/9b/9bc80f83-d"}}
	written := &packages.Package{GoFiles: []string{plain, native}, CompiledGoFiles: []string{plain, native}}
	for _, each := range []struct {
		name     string
		loaded   *packages.Package
		fakesCgo bool
		file     string
		want     bool
	}{
		{"a translated package's cgo file", translated, false, native, true},
		{"the file the tool generated", translated, false, generated, true},
		{"a translated package's plain file", translated, false, plain, false},
		{"a package without cgo", written, false, native, false},
		{"a package checked as written", written, true, plain, true},
	} {
		if found := fromCgo(each.loaded, CgoFiles(each.loaded), each.fakesCgo, each.file); found != each.want {
			test.Errorf("%s hangs on the C side: %v, want %v", each.name, found, each.want)
		}
	}
}
