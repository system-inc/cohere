package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
)

// commitWalk is a walk of some of the roads, over a tree no other road's runs touch.
type commitWalk struct {
	tree  laidTree
	taken *walk
}

// commitTrees are the trees each commit is laid in, one for the roads that only read and one for those that write.
type commitTrees struct {
	walks []commitWalk
	// prepare is a shell command run at each commit, empty for none, and preparing the tree it runs in, which no road
	// runs over.
	prepare   string
	preparing laidTree
	// made is what the command last made there and every walked tree holds now.
	made  []string
	shown io.Writer
}

// overCommits lays the first commit to fill the caches, then compares at each one after it, and returns how that
// ended. A commit whose submodule isn't here, or that can't be prepared, is passed over by name, and the next is held
// to the caches of the last one laid.
func (laid *commitTrees) overCommits(commits []string) (walkEnd, error) {
	isSettled := false
	ended := walkEnd{}
	for index, commit := range commits {
		layError := laid.lay(commit)
		if errors.Is(layError, errorSubmoduleMissing) || errors.Is(layError, errorNotPrepared) {
			if _, writeError := fmt.Fprintf(laid.shown, "Not laid  %s: %v\n", shortCommit(commit),
				layError); writeError != nil {
				return ended, writeError
			}
			ended.notLaid++
			continue
		}
		if layError != nil {
			return ended, layError
		}
		if isSettled {
			if _, writeError := fmt.Fprintf(laid.shown, "%d/%d ", index, len(commits)-1); writeError != nil {
				return ended, writeError
			}
		}
		for _, each := range laid.walks {
			each.taken.restore = func() error {
				return errors.Join(each.tree.lay(commit), each.tree.take(laid.preparing, laid.made, nil))
			}
			var walkError error
			if isSettled {
				before := len(each.taken.steps)
				walkError = each.taken.compare(shortCommit(commit))
				ended.steps = append(ended.steps, each.taken.steps[before:]...)
			} else {
				walkError = each.taken.settle()
			}
			if walkError != nil {
				return ended, fmt.Errorf("at commit %s: %w", shortCommit(commit), walkError)
			}
		}
		isSettled = true
	}
	return ended, nil
}

// lay lays commit in every tree, with what the prepare command makes at it.
func (laid *commitTrees) lay(commit string) error {
	made := []string{}
	if laid.prepare != "" {
		if layError := laid.preparing.lay(commit); layError != nil {
			return layError
		}
		prepared, prepareError := laid.preparing.prepare(laid.prepare)
		if prepareError != nil {
			return prepareError
		}
		made = prepared
	}
	gone := slices.DeleteFunc(slices.Clone(laid.made), func(path string) bool { return slices.Contains(made, path) })
	for _, each := range laid.walks {
		if layError := each.tree.lay(commit); layError != nil {
			return layError
		}
		if takeError := each.tree.take(laid.preparing, made, gone); takeError != nil {
			return takeError
		}
	}
	laid.made = made
	return nil
}
