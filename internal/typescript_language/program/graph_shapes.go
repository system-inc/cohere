package program

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/zeebo/xxh3"
)

// Shapes: what an importer can see of a file.
//
// A file's shape is the hash of all its text but the spacing and plain comments between its tokens. Function bodies are
// in it whole, along with modifiers, annotations, initializers, parameters, decorators, JSDoc and pragma comments, so
// anything the compiler or a rule reads off an imported declaration moves the shape when it changes. A plain comment
// is the one edit that reaches no importer, and the one a shape is for: keyed on bytes, a comment appended to a file
// looked like an export edit, and every type-aware rule ran again on every importer (#zqsdzbq, found by
// @system_cohere).
//
// A type the compiler infers from a file is not in its shape and needs no place there. It comes of the file's own
// syntax and of the types that syntax reaches, and an importer's fingerprint covers both: this file's shape, and that
// of every file it imports. The file's declaration output was once hashed beside the syntax, and over 180 commits of
// three applications it moved no fingerprint the syntax left still (#r246brh). Computing it took the checker, an emit
// for each file, and had no ceiling: one ESLint config, its type inferred from its plugins' objects, ran nine minutes
// and grew to 17 GB (#5txm9gg).
//
// Function bodies stay in it because no rule for leaving them out held. The compiler reads into a body from outside
// it in many ways: a type a body declares and hands out, a variable it assigns, a `this` in it. Leaving out the bodies
// nothing outside can read would save 465 file checks of 88,959, over 60 commits of each of two large applications,
// and every rule tried for which bodies those are let a stale answer through (#qbqfw0w).
//
// A rule can reach a plain comment in another file only by reading that file's text, which the guard counts as reading
// into a body (TestRulesClaimShapesOnlyWhereTheScanAllowsIt). Positions are not in a shape either: a comment moves
// every declaration below it, and leaves their order in the file.

// FileShape is one file's recorded shape, with the version of the bytes it was computed from. Syntax is the shape
// itself (syntaxVersion).
type FileShape struct {
	Version string
	Syntax  string
}

// FileVersion is a file's version as the compiler defines it: the xxh3 hash of its text, in hex.
func FileVersion(text string) string {
	sum := xxh3.HashString128(text).Bytes()
	return hex.EncodeToString(sum[:])
}

// syntaxDefinition prefixes every syntax syntaxVersion computes, and moves when what it covers does.
// 4: a comment that holds a `#` and no `@` is a plain one.
// 3: function bodies are in it (#qbqfw0w).
// 2: whitespace and plain comments outside bodies are left out.
const syntaxDefinition = "syntax4:"

// FileShapes returns every project file's shape, keyed by file name, and how many were computed rather than carried
// forward from previous. One is carried while the file's bytes and what a syntax covers are the same. It reads the
// parse alone, so it costs no checker.
func (graph *Graph) FileShapes(previous map[string]FileShape) (map[string]FileShape, int) {
	projectFiles := graph.ProjectFiles()
	computed := make([]bool, len(projectFiles))
	shapes := make([]FileShape, len(projectFiles))
	workers := runtime.NumCPU()
	var waitGroup sync.WaitGroup
	for worker := range workers {
		waitGroup.Go(func() {
			for index := worker; index < len(projectFiles); index += workers {
				sourceFile := projectFiles[index]
				version := FileVersion(sourceFile.Text())
				recorded := previous[sourceFile.FileName().AsString()]
				if recorded.Version == version && strings.HasPrefix(recorded.Syntax, syntaxDefinition) {
					shapes[index] = recorded
					continue
				}
				shapes[index], computed[index] = FileShape{Version: version, Syntax: syntaxVersion(sourceFile)}, true
			}
		})
	}
	waitGroup.Wait()
	byName, count := make(map[string]FileShape, len(projectFiles)), 0
	for index, sourceFile := range projectFiles {
		byName[sourceFile.FileName().AsString()] = shapes[index]
		if computed[index] {
			count++
		}
	}
	return byName, count
}

// syntaxVersion is the version of a file's SyntaxText, or of its whole text for a declaration file, which reaches
// importers through the global component, and a JSON module, which has no comments the compiler takes.
func syntaxVersion(sourceFile *ast.SourceFile) string {
	if sourceFile.IsDeclarationFile || ast.IsJsonSourceFile(sourceFile) {
		return syntaxDefinition + FileVersion(sourceFile.Text())
	}
	return syntaxDefinition + FileVersion(SyntaxText(sourceFile))
}

