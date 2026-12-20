package main

import (
	"fmt"
	"strings"
)

// A proof (#chcdkq3, the seat's ruling on #dn91att): Loom asks one, on GitHub's `pull_request enqueued`, for a pull
// request that waits behind another, on the pool Macs, as a Preview its runner launches, the change the test merge. It
// judges GitHub's test merge of the pull request, `refs/pull/<N>/merge`, copied as the job's tree, exactly as an
// integration judges a merge: the same copy, build, tests and checks. It lands nothing, pushes nothing, measures
// nothing and keeps nothing of its own, and its verdict is its exit and its last line, `proved <tree>`.

// proofPreflight is a proof's first step: the merge it is handed, GitHub's test merge of a pull request waiting in the
// queue, reached in the mirrors (reachMerge) as a merge of two parents, its second the candidate; its submodules
// recorded as gitlinks (checkGitlinks); and the installed set its tests build cohere-swift from (nameSwiftResolved).
// The rest of the landing's preflight is the queue's own, run before the pull request was queued (verify
// --preflight-only): a proof judges what the merge's tree does. Its first parent is the main GitHub merged onto, the
// base the runner names, which the library's FirstParent step held it to and the check here holds it to again.
func (job *integrateJobRun) proofPreflight() (string, int) {
	if code := job.reachMerge(); code != 0 {
		return "", code
	}
	parents, parentsError := job.historyGit("rev-list", "--parents", "-n", "1", job.merge)
	fields := strings.Fields(parents)
	if parentsError != nil || len(fields) != 3 {
		fmt.Fprintf(job.errorStream, "steward: %s holds no merge %s of two parents (%v)\n",
			job.historyRepository, job.merge, parentsError)
		return "", 1
	}
	if fields[1] != job.running {
		fmt.Fprintf(job.errorStream, "steward: the test merge %s is onto %s, and the main it is judged against is %s, "+
			"so it isn't the merge made on that main\n", shortCommit(job.merge), shortCommit(fields[1]),
			shortCommit(job.running))
		return "", 1
	}
	job.base, job.candidate = fields[1], fields[2]
	if checkGitlinksError := checkGitlinks(job.repository, job.merge); checkGitlinksError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", checkGitlinksError)
		return "", 1
	}
	if code := job.nameSwiftResolved(); code != 0 {
		return "", code
	}
	return shortCommit(job.candidate) + " merged onto " + shortCommit(fields[1]) + " as " + shortCommit(job.merge) +
		", proved and landing nothing", 0
}

// doing is what the job does, as its refusal says nothing of it happens: it integrates, fills or proves.
func (job *integrateJobRun) doing() string {
	switch {
	case job.options.Fill:
		return "fills"
	case job.options.Proof != "":
		return "is proved"
	}
	return "integrates"
}
