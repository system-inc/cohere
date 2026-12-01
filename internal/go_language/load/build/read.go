// cohere:copied std@go1.27.0 go/build/read.go
// cohere:until the copy of go/build/build.go beside this file goes away,
// since it is the only caller (see build.go's cohere:until).
//
// cohere: readGoInfo is the header read the copy of build.go shares across a
// run's builds, and readComments the read of a non-Go file's leading
// comments it still makes in each build. The code is unchanged but for five
// changes: the linkname dropped, which needs package unsafe imported, and
// nothing links to this copy; a directive's literal keyed, since Directive
// is go/build's here, which vet holds to keyed fields; an import's literal
// keyed, since fileImport holds one more field in build.go's copy; the
// imports made at the length the parse counted, since the run keeps them;
// and HeaderSpan added at the end, the bytes readGoInfo reads of a file,
// which a key of headers alone holds (#11p0bcc).

// Copyright 2012 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	// cohere: package unsafe served linkname alone, which the copy drops.
)

type importReader struct {
	b    *bufio.Reader
	buf  []byte
	peek byte
	err  error
	eof  bool
	nerr int
	pos  token.Position
}

var bom = []byte{0xef, 0xbb, 0xbf}

func newImportReader(name string, r io.Reader) *importReader {
	b := bufio.NewReader(r)
	// Remove leading UTF-8 BOM.
	// Per https://golang.org/ref/spec#Source_code_representation:
	// a compiler may ignore a UTF-8-encoded byte order mark (U+FEFF)
	// if it is the first Unicode code point in the source text.
	if leadingBytes, err := b.Peek(3); err == nil && bytes.Equal(leadingBytes, bom) {
		b.Discard(3)
	}
	return &importReader{
		b: b,
		pos: token.Position{
			Filename: name,
			Line:     1,
			Column:   1,
		},
	}
}

func isIdent(c byte) bool {
	return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '_' || c >= utf8.RuneSelf
}

var (
	errSyntax = errors.New("syntax error")
	errNUL    = errors.New("unexpected NUL in input")
)

// syntaxError records a syntax error, but only if an I/O error has not already been recorded.
func (r *importReader) syntaxError() {
	if r.err == nil {
		r.err = errSyntax
	}
}

// readByte reads the next byte from the input, saves it in buf, and returns it.
// If an error occurs, readByte records the error in r.err and returns 0.
func (r *importReader) readByte() byte {
	c, err := r.b.ReadByte()
	if err == nil {
		r.buf = append(r.buf, c)
		if c == 0 {
			err = errNUL
		}
	}
	if err != nil {
		if err == io.EOF {
			r.eof = true
		} else if r.err == nil {
			r.err = err
		}
		c = 0
	}
	return c
}

// readRest reads the entire rest of the file into r.buf.
func (r *importReader) readRest() {
	for {
		if len(r.buf) == cap(r.buf) {
			// Grow the buffer
			r.buf = append(r.buf, 0)[:len(r.buf)]
		}
		n, err := r.b.Read(r.buf[len(r.buf):cap(r.buf)])
		r.buf = r.buf[:len(r.buf)+n]
		if err != nil {
			if err == io.EOF {
				r.eof = true
			} else if r.err == nil {
				r.err = err
			}
			break
		}
	}
}

// peekByte returns the next byte from the input reader but does not advance beyond it.
// If skipSpace is set, peekByte skips leading spaces and comments.
func (r *importReader) peekByte(skipSpace bool) byte {
	if r.err != nil {
		if r.nerr++; r.nerr > 10000 {
			panic("go/build: import reader looping")
		}
		return 0
	}

	// Use r.peek as first input byte.
	// Don't just return r.peek here: it might have been left by peekByte(false)
	// and this might be peekByte(true).
	c := r.peek
	if c == 0 {
		c = r.readByte()
	}
	for r.err == nil && !r.eof {
		if skipSpace {
			// For the purposes of this reader, semicolons are never necessary to
			// understand the input and are treated as spaces.
			switch c {
			case ' ', '\f', '\t', '\r', '\n', ';':
				c = r.readByte()
				continue

			case '/':
				c = r.readByte()
				if c == '/' {
					for c != '\n' && r.err == nil && !r.eof {
						c = r.readByte()
					}
				} else if c == '*' {
					var c1 byte
					for (c != '*' || c1 != '/') && r.err == nil {
						if r.eof {
							r.syntaxError()
						}
						c, c1 = c1, r.readByte()
					}
				} else {
					r.syntaxError()
				}
				c = r.readByte()
				continue
			}
		}
		break
	}
	r.peek = c
	return r.peek
}

