package rule_testing

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// findingPart is how much of what a run said findingPartLines writes out.
type findingPart string

const (
	wholeFinding findingPart = "Whole"
	// findingWithoutEdits is all but what the edits of fixes and suggestions change.
	findingWithoutEdits findingPart = "WithoutEdits"
	// findingEdits is the edits, each under its finding's place and message id. It has no message and no note, since
	// either may name a line.
	findingEdits findingPart = "Edits"
)

// shapesClaimBreach says how a rule's findings on a fixture changed when no file's shape did, or nothing when
// they held.
//
// A rule that claims TypeReachShapes has its findings replayed while the shapes of the files it imports are
// unchanged, and a shape leaves out plain comments, spacing and where anything sits. So a finding that turns on
// one of those in another file is stale on a cached run. The fixture is run four times more, each a program a
// cached run would take for the first:
//
//   - every other file is reduced to exactly what its shape holds (program.SyntaxText), so a rule reading
//     another file's plain comments or spacing answers differently;
//   - every other file gets a plain comment above it, longer than the whole fixture, so everything in them
//     sits further down than anything in the subject;
//   - every other file gets a plain comment in every gap between its nodes (program.PaddedSyntaxText), so a rule
//     reading how long a node of another file is, or how far apart two are, answers differently;
//   - the subject gets one as long instead, all on its first line, so everything in it sits further along than anything
//     in them while its own line numbers, which a message may name, stay.
//
// A rule that compares places across files answers one of the last two differently, whichever way round the
// fixture had them. Moving the subject does change its bytes, so there the findings are compared moved back, all but
// a place at the file's very start, where a rule reports on the file as a whole and which no comment moves.
//
// A comment on the subject's first line also takes that line from the code on it, and an edit may turn on that alone:
// one that deletes a statement takes the line break along when nothing else is on the line. So where only edits
// changed, the subject is run once more with the comment on lines of its own, and its edits are compared again, without
// the messages, whose line numbers that comment does move. What this lets by is an edit, on a finding that says the
// same, which turns on how far along the first line something sits against a place in another file.
//
// An edit that does move a file's shape proves nothing, since a cached run would judge the subject again. A comment
// moves a declaration file's, whose shape is its whole text, and reducing a file moves one that holds a doc comment
// something plain stood beside, whose column is part of it. Such a file is left as written.
//
// One comparison gets past all three. A node's Pos is where the comment ahead of it starts, so a declaration that
// opens its file has Pos 0 whatever comment is put above it. A fixture that means to catch a comparison starts the
// other file with another statement.
func shapesClaimBreach(
	files map[string]string,
	subjectFileName string,
	written fixtureRun,
	run func(files map[string]string) fixtureRun,
) string {
	comment := movingComment(files)
	others := map[string]string{}
	for name, text := range files {
		if name != subjectFileName && takesAComment(name, text) {
			others[name] = text
		}
	}
	if len(others) == 0 {
		return ""
	}

	writtenShapes := shapesOf(written)
	syntaxOf := syntaxTexts(written, program.SyntaxText)
	paddedOf := syntaxTexts(written, func(sourceFile *ast.SourceFile) string {
		return program.PaddedSyntaxText(sourceFile, "/* A plain comment, which no shape holds. */")
	})
	runWithOthers := func(edit func(name string, text string) string) fixtureRun {
		edited := maps.Clone(files)
		for name, text := range others {
			edited[name] = edit(name, text)
		}
		editedRun := run(edited)
		editedShapes, isShapeMoved := shapesOf(editedRun), false
		for name, text := range others {
			if editedShapes[nameInFixture(name)] != writtenShapes[nameInFixture(name)] {
				edited[name], isShapeMoved = text, true
			}
		}
		if isShapeMoved {
			return run(edited)
		}
		return editedRun
	}

	want := findingLines(written, "")
	heldBy := func(texts map[string]string) func(name string, text string) string {
		return func(name string, text string) string {
			if held, isInProgram := texts[nameInFixture(name)]; isInProgram {
				return held
			}
			return text
		}
	}
	reduced := runWithOthers(heldBy(syntaxOf))
	if got := findingLines(reduced, ""); got != want {
		return fmt.Sprintf("it reads another file's plain comments or spacing: reducing the other files to what "+
			"their shapes hold changed what it found.\nas written:\n%s\nreduced:\n%s", want, got)
	}
	moved := runWithOthers(func(_ string, text string) string { return comment + text })
	if got := findingLines(moved, ""); got != want {
		return fmt.Sprintf("it reads where something sits in another file, or that file's text: a plain comment "+
			"above the other files changed what it found.\nas written:\n%s\nwith the comment:\n%s", want, got)
	}
	padded := runWithOthers(heldBy(paddedOf))
	if got := findingLines(padded, ""); got != want {
		return fmt.Sprintf("it reads how long something in another file is, or how far apart two things are: plain "+
			"comments between the other files' nodes changed what it found.\nas written:\n%s\npadded:\n%s", want, got)
	}
	// A subject that can't open with a comment has only the first three to be judged by.
	if !takesAComment(subjectFileName, files[subjectFileName]) {
		return ""
	}
	runMovedBy := func(comment string) fixtureRun {
		subjectMoved := maps.Clone(files)
		subjectMoved[subjectFileName] = comment + files[subjectFileName]
		return run(subjectMoved)
	}
	changed := func(part findingPart, movedRun fixtureRun, movedBy string) string {
		want, got := findingPartLines(written, "", part), findingPartLines(movedRun, movedBy, part)
		if got == want {
			return ""
		}
		return fmt.Sprintf("it compares where things sit in this file with where they sit in another: moving this "+
			"file down by a comment changed what it found.\nas written:\n%s\nwith the comment, moved back:\n%s",
			want, got)
	}
	oneLine := strings.ReplaceAll(comment, "\n", " ")
	movedAlong := runMovedBy(oneLine)
	if changed(wholeFinding, movedAlong, oneLine) == "" {
		return ""
	}
	if breach := changed(findingWithoutEdits, movedAlong, oneLine); breach != "" {
		return breach
	}
	return changed(findingEdits, runMovedBy(comment), comment)
}

