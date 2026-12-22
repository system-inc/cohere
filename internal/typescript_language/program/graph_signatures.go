package program

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/incremental"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/zeebo/xxh3"
)

// Export signatures: what an importer can see of a file through types.
//
// A file's signature is the hash of its declaration output, the .d.ts the compiler would write for it, and of the
// diagnostics that output carries. A plain comment leaves it unchanged; an edit to an exported type, an inferred
// return type, or a JSDoc comment on an export changes it. It is the same definition the compiler's own incremental
// builder uses to decide which importers to re-check, computed the same way, so the two agree: measured on ahra
// 2026-10-02, 3,741 of 3,741 signatures computed here equal the ones the compiler's buildinfo stores for the same
// bytes.
//
// Computing one means emitting a file's declarations, which needs the checker. Every project file costs
// about 500ms on ahra, so only files whose bytes changed since their signature was recorded are computed,
// and every other file carries its recorded signature forward. A file with no signature recorded, from the
// table or the compiler's build info, falls back to its version, the hash of its bytes: the compiler's own
// conservative default, which keys the file's shape on its content, so an edit to it re-runs its
// importers' shape-keyed rules rather than replaying them. It never replays anything stale.
//
// That fallback is also the bound. Declaration emit has no ceiling: on www-ahra-ai one ESLint config, whose
// export's type is inferred from typescript-eslint's and the plugins' objects, ran 9 minutes and grew to
// 17 GB without finishing, and tsgo's own --declaration emit does the same on it (#5txm9gg). It cannot be
// cancelled part way, and it runs on the checker the walk takes next, so a time limit around it would not
// be sound. So a file is emitted up front only when its recorded signature is a real one, computed by an
// emit that once finished: the edit of a known file, the case shapes exist for. A first run on a project
// with no build info emits nothing, and says how many shapes it keyed on content (ContentKeyedShapes).
//
// # What a signature does not cover, and the syntax hash that does
//
// Anything an importer reads off the file's syntax rather than its types. `async f(): Promise<T>` and
// `f(): Promise<T>` emit the same declaration, and so do a function whose return type was written and one
// whose return type was inferred to the same thing. A rule reaches that syntax through a symbol's
// declarations, and 128 of 164 type-aware rules can reach a declaration, measured 2026-10-02.
//
// And anything the compiler reads out of a function's body while it answers about something outside it: a
// type a body declares and hands out, which the declaration writes by its name alone, a variable the body
// assigns, a `this` in it, and more ways than a list has yet held (#qbqfw0w).
//
// So a file's shape is its signature and its Syntax: the hash of all its text but the whitespace and plain comments
// between tokens. Function bodies are in it whole, along with modifiers, annotations, initializers, parameters,
// decorators, JSDoc and pragma comments, so a rule reading any of them off an imported declaration sees a change.
// Leaving out the bodies nothing outside can read would save 465 file checks of 88,959, over 60 commits of each of
// two large applications, and every rule tried for which bodies those are let a stale answer through. See
// SignatureFingerprints.
//
// Whitespace and plain comments are not in it. A rule can reach a plain comment in another file only by reading
// that file's text, which the guard counts as reading into a body (TestRulesClaimShapesOnlyWhereTheScanAllowsIt),
// and positions are not in it either: a comment moves every declaration below it, and leaves their order in the
// file. Keeping them made a comment appended to a file look like an export edit, and every type-aware rule ran
// again on every importer (#zqsdzbq, found by @system_cohere).

// SignatureEntry is one file's recorded shape, with the version of the bytes it was computed from.
type SignatureEntry struct {
	Version   string
	Signature string

	// Syntax is the hash of the file's text without its plain comments and spacing. Computed from the parse
	// alone, so it costs no checker and is filled in for any entry that lacks it, a seeded one included.
	Syntax string

	// Abandoned is set on a content-keyed entry whose emit was still running at GraduateSignatures' deadline, so
	// these bytes are never emitted again. Edited bytes start a fresh entry without it.
	Abandoned bool
}

// FileVersion is a file's version as the compiler defines it: the xxh3 hash of its text, in hex.
func FileVersion(text string) string {
	sum := xxh3.HashString128(text).Bytes()
	return hex.EncodeToString(sum[:])
}

