// Package module_found_by_neither is a fixture module holding a call both sides find, beside a file the load leaves
// out whose case marked found by both neither side is handed.
package module_found_by_neither

func shared() {}

func calls() {
	shared()
}
