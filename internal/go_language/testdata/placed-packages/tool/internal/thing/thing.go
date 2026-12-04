// Package thing is the tool's registry of oracles, internal to the tool's module.
package thing

// registered are the names every oracle registered, in order.
var registered []string

// Register adds name to the oracles RunAll runs.
func Register(name string) {
	registered = append(registered, name)
}

// RunAll runs every registered oracle, and its badHTTP name is a finding in the tool's own package, never ours.
func RunAll() {
	badHTTP := len(registered)
	_ = badHTTP
}