// nextByte is like peekByte but advances beyond the returned byte.
func (r *importReader) nextByte(skipSpace bool) byte {
	c := r.peekByte(skipSpace)
	r.peek = 0
	return c
}

// readKeyword reads the given keyword from the input.
// If the keyword is not present, readKeyword records a syntax error.
func (r *importReader) readKeyword(kw string) {
	r.peekByte(true)
	for i := 0; i < len(kw); i++ {
		if r.nextByte(false) != kw[i] {
			r.syntaxError()
			return
		}
	}
	if isIdent(r.peekByte(false)) {
		r.syntaxError()
	}
}

// readIdent reads an identifier from the input.
// If an identifier is not present, readIdent records a syntax error.
func (r *importReader) readIdent() {
	c := r.peekByte(true)
	if !isIdent(c) {
		r.syntaxError()
		return
	}
	for isIdent(r.peekByte(false)) {
		r.peek = 0
	}
}

// readString reads a quoted string literal from the input.
// If an identifier is not present, readString records a syntax error.
func (r *importReader) readString() {
	switch r.nextByte(true) {
	case '`':
		for r.err == nil {
			if r.nextByte(false) == '`' {
				break
			}
			if r.eof {
				r.syntaxError()
			}
		}
	case '"':
		for r.err == nil {
			c := r.nextByte(false)
			if c == '"' {
				break
			}
			if r.eof || c == '\n' {
				r.syntaxError()
			}
			if c == '\\' {
				r.nextByte(false)
			}
		}
	default:
		r.syntaxError()
	}
}

// readImport reads an import clause - optional identifier followed by quoted string -
// from the input.
func (r *importReader) readImport() {
	c := r.peekByte(true)
	if c == '.' {
		r.peek = 0
	} else if isIdent(c) {
		r.readIdent()
	}
	r.readString()
}

// readComments is like io.ReadAll, except that it only reads the leading
// block of comments in the file.
//
// readComments should be an internal detail,
// but widely used packages access it using linkname.
// Notable members of the hall of shame include:
//   - github.com/bazelbuild/bazel-gazelle
//
// Do not remove or change the type signature.
// See go.dev/issue/67401.
//
// cohere: no linkname, which needs package unsafe imported; nothing links to this copy.
func readComments(f io.Reader) ([]byte, error) {
	r := newImportReader("", f)
	r.peekByte(true)
	if r.err == nil && !r.eof {
		// Didn't reach EOF, so must have found a non-space byte. Remove it.
		r.buf = r.buf[:len(r.buf)-1]
	}
	return r.buf, r.err
}

