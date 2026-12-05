//go:build !darwin && !linux

package main

import (
	"errors"
	"runtime"
)

// accountProcesses reads nothing here, where no process listing is read, so the account is never read as quiet and a
// kept tree's stamp waits out its recency refusal (keptStampWaiverFor).
func accountProcesses() ([]accountProcess, error) {
	return nil, errors.New("no process listing is read on " + runtime.GOOS)
}
