package main

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

// processSampler reads the process table under a command it runs, every interval, keeping at most bound rows, and,
// when the run passes its deadline and stacks is given, the stacks of the runners alive at the end. sampled closes
// once it has read the table for the last time and any stacks, which the command's stop waits for (afterStacks).
type processSampler struct {
	interval time.Duration
	bound    int
	stacks   *stackSampling
	sampled  chan struct{}
}

// newProcessSampler is a processSampler reading every interval, keeping at most bound rows, reading stacks with
// stacks, nil for none.
func newProcessSampler(interval time.Duration, bound int, stacks *stackSampling) *processSampler {
	return &processSampler{interval: interval, bound: bound, stacks: stacks, sampled: make(chan struct{})}
}

// afterStacks is stop made to wait until the sampler has read the table for the last time and any stacks, for a
// command's Cancel: the stacks are then of the hang, never of a process being stopped.
func (sampler *processSampler) afterStacks(stop func() error) func() error {
	return func() error {
		<-sampler.sampled
		return stop()
	}
}

// run starts command and reads the process table every interval until a read shows it exited, or stopping ends, then
// waits for it and returns what it kept of the processes under it, with command's end. A table that can't be read
// stops the sampling, saying why in the tree, and the wait goes on without it. When stopping's deadline passed, the
// last read is the last moment's, and the stacks of the runners alive then are read before the sampler says it is
// done, so a command whose Cancel is afterStacks is stopped only after.
func (sampler *processSampler) run(stopping context.Context, command *exec.Cmd) (*processTree, error) {
	tree := &processTree{began: time.Now(), interval: sampler.interval, bound: sampler.bound,
		rows: map[processKey]*processRow{}, readCommand: processCommand}
	if startError := command.Start(); startError != nil {
		close(sampler.sampled)
		return tree, startError
	}
	tree.root = command.Process.Pid
	tree.sample(stopping, sampler.interval)
	if sampler.stacks != nil && errors.Is(stopping.Err(), context.DeadlineExceeded) {
		tree.readStacks(*sampler.stacks)
	}
	close(sampler.sampled)
	return tree, command.Wait()
}
