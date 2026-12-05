// Package planted is the seal guard's fixture of a test package with no TestMain, so nothing seals the machine's Go
// configuration away before its tests run: the TestMain rule refuses it.
package planted

import "testing"

func TestSomething(test *testing.T) {}
