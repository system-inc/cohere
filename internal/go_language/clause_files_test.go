package go_language

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/format"
	"github.com/system-inc/cohere/internal/go_language/settings"
)

// Where a package's staticcheck.conf is read from follows a directive above the package clause, in either of its forms
// and past any other comment, whatever that comment says, and nothing else: a directive below the clause moves no
// clause, and an indented one is a plain comment, as go's scanner reads them. Each start is named once.
func TestAPackageStartsWhereItsClausesAre(test *testing.T) {
	test.Parallel()
	const here = "/module/parser"
	for _, shape := range []struct {
		name  string
		files []string
		want  []string
	}{
		{"no directive", []string{"package parser\n"}, []string{here}},
		{"a line comment", []string{"//line /grammar/a.y:1\npackage parser\n"}, []string{"/grammar"}},
		{"a relative one", []string{"//line ../grammar/a.y:1\npackage parser\n"}, []string{"/module/grammar"}},
		{"a block comment", []string{"/*line /grammar/a.y:1:1*/package parser\n"}, []string{"/grammar"}},
		{"past other comments", []string{
			"\uFEFF// Made.\n\n/*\npackage none\n*/\n//line /grammar/a.y:1\npackage parser\n",
		}, []string{"/grammar"}},
		{"below the clause", []string{"package parser\n\n//line /grammar/a.y:1\n"}, []string{here}},
		{"indented", []string{"  //line /grammar/a.y:1\npackage parser\n"}, []string{here}},
		{"the last of two", []string{"//line /first/a.y:1\n//line /second/a.y:1\npackage parser\n"},
			[]string{"/second"}},
		{"no clause", []string{"//line /grammar/a.y:1\n"}, []string{here}},
		{"two files, one elsewhere", []string{"package parser\n", "//line /grammar/a.y:1\npackage parser\n"},
			[]string{here, "/grammar"}},
		{"two files here", []string{"package parser\n", "package parser\n"}, []string{here}},
	} {
		contents := map[string][]byte{}
		var files []string
		for index, source := range shape.files {
			file := filepath.Join(here, string(rune('a'+index))+".go")
			files, contents[file] = append(files, file), []byte(source)
		}
		starts := newClauseFiles(contents, false).configurationStarts(files, nil)
		if !slices.Equal(starts, shape.want) {
			test.Errorf("%s starts at %q, want %q", shape.name, starts, shape.want)
		}
	}
	// A package the run holds no file of is never analyzed, so its files are taken where they are and never opened.
	starts := newClauseFiles(nil, false).configurationStarts([]string{"/dependency/a.go"},
		[]string{"/dependency/a_amd64.s"})
	if !slices.Equal(starts, []string{"/dependency"}) {
		test.Errorf("a dependency starts at %q, want its own directory", starts)
	}
}

// A package whose Go files are all out of scope is analyzed for its assembly alone, so where its Go files say they are
// is read all the same, from the disk, since the run holds none of them.
func TestAPackageHeldForItsAssemblyStartsWhereItsClausesAre(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	ignored, assembly := filepath.Join(root, "parser.go"), filepath.Join(root, "add_amd64.s")
	contents := []byte("//line /grammar/a.y:1\npackage parser\n")
	if writeError := os.WriteFile(ignored, contents, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	clauses := newClauseFiles(map[string][]byte{assembly: []byte("// Made.\n")}, false)
	if starts := clauses.configurationStarts([]string{ignored}, []string{assembly}); !slices.Equal(starts,
		[]string{"/grammar"}) {
		test.Errorf("the package starts at %q, want where its Go file says", starts)
	}
}

// A change to the bytes the run holds is read afresh: a file the fix gave another directory by its clause's directive
// is keyed there by the next load, never where the bytes before it said.
func TestTheClausesStartOverWithTheHeldBytes(test *testing.T) {
	test.Parallel()
	const file = "/module/parser/a.go"
	described := &describedProject{contents: map[string][]byte{file: []byte("package parser\n")}}
	pipeline := newPipeline(invocation{}, described, settings.Settings{}, nil, io.Discard, io.Discard, nil)
	if starts := pipeline.clauses.configurationStarts([]string{file}, nil); !slices.Equal(starts,
		[]string{"/module/parser"}) {
		test.Fatalf("the file starts at %q, want its own directory", starts)
	}
	pipeline.hold(format.ChangedFile{File: file, Output: []byte("//line /grammar/a.y:1\npackage parser\n")})
	if starts := pipeline.clauses.configurationStarts([]string{file}, nil); !slices.Equal(starts,
		[]string{"/grammar"}) {
		test.Errorf("after the change the file starts at %q, want where its new bytes say", starts)
	}
}
