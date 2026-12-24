package driver

import (
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// verdictListener is what a run knows of the process listening for its verdict, so a run whose listener is gone before
// the answer can stop.
//
// A caller that kills cohere kills the process it started, and since that one hands cohere to a child to return early,
// the child would live on: `cohere --fix` ended by a caller's time limit rewrote 2,469 more files after the caller had
// moved on (#r246brh). A signal the listener can catch it passes on, but a kill can't be caught, so the run looks for
// itself, at the one thing that ends with its listener however it ends: the verdict descriptor's other end.
type verdictListener struct {
	// settled is set as the descriptor is answered, after which the listener is free to leave.
	settled atomic.Bool
	// unanswered is the descriptor of a run that will never answer on it (dropVerdict), held so it stays open, and
	// watched, until the process ends.
	unanswered *os.File
	// mutex guards children.
	mutex sync.Mutex
	// children are the channels the run's children are told to stop on, as a signal from outside tells them.
	children map[chan os.Signal]bool
}

// unheardWait is how long a run that lost its listener waits for its children to stop.
const unheardWait = 2 * time.Second

// watch calls stop once the process listening on file, the run's verdict descriptor, has ended with no answer given,
// having told the run's children to terminate and waited for them.
func (listener *verdictListener) watch(file *os.File, stop func()) {
	descriptor := int(file.Fd())
	go func() {
		if listener.lost(descriptor) {
			listener.stopChildren()
			stop()
		}
	}()
}

// lost waits until the other end of descriptor is closed, and says whether that left the run with nobody to answer.
func (listener *verdictListener) lost(descriptor int) bool {
	return verdictListenerGone(descriptor) && !listener.settled.Load()
}

// tellChild has channel, which the run's children are stopped by, told when the listener is lost, until the function it
// returns is called, once they have ended.
func (listener *verdictListener) tellChild(channel chan os.Signal) (ended func()) {
	listener.mutex.Lock()
	defer listener.mutex.Unlock()
	if listener.children == nil {
		listener.children = map[chan os.Signal]bool{}
	}
	listener.children[channel] = true
	return func() {
		listener.mutex.Lock()
		defer listener.mutex.Unlock()
		delete(listener.children, channel)
	}
}

// stopChildren tells each child the run has going to terminate, and waits until they have ended or unheardWait is up.
func (listener *verdictListener) stopChildren() {
	listener.mutex.Lock()
	for channel := range listener.children {
		select {
		case channel <- syscall.SIGTERM:
		default:
			// Its one place is taken by a signal that already tells it to stop.
		}
	}
	listener.mutex.Unlock()
	for deadline := time.Now().Add(unheardWait); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		listener.mutex.Lock()
		running := len(listener.children)
		listener.mutex.Unlock()
		if running == 0 {
			return
		}
	}
}
