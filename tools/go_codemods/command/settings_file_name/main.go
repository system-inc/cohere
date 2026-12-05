// Command settingsfilename renames cohere's settings files and every reference to them: `CohereSettings.json`
// becomes `Cohere.jsonc`, and the schema and the schema's documentation follow. It walks the tracked files and edits
// each by what it is. Go files are parsed, and only string literals and comments are rewritten, by byte offset into
// the original source, then formatted as gofmt would, since a shorter name moves an aligned literal. JSON and JSONL
// files are scanned for string tokens and only the bytes inside a token change, so goldens keep their exact bytes.
// Markdown, text, shell and JavaScript files are prose, so a name is replaced wherever it stands as a whole token,
// and every such file is reported. Then each tracked file whose base name is a table name is moved with git mv.
// Binary and generated files are left alone: the generators rewrite documentation/generated and schema, and the index
// fixture holds path lengths. Running it again changes nothing, since no new name contains an old one.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// nameRename is one old file name and the name that replaces it.
type nameRename struct {
	oldName string
	newName string
}

// nameRenames is the whole table, one literal list so the Nexus rows can be dropped later. Matching tries the
// longest old name first, so NexusCohereSettings.json never reaches the shorter CohereSettings.json row.
var nameRenames = []nameRename{
	{"NexusCohereSettings.schema.json", "NexusCohere.schema.json"},
	{"NexusCohereSettings.json", "NexusCohere.jsonc"},
	// A test's own extends target, named as Structure's tier once was.
	{"StructureCohereSettings.json", "StructureCohere.jsonc"},
	{"CohereSettings.schema.json", "Cohere.schema.json"},
	{"CohereSettings.json", "Cohere.jsonc"},
	{"CohereSettings.md", "Cohere.md"},
}

// skippedPrefixes are paths, relative to the root, that are never edited: the TypeScript submodule, the Swift engine
// (another unit's), this codemod and the refusal of a retired name, whose tables hold the old names on purpose, the
// refusal's tests, which write the old files, the README's note of the rename, and the history: the changelog, its
// generated copy and the release floor's reason, which name the file the releases before 0.2 read.
var skippedPrefixes = []string{
	typescript_submodule.Path + "/",
	"swift_language/",
	"tools/go_codemods/command/settings_file_name/",
	"internal/settings/settings_file/",
	"internal/driver/retired_settings_test.go",
	"internal/format/format_options/resolve_test.go",
	"internal/go_language/settings/settings_test.go",
	"README.md",
	"CHANGELOG.md",
	"documentation/generated/changelog.json",
	"internal/release/packaging/build.go",
}

// main is the one way out: it exits with the code finishedExitCode returns, once that has run its deferred show.
func main() {
	os.Exit(finishedExitCode())
}

// finishedExitCode runs the codemod and returns its exit code, through streams.Finish, which delivers what was
// printed and turns a clean exit into 1 when it did not arrive.
func finishedExitCode() int {
	// Deferred calls run while a panic unwinds, though not on os.Exit, so what was written before a panic shows.
	defer func() {
		streams.Show(streams.Errors)
		streams.Show(streams.Output)
	}()
	root := flag.String("root", ".", "the repository root")
	dryRun := flag.Bool("dry-run", false, "print what would change, write nothing")
	flag.Parse()
	if failure := run(*root, *dryRun); failure != nil {
		fmt.Fprintln(streams.Errors, "settingsfilename:", failure)
		return streams.Finish(1)
	}
	return streams.Finish(0)
}

// run edits every tracked file's contents, then renames the files.
func run(root string, dryRun bool) error {
	paths, failure := trackedPaths(root)
	if failure != nil {
		return failure
	}
	var proseFiles []string
	editedCounts := map[string]int{}
	for _, relativePath := range paths {
		if isSkipped(relativePath) {
			continue
		}
		kind := fileKind(relativePath)
		if kind == "" {
			continue
		}
		absolutePath := filepath.Join(root, relativePath)
		original, failure := os.ReadFile(absolutePath)
		if failure != nil {
			return failure
		}
		rewritten, failure := rewriteContents(kind, relativePath, original)
		if failure != nil {
			return failure
		}
		if bytes.Equal(original, rewritten) {
			continue
		}
		editedCounts[kind]++
		if kind == "prose" {
			proseFiles = append(proseFiles, relativePath)
		}
		fmt.Fprintln(streams.Output, "edit", kind, relativePath)
		if !dryRun {
			if failure := os.WriteFile(absolutePath, rewritten, 0o644); failure != nil {
				return failure
			}
		}
	}
	for _, relativePath := range paths {
		if isSkipped(relativePath) {
			continue
		}
		newBase, isTableName := renamedBase(filepath.Base(relativePath))
		if !isTableName {
			continue
		}
		newPath := filepath.Join(filepath.Dir(relativePath), newBase)
		fmt.Fprintln(streams.Output, "rename", relativePath, "->", newPath)
		if dryRun {
			continue
		}
		command := exec.Command("git", "mv", relativePath, newPath)
		command.Dir = root
		if output, failure := command.CombinedOutput(); failure != nil {
			return fmt.Errorf("git mv %s: %w: %s", relativePath, failure, output)
		}
	}
	kinds := make([]string, 0, len(editedCounts))
	for kind := range editedCounts {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		fmt.Fprintf(streams.Output, "summary %s files edited: %d\n", kind, editedCounts[kind])
	}
	for _, path := range proseFiles {
		fmt.Fprintln(streams.Output, "prose-token file:", path)
	}
	return nil
}