// SyntaxText is a file's text with each stretch of spacing and plain comments between tokens reduced to one separator
// (keptTrivia). An edit to a plain comment or to how much spacing there is leaves it unchanged, and an edit to
// anything else changes it, a line break where there was none included. A file that holds it has the same one.
//
// Trivia is found from the parse, never by scanning the text on its own: each node's leading trivia runs
// from its full start to its first token, which the parser fixed, so a regular expression or a string
// holding "//" cannot be mistaken for a comment. Text between JSX tags has no trivia, its spaces and slashes being
// what it says. Trivia between tokens that start no node, before a closing brace say, is kept, which can only make the
// shape move more often.
func SyntaxText(sourceFile *ast.SourceFile) string {
	text := sourceFile.Text()
	var syntax strings.Builder
	kept := 0
	// Nodes are visited in the order of their text, and a node starts where the one it holds first does, so each
	// stretch of trivia is met once here and every later node that starts with it finds it taken.
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if start := node.Pos(); start >= kept && node.Kind != ast.KindJsxText {
			if tokenStart := scanner.SkipTrivia(text, start); tokenStart > start && tokenStart <= len(text) {
				syntax.WriteString(text[kept:start])
				syntax.WriteString(keptTrivia(text, start, tokenStart))
				kept = tokenStart
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	syntax.WriteString(text[kept:])
	return syntax.String()
}

// keptTrivia is what a stretch of trivia contributes to the syntax: each comment something can read without the text
// (isReadableComment), and one separator before, between and after them where the stretch held any spacing or plain
// comment, so two tokens never run together. A separator is a line break when what it stands for held one, and a
// space otherwise. A line break can end a statement, and it says which declaration a doc comment beside it belongs to,
// so each stays on the side of the comment it was on. At the start or the end of the file, with no token on one side,
// there is none. A stretch holding anything but whitespace and comments, a conflict marker or a shebang, is kept whole.
//
// The stretch is walked here rather than through the scanner's comment ranges, which follow the language's
// convention that a comment on the same line as the token before it belongs to that token, and so never
// list it. The stretch is known to be trivia, from the parse, so walking it alone is safe.
func keptTrivia(text string, start int, end int) string {
	var trivia strings.Builder
	separator := ""
	for position := start; position < end; {
		comment := ""
		character, size := utf8.DecodeRuneInString(text[position:end])
		switch {
		case isLineBreak(character):
			separator = "\n"
			position += size
			continue
		case character == ' ' || character == '\t' || character == '\v' || character == '\f':
			separator = cmp.Or(separator, " ")
			position += size
			continue
		case strings.HasPrefix(text[position:end], "//"):
			comment = text[position:end]
			if length := strings.IndexFunc(comment, isLineBreak); length >= 0 {
				comment = comment[:length]
			}
		case strings.HasPrefix(text[position:end], "/*"):
			closing := strings.Index(text[position+2:end], "*/")
			if closing < 0 {
				return text[start:end]
			}
			comment = text[position : position+closing+4]
		default:
			return text[start:end]
		}
		switch {
		case isReadableComment(comment):
			if start > 0 || trivia.Len() > 0 {
				trivia.WriteString(separator)
			}
			trivia.WriteString(comment)
			separator = ""
		case strings.ContainsFunc(comment, isLineBreak):
			separator = "\n"
		default:
			separator = cmp.Or(separator, " ")
		}
		position += len(comment)
	}
	if end < len(text) && (start > 0 || trivia.Len() > 0) {
		trivia.WriteString(separator)
	}
	return trivia.String()
}

// isLineBreak reports whether the compiler takes a character for the end of a line.
func isLineBreak(character rune) bool {
	return character == '\n' || character == '\r' || character == '\u2028' || character == '\u2029'
}

// isReadableComment reports a comment something may read without scanning text: JSDoc, which the parser attaches to
// declarations, a `///` line, and any that holds an `@`. Every directive and pragma of the compiler's is written with
// one, and on any line of a block comment, wherever the comment starts: `/* a note`, then ` * @jsx h */`, sets the
// file's JSX types. An `@` in an address keeps a comment that could go, which moves the shape when it is edited and
// never hides a change. A `#` marks a source map or a bundler's note, which the compiler never reads.
func isReadableComment(comment string) bool {
	return strings.HasPrefix(comment, "/**") && comment != "/**/" || strings.HasPrefix(comment, "///") ||
		strings.Contains(comment, "@")
}

// ShapeFingerprints gives each project file a hash of everything its types can depend on, like TypeFingerprints, except
// that what it hashes of every other file in its import closure is that file's shape rather than its bytes. A comment
// in a file imported by half the tree changes its own fingerprint and nobody else's.
//
// The file's own bytes are still in its fingerprint, all of them: a rule reads its own file's comments too.
// The files of TypeFingerprints' global component are hashed bytes and all, since a global declaration changes
// types everywhere without being imported, and what they import is hashed by its shape, as any importer's is.
//
// It is sound for the type check, and for a rule that reads no plain comment, raw text or position in another file
// (rule.TypeReachShapes). Any other rule stays on TypeFingerprints.
func (graph *Graph) ShapeFingerprints(shapes map[string]FileShape) map[tspath.PathKey][sha256.Size]byte {
	projectFiles := graph.ProjectFiles()
	parts := graph.typeGraph()

	shown := make(map[tspath.PathKey][sha256.Size]byte, len(projectFiles))
	for _, sourceFile := range projectFiles {
		syntax := shapes[sourceFile.FileName().AsString()].Syntax
		if syntax == "" {
			// No shape means the bytes stand in, as they would for a file never computed.
			syntax = FileVersion(sourceFile.Text())
		}
		shown[sourceFile.PathKey()] = sha256.Sum256([]byte(syntax))
	}
	components := parts.fingerprints(graph.Anchor, shown)

	fingerprints := make(map[tspath.PathKey][sha256.Size]byte, len(projectFiles))
	for _, sourceFile := range projectFiles {
		hash := sha256.New()
		component := components[sourceFile.PathKey()]
		content := parts.contents[sourceFile.PathKey()]
		hash.Write(component[:])
		hash.Write(content[:])
		var sum [sha256.Size]byte
		copy(sum[:], hash.Sum(nil))
		fingerprints[sourceFile.PathKey()] = sum
	}
	return fingerprints
}
