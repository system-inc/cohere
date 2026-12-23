//go:build !darwin

package main

// tableSaysEnded takes placeProcess's word that a process ended: on Linux that is its /proc entry gone, which is the
// process table itself, and elsewhere placeProcess never says so.
func tableSaysEnded(accountProcess) bool {
	return true
}
