//go:build !windows

package platform

type Source interface{ Read() int }
