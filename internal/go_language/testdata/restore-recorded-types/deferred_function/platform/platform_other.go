//go:build !windows

package platform

type Cancel struct{ X int }

func Start() Cancel { return Cancel{} }
