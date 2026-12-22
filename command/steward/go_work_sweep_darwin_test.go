package main

import (
	"path/filepath"
	"testing"
	"time"
)

// A dead folder goes the moment its maker is gone, idle or not: every running go started after it was made, by the
// birth time macOS keeps, and an older process of another name made none.
func TestADeadGoWorkFolderGoes(test *testing.T) {
	test.Parallel()
	workCase := newGoWorkCase(test)
	workCase.make(test, "go-build12")
	workCase.make(test, "go-build4071557190")
	shell := goStartedAt(time.Now().Add(-time.Hour))
	shell.name = "zsh"
	workCase.running = []goWorkProcess{shell, goStartedAt(time.Now().Add(time.Minute))}
	if line := workCase.run(test); line != "removed 2, 0.0 GB; left 0" {
		test.Errorf("the sweep says %q", line)
	}
	goWorkGone(test, filepath.Join(workCase.temporary, "go-build12"))
	goWorkGone(test, filepath.Join(workCase.temporary, "go-build4071557190"))
}
