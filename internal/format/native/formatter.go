package native

import (
	"fmt"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/format/format_options"
	ecmascripttext "github.com/system-inc/cohere/internal/text"
)

// Formatter formats with the registered printers and one set of options.
type Formatter struct {
	Options format_options.Options
}

// standardOptions reads the standard options once: the block is compiled into the binary, so every read gives the same.
var standardOptions = sync.OnceValues(format_options.StandardOptions)

// FormatStandard is the standard format of a file a program writes, named by its path so its printer is chosen as the
// format phase chooses it. A generator writes through it, so what it writes is what the format check reads as
// formatted, and a regeneration leaves the tree as it was (#4wjhppw). The standard options, never a resolution from
// the directory the generator happens to run in, so the same inputs give the same bytes wherever it runs.
func FormatStandard(fileName string, text []byte) ([]byte, error) {
	options, standardOptionsError := standardOptions()
	if standardOptionsError != nil {
		return nil, standardOptionsError
	}
	formatted, formatError := Formatter{Options: options}.Format(fileName, string(text))
	if formatError != nil {
		return nil, fmt.Errorf("formatting %s in the standard format: %w", fileName, formatError)
	}
	return []byte(formatted), nil
}

// Handles reports whether a printer is registered for the file's type.
func (formatter Formatter) Handles(fileName string) bool {
	_, present := lookup(fileName)
	return present
}

// Format formats a file, or refuses one no printer handles, or one whose formatted text would hide a type error it
// doesn't hide now (FreedDirectiveError).
func (formatter Formatter) Format(fileName string, text string) (string, error) {
	return formatter.FormatParsed(fileName, text, nil)
}

// FormatParsed is Format with a tree of the text someone already parsed, or nil. A printer that parses
// with typescript-go takes it where it is the tree it would build, and every other printer ignores it.
func (formatter Formatter) FormatParsed(fileName string, text string, parsed *ast.SourceFile) (string, error) {
	print, present := lookup(fileName)
	if !present {
		return "", fmt.Errorf("native: no printer for %s yet", fileName)
	}

	// main/core.js's formatWithCursor, once for every language as upstream does it: the byte order mark
	// comes off before parsing and goes back on after, and carriage returns become newlines. endOfLine
	// is always "lf" (format_options.Resolve refuses anything else), so nothing converts them back.
	hasByteOrderMark := strings.HasPrefix(text, byteOrderMark)
	normalizedText := strings.TrimPrefix(text, byteOrderMark)
	if strings.Contains(normalizedText, "\r") {
		normalizedText = strings.ReplaceAll(strings.ReplaceAll(normalizedText, "\r\n", "\n"), "\r", "\n")
	}

	// The tree is of the text as given, so a byte order mark or a carriage return taken off above leaves it
	// describing other bytes, and the printer is then not offered it. It would refuse it anyway, by comparing
	// texts, but not handing it over says why.
	var formatted string
	var formatError error
	if ecmascripttext.TrimWhitespace(normalizedText) == "" {
		// core.js's coreFormat: empty or whitespace-only text formats to nothing before any parser sees it,
		// in every language. A parser that refuses empty input (JSON's) is never asked (#w6vtsrn).
		formatted = ""
	} else if printParsed, takesTree := lookupParsed(fileName); takesTree && parsed != nil &&
		parsed.Text() == normalizedText {
		formatted, formatError = printParsed(fileName, normalizedText, parsed, formatter.Options)
	} else {
		formatted, formatError = print(fileName, normalizedText, formatter.Options)
	}
	if formatError == nil {
		formatError = freedByFormatting(fileName, normalizedText, formatted)
	}
	if formatError != nil {
		return "", formatError
	}
	if hasByteOrderMark {
		formatted = byteOrderMark + formatted
	}
	return formatted, nil
}
