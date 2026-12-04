package main

// A fixture for the -race list's guard (race_child_test.go): three places the package starts goroutines, one only
// main reaches, one main and a test reach, and one nothing reaches.

func main() {
	serve()
	shared()
}

func serve() { go func() {}() }

func shared() { go func() {}() }

func unreached() { go func() {}() }
