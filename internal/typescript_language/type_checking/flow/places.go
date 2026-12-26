package flow

// places is a set of places in Walker.within, a bit for each. The walk is never inside more pairs than it has steps.
type places uint64

func (set places) with(place int) places { return set | 1<<place }

func (set places) has(place int) bool { return set&(1<<place) != 0 }

// below is the places of set before place.
func (set places) below(place int) places { return set & (1<<place - 1) }
