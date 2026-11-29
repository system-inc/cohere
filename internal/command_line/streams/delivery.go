package streams

import "sync"

// Delivery is what is known about whether a run's output reached its reader by a route other than its two
// buffered streams, and whether a failure has been said yet. The package keeps one for Output and Errors, and a
// command whose runs keep streams of their own keeps one per run beside them, for FinishOver.
//
// The other route is the run cache's tee, which copies what the streams write to the real terminal from a
// goroutine of its own, so a failure there is reported here and counted by Finish. The lock is for that
// goroutine: Report runs on it, Finish on the main one. The zero Delivery is ready for use.
type Delivery struct {
	lock sync.Mutex
	// failure is the first failure reported, nil while every copy arrived.
	failure error
	// said is whether a failure has been written to the last resort, so a second Finish does not say it again.
	said bool
}

// Report records that the run's output failed to reach its reader, keeping failure when it is the first. It is safe
// from any goroutine.
func (state *Delivery) Report(failure error) {
	state.lock.Lock()
	defer state.lock.Unlock()
	if state.failure == nil {
		state.failure = failure
	}
}

// settle is whether the run's output failed to reach its reader, by flushFailure or by any failure reported,
// and the failure still to be said: the first reported, or flushFailure when none was, and nil once it has
// been said, so it is said once however many times the process finishes.
func (state *Delivery) settle(flushFailure error) (bool, error) {
	state.lock.Lock()
	defer state.lock.Unlock()
	failure := state.failure
	if failure == nil {
		failure = flushFailure
	}
	if failure == nil {
		return false, nil
	}
	if state.said {
		return true, nil
	}
	state.said = true
	return true, failure
}
