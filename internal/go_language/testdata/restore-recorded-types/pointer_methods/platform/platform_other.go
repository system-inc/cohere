//go:build !windows

package platform

type Handle struct{ X int }

func Open(name string) *Handle { return nil }

func (*Handle) Errorf(format string, arguments ...any) {}
