//go:build !(darwin || linux)

package main

import (
	"errors"
	"time"
)

// changeTime is refused here, where cohere-dev reads no change time, so the integrate job keeps no tree.
func changeTime(path string) (time.Time, error) {
	return time.Time{}, errors.New("no change time is read on this system, so " + path + "'s can't be")
}