// trackedPaths lists the files git tracks under the root, which leaves out the TypeScript symlink's contents.
func trackedPaths(root string) ([]string, error) {
	command := exec.Command("git", "ls-files", "-z")
	command.Dir = root
	output, failure := command.Output()
	if failure != nil {
		return nil, fmt.Errorf("git ls-files: %w", failure)
	}
	var paths []string
	for _, path := range strings.Split(string(output), "\x00") {
		if path == "" {
			continue
		}
		if _, statFailure := os.Lstat(filepath.Join(root, path)); statFailure != nil {
			continue // deleted in the working tree, nothing to edit or move
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func isSkipped(relativePath string) bool {
	for _, prefix := range skippedPrefixes {
		if strings.HasPrefix(relativePath, prefix) {
			return true
		}
	}
	return false
}

// fileKind says how a file is edited: "go", "json", "prose", or "" for a file the codemod does not edit.
func fileKind(relativePath string) string {
	switch filepath.Ext(relativePath) {
	case ".go":
		return "go"
	case ".json", ".jsonl":
		return "json"
	case ".md", ".txt", ".sh", ".js":
		return "prose"
	}
	return ""
}

// renamedBase returns the new base name when the base is exactly a table name.
func renamedBase(base string) (string, bool) {
	for _, rename := range nameRenames {
		if base == rename.oldName {
			return rename.newName, true
		}
	}
	return "", false
}

// rewriteContents rewrites the table's names in one file, by its kind.
func rewriteContents(kind string, relativePath string, original []byte) ([]byte, error) {
	switch kind {
	case "go":
		return rewriteGo(relativePath, original)
	case "json":
		return rewriteSpans(original, jsonStringSpans(original)), nil
	}
	return rewriteSpans(original, [][2]int{{0, len(original)}}), nil
}

// rewriteGo replaces names inside string literals and comments, by byte offset into the original source.
func rewriteGo(relativePath string, original []byte) ([]byte, error) {
	fileSet := token.NewFileSet()
	file, failure := parser.ParseFile(fileSet, relativePath, original, parser.ParseComments)
	if failure != nil {
		return nil, fmt.Errorf("parse %s: %w", relativePath, failure)
	}
	var spans [][2]int
	ast.Inspect(file, func(node ast.Node) bool {
		if literal, isLiteral := node.(*ast.BasicLit); isLiteral && literal.Kind == token.STRING {
			spans = append(spans,
				[2]int{fileSet.Position(literal.Pos()).Offset, fileSet.Position(literal.End()).Offset})
		}
		return true
	})
	for _, group := range file.Comments {
		for _, comment := range group.List {
			spans = append(spans,
				[2]int{fileSet.Position(comment.Pos()).Offset, fileSet.Position(comment.End()).Offset})
		}
	}
	sort.Slice(spans, func(first int, second int) bool { return spans[first][0] < spans[second][0] })
	rewritten := rewriteSpans(original, spans)
	if bytes.Equal(rewritten, original) {
		return original, nil
	}
	// A shorter name inside an aligned literal moves the alignment, so the file is formatted as gofmt would.
	formatted, formatError := format.Source(rewritten)
	if formatError != nil {
		return nil, fmt.Errorf("format %s: %w", relativePath, formatError)
	}
	return formatted, nil
}

// jsonStringSpans returns the byte span of every double-quoted string in the text, quotes included. A backslash
// skips the byte after it, so an escaped quote does not end a string.
func jsonStringSpans(text []byte) [][2]int {
	var spans [][2]int
	for index := 0; index < len(text); index++ {
		if text[index] != '"' {
			continue
		}
		start := index
		for index++; index < len(text) && text[index] != '"'; index++ {
			if text[index] == '\\' {
				index++
			}
		}
		spans = append(spans, [2]int{start, min(index+1, len(text))})
	}
	return spans
}

// rewriteSpans copies the text, replacing table names only inside the given ascending, non-overlapping spans.
func rewriteSpans(text []byte, spans [][2]int) []byte {
	var rewritten bytes.Buffer
	copiedUpTo := 0
	for _, span := range spans {
		rewritten.Write(text[copiedUpTo:span[0]])
		rewritten.Write(rewriteNames(text, span[0], span[1]))
		copiedUpTo = span[1]
	}
	rewritten.Write(text[copiedUpTo:])
	return rewritten.Bytes()
}

// rewriteNames replaces each whole-token table name in text[start:end], longest name first. A name is a whole
// token when the byte on either side, if any, is not a letter, digit, underscore or hyphen.
func rewriteNames(text []byte, start int, end int) []byte {
	var rewritten bytes.Buffer
	for index := start; index < end; {
		matched := false
		for _, rename := range nameRenames {
			finish := index + len(rename.oldName)
			if finish > end || string(text[index:finish]) != rename.oldName {
				continue
			}
			if index > 0 && isNameByte(text[index-1]) || finish < len(text) && isNameByte(text[finish]) {
				continue
			}
			rewritten.WriteString(rename.newName)
			index = finish
			matched = true
			break
		}
		if !matched {
			rewritten.WriteByte(text[index])
			index++
		}
	}
	return rewritten.Bytes()
}

func isNameByte(character byte) bool {
	return character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
		character >= '0' && character <= '9' || character == '_' || character == '-'
}
