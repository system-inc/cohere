//go:build never

package module_found_by_neither

// Found by both: a call to shared, in a file no target builds, so neither side is handed it.
func excluded() {
	shared()
}
