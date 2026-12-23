package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// queueTicket is a waiting run's place in line for a test slot (#nf1qj58).
//
// Waiters used to poll the slot's lock once a second, and whichever polled first after a release took it,
// so there was no order: at 04:26 on 2026-10-05 five members' runs were waiting, one of them for twenty
// minutes behind runs that arrived after it. Now each waiter holds a ticket, a file in the queue directory
// named so the names sort by arrival, and only the oldest live tickets, as many as slots are free, may take one
// (line_turn.go). The ticket is held under a lock, which the kernel drops however its run ends, so a ticket
// whose lock can be taken belongs to a waiter that is gone and is removed rather than waited on.
//
// A commit gate's ticket goes ahead of every other (#ga69426): a commit is the short loop someone waits on, and
// turns per hour is the measure, so a gate takes the next token freed rather than the one after every long run in
// line. Its name begins with commitGateTicketMark, which sorts before any digit, so the names still sort in the order
// the line is served: the gates by arrival, then everyone else by arrival. Nothing running is stopped, and no token is
// kept back for a gate. A steward that predates the mark sorts the names the same way, so it lets a gate ahead too,
// and its own tickets, unmarked, read as any other run's.
type queueTicket struct {
	file *os.File
	path string
}

// commitGateTicketMark begins a commit gate's ticket name. It sorts before the digits every other name begins with,
// and strconv reads a number after it as the number, so a steward that predates the mark still reads the ticket's
// arrival for steward status.
const commitGateTicketMark = "+"

// joinQueue takes a ticket at the back of the line, or for a commit gate at the back of the gates, ahead of everyone
// else. what, the work's description, is written in the ticket, so a run a gate went ahead of can name it.
//
// The ticket is locked under a name of its own first and only then moved into the line, so another waiter
// never sees it unlocked and removes it as a dead waiter's.
func joinQueue(slotsDirectory string, what string, commitGate bool) (*queueTicket, error) {
	queue := queueDirectory(slotsDirectory)
	if createDirectoryError := os.MkdirAll(queue, 0o755); createDirectoryError != nil {
		return nil, createDirectoryError
	}
	name := fmt.Sprintf("%020d-%d", time.Now().UnixNano(), os.Getpid())
	if commitGate {
		name = commitGateTicketMark + name
	}
	pending := filepath.Join(queue, "."+name)
	file, openError := os.OpenFile(pending, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o644)
	if openError != nil {
		return nil, openError
	}
	// A lock that fails and a lock not taken are two answers: only the first has an error to wrap, and a fresh
	// O_EXCL file that someone else already holds is a different fault worth its own words.
	taken, tryLockFileError := tryLockFile(file)
	if tryLockFileError != nil || !taken {
		// Ignored: the ticket was never written, joining fails with the lock's error either way, and a pending
		// ticket left behind is named with a dot, which no look at the line counts.
		_ = file.Close()
		_ = os.Remove(pending) // Ignored: as the close above.
	}
	if tryLockFileError != nil {
		return nil, fmt.Errorf("locking a new queue ticket: %w", tryLockFileError)
	}
	if !taken {
		return nil, fmt.Errorf("locking a new queue ticket: %s was made by this run and is locked by another", pending)
	}
	if _, writeError := file.WriteString(what); writeError != nil {
		unlockFile(file)
		// Ignored: joining fails with the write's error either way, and a pending ticket left behind is named with a
		// dot, which no look at the line counts.
		_ = file.Close()
		_ = os.Remove(pending) // Ignored: as the close above.
		return nil, fmt.Errorf("writing a new queue ticket: %w", writeError)
	}
	path := filepath.Join(queue, name)
	if renameError := os.Rename(pending, path); renameError != nil {
		unlockFile(file)
		// Ignored: the ticket was never written, joining fails with the rename's error either way, and a pending
		// ticket left behind is named with a dot, which no look at the line counts.
		_ = file.Close()
		_ = os.Remove(pending) // Ignored: as the close above.
		return nil, renameError
	}
	return &queueTicket{file: file, path: path}, nil
}

func queueDirectory(slotsDirectory string) string {
	return filepath.Join(slotsDirectory, "queue")
}

