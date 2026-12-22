package rule

import (
	"fmt"
	"go/token"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/findings_account"
)

// Reported keys, in a pass's ResultOf, the package's Reporting, which cohere-go's checker hands every pass when its
// checker.Options.Reported is this key (#p34jyy2): the tallies each finding is counted in as its rule makes it, so a
// finding any later step loses is named. It lives beside Dependents, for Dependents' reasons.
//
// It is a key and never runs, as Dependents is: no analyzer requires it, so it is in no graph. One that required it
// would fail on every package, naming it.
var Reported = &analysis.Analyzer{
	Name: "reported",
	Doc: "keys the tallies of the findings a package's rules report, which the checker hands every pass, and never " +
		"runs",
	Run: func(pass *analysis.Pass) (any, error) {
		return nil, fmt.Errorf("an analyzer on %s requires %s, which is the key of the tallies the checker hands "+
			"every pass, never an analyzer to run", pass.Pkg.Path(), pass.Analyzer.Name)
	},
}

// Reporting is how a pass's findings are counted. The checker counts whatever a rule gives pass.Report as made by the
// pass's analyzer. Two kinds of finding reach a pass counted already, and are handed on by Replay, which counts
// nothing: a dispatched rule's own, counted as its listener reported it, and the host's in an extra build, counted as
// taken.
type Reporting struct {
	Tallies *findings_account.PackageTallies
	Replay  func(diagnostic analysis.Diagnostic)
}

// reportingOf is the Reporting the checker handed pass, and in a pass of any other driver one that counts nothing and
// replays through pass.Report.
func reportingOf(pass *analysis.Pass) Reporting {
	if reporting, isHanded := pass.ResultOf[Reported].(Reporting); isHanded {
		return reporting
	}
	return Reporting{Replay: pass.Report}
}

// CountMade counts diagnostic, reported by a listener of analyzer's rule during pass, its dispatcher's, as made. The
// dispatcher calls it as the listener reports, before it holds the finding, and hands it on later with Replay.
func CountMade(pass *analysis.Pass, analyzer *analysis.Analyzer, diagnostic analysis.Diagnostic) {
	reportingOf(pass).Tallies.Made(analyzer, FileOf(pass.Fset, diagnostic.Pos))
}

// Replay reports diagnostic on pass as its rule's own without counting it, for a finding CountMade counted.
func Replay(pass *analysis.Pass, diagnostic analysis.Diagnostic) {
	reportingOf(pass).Replay(diagnostic)
}

// replayTaken reports diagnostic, one of the host's findings, on pass as its rule's own, counted as taken.
func replayTaken(pass *analysis.Pass, diagnostic analysis.Diagnostic) {
	reporting := reportingOf(pass)
	reporting.Tallies.Taken(pass.Analyzer, FileOf(pass.Fset, diagnostic.Pos))
	reporting.Replay(diagnostic)
}

// FileOf is the file position lies in, by the name it was parsed from whatever a `//line` directive says, which is the
// name a check.Finding there has, and empty for a position in none.
func FileOf(fileSet *token.FileSet, position token.Pos) string {
	tokenFile := fileSet.File(position)
	if tokenFile == nil {
		return ""
	}
	return tokenFile.Name()
}
