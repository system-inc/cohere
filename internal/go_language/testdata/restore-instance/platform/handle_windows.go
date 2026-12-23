package platform

import "sync"

// state is a lock, so a copy of it copies the lock.
type state struct{ lock sync.Mutex }
