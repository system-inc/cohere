package collected_memory

import (
	"runtime"
	"testing"
	"time"
	"weak"
)

// block is memory of a size the allocator gives a place of its own, so nothing beside it keeps it.
type block [1 << 16]byte

// What nothing holds is let go, and what something holds isn't, however often the collector runs.
func TestOnlyWhatNothingHoldsIsLetGo(test *testing.T) {
	test.Parallel()
	released := weak.Make(new(block))
	if !IsLetGo(func() bool { return released.Value() == nil }) {
		test.Error("a block nothing holds is read as held")
	}
	kept := new(block)
	held := weak.Make(kept)
	if IsLetGoWithin(100*time.Millisecond, func() bool { return held.Value() == nil }) {
		test.Error("a block the test holds is read as let go")
	}
	runtime.KeepAlive(kept)
}

// What a goroutine that hasn't ended still has on its stack is waited for, and let go once it ends.
func TestWhatAnEndingGoroutineHoldsIsWaitedFor(test *testing.T) {
	test.Parallel()
	started := make(chan weak.Pointer[block])
	go func() {
		kept := new(block)
		started <- weak.Make(kept)
		time.Sleep(200 * time.Millisecond)
		runtime.KeepAlive(kept)
	}()
	ending := <-started
	if !IsLetGo(func() bool { return ending.Value() == nil }) {
		test.Error("a block a goroutine held until it ended is read as held after it")
	}
}

// One collection can spare what nothing holds, so it's asked again until it's gone.
func TestTheCollectorIsAskedAgain(test *testing.T) {
	test.Parallel()
	asks := 0
	if !IsLetGo(func() bool { asks++; return asks == 3 }) || asks != 3 {
		test.Errorf("what went at the third collection is read as held, after %d asks", asks)
	}
}
