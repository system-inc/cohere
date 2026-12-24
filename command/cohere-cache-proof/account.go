package main

import "slices"

// account is what a run's summaries say it reused, added up over the projects of a run of several.
type account struct {
	// FilesInScope is every file the run answered for.
	FilesInScope int `json:"filesInScope"`
	// FilesReplayed is how many files' findings came from a cache.
	FilesReplayed int `json:"filesReplayed"`
	// TypesReplayed is how many files' type errors came from a cache, a file once for each program that reports it. A
	// cohere too old to say reads as none.
	TypesReplayed int `json:"typesReplayed"`
	// RulesReplayed is how many times a rule that reads other files, Tailwind's among them, was answered from a cache
	// for a file, and RulesRanAgain how many times one wasn't though its file was replayed. A cohere too old to say
	// reads as none, and so does a run answered whole.
	RulesReplayed int `json:"rulesReplayed,omitempty"`
	RulesRanAgain int `json:"rulesRanAgain,omitempty"`
	// FilesChecked is how many files the run judged afresh.
	FilesChecked int `json:"filesChecked"`
	// FilesFixed is how many files a run that writes fixed, those it only formatted left out.
	FilesFixed int `json:"filesFixed,omitempty"`
	// ReplayedWhole is whether every project was answered from the run cache, no phase running. The check of folders'
	// names keeps no run, so it is no project here.
	ReplayedWhole bool `json:"replayedWhole"`
	// LintReached is whether lint ran in every project that has one, and in one at least. A type error stops a run
	// before lint, so a tree with one proves only the type check's cache.
	LintReached bool `json:"lintReached"`
	// SlowFiles is how many times the run said on stderr that a file was taking long (slowFileNotice).
	SlowFiles int `json:"slowFiles,omitempty"`
	// linted is how many projects' lint ran, or was answered whole from the run cache.
	linted int
	// projects is how many projects the run had, the check of folders' names left out.
	projects int
}

// accountFields are the summary's fields that say how a run went and not what it decided, each with why a cached run
// and a cold one may differ in it. Every other field is compared, one a later release adds included, so a new field
// is held to the bar until someone names it here.
var accountFields = map[string]string{
	"seconds":                     "a time",
	"graphSeconds":                "a time",
	"formattingSeconds":           "a time",
	"cache":                       "what the run reused, which a cold run never does",
	"memory":                      "what was free as the run started, and the limits it ran under",
	"checked":                     "the files examined fresh, the rest being replayed; the sum is compared (addUp)",
	"cached":                      "the files replayed, none in a cold run; the sum is compared (addUp)",
	"nodes":                       "the syntax nodes walked, in the files checked fresh alone",
	"wouldChangeConsidered":       "the files the fix phase examined, less those on the format record",
	"nestedWouldChangeConsidered": "the nested repositories' files examined, less those on their record",
	"packageCache":                "what cohere-go's package cache did",
	"buildsAtOnce":                "how many Go builds ran side by side, decided from free memory",
	"buildsWidthLiveBytes":        "a heap's size",
	"buildsWidthFromHostLive":     "how buildsAtOnce was decided",
	"goVersionsDiffer":            "how a Go run listed its packages, absent from a replay, which lists none",
	"headersUnshared":             "how a Go run read its files' headers, absent from a replay",
}

// slowFileNotice is in the line cohere prints on stderr when one file has spent 30 seconds in the fix phase by the
// clock. A busy machine draws it on one run and not on the next of the same tree (www at load 112, Dec 22), so it says
// how a run went and not what it decided. It is counted (account.SlowFiles) and said, and not compared.
const slowFileNotice = " is still being fixed and formatted after "

// buildAccountFields are the fields of each build a Go run checked that say how it went, each with why, as
// accountFields are the summary's. What a build compiled, added, dropped or left unlinted is compared.
var buildAccountFields = map[string]string{
	"entriesKept":               "what the host kept for the other builds",
	"restoredFromHost":          "packages restored and not checked",
	"untouched":                 "packages restored unjudged",
	"takenFromHost":             "packages restored unjudged",
	"visited":                   "packages judged for a restore",
	"declinedAtLoad":            "restores declined",
	"declinedAtCheck":           "restores declined",
	"declinedBy":                "restores declined",
	"reloadRounds":              "loads made again after a decline",
	"reloadRoundsBy":            "loads made again after a decline",
	"writtenThrough":            "entries written to a cache",
	"systemCacheRestored":       "packages from the machine's cache",
	"systemCacheWritten":        "entries written to the machine's cache",
	"sharedBodyHits":            "cache reads shared",
	"packs":                     "what the caches' packs did",
	"inheritedFiles":            "findings taken from the host's run and not found again",
	"inheritedFindings":         "findings taken from the host's run and not found again",
	"loadMilliseconds":          "a time",
	"shareGateWaitMilliseconds": "a time",
	"lintMilliseconds":          "a time",
	"decideMilliseconds":        "a time",
	"keepMilliseconds":          "a time",
	"waitMilliseconds":          "a time",
	"lintWaitMilliseconds":      "a time",
	"lintWaited":                "a time",
	"checkedFromSource":         "packages checked and not restored",
	"checkedFromSourceRounds":   "packages checked and not restored",
	"checkedFromSourceAtGate":   "packages checked and not restored",
	"packagesLoaded":            "packages the load read, which a restore makes fewer",
}

// The fields addUp writes, by names cohere never prints.
const (
	filesAnswered  = "checked + cached"
	placedAnswered = "placedPackages checked + cached"
)

