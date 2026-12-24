package build_reads

import (
	"sync"

	"golang.org/x/tools/go/packages"
)

// Walks are the type-read walks a run leaves running beside it, each on a goroutine of its own and in a slot of its
// slots, so the walk of the run's largest package never sits at the end of its chain. A reader of the reads waits for
// them first (Wait); a run nothing reads the reads of never waits, so its verdict never pays for them.
type Walks struct {
	slots Slots
	group sync.WaitGroup

	// hold, nil outside tests, is called with each walk's package once it holds its slot and before it runs, so a test
	// can keep a walk from ending until it has read what a reader would read early.
	hold func(owner *packages.Package)

	// waiting, nil outside tests, is called as Wait starts waiting, so a test can let a held walk end only once a
	// reader is waiting for it.
	waiting func()

	// started are the owners Go started a walk of (Started), guarded by startedLock.
	startedLock sync.Mutex
	started     map[*packages.Package]bool
}

// Slots are what a walk takes one of as it starts and gives back as it ends, as the load's are (load.WalkSlots), taken
// below every package's work, so a walk never displaces the load.
type Slots interface {
	Acquire()
	Release()
}

// NewWalks is walks each run in a slot of slots, or of slots of their own, concurrency of them, when slots is nil.
// hold and waiting, nil but in tests, are called before each walk and as Wait starts waiting (see Walks.hold and
// Walks.waiting).
func NewWalks(concurrency int, slots Slots, hold func(owner *packages.Package), waiting func()) *Walks {
	walks := &Walks{slots: slots, hold: hold, waiting: waiting}
	if slots == nil {
		walks.slots = channelSlots(make(chan struct{}, concurrency))
	}
	return walks
}

// Go runs walk, the walk of owner's type reads and whatever must follow it, on a goroutine of its own, once ready is
// closed when it is not nil, and once a slot is free. Wait waits for it from the moment Go returns.
func (walks *Walks) Go(owner *packages.Package, ready <-chan struct{}, walk func()) {
	walks.startedLock.Lock()
	if walks.started == nil {
		walks.started = map[*packages.Package]bool{}
	}
	walks.started[owner] = true
	walks.startedLock.Unlock()
	walks.group.Go(func() {
		if ready != nil {
			<-ready
		}
		walks.slots.Acquire()
		defer walks.slots.Release()
		if walks.hold != nil {
			walks.hold(owner)
		}
		walk()
	})
}

// Started reports whether Go started a walk of owner, false for nil walks, so a caller walking whatever no walk reached
// starts none twice (check's recordUnreachedTypes).
func (walks *Walks) Started(owner *packages.Package) bool {
	if walks == nil {
		return false
	}
	walks.startedLock.Lock()
	defer walks.startedLock.Unlock()
	return walks.started[owner]
}

// Wait returns once every walk Go started has ended, at once for nil walks, a run that started none.
func (walks *Walks) Wait() {
	if walks == nil {
		return
	}
	if walks.waiting != nil {
		walks.waiting()
	}
	walks.group.Wait()
}
