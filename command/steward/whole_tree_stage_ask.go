package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/package_closure"
)

// takenForAsk takes the keyed whole tree readers of readers out of packages, the gate's import paths, on the runner's
// verb road, where root's run of steward whole-tree judges them by the same plan (wholeTreeAsked), and returns the
// packages left and each run it asks root for: every reader's plain run in readers' order, then its -race runs in
// races' order. It needs no build, since plan's first rules alone say what root's plan judges. A keyed reader the
// listing holds is root's to judge: its plain run, and the -race run of each of races, racePatterns' tokens, whose
// directory is its own, which it notes in racesTaken for the caller to take out of the -race run. Its package leaves
// packages and is noted in taken, but a gated one's (whole_tree_readers.Reader.Gate), which stays, its other tests
// run there with its gate unset, and is noted in gating.keyed, since root runs its gated tests alone. Each is noted in
// keyed, whose patterns the Tests step counts (writeUncontrolledCounts). A reader with no key stays in packages, as
// plan leaves it, and root judges nothing of it. A keyed run root can't key is red there (fallbackOutcomes), never
// left to the module's run, so it leaves packages all the same. A tree whose modules can't be read is an error, since
// which packages are readers can't be told.
func (stage *wholeTreeStage) takenForAsk(readers []whole_tree_readers.Reader, packages []string,
	races []string) ([]string, []wholeTreeAskedRun, error) {
	listing, listError := readTreeListing(stage.tree, "HEAD")
	var modules map[string]string
	if listError == nil {
		modules, listError = listing.modules(stage.tree)
	}
	if listError != nil {
		return nil, nil, fmt.Errorf("the copied tree's modules couldn't be read to tell its whole tree readers: %w",
			listError)
	}
	listed := map[string]string{}
	for _, importPath := range packages {
		if directory, ours := package_closure.OurDirectory(modules, importPath); ours {
			listed[directory] = importPath
		}
	}
	left, asked, askedByDirectory := slices.Clone(packages), []wholeTreeAskedRun{}, map[string]string{}
	for _, reader := range readers {
		importPath, isListed := listed[reader.Directory]
		if !reader.Keyed || !isListed {
			continue
		}
		askedByDirectory[reader.Directory] = importPath
		if stage.keyed == nil {
			stage.keyed = map[string]whole_tree_readers.Reader{}
		}
		stage.keyed[importPath] = reader
		if reader.Gate != "" {
			if stage.gating.keyed == nil {
				stage.gating.keyed = map[string]whole_tree_readers.Reader{}
			}
			stage.gating.keyed[importPath] = reader
		} else {
			stage.taken = append(stage.taken, importPath)
			left = slices.DeleteFunc(left, func(each string) bool { return each == importPath })
		}
		asked = append(asked, wholeTreeAskedRun{directory: reader.Directory, importPath: importPath})
	}
	for _, token := range races {
		// A token is `./<directory>` or `./<directory>@<run>`, its directory from the tree's root.
		directory, _, _ := strings.Cut(token, raceRunSeparator)
		if importPath, isAsked := askedByDirectory[strings.TrimPrefix(directory, "./")]; isAsked {
			stage.racesTaken = append(stage.racesTaken, token)
			asked = append(asked, wholeTreeAskedRun{directory: strings.TrimPrefix(directory, "./"),
				importPath: importPath, race: true})
		}
	}
	return left, asked, nil
}
