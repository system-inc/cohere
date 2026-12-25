package rule_testing

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// importedValueRule reports each identifier an import names, when judge says so of the use and the
// declaration it resolves to.
func importedValueRule(judge func(use *ast.Node, declaration *ast.Node) bool) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "probe-imported-value",
		NeedsTypeChecker: true,
		TypeReach:        rule.TypeReachShapes,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindVoidExpression: func(node *ast.Node) {
					use := node.AsVoidExpression().Expression
					symbol := ruleContext.TypeChecker.GetSymbolAtLocation(use)
					if symbol == nil {
						return
					}
					for _, declaration := range ruleContext.TypeChecker.SkipAlias(symbol).Declarations() {
						if judge(use, declaration) {
							ruleContext.ReportNode(node, rule.Message{
								Id: "imported", Description: "An imported value.",
							})
						}
					}
				},
			}
		},
	}
}

// shapesClaimFixture is a use and its declaration in two files, with padding lines before each, so a test can
// put either one further down its file.
func shapesClaimFixture(beforeUse int, beforeDeclaration int) map[string]string {
	return map[string]string{
		"Helper.ts": strings.Repeat("void 'padding';\n", beforeDeclaration) + "export const value = 3;",
		"Subject.ts": "import { value } from './Helper';\n" + strings.Repeat("void 'padding';\n", beforeUse) +
			"void value;",
	}
}

// breachOf runs a probe over the fixture and answers how it breaks its claim, as runTypedFiles does.
func breachOf(test *testing.T, probe rule.Rule[rule.NoOptions], files map[string]string) string {
	test.Helper()
	return breachOver(test, probe, files, "Subject.ts")
}

// breachOver is breachOf for a fixture whose judged file is subject.
func breachOver(
	test *testing.T,
	probe rule.Rule[rule.NoOptions],
	files map[string]string,
	subject string,
) string {
	test.Helper()
	bindAt := givenAt(probe, subject, 1, fixedOptions(rule.Given[rule.NoOptions]{}))
	run := func(files map[string]string) fixtureRun {
		return runTypedFilesOnce(test, bindAt, files, subject, nil, fixtureForm{verbatim: true}, nil)
	}
	return shapesClaimBreach(files, subject, run(files), run)
}

// TestARuleComparingPlacesAcrossFilesBreaksItsClaim holds the check in both orders: whichever of the two sits
// further down as written, one of the two moves turns the comparison over.
func TestARuleComparingPlacesAcrossFilesBreaksItsClaim(test *testing.T) {
	test.Parallel()
	probe := importedValueRule(func(use *ast.Node, declaration *ast.Node) bool {
		return declaration.Pos() < use.Pos()
	})
	if breach := breachOf(test, probe, shapesClaimFixture(9, 0)); !strings.Contains(breach, "where something sits") {
		test.Errorf("the use further down: expected the comment above the other file to change it, got %q", breach)
	}
	breach := breachOf(test, probe, shapesClaimFixture(0, 9))
	if !strings.Contains(breach, "compares where things sit") {
		test.Errorf("the declaration further down: expected moving the subject to change it, got %q", breach)
	}
}

// TestARuleMeasuringAnotherFilesNodesBreaksItsClaim holds the check to a length, which moving a file down never
// changes: only a comment inside the node makes it longer.
func TestARuleMeasuringAnotherFilesNodesBreaksItsClaim(test *testing.T) {
	test.Parallel()
	probe := importedValueRule(func(_ *ast.Node, declaration *ast.Node) bool {
		return declaration.End()-declaration.Pos() > 40
	})
	breach := breachOf(test, probe, shapesClaimFixture(3, 3))
	if !strings.Contains(breach, "how long something in another file is") {
		test.Errorf("expected comments between the other file's nodes to change it, got %q", breach)
	}
}

