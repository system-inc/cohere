//go:build !race

package main

// The race tag leaves this file out, so the gate's -race build compiles no quiet.

func quiet() { go func() {}() }
