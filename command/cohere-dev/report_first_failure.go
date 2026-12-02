package main

import "encoding/json"

// reportFirstFailure is the report's firstFailure, which tells three things apart: left out, when Said is false; null,
// a job that passed; and the failure, with schema 7's lines beside its keys, its own lines naming where it failed
// (reportFailureLines), left out when it has none, and nil before schema 7.
type reportFirstFailure struct {
	Said    bool
	Failure *reportFailure
	Lines   []string
}

// IsZero is a firstFailure the report leaves out, for `omitzero`.
func (first reportFirstFailure) IsZero() bool {
	return !first.Said
}

// MarshalJSON says the failure, its lines among its keys when it has any, or null when there is none.
func (first reportFirstFailure) MarshalJSON() ([]byte, error) {
	if first.Failure == nil || len(first.Lines) == 0 {
		return json.Marshal(first.Failure)
	}
	return json.Marshal(struct {
		reportFailure
		Lines []string `json:"lines"`
	}{*first.Failure, first.Lines})
}
