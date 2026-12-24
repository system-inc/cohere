package program

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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
// reaches no importer, unless it sits where the compiler prints a file's own text, and those are kept. It is the edit
// a shape is for: keyed on bytes, a comment appended to a file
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
// A rule can reach a plain comment in another file only by reading that file's text, which the guard refuses a rule
// keyed on shapes (TestRulesClaimShapesOnlyWhereTheScanAllowsIt). Positions are not in a shape either: a comment moves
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
// 4: the text the compiler prints and the column of a doc comment are in it, a line break inside a comment is told
// from one outside it, code after a JavaScript doc comment stays, and a comment that holds a `#` and no `@` is a
// plain one.
// 3: function bodies are in it (#qbqfw0w).
// 2: whitespace and plain comments outside bodies are left out.
const syntaxDefinition = "syntax4:"

// FileShapes returns every project file's shape, keyed by file name, and how many were computed rather than carried
// forward from previous. One is carried while the file's bytes and what a syntax covers are the same. It reads the
// parse alone, so it costs no checker.
//
// A run computes shapes while its checkers are being made, and making them binds every file, which writes the flags of
// nodes a shape reads. So each file is bound before its shape is read. A file is bound once, whoever asks first, so a
// worker does work the checkers would, or waits for that one file. A shape carried forward reads no node, and its file
// is left alone.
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
				// Asked for the binding alone, which orders the read after it. The type check reports what it found.
				graph.Program.GetBindDiagnostics(context.Background(), sourceFile)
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
	text, columns := reducedText(sourceFile, "")
	return syntaxDefinition + FileVersion(fmt.Sprintf("%v\x00%s", columns, text))
}

// SyntaxText is a file's text with each stretch of spacing and plain comments between tokens reduced to one separator
// (keptTrivia), but inside a name the compiler prints as written (isSpelledOutName). An edit to a plain comment or to
// how much spacing there is leaves it unchanged anywhere else, and any other edit changes it, a line break where there
// was none included. A file that holds it has the same one, and the same shape unless a doc comment on more than one
// line moved sideways (docCommentColumn).
//
// It reads the flags of the file's nodes, so it is not to be called while something may be binding the file.
func SyntaxText(sourceFile *ast.SourceFile) string {
	text, _ := reducedText(sourceFile, "")
	return text
}

// PaddedSyntaxText is a file's SyntaxText with comment, a plain one that holds no line break, in every stretch its
// separators stand for. It has the file's own SyntaxText, and the same shape but where a doc comment moved sideways,
// while every node after the first gap sits somewhere else and is longer by what is inside it. A rule that reads where
// another file's nodes sit, or how long they are, answers differently.
func PaddedSyntaxText(sourceFile *ast.SourceFile, comment string) string {
	text, _ := reducedText(sourceFile, comment)
	return text
}

