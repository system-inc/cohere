// Package generated_markers_repository exists only for its test, which compares generated_markers' scanner with
// staticcheck's generated.Analyzer over every Go file of the repository. That test reads the whole tree, so Go's test
// cache reruns it on every change by design; it lives in a package of its own so that nothing else has to rerun with
// it (#zychpb8), and it keeps a verdict per file in the verdict store, so a run judges only the files whose bytes
// moved (#mzcpwa1).
package generated_markers_repository
