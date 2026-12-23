//go:build unix

package main

import (
	"bytes"
	"sync"
)

// waitingForAToken is what a job that waits on the pool says first.
const waitingForAToken = "steward: waiting for a token"

// waitingSaid is a job's error stream read for waitingForAToken, said closed once the job has said it.
type waitingSaid struct {
	read bytes.Buffer
	said chan struct{}
	once sync.Once
}

// Write reads more of the stream, which only one goroutine writes.
func (stream *waitingSaid) Write(more []byte) (int, error) {
	stream.read.Write(more)
	if bytes.Contains(stream.read.Bytes(), []byte(waitingForAToken)) {
		stream.once.Do(func() { close(stream.said) })
	}
	return len(more), nil
}
