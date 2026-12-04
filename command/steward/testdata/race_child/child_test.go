package main

import "testing"

// A fixture for the -race list's guard: two tests reach shared, and none reaches serve or unreached.

func TestShares(test *testing.T) { shared() }

func TestSharesToo(test *testing.T) { shared() }