// addUp writes how many files, and how many placed packages, a summary answered for, checked or cached. A cached run
// shares them out otherwise than a cold one and must still answer for as many: fewer is a file nobody looked at, which
// filesInScope doesn't show.
//
// Mutates: summary the two sums are written into it, the second in place of placedPackages
func addUp(summary jsonObject) {
	_, isChecked := summary["checked"]
	_, isCached := summary["cached"]
	if isChecked || isCached {
		summary[filesAnswered] = encoded(summary.count("checked") + summary.count("cached"))
	}
	if placed, isObject := summary.object("placedPackages"); isObject {
		delete(summary, "placedPackages")
		summary[placedAnswered] = encoded(placed.count("checked") + placed.count("cached"))
	}
}

// dropBuildAccount takes out of each build a Go run checked what only says how it went (buildAccountFields).
//
// Mutates: summary its builds are written again without those fields
func dropBuildAccount(summary jsonObject) {
	builds, isList := summary.objects("builds")
	if !isList {
		return
	}
	for _, build := range builds {
		for field := range buildAccountFields {
			delete(build, field)
		}
	}
	summary["builds"] = encoded(builds)
}

// dropSwiftAccount takes out of a summary what a Swift run says of the SDK index it was seeded from, which is a cache
// of the machine's and absent from a replayed run. Anything else a Swift run says of itself is compared.
//
// Mutates: summary its Swift field is written again without the index, or taken out when it held nothing else
func dropSwiftAccount(summary jsonObject) {
	swift, isObject := summary.object("swift")
	if !isObject {
		return
	}
	delete(swift, "sdkIndexSeed")
	if len(swift) == 0 {
		delete(summary, "swift")
		return
	}
	summary["swift"] = encoded(swift)
}

// phasesRun is the field splitPhases writes the phases that ran to. Only a run answered whole from the run cache holds
// none, since it ran no phase, and is not held to it.
const phasesRun = "phasesRun"

// splitPhases leaves in a summary's phases those that fell short, skipped or not reached, with why, which a reader acts
// on and every run must say alike. The names of those that ran, whether computed or reused, move to phasesRun, but for
// a summary answered whole from the run cache (replayed), which names none.
//
// Mutates: summary its phases are written again as those that fell short, the rest named under phasesRun
func splitPhases(summary jsonObject, replayed bool) {
	phases, isList := summary.objects("phases")
	if !isList {
		return
	}
	short, ran := []jsonObject{}, []string{}
	for _, phase := range phases {
		delete(phase, "seconds")
		switch phase.text("outcome") {
		case "skipped", "not reached":
			short = append(short, phase)
		default:
			ran = append(ran, phase.text("name"))
		}
	}
	summary["phases"] = encoded(short)
	if !replayed {
		summary[phasesRun] = encoded(ran)
	}
}

// isReplaying is whether a run said that anything came from a cache.
func (total account) isReplaying() bool {
	return total.FilesReplayed > 0 || total.TypesReplayed > 0
}

// isReplayingEveryRule is whether every rule that reads other files was answered from a cache for every file replayed.
// cohere counts those rules together, so this is what says that Tailwind's were.
func (total account) isReplayingEveryRule() bool {
	return total.RulesReplayed > 0 && total.RulesRanAgain == 0
}

// add adds what one summary says it reused, and returns whether it was answered whole from the run cache.
func (total *account) add(summary jsonObject) bool {
	total.FilesInScope += summary.count("filesInScope")
	total.FilesChecked += summary.count("checked")
	cache, isObject := summary.object("cache")
	if isObject {
		total.FilesReplayed += cache.count("filesReplayed")
		types := cache.count("typesReplayed")
		if string(cache["replayed"]) == "true" {
			// A project answered whole checked no file and names no types: every one of its files' came with it.
			types = summary.count("filesInScope")
		}
		total.TypesReplayed += types
		if rules, isCounted := cache.object("projectWideRules"); isCounted {
			total.RulesReplayed += rules.count("replayed")
			total.RulesRanAgain += rules.count("ranAgain")
		}
	}
	replayed := isObject && string(cache["replayed"]) == "true"
	if !isFolderCheck(summary) {
		total.ReplayedWhole = total.ReplayedWhole && replayed
		total.projects++
	}
	isLinted, isListed := replayed, false
	phases, _ := summary.objects("phases")
	for _, phase := range phases {
		if phase.text("name") == "lint" {
			outcome := phase.text("outcome")
			isListed = true
			isLinted = outcome != "not reached" && outcome != "skipped"
		}
	}
	switch {
	case isLinted:
		total.linted++
	case isListed || !hasNoLint(summary):
		total.LintReached = false
	}
	return replayed
}

// isFolderCheck is whether a summary is of the check of folders' names beside a run's projects, which judges no file
// and names no language. A project that couldn't be loaded says so under error, and is no such check.
func isFolderCheck(summary jsonObject) bool {
	_, isFailed := summary["error"]
	return !isFailed && summary.text("language") == "" && summary.count("filesInScope") == 0
}

// hasNoLint is whether a summary is of a project that has no lint phase to reach: one whose files are only formatted,
// or the check of folders' names, which names no language. One that couldn't be loaded says so under error, and is no
// such project.
func hasNoLint(summary jsonObject) bool {
	_, isFailed := summary["error"]
	return !isFailed && slices.Contains([]string{"", "Format"}, summary.text("language"))
}
