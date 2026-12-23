//go:build !windows

package platform

type T struct{ X int }

func (*T) Close() {}
