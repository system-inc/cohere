package build

import (
	"bytes"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/go_root"
)

// spanCases are files written to each read HeaderSpan names, with whether each is read whole: headers in every shape
// the import reader reads, and each case where readGoInfo reads on past the header.
var spanCases = []struct {
	name   string
	source string
	whole  bool
}{
	{name: "plain", source: "package p\n\nimport \"os\"\n\nfunc F() { _ = os.Args }\n"},
	{name: "no imports", source: "package p\n\nvar x = 1\n"},
	{name: "byte order mark", source: "\ufeffpackage p\n\nimport \"os\"\n\nvar _ = os.Args\n"},
	{
		name: "block comments",
		source: "/* a\n block */ package /* x */ p /* y */\n\nimport /* z */ \"os\" /* after */\n" +
			"/* above the body\n */\nvar _ = os.Args\n",
	},
	{
		name: "import blocks",
		source: "package p\n\nimport (\n\t\"fmt\"\n\tsorting \"sort\"\n\t. \"strings\"\n\t_ \"os\"\n)\n" +
			"import `bytes`; import \"io\"\n\n// F is the body's doc.\nfunc F() { _, _, _ = fmt.Sprint, sorting.Ints, Cut }\n",
	},
	{
		name:   "constraint and doc",
		source: "//go:build linux\n\n// Package p is read.\npackage p\n\nimport \"os\"\n\nvar _ = os.Args\n",
	},
	{name: "stop byte last", source: "package p\n\nimport \"os\"\nv"},
	{name: "NUL past the header", source: "package p\n\nvar x = \"\x00\"\n"},
	{name: "invalid import path", source: "package p\n\nimport \"a b\"\n\nvar x = 1\n"},
	{name: "NUL in the header", source: "package p\n\nimport \"o\x00s\"\n\nvar x = 1\n", whole: true},
	{name: "parse error", source: "package p\n\nimport (\n\t\"os\"\n\t42\n)\n\nvar x = 1\n", whole: true},
	{name: "parse error in the clause", source: "packge p\n\nvar x = 1\n", whole: true},
	{
		name: "embed",
		source: "package p\n\nimport _ \"embed\"\n\n// data is embedded.\n//\n//go:embed data.txt\n" +
			"var data string\n\n//go:embed other.txt\nvar other string\n",
		whole: true,
	},
	{name: "ends mid-import", source: "package p\n\nimport (\n\t\"os\"\n", whole: true},
	{name: "ends after the imports", source: "package p\n\nimport \"os\"", whole: true},
	{name: "empty", source: "", whole: true},
}

// spanTails are what each file's span is followed by in place of the rest of it: nothing, and bytes that would move
// readGoInfo's read were the span short of where it stops, another import, a NUL, an open comment or string, an embed.
var spanTails = []string{"", "i", "import \"zz\"\n", "\nimport \"zz\"\n", "\x00", "/*", "\"", "//go:embed x\n"}

// spanRead is what readGoInfo records of a file, each position resolved, so two reads compare field by field.
type spanRead struct {
	header     string
	readError  string
	parseError string
	imports    []string
	embeds     []string
	directives []string
}

// readOf is readGoInfo's read of contents.
func readOf(contents []byte) spanRead {
	info := fileInfo{name: "span.go", fset: token.NewFileSet()}
	var read spanRead
	if readError := readGoInfo(bytes.NewReader(contents), &info); readError != nil {
		read.readError = readError.Error()
	}
	read.header = string(info.header)
	if info.parseErr != nil {
		read.parseError = info.parseErr.Error()
	}
	for _, imported := range info.imports {
		read.imports = append(read.imports, imported.path+" at "+info.fset.Position(imported.pos).String())
	}
	for _, embedded := range info.embeds {
		read.embeds = append(read.embeds, embedded.pattern+" at "+embedded.pos.String())
	}
	for _, directive := range info.directives {
		read.directives = append(read.directives, directive.Text+" at "+directive.Pos.String())
	}
	return read
}

