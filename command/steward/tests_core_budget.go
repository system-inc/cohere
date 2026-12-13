package main

import (
	"fmt"
	"strconv"
	"strings"
)

// coreBudget is a gate box's core budget (boxCoreBudgetVariable) as the script's budget block keeps it, read for the
// library's test plan (testsPlan): cores, the budget, which the script's rows asking for 0 shards are dealt by;
// threads, each test binary's `GOMAXPROCS` (boxCoreBudgetThreads); and packages, go test's -p, the cores over the
// threads. Every field is 0 for a box with no budget.
type coreBudget struct {
	cores    int
	threads  int
	packages int
}

// testsCoreBudget is value, boxCoreBudgetVariable's, as a core budget, the zero one when it is empty. A budget that
// isn't a whole number, or whose cores hold no test binary, is an error, as the budget block refuses it.
func testsCoreBudget(value string) (coreBudget, error) {
	if value == "" {
		return coreBudget{}, nil
	}
	threads, threadsError := strconv.Atoi(boxCoreBudgetThreads)
	if threadsError != nil {
		return coreBudget{}, fmt.Errorf("a core budget's threads per test binary, %q, are no count of threads: %w",
			boxCoreBudgetThreads, threadsError)
	}
	if threads < 1 {
		return coreBudget{}, fmt.Errorf("a core budget runs each test binary on %d threads, and one runs on one or "+
			"more", threads)
	}
	cores, coresError := strconv.Atoi(strings.TrimSpace(value))
	if coresError != nil {
		return coreBudget{}, fmt.Errorf("%s=%q is no count of cores: %w", boxCoreBudgetVariable, value, coresError)
	}
	if cores/threads < 1 {
		return coreBudget{}, fmt.Errorf("a core budget of %d holds no test binary", cores)
	}
	return coreBudget{cores: cores, threads: threads, packages: cores / threads}, nil
}
