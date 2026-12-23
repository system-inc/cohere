//go:build !windows

package platform

type S struct{ X int }

type Dest = *S

func Get() Dest { return &S{} }
