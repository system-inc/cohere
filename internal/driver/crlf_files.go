package driver

import (
	"bufio"
	"fmt"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
)

// crlfFiles counts the files the formatter was handed with CRLF line endings.
//
// The standard format is LF, and formatting is never customized (Kirk's ruling), so a CRLF file is
// rewritten by `--fix` and reported by `--no-fix`, which is right. What a reader can't see is why every
// file in a fresh Windows checkout is suddenly unformatted: git's core.autocrlf, the default there,
// writes CRLF on checkout and LF on commit, so the files look changed only to cohere. One note says so
// and names the fix, rather than the formatter quietly fighting git on every run.
type crlfFiles struct {
	mutex sync.Mutex
	files map[string]struct{}
}

// observing wraps the format transform so it counts each file whose text arrives with CRLF. The format
// pass runs in parallel, so the count is guarded.
func (files *crlfFiles) observing(transform edit.Transform) edit.Transform {
	return func(fileName string, text string, parsed *ast.SourceFile) (string, error) {
		if strings.Contains(text, "\r\n") {
			files.mutex.Lock()
			if files.files == nil {
				files.files = map[string]struct{}{}
			}
			files.files[fileName] = struct{}{}
			files.mutex.Unlock()
		}
		return transform(fileName, text, parsed)
	}
}

// has reports whether fileName arrived with CRLF. A nil set holds none.
func (files *crlfFiles) has(fileName string) bool {
	if files == nil {
		return false
	}
	files.mutex.Lock()
	defer files.mutex.Unlock()
	_, held := files.files[fileName]
	return held
}

// crlfReason is what a CRLF file's would-change finding adds, so the cause and its one-line fix reach a
// default run, where the note above does not (#dr78rt8).
const crlfReason = ". It has CRLF line endings, and the standard format is LF. If git converts them on checkout " +
	"(core.autocrlf, the default on Windows), add `* text=auto eol=lf` to the repository's .gitattributes"

// report prints the note once, after the fix phase, when any file arrived with CRLF.
func (files *crlfFiles) report(out *bufio.Writer, write bool) {
	if len(files.files) == 0 {
		return
	}
	noun, them := "file has", "it"
	if len(files.files) != 1 {
		noun, them = "files have", "them"
	}
	consequence := "--no-fix reports " + them + " as unformatted"
	if write {
		consequence = "--fix rewrote " + them + " to LF"
	}
	fmt.Fprintf(out, "note: %d %s CRLF line endings, and the standard format is LF, so %s. "+
		"If git converts them on checkout (core.autocrlf, the default on Windows), add `* text=auto eol=lf` "+
		"to the repository's .gitattributes so the checkout is LF too\n", len(files.files), noun, consequence)
}