// TestARuleReadingAnotherFilesCommentsBreaksItsClaim covers the other thing a shape leaves out, both ways: a
// comment the rule looks for, which only taking it away can show, and one it doesn't expect.
func TestARuleReadingAnotherFilesCommentsBreaksItsClaim(test *testing.T) {
	test.Parallel()
	reads := func(words string, want bool) rule.Rule[rule.NoOptions] {
		return importedValueRule(func(_ *ast.Node, declaration *ast.Node) bool {
			return strings.Contains(ast.GetSourceFileOfNode(declaration).Text(), words) == want
		})
	}
	files := shapesClaimFixture(0, 0)
	if breach := breachOf(test, reads("/*", false), files); !strings.Contains(breach, "a plain comment above") {
		test.Errorf("no comment there: expected adding one to change it, got %q", breach)
	}
	files["Helper.ts"] = "// shared by hand\n" + files["Helper.ts"]
	breach := breachOf(test, reads("shared by hand", true), files)
	if !strings.Contains(breach, "reducing the other files") {
		test.Errorf("a comment read by its words: expected taking it away to change it, got %q", breach)
	}
}

// TestAFixtureNamedFromTheRootHoldsAClaimAsAnyOtherDoes covers the two checks that look a file up by its name: a
// fixture may write `/Helper.ts`, and one that found no such file left it as it was and compared a run with itself.
func TestAFixtureNamedFromTheRootHoldsAClaimAsAnyOtherDoes(test *testing.T) {
	test.Parallel()
	files := map[string]string{}
	for name, text := range shapesClaimFixture(3, 3) {
		files["/"+name] = text
	}
	files["/Helper.ts"] = "// shared by hand\n" + files["/Helper.ts"]
	for expected, judge := range map[string]func(use *ast.Node, declaration *ast.Node) bool{
		"reducing the other files": func(_ *ast.Node, declaration *ast.Node) bool {
			return strings.Contains(ast.GetSourceFileOfNode(declaration).Text(), "shared by hand")
		},
		"how long something in another file is": func(_ *ast.Node, declaration *ast.Node) bool {
			return declaration.End()-declaration.Pos() > 40
		},
	} {
		breach := breachOver(test, importedValueRule(judge), files, "/Subject.ts")
		if !strings.Contains(breach, expected) {
			test.Errorf("expected a breach saying %q, got %q", expected, breach)
		}
	}
}

// TestARuleReadingAnotherFilesSyntaxKeepsItsClaim is the negative: a shape holds all of a file's syntax, so a
// rule may read it, and moving either file down says nothing.
func TestARuleReadingAnotherFilesSyntaxKeepsItsClaim(test *testing.T) {
	test.Parallel()
	probe := importedValueRule(func(_ *ast.Node, declaration *ast.Node) bool {
		return ast.IsVariableDeclaration(declaration) &&
			ast.IsNumericLiteral(declaration.AsVariableDeclaration().Initializer)
	})
	files := shapesClaimFixture(3, 3)
	if breach := breachOf(test, probe, files); breach != "" {
		test.Errorf("expected no breach, got %q", breach)
	}
	// Run through the door every rule's tests use, which must find it and stay green.
	ExpectFindings(test, RunTypedFiles(test, probe, files, "Subject.ts"), "imported")
}

// TestAFindingOnTheWholeFileKeepsItsClaim covers a rule that reports once at the file's start, as one does when a
// compiler option it needs is off. A comment above the file's code leaves that place where it was.
func TestAFindingOnTheWholeFileKeepsItsClaim(test *testing.T) {
	test.Parallel()
	probe := rule.Rule[rule.NoOptions]{
		Name:             "probe-whole-file",
		NeedsTypeChecker: true,
		TypeReach:        rule.TypeReachShapes,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(_ *ast.Node) {
					ruleContext.ReportRange(core.NewTextRange(0, 0), rule.Message{
						Id: "file", Description: "Something about the whole file.",
					})
				},
			}
		},
	}
	files := shapesClaimFixture(3, 3)
	if breach := breachOf(test, probe, files); breach != "" {
		test.Errorf("expected no breach, got %q", breach)
	}
	ExpectFindings(test, RunTypedFiles(test, probe, files, "Subject.ts"), "file")
}

