package build

import (
	"bytes"
	"fmt"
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
	{
		name:   "comments after the imports",
		source: "package p\n\nimport \"os\"\n\n// A block\n// of comments.\n\n/* and a block */\nvar _ = os.Args\n",
	},
	{
		name:   "build line after the imports",
		source: "package p\n\nimport \"os\"\n\n//go:build linux\n\nvar _ = os.Args\n",
	},
	{name: "import comment and no import", source: "package p // import \"example.com/p\"\n\nvar x = 1\n"},
	{
		name:   "import comment and an import",
		source: "package p // import \"example.com/p\"\n\nimport \"os\"\n\nvar _ = os.Args\n",
	},
	{name: "semicolon after the last import", source: "package p; import \"os\"; var _ = os.Args\n"},
	{name: "no space after the last import", source: "package p\n\nimport \"os\"var _ = os.Args\n"},
	{name: "empty import block", source: "package p // import \"example.com/p\"\nimport ()\n// c\nvar x = 1\n"},
	{name: "invalid UTF-8 after the imports", source: "package p\n\nimport \"os\"\n\n// bad \xff\nvar _ = os.Args\n"},
	{name: "line directive after the imports", source: "package p\n\nimport \"os\"\n//line f.go:0\nvar _ = os.Args\n"},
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
	fileInformation := fileInfo{name: "span.go", fset: token.NewFileSet()}
	var read spanRead
	if readError := readGoInfo(bytes.NewReader(contents), &fileInformation); readError != nil {
		read.readError = readError.Error()
	}
	read.header = string(fileInformation.header)
	if fileInformation.parseErr != nil {
		read.parseError = fileInformation.parseErr.Error()
	}
	for _, imported := range fileInformation.imports {
		read.imports = append(read.imports, imported.path+" at "+fileInformation.fset.Position(imported.pos).String())
	}
	for _, embedded := range fileInformation.embeds {
		read.embeds = append(read.embeds, embedded.pattern+" at "+embedded.pos.String())
	}
	for _, directive := range fileInformation.directives {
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
func TestAHeaderSpanHoldsAllReadGoInformationReads(test *testing.T) {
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
func TestAHeaderSpanIsWholeWhereReadGoInformationReadsOn(test *testing.T) {
	test.Parallel()
	for _, each := range spanCases {
		if _, whole := HeaderSpan([]byte(each.source)); whole != each.whole {
			test.Errorf("%s: the span is whole %t, want %t", each.name, whole, each.whole)
		}
	}
}

// skippedRuns are the run HeaderSkip leaves out of each of spanCases that names one, contents[declaredEnd:end-1]: the
// spaces, semicolons and comments past the last import, and nothing where no import was read, since the run then
// holds the package clause's own line, which findImportComment reads (#24pasb6).
var skippedRuns = map[string]string{
	"plain":                            "\n\n",
	"no imports":                       "",
	"byte order mark":                  "\n\n",
	"block comments":                   " /* after */\n/* above the body\n */\n",
	"import blocks":                    "\n\n// F is the body's doc.\n",
	"comments after the imports":       "\n\n// A block\n// of comments.\n\n/* and a block */\n",
	"build line after the imports":     "\n\n//go:build linux\n\n",
	"import comment and no import":     "",
	"import comment and an import":     "\n\n",
	"semicolon after the last import":  "; ",
	"no space after the last import":   "",
	"empty import block":               "\n// c\n",
	"invalid UTF-8 after the imports":  "\n\n// bad \xff\n",
	"line directive after the imports": "\n//line f.go:0\n",
}

// collapsed is contents with the run HeaderSkip leaves out cut to one newline, and then tail in place of the rest
// past the byte that ends the run: what a reader of the run would read differently. A file with no run left out, one
// with no import among them, is kept as it is up to that byte, since all of it is keyed.
func collapsed(contents []byte, declaredEnd int, end int, tail []byte) []byte {
	if declaredEnd == end-1 {
		return slices.Concat(contents[:end], tail)
	}
	return slices.Concat(contents[:declaredEnd], []byte("\n"), contents[end-1:end], tail)
}

// headerReadsOf is what go/build reads of a header past readGoInfo, its import comment and its constraint lines, for
// two headers to compare.
func headerReadsOf(header string) string {
	comment, line := findImportComment([]byte(header))
	trimmed, goBuild, sawBinaryOnly, parseError := parseFileHeader([]byte(header))
	return fmt.Sprintf("import comment %q at %d, header %q, go:build %q, binary only %t, error %v", comment, line,
		trimmed, goBuild, sawBinaryOnly, parseError)
}

// Every file's skipped run holds nothing readGoInfo records but its parse error (#24pasb6): HeaderSkip shares
// HeaderSpan's end and whole, its run ends on the last import's closing byte, and readGoInfo reads the same of the file
// with its run cut to one newline, followed by the rest or by any tail, as of the file, the header's own bytes aside,
// wherever HeaderKeyed keys the two alike, as does go/build's read of the import comment and constraint lines. Where
// the two read differently, HeaderKeyed keys them apart.
func TestASkippedRunHoldsNothingReadGoInformationRecordsButItsParseError(test *testing.T) {
	test.Parallel()
	collapsedApart := 0
	for name, contents := range spanCorpus(test) {
		declaredEnd, end, whole := HeaderSkip(contents)
		spanEnd, spanWhole := HeaderSpan(contents)
		if end != spanEnd || whole != spanWhole {
			test.Errorf("%s: HeaderSkip ends at %d, whole %t, and HeaderSpan at %d, whole %t", name, end, whole,
				spanEnd, spanWhole)
			continue
		}
		if whole {
			if declaredEnd != end {
				test.Errorf("%s: a whole file's declared end is %d of %d", name, declaredEnd, end)
			}
			continue
		}
		if declaredEnd < 0 || declaredEnd > end-1 {
			test.Errorf("%s: the declared end is %d, past the span's %d", name, declaredEnd, end)
			continue
		}
		// A run left out begins past an import's last byte, its closing quote or its block's parenthesis.
		if declaredEnd < end-1 && declaredEnd > 0 && !strings.ContainsRune("\"`)", rune(contents[declaredEnd-1])) {
			test.Errorf("%s: the run %q begins past %q, no import's last byte", name, contents[declaredEnd:end-1],
				contents[declaredEnd-1])
		}
		read := readOf(contents)
		for _, tail := range append([][]byte{contents[end:]}, stringsAsBytes(spanTails)...) {
			copied := collapsed(contents, declaredEnd, end, tail)
			if !bytes.Equal(HeaderKeyed(copied), HeaderKeyed(contents)) {
				collapsedApart++
				continue
			}
			copiedRead := readOf(copied)
			if headerReadsOf(copiedRead.header) != headerReadsOf(read.header) {
				test.Errorf(
					"%s: go/build reads the header copied collapsed followed by %q as\n%s\nand the file's as\n%s",
					name,
					tail,
					headerReadsOf(copiedRead.header),
					headerReadsOf(read.header),
				)
			}
			// The header's own bytes differ by design, the run cut to one newline.
			copiedRead.header = read.header
			if !sameRead(copiedRead, read) {
				test.Errorf(
					"%s: readGoInfo reads the file copied collapsed followed by %q\n%+v\nand the file\n%+v",
					name,
					tail,
					copiedRead,
					read,
				)
			}
		}
	}
	// The two cases whose run the parse reports an error in, each with the rest and every tail.
	if want := 2 * (1 + len(spanTails)); collapsedApart != want {
		test.Errorf("%d collapsed files keyed apart from their file, want %d", collapsedApart, want)
	}
}

// stringsAsBytes is each of texts as bytes.
func stringsAsBytes(texts []string) [][]byte {
	all := make([][]byte, 0, len(texts))
	for _, text := range texts {
		all = append(all, []byte(text))
	}
	return all
}

// HeaderSkip leaves out of each case exactly the run skippedRuns names: the spaces, semicolons and comments past the
// last import, and nothing in a file with no import, whose run holds the package clause's import comment.
func TestHeaderSkipLeavesOutOnlyTheRunPastTheLastImport(test *testing.T) {
	test.Parallel()
	named := 0
	for _, each := range spanCases {
		run, isNamed := skippedRuns[each.name]
		if !isNamed {
			continue
		}
		named++
		declaredEnd, end, whole := HeaderSkip([]byte(each.source))
		if whole || each.source[declaredEnd:end-1] != run {
			test.Errorf("%s: HeaderSkip leaves out %q, whole %t, want %q", each.name, each.source[declaredEnd:end-1],
				whole, run)
		}
	}
	if named != len(skippedRuns) {
		test.Errorf("%d of skippedRuns' %d cases are among spanCases", named, len(skippedRuns))
	}
}

// HeaderKeyed keys a header's parse error in place of its skipped run (#24pasb6): each error go/scanner reports from
// inside a comment there, an invalid UTF-8 encoding in a line comment and in a block comment, a byte order mark and a
// malformed `//line` directive, moves it against a plain comment, and a plain comment reworded leaves it. In a file
// with no import the run is keyed whole, so its package clause's import comment moves it.
func TestHeaderKeyedHoldsTheSkippedRunsParseError(test *testing.T) {
	test.Parallel()
	const file = "package p\n\nimport \"os\"\n\n// fine\n\nvar _ = os.Args\n"
	base := HeaderKeyed([]byte(file))
	for _, each := range []struct {
		name    string
		comment string
		moves   bool
	}{
		{name: "a plain comment reworded", comment: "// fine, and reworded"},
		{name: "a line comment holding invalid UTF-8", comment: "// bad \xff here", moves: true},
		{name: "a block comment holding invalid UTF-8", comment: "/* bad \xff */", moves: true},
		{name: "a byte order mark", comment: "// bom \ufeff here", moves: true},
		{name: "a line directive at line 0", comment: "//line f.go:0", moves: true},
		{name: "a line directive at column x", comment: "//line f.go:9:x", moves: true},
	} {
		keyed := HeaderKeyed([]byte(strings.Replace(file, "// fine", each.comment, 1)))
		if moved := !bytes.Equal(keyed, base); moved != each.moves {
			test.Errorf("%s: HeaderKeyed moved %t, want %t:\n%q\n%q", each.name, moved, each.moves, keyed, base)
		}
	}
	const noImport = "package p // import \"example.com/p\"\n\nvar x = 1\n"
	if bytes.Equal(HeaderKeyed([]byte(noImport)),
		HeaderKeyed([]byte(strings.Replace(noImport, "example.com/p", "example.com/q", 1)))) {
		test.Error("the import comment of a file with no import was left out of HeaderKeyed")
	}
}
