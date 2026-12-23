//go:build !windows

package platform

type Yield func(item int) bool
