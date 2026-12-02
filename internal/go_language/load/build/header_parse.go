package build

import (
	"go/ast"
	"go/parser"
	"go/token"
)

// ParseHeader parses, in mode, only the part of a Go file readGoInfo parses: the header HeaderSpan names less the
// span's last byte, the one whose read ended readGoInfo's loop over the imports, or the whole file when the span is
// whole, as readGoInfo then parses all of it. A key of the span alone holds what every header read through it sees,
// which a whole-file parse would break: for a header the import reader takes and go/parser does not, two imports on
// one line in parentheses, go/parser's recovery walks into the bodies and takes a string there as an import path, so
// a body edit would move what the reader decides (#7b9japd). A leading byte order mark stays in the span, and
// go/parser skips it as readGoInfo's reader drops it. Every reader of a file's imports or package clause outside
// go/build reads through it, project's builds and load's exclusion reasons alike, so the two never disagree on a
// malformed header.
func ParseHeader(file string, contents []byte, mode parser.Mode) (*ast.File, error) {
	end, whole := HeaderSpan(contents)
	header := contents
	if !whole {
		header = contents[:end-1]
	}
	return parser.ParseFile(token.NewFileSet(), file, header, mode)
}
