package rule

// ReadEachFile returns once every file of reads has been read, each by the checker that owns it. Files already read
// are not read again, so a rule calls it on every ask.
//
// The asking worker reads its own checker's files, then waits while the others read theirs, each at the end of the
// file it is on. So the caller must hold nothing another worker can wait on while it walks a file: no lock, and no
// sync.Once or cache fill it is inside of. A worker blocked on one never reaches the end of its file.
//
// Without a walk (a test harness, --explain) every file is read through this file's checker. The rule must declare
// NeedsTypeChecker.
func (ruleContext Context) ReadEachFile(reads *FileReads) {
	defer reads.requireWhole()
	if reads.Ended() {
		return
	}
	if ruleContext.TypeChecker == nil && ruleContext.ReadFiles == nil {
		// Invariant: a rule that reads through checkers declares NeedsTypeChecker, so it always holds one.
		panic("ReadEachFile was called by a rule with no checker; declare NeedsTypeChecker")
	}
	if ruleContext.ReadFiles != nil {
		ruleContext.ReadFiles(reads)
	} else {
		reads.alone.Do(func() {
			var failure any
			defer func() { reads.Finish(failure) }()
			defer func() { failure = recover() }()
			read := reads.NewReader(ruleContext.TypeChecker)
			for _, sourceFile := range reads.Files {
				read(sourceFile)
			}
		})
	}
}