// TestAFileWhoseShapeTheCheckMovesIsLeftAsWritten holds the check to what a cached run replays. Each probe reads
// something of the other file that is in its shape and that one of the edits changes, so a cached run would judge the
// subject again, and the rule keeps its claim.
func TestAFileWhoseShapeTheCheckMovesIsLeftAsWritten(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name  string
		file  string
		text  string
		reads func(text string) bool
	}{
		{
			name: "a doc comment's column",
			file: "Helper.ts",
			text: "void 'padding';\n/* plain */ /** The words\n    go on. */\nexport const value = 3;",
			reads: func(text string) bool {
				start := strings.Index(text, "/**")
				return start-strings.LastIndex(text[:start], "\n") > len("/* plain */")
			},
		},
		{
			name:  "a declaration file's plain comment",
			file:  "Helper.d.ts",
			text:  "// shared by hand\nexport declare const value: 3;",
			reads: func(text string) bool { return strings.HasPrefix(text, "// shared by hand") },
		},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			probe := importedValueRule(func(_ *ast.Node, declaration *ast.Node) bool {
				return each.reads(ast.GetSourceFileOfNode(declaration).Text())
			})
			files := map[string]string{each.file: each.text, "Subject.ts": shapesClaimFixture(0, 0)["Subject.ts"]}
			if breach := breachOf(test, probe, files); breach != "" {
				test.Errorf("expected no breach, got %q", breach)
			}
			ExpectFindings(test, RunTypedFiles(test, probe, files, "Subject.ts"), "imported")
		})
	}
}

// seenImport is what an import probe goes by: what is so of the import in its own file, and whether it sits further
// down than the declaration it names does in the other.
type seenImport struct {
	line         int
	hasOwnLine   bool
	isFurtherOff bool
}

// saidOfImport is what an import probe says of it. Its edit deletes the import, and the line break after it when
// takesLineBreak.
type saidOfImport struct {
	message           string
	suggestionMessage string
	note              string
	takesLineBreak    bool
}

// importEditRule reports the judged file's import as say has it, with an edit, as a fix or as a suggestion.
func importEditRule(isFix bool, say func(seen seenImport) saidOfImport) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "probe-import-edit",
		NeedsTypeChecker: true,
		TypeReach:        rule.TypeReachShapes,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindImportSpecifier: func(node *ast.Node) {
					symbol := ruleContext.TypeChecker.GetSymbolAtLocation(node.Name())
					declaration := ruleContext.TypeChecker.SkipAlias(symbol).Declarations()[0]
					imported := ast.FindAncestorKind(node, ast.KindImportDeclaration)
					statement := rule.TokenRange(ruleContext.SourceFile, imported)
					text := ruleContext.SourceFile.Text()
					before := text[strings.LastIndex(text[:statement.Pos()], "\n")+1 : statement.Pos()]
					line, _ := scanner.GetECMALineAndByteOffsetOfPosition(ruleContext.SourceFile, statement.Pos())
					said := say(seenImport{
						line:         line + 1,
						hasOwnLine:   before == "" && strings.HasPrefix(text[statement.End():], "\n"),
						isFurtherOff: declaration.Pos() < statement.Pos(),
					})
					end := statement.End()
					if said.takesLineBreak {
						end++
					}
					if said.note != "" {
						ruleContext.RecordNote(said.note)
					}
					message := rule.Message{Id: "import", Description: "An import" + said.message}
					fix := rule.Fix{Range: core.NewTextRange(statement.Pos(), end)}
					if isFix {
						ruleContext.ReportRangeWithFixes(statement, message, fix)
						return
					}
					ruleContext.ReportRangeWithSuggestions(statement, message, rule.Suggestion{
						Message: rule.Message{Id: "delete", Description: "Delete it" + said.suggestionMessage},
						Fixes:   []rule.Fix{fix},
					})
				},
			}
		},
	}
}

