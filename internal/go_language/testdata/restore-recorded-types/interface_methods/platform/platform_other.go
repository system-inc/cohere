//go:build !windows

package platform

type I interface{ Stop() }
