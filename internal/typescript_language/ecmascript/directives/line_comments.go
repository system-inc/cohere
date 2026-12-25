package directives

import (
	"regexp"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/text"
)

// lineCommentPrefixes begin the comments whose reader can't be asked: other tools', and the one cohere's formatter
// honors, since a package that imported the formatter would be rebuilt with it.
//
// TypeScript folds code between a `#region` and an `#endregion` in line comments alone, and TSLint reads its word only
// at a comment's start, where a block has a star. Two are not here. A `biome-ignore` goes on working in a block,
// because Biome reads every line of one. A `prettier-ignore` is an ordinary comment to cohere's formatter (#ft27ahs).
var lineCommentPrefixes = []string{
	"cohere-format-ignore", "istanbul ", "c8 ", "v8 ", "#__PURE__", "global ", "globals ", "exported ",
	"#region", "#endregion", "tslint:",
}

// lineCommentPatterns are the comments other tools read by more than how they begin, each as its reader matches it.
var lineCommentPatterns = []*regexp.Regexp{
	// A license esbuild and terser keep in a bundle, with no space before the mark.
	// https://esbuild.github.io/api/#legal-comments
	// https://github.com/terser/terser/blob/master/lib/output.js (is_some_comments)
	regexp.MustCompile(`^//!`),
	// VS Code's own marker, with or without the `#`. It heads a section of the minimap with whatever follows the word,
	// so `// region names are sorted` is one as well.
	// https://github.com/microsoft/vscode/blob/main/extensions/typescript-basics/language-configuration.json
	regexp.MustCompile(`^//\s*#?(?:end)?region\b`),
	// Where a file's source map is.
	// https://github.com/microsoft/TypeScript/blob/v5.9.3/src/compiler/sourcemap.ts (sourceMapCommentRegExp)
	regexp.MustCompile(`^//[@#] sourceMappingURL=.`),
	// What TypeScript 5 writes into an AMD module. The compiler cohere is built on reads neither.
	// https://github.com/microsoft/TypeScript/blob/v5.9.3/src/compiler/utilities.ts (isRecognizedTripleSlashComment)
	regexp.MustCompile(`^///\s*<amd-(?:module|dependency)\s.*?/>`),
	// Deno wants the word first in its comment, where a block has a star.
	// https://github.com/denoland/deno_lint/blob/main/src/ignore_directives.rs (parse_ignore_comment)
	regexp.MustCompile(`^//\s*deno-lint-ignore(?:-file)?(?:\s|$)`),
}

// IsReadAsALineComment reports a line comment, by its full source text, that a tool with no reader here reads, and
// wouldn't read as a line of a block. The comments cohere and TypeScript read are asked of Recognize,
// ParseLineCommentRange and IsReadForTheWholeFile.
func IsReadAsALineComment(commentText string) bool {
	afterSlashes, isLine := strings.CutPrefix(commentText, "//")
	if !isLine {
		return false
	}
	body := text.TrimWhitespace(afterSlashes)
	return slices.ContainsFunc(lineCommentPrefixes, func(prefix string) bool {
		return strings.HasPrefix(body, prefix)
	}) || slices.ContainsFunc(lineCommentPatterns, func(pattern *regexp.Regexp) bool {
		return pattern.MatchString(commentText)
	})
}
