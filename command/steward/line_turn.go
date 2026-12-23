package main

import "time"

// A freed token goes to the front of the line (#d2qqhsh).
//
// A waiter takes one only when fewer live tickets are ahead of it than tokens are free. It used to compare with every
// token the pool has, so when one of four came free the first four in line were all let at it and whichever looked
// first had it: on 2026-12-22, with up to 18 waiting, 86 of 152 commit gates had another run take a token while they
// waited ahead of it.
//
// A waiter reads its place first and counts the free tokens after, never the other way round. Counted first, a token
// one waiter ahead takes and leaves the line with would still count, with that waiter no longer ahead, and the run
// behind would pass another still waiting there.

// linePatience is how long a free token may lie untaken before the waiter just behind goes ahead of the one that
// leaves it, which is stopped or too slow to look: several looks (lineLookDefault), and nothing beside the minutes a
// token is held. Each waiter further back waits as long again, so only one at a time goes ahead.
const linePatience = 5 * time.Second

// lineTurn is one waiter's reading of whether a free token is its own to take. since is when it first saw a token free
// that the waiters ahead had not taken, zero when none lies so, and ahead how many stood ahead of it then.
type lineTurn struct {
	ahead int
	since time.Time
}

// mine reports whether a waiter with ahead live tickets ahead of it may take one of free tokens at now, and whether it
// passes the front of the line in doing so, a token having lain free past its patience. Any move of the line starts
// that wait again, since the waiters ahead are then taking their turns.
func (turn *lineTurn) mine(ahead int, free int, now time.Time) (mine bool, passing bool) {
	if ahead == 0 || ahead < free {
		return true, false
	}
	if free == 0 {
		turn.since = time.Time{}
		return false, false
	}
	if turn.since.IsZero() || ahead != turn.ahead {
		turn.ahead, turn.since = ahead, now
		return false, false
	}
	return now.Sub(turn.since) >= time.Duration(ahead-free+1)*linePatience, true
}
