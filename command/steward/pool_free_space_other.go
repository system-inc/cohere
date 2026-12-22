//go:build !(darwin || linux)

package main

import "math"

// freeSpace is never under a floor here: the pool is for the machines we develop on, which are Macs and Linux.
func freeSpace(string) (int64, error) {
	return math.MaxInt64, nil
}
