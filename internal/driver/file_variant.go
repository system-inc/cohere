package driver

import (
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/edit"
)

// fileVariant is a file to be settled without the fixes of the rules left out, or without any rule's when plain.
type fileVariant struct {
	file    *guardedFile
	leftOut []string
	plain   bool
}

// variantKey names a variant among its file's.
func (variant fileVariant) variantKey() string {
	if variant.plain {
		return ""
	}
	return strings.Join(variant.leftOut, "\n")
}

// settle settles the variant from the text the walk read, with propose, which is asked afresh, and keeps nothing.
func (variant fileVariant) settle(propose edit.Propose) (edit.SettledFile, error) {
	if variant.plain {
		return variant.file.fixed.WithoutFixes()
	}
	return variant.file.fixed.With(func(fileName string, text string) ([]edit.Proposal, error) {
		proposals, proposeError := propose(fileName, text)
		var kept []edit.Proposal
		for _, proposal := range proposals {
			if !slices.Contains(variant.leftOut, proposal.RuleName) {
				kept = append(kept, proposal)
			}
		}
		return kept, proposeError
	})
}