// linePlace is where a ticket stands in line.
type linePlace struct {
	// ahead counts the live tickets ahead of this one, and waiting every live ticket in line with it.
	ahead, waiting int
	// passedBy names, by ticket, the commit gates that arrived after this ticket and stand ahead of it, each as
	// ticketLine says it.
	passedBy map[string]string
}

// place is where this ticket stands in line. A ticket whose lock can be taken is a waiter that is gone, however it
// ended, and is removed on the way.
func (ticket *queueTicket) place() (linePlace, error) {
	queue := filepath.Dir(ticket.path)
	// Sorted by name, which is the order the line is served in: the commit gates, then everyone else, each by arrival.
	entries, readDirectoryError := os.ReadDir(queue)
	if readDirectoryError != nil {
		return linePlace{}, readDirectoryError
	}
	mine := filepath.Base(ticket.path)
	_, mineArrived, _ := readTicketName(mine)
	place := linePlace{passedBy: map[string]string{}}
	for _, entry := range entries {
		name := entry.Name()
		if name == mine {
			place.waiting++
			continue
		}
		// A ticket still being made is not in line yet.
		if name[0] == '.' {
			continue
		}
		path := filepath.Join(queue, name)
		other, openError := os.OpenFile(path, os.O_RDWR, 0)
		if openError != nil {
			// Removed since the listing, by its waiter taking a slot or by another waiter's cleanup.
			continue
		}
		// Ignored: a ticket whose lock can't be tested counts as a live waiter, the side on which no one in line
		// is passed over or removed.
		taken, _ := tryLockFile(other)
		if taken {
			// Ignored: a dead waiter's ticket that stays is passed over by every look, as here, and the next
			// look removes it.
			_ = os.Remove(path)
			unlockFile(other)
			_ = other.Close() // Ignored: opened only to test its lock, and never written.
			continue
		}
		place.waiting++
		if name < mine {
			place.ahead++
			if commitGate, arrived, _ := readTicketName(name); commitGate && arrived > mineArrived {
				// Ignored: a ticket whose description can't be read is still named, by its pid and arrival.
				what, _ := io.ReadAll(other)
				place.passedBy[name] = ticketLine(name, string(what))
			}
		}
		_ = other.Close() // Ignored: opened only to test its lock and read, and never written.
	}
	return place, nil
}

// readTicketName reads a ticket's name: whether it is a commit gate's, when it arrived, in nanoseconds, and the pid
// of the run waiting on it. A name that doesn't read arrived at zero, with whatever pid it names.
func readTicketName(name string) (commitGate bool, arrived int64, pid string) {
	unmarked, commitGate := strings.CutPrefix(name, commitGateTicketMark)
	since, pid, _ := strings.Cut(unmarked, "-")
	// Ignored: a name that doesn't read arrived at zero, which only words a line for a person.
	arrived, _ = strconv.ParseInt(since, 10, 64)
	return commitGate, arrived, pid
}

// ticketLine names a waiter as a person reads it, from its ticket's name and the description written in it: its pid,
// when it arrived, whether it is a commit gate, and what it runs.
func ticketLine(name string, what string) string {
	commitGate, arrived, pid := readTicketName(name)
	line := "pid " + pid
	if arrived > 0 {
		line += " since " + time.Unix(0, arrived).Format("15:04:05")
	}
	if commitGate {
		line += ", a commit gate"
	}
	if described := strings.TrimSpace(what); described != "" {
		line += ": " + described
	}
	return line
}

// leave takes the ticket out of line, once its run holds a slot or gives up waiting.
func (ticket *queueTicket) leave() {
	// Ignored: a ticket left in line once its lock is dropped below is a dead waiter's, which the next look at
	// the line passes over and removes.
	_ = os.Remove(ticket.path)
	unlockFile(ticket.file)
	_ = ticket.file.Close() // Ignored: never written, and its lock goes with the descriptor.
}

// ordinal is a place in line as a person says it: 1st, 2nd, 3rd, 4th, 11th, 12th, 13th, 21st.
func ordinal(place int) string {
	suffix := "th"
	if place%100 < 11 || place%100 > 13 {
		switch place % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return fmt.Sprintf("%d%s", place, suffix)
}
