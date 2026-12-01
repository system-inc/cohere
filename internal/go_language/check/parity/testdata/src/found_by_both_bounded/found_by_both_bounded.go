// Package found_by_both_bounded holds calls both sides find, each past the reach of the marker before it: one past the
// next marker, and one past the closing brace of the marker's block.
package found_by_both_bounded

func shared() {}

func bounded(condition bool) {
	// Found by both: nothing before the next marker.
	_ = condition
	// Found by neither: a call the marker above does not reach.
	shared()
	if condition {
		shared()
		// Found by both: past the call, through the block's closing brace.
	}
	shared()
}