// reducedText is a file's SyntaxText, padded with a comment when one is given (PaddedSyntaxText), and the column of
// each doc comment whose words depend on it (docCommentColumn).
//
// Trivia is found from the parse, never by scanning the text on its own: each node's leading trivia runs from its
// full start to its first token, which the parser fixed, so a regular expression or a string holding "//" cannot be
// mistaken for a comment. Text between JSX tags has no trivia, its spaces and slashes being what it says. A node the
// parser made from a JavaScript file's doc comment sits inside the comment, where what follows it is no trivia of the
// file's, so it is not visited, nor what it holds. Trivia between tokens that start no node, before a closing brace
// say, is kept, which can only make the shape move more often.
//
// The compiler prints a declaration's name as its file spells it, comments and spacing included, so whatever can be one
// and is more than a token is kept as written inside (isSpelledOutName).
func reducedText(sourceFile *ast.SourceFile, padding string) (string, []int) {
	text := sourceFile.Text()
	var syntax strings.Builder
	columns := []int{}
	kept := 0
	// The left side of the assignment being visited, when it can declare a member: `made[key] = 1` declares one of
	// made, whose name is all of it.
	var assigned *ast.Node
	// Nodes are visited in the order of their text, and a node starts where the one it holds first does, so each
	// stretch of trivia is met once here and every later node that starts with it finds it taken.
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Flags&ast.NodeFlagsReparsed != 0 {
			return false
		}
		if start := node.Pos(); start >= kept && node.Kind != ast.KindJsxText {
			if tokenStart := scanner.SkipTrivia(text, start); tokenStart > start && tokenStart <= len(text) {
				syntax.WriteString(text[kept:start])
				trivia, docColumns := keptTrivia(text, start, tokenStart, padding)
				syntax.WriteString(trivia)
				columns = append(columns, docColumns...)
				kept = tokenStart
			}
		}
		if node == assigned || isSpelledOutName(node) {
			return false
		}
		if ast.IsAssignmentExpression(node, true) && ast.IsAccessExpression(node.AsBinaryExpression().Left) {
			assigned = node.AsBinaryExpression().Left
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	syntax.WriteString(text[kept:])
	return syntax.String(), columns
}

// isSpelledOutName reports whether a node can be a declaration's name and is more than one token: a computed one,
// `[/* why */ key]`, or a destructuring pattern, which names a class or function it is initialized with.
func isSpelledOutName(node *ast.Node) bool {
	return node.Kind == ast.KindComputedPropertyName || ast.IsBindingPattern(node)
}

// The separators a stretch of trivia is reduced to, weakest first. The compiler takes two kinds of line break: any ends
// a statement where one can, and only a line feed or a carriage return outside a comment gives the comments after it to
// the token they lead, as a doc comment is given to its declaration. A line separator is the first kind and not the
// second, so it stands for a break inside a comment too.
const (
	triviaSpace         = " "
	triviaStatementEnd  = "\u2028"
	triviaLineBreak     = "\n"
	triviaSeparatorless = ""
)

// strongerSeparator is whichever of two separators says more, so one stands for all the trivia it replaced.
func strongerSeparator(first string, second string) string {
	for _, separator := range []string{triviaLineBreak, triviaStatementEnd, triviaSpace} {
		if first == separator || second == separator {
			return separator
		}
	}
	return triviaSeparatorless
}

// keptTrivia is what a stretch of trivia contributes to the syntax: each comment something can read without the text
// (isReadableComment), and one separator before, between and after them where the stretch held any spacing or plain
// comment, so two tokens never run together. The compiler's scanner reads the same from it as from the whole stretch:
// whether a line breaks before the next token, and which readable comments trail one token and lead the next. The
// columns are those of the doc comments whose words depend on where they start (docCommentColumn). At the start or the
// end of the file, with no token on one side, there is no separator there. A stretch holding anything but whitespace
// and comments, a conflict marker or a shebang, is kept whole.
//
// The stretch is walked here rather than through the scanner's comment ranges, which follow the language's
// convention that a comment on the same line as the token before it belongs to that token, and so never
// list it. The stretch is known to be trivia, from the parse, so walking it alone is safe.
func keptTrivia(text string, start int, end int, padding string) (string, []int) {
	var trivia strings.Builder
	columns := []int{}
	separator := triviaSeparatorless
	for position := start; position < end; {
		comment := ""
		character, size := utf8.DecodeRuneInString(text[position:end])
		switch {
		case character == '\n' || character == '\r':
			separator = triviaLineBreak
			position += size
			continue
		case isLineBreak(character):
			separator = strongerSeparator(separator, triviaStatementEnd)
			position += size
			continue
		case character == ' ' || character == '\t' || character == '\v' || character == '\f':
			separator = strongerSeparator(separator, triviaSpace)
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
				return text[start:end], nil
			}
			comment = text[position : position+closing+4]
		default:
			return text[start:end], nil
		}
		switch {
		case isReadableComment(comment):
			if start > 0 || trivia.Len() > 0 {
				trivia.WriteString(padded(separator, padding))
			}
			trivia.WriteString(comment)
			if column, matters := docCommentColumn(text, position, comment); matters {
				columns = append(columns, column)
			}
			separator = triviaSeparatorless
		case strings.ContainsFunc(comment, isLineBreak):
			separator = strongerSeparator(separator, triviaStatementEnd)
		default:
			separator = strongerSeparator(separator, triviaSpace)
		}
		position += len(comment)
	}
	if end < len(text) && (start > 0 || trivia.Len() > 0) {
		trivia.WriteString(padded(separator, padding))
	}
	return trivia.String(), columns
}

