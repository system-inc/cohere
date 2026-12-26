package program

import (
	"fmt"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/moved_code"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// SilencedFinding is a finding that a comment for one line silenced: its rule, where it starts, and where the comment
// does.
type SilencedFinding struct {
	RuleName string
	Position int
	Comment  int
}

// SilencedCode is every such finding of a file, in the text the walk read.
type SilencedCode struct {
	Text     string
	Findings []SilencedFinding
}

// SilencedOnOneLine is each of withheld that a comment for one line silenced.
func SilencedOnOneLine(index *suppression.Index, withheld []LintCacheWithheld) []SilencedFinding {
	var found []SilencedFinding
	for _, finding := range withheld {
		if directive := index.Directives()[finding.Directive]; directive.Kind != suppression.KindFile {
			found = append(found, SilencedFinding{
				RuleName: finding.RuleName, Position: int(finding.Position), Comment: directive.Position,
			})
		}
	}
	return found
}

// PartedFinding is a silenced finding that its comment wouldn't cover in the formatted text, or may not, where
// formatting did more than move code and the place can't be told.
type PartedFinding struct {
	SilencedFinding
	IsInDoubt bool
}

// PartedByFormatting is each of silenced, findings of a file laid out as before, that its comment no longer covers in
// formatted, or may not. Where some of the comments are gone, as when formatting joins two, those are their findings
// alone.
func PartedByFormatting(
	before *moved_code.Layout, formatted *moved_code.Layout, silenced []SilencedFinding,
) []PartedFinding {
	var parted []PartedFinding
	var gone []PartedFinding
	for _, finding := range silenced {
		if keeps, isFound := before.Keeps(formatted, finding.Comment, finding.Position); !keeps {
			parted = append(parted, PartedFinding{SilencedFinding: finding, IsInDoubt: !isFound})
		}
		if !before.HasComment(formatted, finding.Comment) {
			gone = append(gone, PartedFinding{SilencedFinding: finding, IsInDoubt: true})
		}
	}
	if len(gone) > 0 {
		return gone
	}
	return parted
}

// PartedComment is what to say of a comment that formatting would part from code, where the comment starts.
type PartedComment struct {
	Position int
	Words    string
}

// DescribeParted says each comment of parted once, with what a person can do. It is the pair of comments that findings
// on parted code are told of too (PartedCode), since it covers the code wherever formatting puts it. silenced is
// everything the comments cover, which the pair has to as well.
func DescribeParted(layout *moved_code.Layout, parted []PartedFinding, silenced []SilencedFinding) []PartedComment {
	var described []PartedComment
	for _, finding := range parted {
		isSaid := func(said PartedComment) bool { return said.Position == finding.Comment }
		if slices.ContainsFunc(described, isSaid) {
			continue
		}
		var ruleNames []string
		first, last := "the whole statement it is in", "that statement"
		for _, other := range silenced {
			if other.Comment != finding.Comment {
				continue
			}
			ruleNames = append(ruleNames, other.RuleName)
			if other.Position != finding.Position {
				first, last = "the first of the statements it covers code of", "the last"
			}
		}
		slices.Sort(ruleNames)
		names := strings.Join(slices.Compact(ruleNames), ", ")
		would := "would"
		if finding.IsInDoubt {
			would = "may"
		}
		described = append(described, PartedComment{Position: finding.Comment, Words: fmt.Sprintf(
			"This file isn't formatted, because that %s move the code this comment covers on line %d to a line it "+
				"doesn't cover. To keep the code as it is, %s, in place of the comment.",
			would, layout.Line(finding.Position)+1, pairAround(names, first, last))})
	}
	slices.SortFunc(described, func(one PartedComment, other PartedComment) int {
		return one.Position - other.Position
	})
	return described
}
