package recorded_reads

// request is what a test asks the child to hear, written as JSON to the file childVariable names.
type request struct {
	// Planted has the child make each of plantedReads, and Trees each run every rule.
	Planted bool
	Trees   []tree

	// Beneath, when set, is cohere's root, above which no staticcheck.conf may lie (configuredAbove).
	Beneath string

	// PastRecorder has pastRecorder, a rule that reads what no recorder keeps, run beside the others.
	PastRecorder bool

	// Asking has askingRule, a rule that asks everything a rule may of every expression's type, run beside the others.
	Asking bool

	// Options are the options the rules run with, by the rule's name and then the option's, for a rule that makes no
	// finding without one.
	Options map[string]map[string]string

	// Report is the file the child writes its report to, as JSON.
	Report string
}

// tree is one load the child runs every rule over: patterns loaded from Root, an absolute path, under Environment
// beside the process's own.
type tree struct {
	Root        string
	Patterns    []string
	Environment []string
}

// report is what the child heard.
type report struct {
	// Planted is what each of plantedReads was heard to read, by its name, sorted and joined by commas.
	Planted map[string]string

	// Packages is how many packages the trees hold, IllTyped how many of each tree's have type errors, by its root, on
	// which each rule that needs types is skipped, and Findings how many findings each rule made over them all, by
	// name, none included.
	Packages int
	IllTyped map[string]int
	Findings map[string]int

	// Heard is how many reads of another package's types were recorded of the rules' actions, each once an action, by
	// kind, and Entered how many times each reason of placings was entered.
	Heard   map[string]int
	Entered map[string]int

	// Judged is what holding each of those reads, and each of the type checker's, to a verdict came to.
	Judged judged

	// Kept is how much the listener still held once every tree was judged (listener.kept), and Unjudged each package
	// that had reads heard as its own and no tree judged, with who made them.
	Kept     int
	Unjudged []string

	// GoReads are the files go names of the packages the trees loaded, each package's own and its go.mod, whichever of
	// go and the child read them, by absolute path.
	GoReads []string

	// ChildReads is go's test log of what the child itself read, a line a read, which the parent fills in.
	ChildReads []string `json:"-"`

	// Failures are each tree that could not be loaded or run or holds no package, each rule that didn't finish on a
	// package that type-checks, and each package whose own type check wasn't heard, and why.
	Failures []string
}
