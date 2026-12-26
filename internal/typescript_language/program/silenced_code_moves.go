package program

import (
	"fmt"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// codeMove is what a fix does to a silenced finding's code and the comment that covers it.
type codeMove int

const (
	// codeStays is code its comment still covers, or that is written anew on the line it was on.
	codeStays codeMove = iota
	// codeGoes is code that is nowhere on the lines the fix leaves, so its comment has nothing left to silence.
	codeGoes
	// codeMayMove is code whose line can't be told from the edits.
	codeMayMove
	// codeMoves is code that ends up on another line than the one its comment covers.
	codeMoves
)

// HoldFixesThatMoveSilencedCode takes the fix from each of findings, a file's own, that would take code off the line a
// disable comment covers for it, and says why (rule.Diagnostic.WouldPart). Otherwise the next pass would find the
// comment silencing nothing and the code reported, and take out the one and change the other. silenced is what the
// file's comments for one line silence, and index the file's comments.
//
// Each fix is judged by its edits alone, so it needs no answer from the silenced rule, which may need types no later
// pass has. Where the edits don't say, the fix is held: that costs a person one finding, and a lost comment costs them
// the code and the reason they wrote. So one is held for nothing where it writes the code's only word anew elsewhere,
// as nexus/correctness-no-call-through-current-capability does with the `true` of a `currentClockForWait(true)` whose
// call goes on over the lines below.
//
// The fixes that are left can all land together. One that adds or takes a line between a comment and its code is held
// by itself, and one that takes silenced code out is held when another edit, its own or another fix's, writes that code
// elsewhere.
//
// A suggestion isn't judged, since only a person applies one, and sees what it does.
//
// Mutates: findings those held lose their fixes and gain the reason
func HoldFixesThatMoveSilencedCode(
	sourceFile *ast.SourceFile,
	index *suppression.Index,
	silenced []SilencedFinding,
	findings []rule.Diagnostic,
) {
	if len(silenced) == 0 {
		return
	}
	isJudged := func(finding rule.Diagnostic) bool {
		// The fix of a finding about a disable comment takes out what silences nothing.
		return len(finding.Fixes) > 0 && finding.RuleName != settings.UnusedDisable &&
			(finding.SourceFile == nil || finding.SourceFile == sourceFile)
	}
	if !slices.ContainsFunc(findings, isJudged) {
		return
	}
	var pairs []silencedPair
	for _, finding := range silenced {
		for _, directive := range index.Directives() {
			if directive.Position == finding.Comment {
				pairs = append(pairs, newSilencedPair(sourceFile.Text(), directive, finding.Position))
			}
		}
	}
	proposed := make([][]rule.Fix, len(findings))
	for place, finding := range findings {
		if isJudged(finding) {
			proposed[place] = finding.Fixes
		}
	}
	for place, fixes := range proposed {
		for _, pair := range pairs {
			if len(fixes) == 0 {
				break
			}
			move := pair.moveBy(fixes)
			if move < codeMayMove && pair.isDeletedHereAndWrittenElsewhere(fixes, proposed) {
				move = codeMayMove
			}
			if move < codeMayMove {
				continue
			}
			would := "would"
			if move == codeMayMove {
				would = "may"
			}
			findings[place].Fixes = nil
			findings[place].WouldPart = fmt.Sprintf("the fix %s move the code on line %d to a line its disable "+
				"comment doesn't cover, so make it by hand and take the comment along", would,
				index.LineOf(pair.position)+1)
			break
		}
	}
}
