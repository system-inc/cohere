package main

// wholeTreeRunsRead is what a run of the due whole tree readers said of them, read once they ran, which
// wholeTreeStage.provePlain and proveRaces hold each one's run to its key by: the plain parts' test logs (reads) and
// the -race parts' (raceReads), by import path (logsOfRunParts); the packages whose test failed in the plain run
// (failed) and in the -race run (raceFailed); each package's two runs, for a gated reader (gated, gatedRunsOf);
// each due reader whose go test replayed from go's cache (replays, wholeTreeGoReplaysOf); and how each one's keyed run
// ended (ends, wholeTreeEndsOf). A nil field says none.
type wholeTreeRunsRead struct {
	reads      map[string][]string
	raceReads  map[string][]string
	failed     []string
	raceFailed []string
	gated      gatedRuns
	replays    wholeTreeReplays
	ends       wholeTreeEnds
}
