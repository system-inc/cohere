package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/system-inc/steward-go/source/gotest"
)

// forecastTests forecasts the job's test parts for packages, the import paths the listing gave, and races, the race
// tokens, against the record the last job left in rerunRecordDirectory: beside each other only when forecastReruns
// says so of the paths changed since that job's tree. A record or a tree it can't read runs them in series.
func (job *integrateJobRun) forecastTests(packages []string, races []string) testsForecast {
	directory := job.rerunRecordDirectory()
	if directory == "" {
		return testsForecast{why: "no kept cache and no runner's shared Go cache, so no record says what the cache " +
			"last tested"}
	}
	place := filepath.Join(directory, rerunRecordName)
	contents, readError := os.ReadFile(place)
	if errors.Is(readError, fs.ErrNotExist) {
		return testsForecast{why: "no record of the last job's tree at " + place + ", so nothing says what the " +
			"cache last tested"}
	}
	if readError != nil {
		return testsForecast{why: fmt.Sprintf("the last job's record at %s is unread: %v", place, readError)}
	}
	last := gotest.RerunRecord{}
	if json.Unmarshal(contents, &last) != nil || last.Tree == nil {
		return testsForecast{why: "the last job's record at " + place + " holds no tree to read the change from"}
	}
	now, nowError := copiedTreeObjects(job.repository, job.merge)
	if nowError != nil {
		return testsForecast{why: fmt.Sprintf("the copied tree's objects are unread: %v", nowError)}
	}
	listing, listError := readTreeListing(job.repository, job.merge)
	if listError != nil {
		return testsForecast{why: fmt.Sprintf("the copied tree is unread: %v", listError)}
	}
	graph, graphError := readImportGraph(listing, job.repository)
	if graphError != nil {
		return testsForecast{why: fmt.Sprintf("the copied tree's imports are unread: %v", graphError)}
	}
	return forecastReruns(last.Tree, now, graph, packages, races, last.OpenedDirectories)
}