// syntaxDefinition prefixes every syntax syntaxVersion computes, and moves when what it covers does.
// 3: function bodies are in it (#qbqfw0w).
// 2: whitespace and plain comments outside bodies are left out.
const syntaxDefinition = "syntax3:"

// Signatures returns every project file's signature, keyed by file name, and how many were computed rather
// than carried forward from previous.
func (graph *Graph) Signatures(
	callerContext context.Context,
	previous map[string]SignatureEntry,
) (map[string]SignatureEntry, int) {
	projectFiles := graph.ProjectFiles()
	signatures := make(map[string]SignatureEntry, len(projectFiles))
	stale := []*ast.SourceFile{}
	contentKeyed := 0
	for _, sourceFile := range projectFiles {
		version := FileVersion(sourceFile.Text())
		if recorded, found := previous[sourceFile.FileName().AsString()]; found &&
			recorded.Version == version &&
			recorded.Signature != "" {
			// A syntax of another definition is recomputed rather than carried: kept, it would differ from the
			// next edit's and move the shape once for nothing. A syntax that is the version stands for a file
			// whose whole text is its shape, and stays.
			if recorded.Syntax == "" ||
				recorded.Syntax != recorded.Version && !strings.HasPrefix(recorded.Syntax, syntaxDefinition) {
				recorded.Syntax = syntaxVersion(sourceFile)
			}
			signatures[sourceFile.FileName().AsString()] = recorded
			continue
		}
		// A declaration file or a JSON module has no declaration output of its own. The compiler uses the
		// version for both, and so does this. Its whole text is its shape, so its syntax is its version too.
		if sourceFile.IsDeclarationFile || ast.IsJsonSourceFile(sourceFile) {
			signatures[sourceFile.FileName().AsString()] = SignatureEntry{
				Version:   version,
				Signature: version,
				Syntax:    version,
			}
			continue
		}
		// No real signature recorded, so none is computed: see the bound above. Its whole text is its shape.
		if recorded, found := previous[sourceFile.FileName().AsString()]; !found ||
			recorded.Signature == "" ||
			recorded.Signature == recorded.Version {
			signatures[sourceFile.FileName().AsString()] = SignatureEntry{
				Version:   version,
				Signature: version,
				Syntax:    version,
			}
			contentKeyed++
			continue
		}
		stale = append(stale, sourceFile)
	}
	graph.ContentKeyedShapes = countContentKeyed(projectFiles, signatures)
	if len(stale) == 0 {
		return signatures, contentKeyed
	}

	var mutex sync.Mutex
	graph.signatureEmits += len(stale)
	graph.Program.Emit(callerContext, compiler.EmitOptions{
		TargetSourceFiles: stale,
		EmitOnly:          compiler.EmitOnlyBuilderSignature,
		WriteFile: func(fileName tspath.RootedFilePath, text string, data *compiler.WriteFileData) error {
			if data == nil || data.SourceFile == nil {
				return nil
			}
			signature := declarationSignature(data.SourceFile, text, data)
			entry := SignatureEntry{
				Version:   FileVersion(data.SourceFile.Text()),
				Signature: signature,
				Syntax:    syntaxVersion(data.SourceFile),
			}
			mutex.Lock()
			signatures[data.SourceFile.FileName().AsString()] = entry
			mutex.Unlock()
			return nil
		},
	})

	// A file the emit did not write for has no signature to compare, so its version stands in, which
	// can only over-invalidate.
	for _, sourceFile := range stale {
		if _, found := signatures[sourceFile.FileName().AsString()]; !found {
			version := FileVersion(sourceFile.Text())
			signatures[sourceFile.FileName().AsString()] = SignatureEntry{
				Version:   version,
				Signature: version,
				Syntax:    version,
			}
		}
	}
	graph.ContentKeyedShapes = countContentKeyed(projectFiles, signatures)
	return signatures, len(stale) + contentKeyed
}

// beforeSignatureEmit, when set, runs before GraduateSignatures emits a file. Only a test sets it, to plant a
// file whose emit outruns the deadline.
var beforeSignatureEmit func(fileName string)

