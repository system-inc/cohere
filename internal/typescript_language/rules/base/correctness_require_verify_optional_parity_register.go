package base

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers base/correctness-require-verify-optional-parity.
//
// A file of its own rather than a line in a shared register.go, so two authors landing in this new
// package at once touch nothing in common.
//
// On at error in the sets that judge Base and the projects built on it,
// cohere:system-inc/base-library and cohere:system-inc/base.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: CorrectnessRequireVerifyOptionalParity})
}
