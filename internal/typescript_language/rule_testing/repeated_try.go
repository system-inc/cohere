package rule_testing

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// repeatedTry is a source, a repair of it and what that makes of it, as the judgement is asked of them.
type repeatedTry struct {
	sourceFile *ast.SourceFile
	diagnostic rule.Diagnostic
	rewritten  string
	// other is the word the finding's own was spelled as, empty before asRepeated.
	other string
}

// asRepeated is try with word, which stands in its source once, at place, spelled as the name that stands most often on
// the lines the repair changes, or false where no other name stands there or the source no longer parses.
func (try repeatedTry) asRepeated(word string, place int) (repeatedTry, bool) {
	source := try.sourceFile.Text()
	start, end := len(source), 0
	for _, fix := range try.diagnostic.Fixes {
		start, end = min(start, max(fix.Range.Pos(), 0)), max(end, min(fix.Range.End(), len(source)))
	}
	if start > end {
		return try, false
	}
	start = strings.LastIndexByte(source[:start], '\n') + 1
	end += strings.IndexByte(source[end:]+"\n", '\n')
	most := 0
	for from := start; from < end; from++ {
		other := wordAt(source, from)
		if other == word || !isName(other) || strings.Contains(silencedRule, other) {
			continue
		}
		if times := len(placesOfWord(source[start:end], other)); times > most {
			most, try.other = times, other
		}
	}
	if most == 0 {
		return try, false
	}
	longer := len(try.other) - len(word)
	moved := func(position int) int {
		if position > place {
			return position + longer
		}
		return position
	}
	fixes := slices.Clone(try.diagnostic.Fixes)
	for index, fix := range fixes {
		fixes[index].Range = core.NewTextRange(moved(fix.Range.Pos()), moved(fix.Range.End()))
		fixes[index].Text = respelled(fix.Text, word, try.other)
	}
	try.diagnostic.Fixes = fixes
	try.sourceFile = parsedLike(try.sourceFile, respelled(source, word, try.other))
	try.diagnostic.SourceFile = try.sourceFile
	try.rewritten = respelled(try.rewritten, word, try.other)
	// Another name can change how the text around it is read, as that of one tag of two.
	return try, len(try.sourceFile.Diagnostics()) == 0
}

// isName is whether word is one, and no keyword or number: spelled as another name, those make code nobody writes.
func isName(word string) bool {
	return word != "" && (word[0] < '0' || word[0] > '9') && scanner.StringToToken(word) == ast.KindUnknown
}

// isLeftAsItWas is whether the comments cover the same text before the repair and after it, and the finding's word
// isn't written more often. Another place of the word was put where the finding's stood, and nobody can tell the two
// apart. repaired is what the repair made of the source with the word in its own spelling.
func (try repeatedTry) isLeftAsItWas(repaired *ast.SourceFile) bool {
	return slices.Equal(coveredLines(try.sourceFile), coveredLines(parsedLike(repaired, try.rewritten))) &&
		len(placesOfWord(try.rewritten, try.other)) <= len(placesOfWord(try.sourceFile.Text(), try.other))
}

// coveredLines is each line of sourceFile that a comment of the sweep covers, without the blanks around it.
func coveredLines(sourceFile *ast.SourceFile) []string {
	var covered []string
	for _, directive := range suppression.Build(sourceFile).Directives() {
		for number, line := range strings.Split(sourceFile.Text(), "\n") {
			if slices.Contains(directive.Rules, silencedRule) && directive.Covers(silencedRule, number) {
				covered = append(covered, text.TrimWhitespace(line))
			}
		}
	}
	return covered
}

// respelled is source with word spelled as other wherever it stands.
func respelled(source string, word string, other string) string {
	var spelled strings.Builder
	from := 0
	for _, place := range placesOfWord(source, word) {
		spelled.WriteString(source[from:place] + other)
		from = place + len(word)
	}
	return spelled.String() + source[from:]
}

// parsedLike is source parsed as sourceFile was.
func parsedLike(sourceFile *ast.SourceFile, source string) *ast.SourceFile {
	return parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: sourceFile.FileName(), PathKey: sourceFile.PathKey(),
	}, source, sourceFile.ScriptKind)
}