// GraduateSignatures gives files whose shape is keyed on content a real declaration signature, emitting them
// one at a time until every one is done or deadline passes, and updates shapes in place. It returns how many
// graduated, and the file it abandoned, "" when it abandoned none (#9knyr86).
//
// Signatures never emits a file without a real recorded signature, because an emit has no ceiling and cannot
// be cancelled (#5txm9gg), so a project with no build info keyed every shape on content forever. Here the run's
// verdict is already out, so an emit nobody waits on can be left behind at the deadline: the caller writes the
// table and exits, which ends it. The file it was on is marked Abandoned, and is not tried again while its
// bytes are the same, but only when that emit had run for abandonAfter: a file the deadline caught a moment
// after it began is innocent (ahra's slowest emit is 116ms, its median 0.1ms), and the next run tries it first,
// with the whole budget. A file the deadline stopped before it began is simply tried by the next run.
//
// The emits run on a goroutine of their own, and only this function touches shapes, so whatever the goroutine
// finishes after the deadline is dropped.
//
// Mutates: shapes takes each graduated entry and the abandoned one, for the caller to write to the table
func (graph *Graph) GraduateSignatures(
	shapes map[string]SignatureEntry,
	deadline time.Time,
	abandonAfter time.Duration,
) (graduated int, abandoned string) {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	return graph.graduateSignaturesUntil(shapes, timer.C, abandonAfter)
}

// graduateSignaturesUntil is GraduateSignatures with its deadline as the moment deadline delivers, so a test can
// say when the deadline passes rather than race the wall clock for it: a 200ms deadline on a loaded 64-core box
// once passed before the first file's emit finished (#3sz36vs).
//
// Mutates: shapes takes each graduated entry and the abandoned one, for the caller to write to the table
func (graph *Graph) graduateSignaturesUntil(
	shapes map[string]SignatureEntry,
	deadline <-chan time.Time,
	abandonAfter time.Duration,
) (graduated int, abandoned string) {
	var candidates []*ast.SourceFile
	for _, sourceFile := range graph.ProjectFiles() {
		if sourceFile.IsDeclarationFile || ast.IsJsonSourceFile(sourceFile) {
			continue
		}
		entry, found := shapes[sourceFile.FileName().AsString()]
		if !found ||
			entry.Signature != entry.Version ||
			entry.Abandoned ||
			entry.Version != FileVersion(sourceFile.Text()) {
			continue
		}
		candidates = append(candidates, sourceFile)
	}
	if len(candidates) == 0 {
		return 0, ""
	}

	type emitted struct {
		fileName string
		entry    SignatureEntry
	}
	type emitting struct {
		fileName string
		started  time.Time
	}
	results := make(chan emitted, len(candidates))
	var inProgress atomic.Pointer[emitting]
	// Read once, here, so a test restoring the hook never races the goroutine it left behind.
	hook := beforeSignatureEmit
	go func() {
		defer close(results)
		for _, sourceFile := range candidates {
			fileName := sourceFile.FileName()
			inProgress.Store(&emitting{fileName: fileName.AsString(), started: time.Now()})
			if hook != nil {
				hook(fileName.AsString())
			}
			var entry *SignatureEntry
			graph.Program.Emit(context.Background(), compiler.EmitOptions{
				TargetSourceFiles: []*ast.SourceFile{sourceFile},
				EmitOnly:          compiler.EmitOnlyBuilderSignature,
				WriteFile: func(_ tspath.RootedFilePath, text string, data *compiler.WriteFileData) error {
					if data != nil && data.SourceFile != nil {
						entry = &SignatureEntry{
							Version:   FileVersion(data.SourceFile.Text()),
							Signature: declarationSignature(data.SourceFile, text, data),
							Syntax:    syntaxVersion(data.SourceFile),
						}
					}
					return nil
				},
			})
			inProgress.Store(nil)
			// A file the emit wrote nothing for keeps its version as its signature, as Signatures does, and is
			// tried again next run.
			if entry != nil {
				results <- emitted{fileName.AsString(), *entry}
			}
		}
	}()

	for {
		select {
		case result, open := <-results:
			if !open {
				return graduated, ""
			}
			shapes[result.fileName] = result.entry
			graduated++
		case <-deadline:
			// What finished before now is kept, the file in progress included if it finished while this read.
			current := inProgress.Load()
			for drained := false; !drained; {
				select {
				case result, open := <-results:
					if !open {
						return graduated, ""
					}
					shapes[result.fileName] = result.entry
					graduated++
				default:
					drained = true
				}
			}
			if current == nil || time.Since(current.started) < abandonAfter {
				return graduated, ""
			}
			if entry := shapes[current.fileName]; entry.Signature == entry.Version {
				entry.Abandoned = true
				shapes[current.fileName] = entry
				return graduated, current.fileName
			}
			return graduated, ""
		}
	}
}