// TestAnEditThatTurnsOnItsOwnLineKeepsItsClaim covers edits that read only the judged file, and change when a comment
// stands before the first statement on its line, or above it.
func TestAnEditThatTurnsOnItsOwnLineKeepsItsClaim(test *testing.T) {
	test.Parallel()
	onLine := func(seen seenImport) string { return " on line " + strconv.Itoa(seen.line) }
	for name, say := range map[string]func(seen seenImport) saidOfImport{
		"it takes its line break along": func(seen seenImport) saidOfImport {
			return saidOfImport{takesLineBreak: seen.hasOwnLine}
		},
		"it does, and the message names its line": func(seen seenImport) saidOfImport {
			return saidOfImport{takesLineBreak: seen.hasOwnLine, message: onLine(seen)}
		},
		"it does, and the suggestion names its line": func(seen seenImport) saidOfImport {
			return saidOfImport{takesLineBreak: seen.hasOwnLine, suggestionMessage: onLine(seen)}
		},
		"it does, and a note names its line": func(seen seenImport) saidOfImport {
			return saidOfImport{takesLineBreak: seen.hasOwnLine, note: "seen" + onLine(seen)}
		},
		"it differs on the file's first line": func(seen seenImport) saidOfImport {
			return saidOfImport{takesLineBreak: seen.line == 1}
		},
	} {
		for _, isFix := range []bool{true, false} {
			if breach := breachOf(test, importEditRule(isFix, say), shapesClaimFixture(0, 9)); breach != "" {
				test.Errorf("%s, as a fix %v: expected no breach, got %q", name, isFix, breach)
			}
		}
	}
}

// TestARuleComparingPlacesBesideAnEditBreaksItsClaim covers a comparison across files that only the edit shows, and one
// shown beside an edit that changes for a reason of its own.
func TestARuleComparingPlacesBesideAnEditBreaksItsClaim(test *testing.T) {
	test.Parallel()
	anotherLine := regexp.MustCompile(`on line (?:[02-9]|1[0-9])`)
	further := func(seen seenImport) string {
		if seen.isFurtherOff {
			return " further off"
		}
		return ""
	}
	for name, say := range map[string]func(seen seenImport) saidOfImport{
		"the edit": func(seen seenImport) saidOfImport {
			return saidOfImport{takesLineBreak: !seen.isFurtherOff}
		},
		"the message": func(seen seenImport) saidOfImport {
			return saidOfImport{takesLineBreak: seen.hasOwnLine, message: further(seen)}
		},
		"the note": func(seen seenImport) saidOfImport {
			return saidOfImport{takesLineBreak: seen.hasOwnLine, note: "seen" + further(seen)}
		},
	} {
		for _, isFix := range []bool{true, false} {
			probe := importEditRule(isFix, func(seen seenImport) saidOfImport {
				said := say(seen)
				said.message += " on line " + strconv.Itoa(seen.line)
				return said
			})
			breach := breachOf(test, probe, shapesClaimFixture(0, 9))
			if !strings.Contains(breach, "compares where things sit") {
				test.Errorf("%s, as a fix %v: expected moving the subject to change it, got %q", name, isFix, breach)
			}
			if anotherLine.MatchString(breach) {
				test.Errorf("%s, as a fix %v: the breach names another line than the judged file's: %q",
					name, isFix, breach)
			}
		}
	}
	suggested := importEditRule(false, func(seen seenImport) saidOfImport {
		return saidOfImport{takesLineBreak: seen.hasOwnLine, suggestionMessage: further(seen)}
	})
	if breach := breachOf(test, suggested, shapesClaimFixture(0, 9)); !strings.Contains(breach, "compares where") {
		test.Errorf("the suggestion's message: expected moving the subject to change it, got %q", breach)
	}
}
