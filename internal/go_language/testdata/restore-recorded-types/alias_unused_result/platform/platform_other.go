//go:build !windows

package platform

type Name = int

type T struct{ X int }

func (*T) String() Name { return 0 }