// shapesOf is the shape of each file of a run's program, by the name the fixture gives it.
func shapesOf(run fixtureRun) map[string]string {
	shapes := map[string]string{}
	computed, _ := run.graph.FileShapes(nil)
	for fileName, shape := range computed {
		shapes[fixtureName(run, fileName)] = shape.Syntax
	}
	return shapes
}

// syntaxTexts is what textOf makes of each file of a run's program, by the name the fixture gives it. textOf reads
// what binding a file writes, so it is called once the run's checker has bound them all.
func syntaxTexts(run fixtureRun, textOf func(sourceFile *ast.SourceFile) string) map[string]string {
	texts := map[string]string{}
	for _, sourceFile := range run.graph.ProjectFiles() {
		texts[fixtureName(run, sourceFile.FileName().AsString())] = textOf(sourceFile)
	}
	return texts
}

// fixtureName is a program's file named as the fixture names it, from its own folder.
func fixtureName(run fixtureRun, fileName string) string {
	return strings.TrimPrefix(filepath.ToSlash(fileName), run.directory+"/")
}

// nameInFixture is a name a fixture writes as fixtureName spells it. A fixture may name a file from the root,
// `/repository/source/Order.ts`, which lands in the fixture's folder as any other does. Looked up as written, such a
// file is in no program, so it would be left as it is and the checks that change it would hold nothing.
func nameInFixture(name string) string {
	return strings.TrimPrefix(filepath.ToSlash(filepath.Clean(name)), "/")
}

// movingComment is a plain comment longer than every file of the fixture together. It holds no `@`, since a
// shape keeps a comment that holds one.
func movingComment(files map[string]string) string {
	longest := 0
	for _, text := range files {
		longest += len(text)
	}
	line := "A plain comment, which no shape holds.\n"
	return "/*\n" + strings.Repeat(line, longest/len(line)+1) + "*/\n"
}

// takesAComment reports whether a fixture file is code that may open with a comment: not JSON, and not a
// script whose first line names its interpreter, which has to stay first.
func takesAComment(name string, source string) bool {
	switch filepath.Ext(source_name.TreatedAs(name)) {
	case ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs":
		return !strings.HasPrefix(text.TrimWhitespace(source), "#!")
	}
	return false
}

// findingLines is findingPartLines for everything a run said.
func findingLines(run fixtureRun, movedBy string) string {
	return findingPartLines(run, movedBy, wholeFinding)
}

// findingPartLines writes out what a run said, a line for each finding, edit and note, with every place moved back by
// the length of movedBy, the comment the judged file was moved down by, but for the file's start, which stays where it
// is. An edit that rewrites the file from there holds that comment, and is written without it. The fixture's folder is
// named for its contents, so a message or note naming it is written without it.
func findingPartLines(run fixtureRun, movedBy string, part findingPart) string {
	var lines strings.Builder
	withoutFolder := func(words string) string { return strings.ReplaceAll(words, run.directory+"/", "") }
	message := func(message rule.Message) string {
		if part == findingEdits {
			return message.Id
		}
		return message.Id + ": " + withoutFolder(message.Description)
	}
	place := func(position int) int {
		if position == 0 {
			return 0
		}
		return position - len(movedBy)
	}
	edits := func(fixes []rule.Fix) {
		if part == findingWithoutEdits {
			return
		}
		for _, fix := range fixes {
			replacement := fix.Text
			if movedBy != "" && fix.Range.Pos() == 0 {
				replacement = strings.Replace(replacement, movedBy, "", 1)
			}
			fmt.Fprintf(&lines, "    edit %d-%d: %q\n", place(fix.Range.Pos()), place(fix.Range.End()), replacement)
		}
	}
	for _, diagnostic := range run.result.Diagnostics {
		fmt.Fprintf(&lines, "  %d-%d %s\n",
			place(diagnostic.Range.Pos()), place(diagnostic.Range.End()), message(diagnostic.Message))
		edits(diagnostic.Fixes)
		for _, suggestion := range diagnostic.Suggestions {
			fmt.Fprintf(&lines, "    suggestion %s\n", message(suggestion.Message))
			edits(suggestion.Fixes)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(run.result.Notes)) {
		if part == findingEdits {
			break
		}
		fmt.Fprintf(&lines, "  note %s: %d\n", withoutFolder(noteMovedBack(key, movedBy)), run.result.Notes[key])
	}
	if lines.Len() == 0 {
		return "  nothing\n"
	}
	return lines.String()
}

// noteMovedBack is a note with the column it names moved back past movedBy, as findingLines moves a finding's place. A
// note names one only for a site left undecided (rule.Context.CompilationUndecided), and the comment, which is one
// line, moves only what stands on the judged file's first.
func noteMovedBack(note string, movedBy string) string {
	onFirstLine := rule.CompilationUndecidedNotePrefix + "1:"
	written, reason, hasReason := strings.Cut(strings.TrimPrefix(note, onFirstLine), " ")
	column, notAColumn := strconv.Atoi(written)
	if movedBy == "" || !strings.HasPrefix(note, onFirstLine) || !hasReason || notAColumn != nil {
		return note
	}
	return onFirstLine + strconv.Itoa(column-len(movedBy)) + " " + reason
}
