package main

import (
	"bytes"
	"slices"
	"sync"
)

// besideSaid is what a check beside the integrate job's steps said (startBeside), in order, each part bound for the
// job's errorStream, or, when the job says its account on a stream of its own (integrateJobRun.account), for that. Its
// writes are held one at a time, since a command's output and errors are copied on a goroutine apiece.
type besideSaid struct {
	mutex sync.Mutex
	parts []besideSaidPart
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

// add keeps text, joined to the part before it when both are bound for one stream.
func (said *besideSaid) add(account bool, text []byte) {
	said.mutex.Lock()
	defer said.mutex.Unlock()
	if last := len(said.parts) - 1; last >= 0 && said.parts[last].account == account {
		said.parts[last].text = append(said.parts[last].text, text...)
		return
	}
	said.parts = append(said.parts, besideSaidPart{account: account, text: bytes.Clone(text)})
}

// taken is every part said, in order.
func (said *besideSaid) taken() []besideSaidPart {
	said.mutex.Lock()
	defer said.mutex.Unlock()
	return slices.Clone(said.parts)
}
