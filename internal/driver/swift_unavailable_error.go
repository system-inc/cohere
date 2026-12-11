package driver

import (
	"errors"

	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// swiftUnavailableError is the refusal of a platform cohere-swift does not ship for: why, and the root whose Swift
// nothing checked. A type of its own so the run can tell it from every other way resolving the child fails, and say
// in its summary how many files went unread (noteSwiftUnavailable).
type swiftUnavailableError struct {
	reason string
	root   string
}

func (refusal *swiftUnavailableError) Error() string {
	return refusal.reason + ", so no Swift in " + refusal.root + " was checked"
}

// noteSwiftUnavailable records, when resolveError is the platform refusal, the gap the failed run's summary carries:
// the reason and how many Swift files the root holds that nothing read, counted by discovery's census of the root,
// so a root with Swift reads as blind and never as empty, and how many more sit under testdata directories, which
// the census never enters. The error comes back as it was, the run fails. The gap is written whatever the counts
// do: a count that can't be taken is named in it (CountError), never left out, since a gap that vanished would read
// as a root with nothing in it.
//
// Mutates: invocation the summary's EngineUnavailable gap
func noteSwiftUnavailable(invocation *cohereInvocation, location projectLocation, resolveError error) error {
	var refusal *swiftUnavailableError
	if !errors.As(resolveError, &refusal) {
		return resolveError
	}
	gap := &engineUnavailableGap{Reason: refusal.reason}
	invocation.summary.Gaps.EngineUnavailable = gap
	ignoreEntries, ignoreEntriesError := rootIgnoreEntries(location.Root)
	if ignoreEntriesError != nil {
		gap.CountError = sentence.FromError(ignoreEntriesError)
		return resolveError
	}
	census, discoverProjectsError := discoverProjects(location.Root, settings_file.IgnorePatternsFrom(ignoreEntries))
	if discoverProjectsError != nil {
		gap.CountError = sentence.FromError(discoverProjectsError)
		return resolveError
	}
	gap.Files = census.swiftFileTotal()
	underTestdata, countUnderTestdataError := countSwiftUnderTestdata(
		location.Root,
		settings_file.IgnorePatternsFrom(ignoreEntries),
	)
	if countUnderTestdataError != nil {
		gap.CountError = sentence.FromError(countUnderTestdataError)
		return resolveError
	}
	gap.UnderTestdata = underTestdata
	return resolveError
}
