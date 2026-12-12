package main

import (
	"bytes"
	"slices"
	"sync"
)

// besideSaid is what a check beside the integrate job's steps said (startBeside), in order, each part bound for the
// job's errorStream, or, when the job says its account on a stream of its own (integrateJobRun.account), for that. Its
// writes are held one at a time, since a command's output and errors are copied on a goroutine apiece. It keeps the
// last checkOutputMost bytes, as checkOutput does, so a check that prints without end can't fill the job's memory, and
// counts the bytes it dropped from its start.
type besideSaid struct {
	mutex       sync.Mutex
	parts       []besideSaidPart
	size        int
	droppedSize int
}

// besideSaidPart is one stretch of what a check beside said, account when it is the account's.
type besideSaidPart struct {
	account bool
	text    []byte
}

// Write keeps data as bound for the job's errorStream.
func (said *besideSaid) Write(data []byte) (int, error) {
	said.add(false, data)
	return len(data), nil
}

// addAccount keeps line, one of the account's, as bound for the job's account.
func (said *besideSaid) addAccount(line string) {
	said.add(true, []byte(line))
}

// add keeps text, joined to the part before it when both are bound for one stream, and once what it keeps holds twice
// checkOutputMost, drops its first bytes down to its last checkOutputMost, so a long run copies now and then, never on
// every write.
func (said *besideSaid) add(account bool, text []byte) {
	said.mutex.Lock()
	defer said.mutex.Unlock()
	said.size += len(text)
	if last := len(said.parts) - 1; last >= 0 && said.parts[last].account == account {
		said.parts[last].text = append(said.parts[last].text, text...)
	} else {
		said.parts = append(said.parts, besideSaidPart{account: account, text: bytes.Clone(text)})
	}
	if said.size <= 2*checkOutputMost {
		return
	}
	for said.size > checkOutputMost {
		over := said.size - checkOutputMost
		if first := len(said.parts[0].text); first <= over {
			said.parts, said.size, said.droppedSize = said.parts[1:], said.size-first, said.droppedSize+first
			continue
		}
		said.parts[0].text = bytes.Clone(said.parts[0].text[over:])
		said.size, said.droppedSize = said.size-over, said.droppedSize+over
	}
}

// dropped is how many of the first bytes said were dropped, its last checkOutputMost kept.
func (said *besideSaid) dropped() int {
	said.mutex.Lock()
	defer said.mutex.Unlock()
	return said.droppedSize
}

// taken is every part said, in order.
func (said *besideSaid) taken() []besideSaidPart {
	said.mutex.Lock()
	defer said.mutex.Unlock()
	return slices.Clone(said.parts)
}
