// Package platform declares Handle and Get alike in every build, and the state a Handle holds its own way in each.
package platform

// Handle holds a state.
type Handle struct{ state state }

// Get is a new Handle.
func Get() Handle { return Handle{} }