// readGoInfo expects a Go file as input and reads the file up to and including the import section.
// It records what it learned in *info.
// If info.fset is non-nil, readGoInfo parses the file and sets info.parsed, info.parseErr,
// info.imports and info.embeds.
//
// It only returns an error if there are problems reading the file,
// not for syntax errors in the file itself.
func readGoInfo(f io.Reader, info *fileInfo) error {
	r := newImportReader(info.name, f)

	r.readKeyword("package")
	r.readIdent()
	for r.peekByte(true) == 'i' {
		r.readKeyword("import")
		if r.peekByte(true) == '(' {
			r.nextByte(false)
			for r.peekByte(true) != ')' && r.err == nil {
				r.readImport()
			}
			r.nextByte(false)
		} else {
			r.readImport()
		}
	}

	info.header = r.buf

	// If we stopped successfully before EOF, we read a byte that told us we were done.
	// Return all but that last byte, which would cause a syntax error if we let it through.
	if r.err == nil && !r.eof {
		info.header = r.buf[:len(r.buf)-1]
	}

	// If we stopped for a syntax error, consume the whole file so that
	// we are sure we don't change the errors that go/parser returns.
	if r.err == errSyntax {
		r.err = nil
		r.readRest()
		info.header = r.buf
	}
	if r.err != nil {
		return r.err
	}

	if info.fset == nil {
		return nil
	}

	// Parse file header & record imports.
	info.parsed, info.parseErr = parser.ParseFile(info.fset, info.name, info.header, parser.ImportsOnly|parser.ParseComments|parser.SkipObjectResolution)
	if info.parseErr != nil {
		return nil
	}

	// cohere: made at the length the parse counted, so the run keeps each
	// file's imports at that length (compacted) with no append regrowing them.
	if count := len(info.parsed.Imports); count > 0 {
		info.imports = make([]fileImport, 0, count)
	}

	hasEmbed := false
	for _, decl := range info.parsed.Decls {
		d, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, dspec := range d.Specs {
			spec, ok := dspec.(*ast.ImportSpec)
			if !ok {
				continue
			}
			quoted := spec.Path.Value
			path, err := strconv.Unquote(quoted)
			if err != nil {
				return fmt.Errorf("parser returned invalid quoted string: <%s>", quoted)
			}
			if !isValidImport(path) {
				// The parser used to return a parse error for invalid import paths, but
				// no longer does, so check for and create the error here instead.
				info.parseErr = &scanner.Error{Pos: info.fset.Position(spec.Pos()), Msg: "invalid import path: " + path}
				info.imports = nil
				return nil
			}
			if path == "embed" {
				hasEmbed = true
			}

			doc := spec.Doc
			if doc == nil && len(d.Specs) == 1 {
				doc = d.Doc
			}
			// cohere: keyed, since fileImport holds one more field here, the position resolved after the read.
			info.imports = append(info.imports, fileImport{path: path, pos: spec.Pos(), doc: doc})
		}
	}

	// Extract directives.
	for _, group := range info.parsed.Comments {
		if group.Pos() >= info.parsed.Package {
			break
		}
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "//go:") {
				// cohere: keyed, since Directive is go/build's, whose literals vet's composites check holds to keyed fields.
				info.directives = append(info.directives, Directive{Text: c.Text, Pos: info.fset.Position(c.Slash)})
			}
		}
	}

	// If the file imports "embed",
	// we have to look for //go:embed comments
	// in the remainder of the file.
	// The compiler will enforce the mapping of comments to
	// declared variables. We just need to know the patterns.
	// If there were //go:embed comments earlier in the file
	// (near the package statement or imports), the compiler
	// will reject them. They can be (and have already been) ignored.
	if hasEmbed {
		r.readRest()
		fset := token.NewFileSet()
		file := fset.AddFile(r.pos.Filename, -1, len(r.buf))
		var sc scanner.Scanner
		sc.Init(file, r.buf, nil, scanner.ScanComments)
		for {
			pos, tok, lit := sc.Scan()
			if tok == token.EOF {
				break
			}
			if tok == token.COMMENT && strings.HasPrefix(lit, "//go:embed") {
				// Ignore badly-formed lines - the compiler will report them when it finds them,
				// and we can pretend they are not there to help go list succeed with what it knows.
				embs, err := parseGoEmbed(fset, pos, lit)
				if err == nil {
					info.embeds = append(info.embeds, embs...)
				}
			}
		}
	}

	return nil
}

// isValidImport checks if the import is a valid import using the more strict
// checks allowed by the implementation restriction in https://go.dev/ref/spec#Import_declarations.
// It was ported from the function of the same name that was removed from the
// parser in CL 424855, when the parser stopped doing these checks.
func isValidImport(s string) bool {
	const illegalChars = `!"#$%&'()*,:;<=>?[\]^{|}` + "`\uFFFD"
	for _, r := range s {
		if !unicode.IsGraphic(r) || unicode.IsSpace(r) || strings.ContainsRune(illegalChars, r) {
			return false
		}
	}
	return s != ""
}

