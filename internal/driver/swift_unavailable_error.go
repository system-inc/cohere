package driver

import (
	"errors"

	"github.com/system-inc/cohere/internal/settings"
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
// the census never enters and no engine checks. The error comes back as it was, the run fails. A census
// that cannot be taken is joined to it, since a gap with no count would read as none.
//
// Mutates: invocation the summary's EngineUnavailable gap
func noteSwiftUnavailable(invocation *cohereInvocation, location projectLocation, resolveError error) error {
	var refusal *swiftUnavailableError
	if !errors.As(resolveError, &refusal) {
		return resolveError
	}
	ignoreEntries, ignoreEntriesError := rootIgnoreEntries(location.Root)
	if ignoreEntriesError != nil {
		return errors.Join(resolveError, ignoreEntriesError)
	}
	census, discoverProjectsError := discoverProjects(location.Root, settings.IgnorePatternsFrom(ignoreEntries))
	if discoverProjectsError != nil {
		return errors.Join(resolveError, discoverProjectsError)
	}
	underTestdata, countUnderTestdataError := countSwiftUnderTestdata(
		location.Root,
		settings.IgnorePatternsFrom(ignoreEntries),
	)
	if countUnderTestdataError != nil {
		return errors.Join(resolveError, countUnderTestdataError)
	}
	invocation.summary.Gaps.EngineUnavailable = &engineUnavailableGap{
		Reason:        refusal.reason,
		Files:         census.swiftFileTotal(),
		UnderTestdata: underTestdata,
	}
	return resolveError
}
