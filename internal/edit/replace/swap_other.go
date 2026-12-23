//go:build !linux && !darwin

package replace

import "errors"

// swap refuses: this platform has no call that exchanges two files in one step.
func swap(string, string) error {
	return errors.ErrUnsupported
}
