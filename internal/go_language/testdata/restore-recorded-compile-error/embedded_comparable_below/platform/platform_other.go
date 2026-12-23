//go:build !windows

package platform

type Base interface{ Ask() }