// sameRead reports whether two reads record the same.
func sameRead(left spanRead, right spanRead) bool {
	return left.header == right.header && left.readError == right.readError && left.parseError == right.parseError &&
		slices.Equal(left.imports, right.imports) && slices.Equal(left.embeds, right.embeds) &&
		slices.Equal(left.directives, right.directives)
}

// spanCorpus is every file the span is held to readGoInfo on, by name: spanCases, the files of positionFiles, this
// package's own Go files, and go/build's own testdata in the toolchain's source, which the copy is of.
func spanCorpus(test *testing.T) map[string][]byte {
	test.Helper()
	corpus := map[string][]byte{}
	for _, each := range spanCases {
		corpus["case "+each.name] = []byte(each.source)
	}
	for name, contents := range positionFiles {
		if strings.HasSuffix(name, ".go") {
			corpus["positionFiles "+name] = []byte(contents)
		}
	}
	entries, readError := os.ReadDir(".")
	if readError != nil {
		test.Fatal(readError)
	}
	own := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		contents, fileError := os.ReadFile(entry.Name())
		if fileError != nil {
			test.Fatal(fileError)
		}
		corpus[entry.Name()] = contents
		own++
	}
	testdata := filepath.Join(go_root.GoRoot(test), "src", "go", "build", "testdata")
	upstream := 0
	walkError := filepath.WalkDir(testdata, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		contents, fileError := os.ReadFile(path)
		if fileError != nil {
			return fileError
		}
		corpus[path] = contents
		upstream++
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	// A corpus without either would hold the span to nothing of the copy's or of upstream's.
	if own < 5 || upstream < 10 {
		test.Fatalf("the corpus holds %d of this package's files and %d of go/build's testdata, too few", own, upstream)
	}
	return corpus
}

// Every file's span holds all readGoInfo reads of it: a span short of the file ends on the byte past the header
// readGoInfo keeps, and readGoInfo reads the same of the span alone, and of the span followed by any tail in place of
// the rest, field by field, so nothing past the span moves what go/build reads (#11p0bcc). A whole span is the file.
func TestAHeaderSpanHoldsAllReadGoInfoReads(test *testing.T) {
	test.Parallel()
	for name, contents := range spanCorpus(test) {
		end, whole := HeaderSpan(contents)
		if end < 0 || end > len(contents) || whole && end != len(contents) {
			test.Errorf("%s: the span ends at %d, whole %t, in %d bytes", name, end, whole, len(contents))
			continue
		}
		read := readOf(contents)
		if !whole {
			start := 0
			if bytes.HasPrefix(contents, bom) {
				start = len(bom)
			}
			// The header readGoInfo keeps is the span less its byte order mark and the byte that ended the loop.
			if end-1 < start || read.header != string(contents[start:end-1]) {
				test.Errorf("%s: the span ends at %d, and readGoInfo keeps the header %q", name, end, read.header)
				continue
			}
		}
		if spanned := readOf(contents[:end]); !sameRead(spanned, read) {
			test.Errorf("%s: readGoInfo reads the span\n%+v\nand the file\n%+v", name, spanned, read)
		}
		if whole {
			continue
		}
		for _, tail := range spanTails {
			followed := append(slices.Clone(contents[:end]), tail...)
			if tailed := readOf(followed); !sameRead(tailed, read) {
				test.Errorf("%s: readGoInfo reads the span followed by %q\n%+v\nand the file\n%+v", name, tail,
					tailed, read)
			}
		}
	}
}

// A span is whole in each case readGoInfo reads on past the header, a header that does not read, a NUL in it, a file
// that ends inside it and one that imports "embed", and in no other.
func TestAHeaderSpanIsWholeWhereReadGoInfoReadsOn(test *testing.T) {
	test.Parallel()
	for _, each := range spanCases {
		if _, whole := HeaderSpan([]byte(each.source)); whole != each.whole {
			test.Errorf("%s: the span is whole %t, want %t", each.name, whole, each.whole)
		}
	}
}
