package main

import (
	"strings"
	"time"
)

// laneLookAgain is how soon a borrowed token's slot looks again when a token changing hands kept it from telling
// whether anyone is left waiting. A run names the token it took within a few system calls.
const laneLookAgain = 10 * time.Millisecond

// laneLook is the pool as a borrowed token's slot reads it before its next batch: how many runs wait in line for a
// token, how many tokens are free, and how many are changing hands, held with no run named.
type laneLook struct {
	waiting, free, changing int
}

// lookFromLane reads the directory's tokens for a slot that has just read the line, as waiters says it. A run in line
// whose pid a held token names isn't waiting (#zs108f6): it took that token and is about to leave the line, or left it
// since the line was read. Counted, it would have a second token sent back to no one. That holds because a run holds no
// token while it waits for one, and because the line is read first: a token its run let go before joining the line
// names it no longer.
//
// A token is held with no run named for the moment after a run takes it and the moment before one lets it go.
func lookFromLane(line []string, directory string, tokens int) laneLook {
	look := laneLook{}
	holding := map[string]bool{}
	for token := 1; token <= tokens; token++ {
		holder := heldBy(directory, token)
		pid := pidOfLine(holder)
		switch {
		case holder == "":
			look.free++
		case pid == "":
			look.changing++
		default:
			holding[pid] = true
		}
	}
	for _, waiter := range line {
		if !holding[pidOfLine(waiter)] {
			look.waiting++
		}
	}
	return look
}

// pidOfLine is the pid a holder's line (holderLine) or a waiter's (ticketLine) begins with, or nothing for one that
// names none.
func pidOfLine(line string) string {
	named, names := strings.CutPrefix(line, "pid ")
	if !names {
		return ""
	}
	pid, _, _ := strings.Cut(named, " ")
	return pid
}
