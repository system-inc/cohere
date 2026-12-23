package replace

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Outcome is what Unchanged did with the file it was asked to replace.
type Outcome int

const (
	// Written is the target replaced: it held what the new contents were made from, and holds the new contents.
	Written Outcome = iota
	// Already is the target left alone because it held the new contents, as when another run wrote the same first.
	Already
	// Changed is the target left holding what somebody saved, or gone where somebody removed it.
	Changed
	// Unsettled comes only with an error, one after the swap: the target may hold the new contents, and temporary,
	// which the error names, what came out of it. A caller that writes several files as one has this one to put back
	// too.
	Unsettled
)

// swapBackLimit bounds how many saves in a row Unchanged follows while it puts one back. Each takes a save landing
// between two calls to the kernel, so a second is rare, and past this many something other than a person is writing.
const swapBackLimit = 16

// Unchanged replaces target with temporary, a finished file beside it holding to, only while target holds from, the
// bytes to was made from. On every answer but an error temporary is gone when it returns, and target is resolved
// already: a link given here would itself be replaced.
//
// A rename doesn't ask what it replaces, so a file compared and then renamed over loses a save that lands between the
// two: formatting 200 files under a burst of saves lost 513 of 59,400 that way, and 7 of 58,400 this way (#bd8rr0j).
// So the two files are swapped in one step instead, and what came out is read: if it isn't what the target was thought
// to hold, it's a save, and is swapped back. Where the file system has no swap, and on Windows, the comparison right
// before the rename is what there is.
//
// One save still escapes, and those 7 were all of it: a program that opened the file before the swap and writes into it
// after what came out was read is writing into a file no name reaches any more. A save through a rename never is.
//
// An error after the swap leaves temporary where it is and names it, since it may hold the only copy of a save, and
// the answer beside it is Unsettled.
func Unchanged(temporary string, target string, from []byte, to []byte) (Outcome, error) {
	return unchanged(swap, temporary, target, from, to)
}

// unchanged is Unchanged with the swap handed in, so a test can land a save on either side of it, or have none.
func unchanged(
	swapFiles func(string, string) error,
	temporary string,
	target string,
	from []byte,
	to []byte,
) (Outcome, error) {
	discard := func(outcome Outcome, outcomeError error) (Outcome, error) {
		// Ignored: temporary is ours, and the answer worth returning is what became of the target.
		_ = os.Remove(temporary)
		return outcome, outcomeError
	}
	held, readError := os.ReadFile(target)
	switch {
	case errors.Is(readError, fs.ErrNotExist):
		return discard(Changed, nil)
	case readError != nil:
		return discard(Changed, fmt.Errorf("reading %s before writing it: %w", target, readError))
	case !bytes.Equal(held, from) && bytes.Equal(held, to):
		return discard(Already, nil)
	case !bytes.Equal(held, from):
		return discard(Changed, nil)
	}

	if swapError := swapFiles(temporary, target); swapError != nil {
		if errors.Is(swapError, fs.ErrNotExist) {
			// Removed since it was read, and a rename would bring it back.
			return discard(Changed, nil)
		}
		// No swap here, whatever the reason: the rename is tried, and a reason that stops it too is its error.
		if fileError := File(temporary, target); fileError != nil {
			return discard(Changed, fmt.Errorf("renaming %s over %s: %w", temporary, target, fileError))
		}
		return Written, nil
	}

	cameOut, cameOutError := os.ReadFile(temporary)
	switch {
	case cameOutError != nil:
		return Unsettled, fmt.Errorf("reading what %s held, now in %s: %w", target, temporary, cameOutError)
	case bytes.Equal(cameOut, from):
		return discard(Written, nil)
	case bytes.Equal(cameOut, to):
		return discard(Already, nil)
	}
	if putBackError := putBack(swapFiles, temporary, target, to, cameOut); putBackError != nil {
		return Unsettled, putBackError
	}
	return Changed, nil
}

// putBack gives target the save that came out of it into temporary, and removes temporary. placed is what the swap put
// in target, and saved what temporary holds. What comes out this time is asked too: anything but placed is a later save
// still, which is the one the file must end with, so it goes back in turn.
func putBack(
	swapFiles func(string, string) error,
	temporary string,
	target string,
	placed []byte,
	saved []byte,
) error {
	// What the target holds, and what temporary does, before each swap.
	inTarget, aside := placed, saved
	for range swapBackLimit {
		swapError := swapFiles(temporary, target)
		if errors.Is(swapError, fs.ErrNotExist) {
			// Removed after it was saved, and stays removed.
			// Ignored: temporary is ours, and nothing asks for what it holds.
			_ = os.Remove(temporary)
			return nil
		}
		if swapError != nil {
			return fmt.Errorf("putting back what was saved to %s, kept in %s: %w", target, temporary, swapError)
		}
		cameOut, readError := os.ReadFile(temporary)
		if readError != nil {
			return fmt.Errorf("reading what %s held, now in %s: %w", target, temporary, readError)
		}
		if bytes.Equal(cameOut, inTarget) {
			// Ignored: temporary is ours, and the target holds what was saved.
			_ = os.Remove(temporary)
			return nil
		}
		inTarget, aside = aside, cameOut
	}
	return fmt.Errorf("%s was saved again each of %d times its last save was put back; one save is kept in %s", target,
		swapBackLimit, temporary)
}
