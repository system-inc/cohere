package main

// A fixture for the -race list's guard (race_child_test.go): places the package starts goroutines, one only main
// reaches, one main and a test reach, one main and a test only linux/amd64 compiles reach (child_linux_test.go), one
// nothing reaches, and two that run as the package starts, in its test binary too. child_norace.go holds one the
// gate's -race build doesn't compile.

func main() {
	serve()
	shared()
	relay()
}

func serve() { go func() {}() }

func shared() { go func() {}() }

func relay() { go func() {}() }

func unreached() { go func() {}() }

func init() { go func() {}() }

var started = func() bool { go func() {}(); return true }()