// countContentKeyed is how many of the project's source files have their version for a signature: no
// declaration output stands behind their shape. Declaration files and JSON modules are left out, since
// their version is their signature by definition.
func countContentKeyed(projectFiles []*ast.SourceFile, signatures map[string]SignatureEntry) int {
	count := 0
	for _, sourceFile := range projectFiles {
		if sourceFile.IsDeclarationFile || ast.IsJsonSourceFile(sourceFile) {
			continue
		}
		if entry := signatures[sourceFile.FileName().AsString()]; entry.Signature == entry.Version {
			count++
		}
	}
	return count
}

// syntaxVersion is the version of a file's text with each stretch of spacing and plain comments between tokens reduced
// to one separator (keptTrivia). An edit to a plain comment or to how much spacing there is leaves it unchanged, and an
// edit to anything else changes it, a line break where there was none included.
//
// Trivia is found from the parse, never by scanning the text on its own: each node's leading trivia runs
// from its full start to its first token, which the parser fixed, so a regular expression or a string
// holding "//" cannot be mistaken for a comment. Text between JSX tags has no trivia, its spaces and slashes being
// what it says. Trivia between tokens that start no node, before a closing brace say, is kept, which can only make the
// shape move more often.
func syntaxVersion(sourceFile *ast.SourceFile) string {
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
	return syntaxDefinition + FileVersion(syntax.String())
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
// declarations, a `///` line, and any that holds an `@` or a `#`. Every directive and pragma of the compiler's is
// written with one of those, and on any line of a block comment, wherever the comment starts: `/* a note`, then
// ` * @jsx h */`, sets the file's JSX types. An `@` in an address keeps a comment that could go, which moves the shape
// when it is edited and never hides a change.
func isReadableComment(comment string) bool {
	return strings.HasPrefix(comment, "/**") && comment != "/**/" || strings.HasPrefix(comment, "///") ||
		strings.ContainsAny(comment, "@#")
}

// SeedSignatures returns previous with an entry added for every project file it lacks, taken from the
// signatures the compiler's own buildinfo recorded. A first run of the table then starts from what the
// compiler already computed instead of computing every signature (about 500ms on ahra) or falling back to
// versions, which would make each file's first edit invalidate its importers once for nothing.
//
// Only real shapes are taken. An entry whose signature is its version, or that has none, says the compiler
// never computed a shape for that file, and the file is left to be computed here.
func (graph *Graph) SeedSignatures(previous map[string]SignatureEntry) map[string]SignatureEntry {
	seeded := make(map[string]SignatureEntry, len(previous))
	for name, entry := range previous {
		seeded[name] = entry
	}
	if graph.CompilerHost == nil || graph.Configuration == nil {
		return seeded
	}
	buildInformationFileName := graph.Configuration.GetBuildInfoFileName()
	if buildInformationFileName == "" {
		return seeded
	}
	buildInformation := incremental.NewBuildInformationReader(graph.CompilerHost).ReadBuildInfo(graph.Configuration)
	if buildInformation == nil || len(buildInformation.FileNames) != len(buildInformation.FileInfos) {
		return seeded
	}
	directory := tspath.GetDirectoryPath(buildInformationFileName.AsString())
	recorded := make(map[tspath.PathKey]SignatureEntry, len(buildInformation.FileNames))
	for index, name := range buildInformation.FileNames {
		fileInformation := buildInformation.FileInfos[index].GetFileInfo()
		if fileInformation == nil ||
			fileInformation.Signature() == "" ||
			fileInformation.Signature() == fileInformation.Version() {
			continue
		}
		recorded[graph.pathFor(
			tspath.GetNormalizedAbsolutePath(string(name), tspath.RootedDirectoryPath(directory)),
		)] = SignatureEntry{Version: fileInformation.Version(), Signature: fileInformation.Signature()}
	}
	for _, sourceFile := range graph.ProjectFiles() {
		if _, found := seeded[sourceFile.FileName().AsString()]; found {
			continue
		}
		if entry, found := recorded[sourceFile.PathKey()]; found {
			seeded[sourceFile.FileName().AsString()] = entry
		}
	}
	return seeded
}

// declarationSignature is the compiler's computeSignatureWithDiagnostics, which is unexported: the
// declaration text up to any source-map comment, then each diagnostic rendered as the compiler renders it,
// hashed.
func declarationSignature(sourceFile *ast.SourceFile, text string, data *compiler.WriteFileData) string {
	var builder strings.Builder
	if data.SourceMapUrlPos != -1 {
		builder.WriteString(text[:data.SourceMapUrlPos])
	} else {
		builder.WriteString(text)
	}
	for _, diagnostic := range data.Diagnostics {
		writeSignatureDiagnostic(diagnostic, sourceFile, &builder)
	}
	return FileVersion(builder.String())
}

func writeSignatureDiagnostic(diagnostic *ast.Diagnostic, sourceFile *ast.SourceFile, builder *strings.Builder) {
	if diagnostic == nil {
		return
	}
	builder.WriteString("\n")
	if diagnostic.File() != sourceFile {
		builder.WriteString(tspath.EnsurePathIsNonModuleName(tspath.GetRelativePathFromDirectory(
			tspath.GetDirectoryPath(string(sourceFile.PathKey())),
			string(diagnostic.File().PathKey()),
			tspath.CaseInsensitive,
		)))
	}
	if diagnostic.File() != nil {
		fmt.Fprintf(builder, "(%d,%d): ", diagnostic.Pos(), diagnostic.Len())
	}
	builder.WriteString(diagnostic.Category().Name())
	fmt.Fprintf(builder, "%d: ", diagnostic.Code())
	builder.WriteString(string(diagnostic.MessageKey()))
	builder.WriteString("\n")
	for _, argument := range diagnostic.MessageArgs() {
		builder.WriteString(argument)
		builder.WriteString("\n")
	}
	for _, chained := range diagnostic.MessageChain() {
		writeSignatureDiagnostic(chained, sourceFile, builder)
	}
	for _, related := range diagnostic.RelatedInformation() {
		writeSignatureDiagnostic(related, sourceFile, builder)
	}
}

// SignatureFingerprints gives each project file a hash of everything its types can depend on, like
// TypeFingerprints, except that what it hashes of every other file in its import closure is that file's
// shape rather than its bytes. A comment in a file imported by half the tree changes its own fingerprint and
// nobody else's.
//
// The file's own bytes are still in its fingerprint, all of them: a rule reads its own file's syntax.
// The files of TypeFingerprints' global component are hashed bytes and all, since a global declaration changes
// types everywhere without being imported, and what they import is hashed by its shape, as any importer's is.
//
// It is sound only for a rule that sees other files through types. A rule that reads an imported
// declaration's syntax stays on TypeFingerprints.
func (graph *Graph) SignatureFingerprints(signatures map[string]SignatureEntry) map[tspath.PathKey][sha256.Size]byte {
	projectFiles := graph.ProjectFiles()
	parts := graph.typeGraph()

	shapes := make(map[tspath.PathKey][sha256.Size]byte, len(projectFiles))
	for _, sourceFile := range projectFiles {
		entry, found := signatures[sourceFile.FileName().AsString()]
		shape := entry.Signature + "\x00" + entry.Syntax
		if !found || entry.Signature == "" || entry.Syntax == "" {
			// No shape means the bytes stand in, as they would for a file never computed.
			shape = "version " + FileVersion(sourceFile.Text())
		}
		shapes[sourceFile.PathKey()] = sha256.Sum256([]byte(shape))
	}
	components := parts.fingerprints(graph.Anchor, shapes)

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
