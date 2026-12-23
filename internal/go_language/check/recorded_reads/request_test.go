package recorded_reads

// request is what a test asks the child to hear, written as JSON to the file childVariable names.
type request struct {
	// Planted has the child make each of plantedReads, and Trees each run every rule.
	Planted bool
	Trees   []tree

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

	// Packages is how many packages the trees hold, IllTyped how many of them have type errors, on which each rule
	// that needs types is skipped, and Findings how many findings each rule made over them all, by name, none included.
	Packages int
	IllTyped int
	Findings map[string]int

	// Heard is how many reads of another package's types were recorded of the rules' actions, each once an action, by
	// kind, and Entered how many times each reason of placings was entered.
	Heard   map[string]int
	Entered map[string]int

	// Kept is how much the listener still held once every tree had run (listener.kept), and Uncounted each package that
	// had reads heard as its own and no tree took, with who made them.
	Kept      int
	Uncounted []string

	// Failures are each tree that could not be loaded or run or holds no package, and each rule that didn't finish on
	// a package that type-checks, and why.
	Failures []string
}
