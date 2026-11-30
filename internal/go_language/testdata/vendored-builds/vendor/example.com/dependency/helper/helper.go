// Package helper is a vendored package only the tests import.
package helper

// Expected is what a test expects a joined path to read.
func Expected(first string, second string, separator string) string {
	return "path: " + first + separator + second
}
