package main

import "encoding/json"

// reportFirstFailure is the report's firstFailure, which tells three things apart: left out, when Said is false; null,
// a job that passed; and the failure.
type reportFirstFailure struct {
	Said    bool
	Failure *reportFailure
}

// IsZero is a firstFailure the report leaves out, for `omitzero`.
func (first reportFirstFailure) IsZero() bool {
	return !first.Said
}

// MarshalJSON says the failure, or null when there is none.
func (first reportFirstFailure) MarshalJSON() ([]byte, error) {
	return json.Marshal(first.Failure)
}
