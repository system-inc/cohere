// Package guard_overlay names the variable a test run hands the guards their overlay in. It is a package of its own,
// and steward, which sets the variable, builds it rather than the guards' own: steward's tests read the folder of every
// package steward is built from, so a test file added among the guards would run all of them again (#hym6h87).
package guard_overlay

// Variable names the overlay file a test run means the guards to read the rule packages through, an absolute path.
// `steward test` sets it beside the `GOFLAGS` it carries the overlay in, so the guards read it from a variable of its
// own: their TestMain seals the machine's Go configuration away, `GOFLAGS` among it (own_go_cache.Seal), and a variable
// that says only this keeps nothing else of the machine's for a test to read later.
const Variable = "COHERE_GUARD_OVERLAY"