// parseGoEmbed parses a "//go:embed" to extract the glob patterns.
// It accepts unquoted space-separated patterns as well as double-quoted and back-quoted Go strings.
// This must match the behavior of cmd/compile/internal/noder.go.
func parseGoEmbed(fset *token.FileSet, pos token.Pos, comment string) ([]fileEmbed, error) {
	dir, ok := ast.ParseDirective(pos, comment)
	if !ok || dir.Tool != "go" || dir.Name != "embed" {
		return nil, nil
	}
	args, err := dir.ParseArgs()
	if err != nil {
		return nil, err
	}
	var list []fileEmbed
	for _, arg := range args {
		list = append(list, fileEmbed{arg.Arg, fset.Position(arg.Pos)})
	}
	return list, nil
}

// cohere: HeaderSpanVersion and HeaderSpan are ours, added beside readGoInfo, whose read they bound (#11p0bcc).

// HeaderSpanVersion is the version of HeaderSpan's rule, which a key built on the span holds, so a key kept under an
// older rule is never read as the current rule's. Bump it whenever the rule moves: where the span ends, or when it is
// the whole file.
const HeaderSpanVersion = 1

// HeaderSpan is how much of a Go file readGoInfo reads to know all it records of the file: contents[:end], from the
// file's first byte, a byte order mark among them, or the whole file when whole is set, and then end is len(contents).
// A key of contents[:end] moves whenever anything go/build reads of the file moves, and holds when only what lies past
// the span moves, a function's body, so a whole tree reader that reads only headers is keyed on them alone (#11p0bcc).
//
// end is the byte after the first byte of the first token past the imports, the byte whose read ends readGoInfo's loop
// over them. readGoInfo keeps the header short of that byte, but which byte it is decides whether the loop ends, so the
// span holds it, and every comment and space between the imports and it.
//
// whole is set in the four cases where readGoInfo reads past the header, or where a span short of the file could not
// say what it read:
//   - the import reader cannot read the header, a syntax error, after which readGoInfo reads the rest of the file
//     (readRest, below its loop) and parses it all;
//   - the header holds a NUL byte, which ends the read with an error;
//   - the file ends inside its header, which is then all of it;
//   - the header imports "embed", for which readGoInfo scans the rest of the file for //go:embed lines, their
//     positions among what it keeps. The span is whole for such a header even where readGoInfo skips the scan, a
//     header whose parse fails or that names an invalid import path: a span too whole only costs a reread.
//
// It reads through the import reader readGoInfo reads through, in readGoInfo's own order, and parses the header with
// readGoInfo's own parse, so the two never read a header two ways, and a test holds them together on a corpus. It
// moves with readGoInfo: a change there that reads further, or reads the whole file in a case of its own, is a change
// here, and of HeaderSpanVersion.
func HeaderSpan(contents []byte) (end int, whole bool) {
	reader := newImportReader("", bytes.NewReader(contents))
	// readGoInfo's loop over the package clause and the imports, line for line.
	reader.readKeyword("package")
	reader.readIdent()
	for reader.peekByte(true) == 'i' {
		reader.readKeyword("import")
		if reader.peekByte(true) == '(' {
			reader.nextByte(false)
			for reader.peekByte(true) != ')' && reader.err == nil {
				reader.readImport()
			}
			reader.nextByte(false)
		} else {
			reader.readImport()
		}
	}
	// A byte slice reads with no error of its own, so a syntax error and a NUL are the only errors the reader holds.
	switch {
	case reader.err == errSyntax:
		return len(contents), true
	case reader.err == errNUL:
		return len(contents), true
	case reader.eof:
		return len(contents), true
	}
	// The reader stopped on the byte past the imports, the last it read, and dropped a leading byte order mark, which
	// the span keeps.
	end = len(reader.buf)
	if bytes.HasPrefix(contents, bom) {
		end += len(bom)
	}
	parsed, _ := parser.ParseFile(token.NewFileSet(), "", reader.buf[:len(reader.buf)-1],
		parser.ImportsOnly|parser.ParseComments|parser.SkipObjectResolution)
	if parsed != nil {
		for _, spec := range parsed.Imports {
			if path, unquoteError := strconv.Unquote(spec.Path.Value); unquoteError == nil && path == "embed" {
				return len(contents), true
			}
		}
	}
	return end, false
}