// padded is separator with a plain comment beside it, which keptTrivia reduces to the same separator: between two of
// it, so what follows a line break still starts its line. Where nothing separates two tokens nothing is put between
// them.
func padded(separator string, comment string) string {
	if comment == "" || separator == triviaSeparatorless {
		return separator
	}
	return separator + comment + separator
}

// docCommentColumn is where on its line a comment starts, and whether that changes what the compiler takes its words to
// be. It strips the later lines of a doc comment by the column of the first when words follow the `/**`, so moving the
// comment sideways can change the spaces in a `@deprecated` reason a message prints.
func docCommentColumn(text string, position int, comment string) (column int, matters bool) {
	end := strings.IndexAny(comment, "\r\n")
	if !strings.HasPrefix(comment, "/**") || end < 0 || strings.Trim(comment[:end], "/* \t") == "" {
		return 0, false
	}
	return position - (strings.LastIndex(text[:position], "\n") + 1), true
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

// OwnShapeFingerprints is ShapeFingerprints over the graph's own Shapes, made once: the type check's reuse, the walk
// and the duplicates report each ask, and the first two at the same time. Asked only once Shapes is set, which
// nothing sets again. The callers only read it.
func (graph *Graph) OwnShapeFingerprints() map[tspath.PathKey][sha256.Size]byte {
	graph.shapeFingerprintsOnce.Do(func() {
		graph.shapeComponents = graph.shapeComponentsOver(graph.Shapes)
		graph.shapeFingerprints = graph.withOwnText(graph.shapeComponents)
	})
	return graph.shapeFingerprints
}

// ShapeFingerprints gives each file the type check reports on (CheckedFiles) a hash of everything its types can depend
// on, like TypeFingerprints, except that what it hashes of every other file in its import closure is that file's shape
// rather than its bytes. A comment in a file imported by half the tree changes its own fingerprint and nobody else's.
//
// The file's own bytes are still in its fingerprint, all of them: a rule reads its own file's comments too.
// The files of TypeFingerprints' global component are hashed bytes and all, since a global declaration changes
// types everywhere without being imported, and what they import is hashed by its shape, as any importer's is.
//
// It is made for the type check, and for a rule that reads no plain comment, raw text or position in another file
// (rule.TypeReachShapes). Any other rule stays on TypeFingerprints.
func (graph *Graph) ShapeFingerprints(shapes map[string]FileShape) map[tspath.PathKey][sha256.Size]byte {
	return graph.withOwnText(graph.shapeComponentsOver(shapes))
}

// shapeComponentsOver is every file's fingerprint by shapes alone, before its own text is added (withOwnText).
func (graph *Graph) shapeComponentsOver(shapes map[string]FileShape) ComponentFingerprints {
	projectFiles := graph.ProjectFiles()
	shown := make(map[tspath.PathKey][sha256.Size]byte, len(projectFiles))
	for _, sourceFile := range projectFiles {
		syntax := shapes[sourceFile.FileName().AsString()].Syntax
		if syntax == "" {
			// No shape means the bytes stand in, as they would for a file never computed.
			syntax = FileVersion(sourceFile.Text())
		}
		shown[sourceFile.PathKey()] = sha256.Sum256([]byte(syntax))
	}
	return graph.typeGraph().fingerprints(graph.Anchor, shown)
}

// withOwnText is each of CheckedFiles' fingerprint in components with the file's own text added.
func (graph *Graph) withOwnText(components ComponentFingerprints) map[tspath.PathKey][sha256.Size]byte {
	files := graph.CheckedFiles()
	parts := graph.typeGraph()
	fingerprints := make(map[tspath.PathKey][sha256.Size]byte, len(files))
	for _, sourceFile := range files {
		hash := sha256.New()
		component := components.Of(sourceFile)
		content := parts.contents[sourceFile.PathKey()]
		hash.Write(component[:])
		hash.Write(content[:])
		var sum [sha256.Size]byte
		copy(sum[:], hash.Sum(nil))
		fingerprints[sourceFile.PathKey()] = sum
	}
	return fingerprints
}
