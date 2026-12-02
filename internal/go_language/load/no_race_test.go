//go:build !race

package load

// raceDetector is whether this test binary was built with -race, under which load's tests read no file of cohere's
// tree (coheresRoot, #8036dsv).
const raceDetector = false
