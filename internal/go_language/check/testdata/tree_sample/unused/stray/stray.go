// Package stray is in a module the tree's go.work does not use, which the sampled pass leaves out.
package stray

// Sum is left and right added.
func Sum(left int, right int) int {
	return left + right
}
