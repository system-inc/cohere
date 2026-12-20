package driver

import (
	"bufio"
	"bytes"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A file handed to the formatter with CRLF is counted once, however many passes it takes, and the note
// names the count and the .gitattributes line. A tree with none prints nothing.
func TestCrlfFilesAreNamedOnceWithTheFix(test *testing.T) {
	test.Parallel()
	var lineEndings crlfFiles
	transform := lineEndings.observing(func(fileName string, text string, _ *ast.SourceFile) (string, error) {
		return strings.ReplaceAll(text, "\r\n", "\n"), nil
	})

	var group sync.WaitGroup
	for _, file := range []struct{ name, text string }{
		{"a.ts", "export const a = 1;\r\n"},
		{"a.ts", "export const a = 1;\n"},
		{"b.ts", "export const b = 2;\r\nexport const c = 3;\r\n"},
		{"lf.ts", "export const lf = 4;\n"},
	} {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, transformError := transform(file.name, file.text, nil); transformError != nil {
				test.Error(transformError)
			}
		}()
	}
	group.Wait()

	var checked bytes.Buffer
	checkedStream := bufio.NewWriter(&checked)
	lineEndings.report(checkedStream, false)
	flushStream(test, checkedStream)
	if got := checked.String(); !strings.HasPrefix(
		got,
		"note: 2 files have CRLF line endings, and the standard format is LF, so --no-fix reports them as unformatted.",
	) ||
		!strings.Contains(got, "add `* text=auto eol=lf` to the repository's .gitattributes") {
		test.Fatalf("the note reads %q", got)
	}

	var written bytes.Buffer
	writtenStream := bufio.NewWriter(&written)
	lineEndings.report(writtenStream, true)
	flushStream(test, writtenStream)
	if !strings.Contains(written.String(), "so --fix rewrote them to LF.") {
		test.Fatalf("a writing run's note reads %q", written.String())
	}

	var none crlfFiles
	var quiet bytes.Buffer
	quietStream := bufio.NewWriter(&quiet)
	none.report(quietStream, false)
	flushStream(test, quietStream)
	if quiet.Len() != 0 {
		test.Fatalf("a tree with no CRLF printed %q", quiet.String())
	}
}

// A CRLF file's would-change finding carries the cause and the .gitattributes line, since the note above
// prints only under --verbose; a file `--fix` would change for any other reason says nothing about line
// endings (#dr78rt8). Both through a whole run, in process, so the name the formatter saw and the name the finding
// prints are proven to be the same file.
func TestACrlfFilesWouldChangeFindingSaysWhy(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": fixScopeTsconfig,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			"{ \"extends\": \"./NexusCohere.jsonc\", \"rules\": {} }\n",
		),
		"NexusCohere.jsonc": "{ \"format\": { \"ignore\": [] } }\n",
		// Formatted but for its line endings.
		"Windows.ts": "export const windows = 1;\r\nexport const checkout = 2;\r\n",
		// Line endings already LF, and unformatted.
		"Ugly.ts": "export const ugly   =   1\n",
	})

	output, _ := runCohereInProcess(test, root, "--no-fix", "--format-all", "--no-cache")
	lines := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		for _, name := range []string{"Windows.ts", "Ugly.ts"} {
			if strings.Contains(line, name+":1:1 - --fix would rewrite this file") {
				lines[name] = line
			}
		}
	}
	if !strings.Contains(lines["Windows.ts"], "It has CRLF line endings, and the standard format is LF") ||
		!strings.Contains(lines["Windows.ts"], "add `* text=auto eol=lf` to the repository's .gitattributes") {
		test.Errorf("the CRLF file's finding does not say why or give the fix: %q\n%s", lines["Windows.ts"], output)
	}
	if lines["Ugly.ts"] == "" {
		test.Fatalf("the unformatted LF file has no would-change finding, so the control proves nothing:\n%s", output)
	}
	// "CRLF line endings" rather than "CRLF": the test's own temporary directory is named after it.
	if strings.Contains(lines["Ugly.ts"], "CRLF line endings") {
		test.Errorf("an LF file's finding names CRLF: %q", lines["Ugly.ts"])
	}
}
