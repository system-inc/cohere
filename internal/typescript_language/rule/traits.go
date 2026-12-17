package rule

// ReadsOtherFiles reports whether the rule judges a fact about files beyond the one it is handed, an importer, a
// reachable module, a sibling folder. Such a verdict is only as true as the program it is handed, so a runtime's
// partial program never runs it: the project's own program does.
func (traits Traits) ReadsOtherFiles() bool {
	return traits.ProgramReads&ReadsOtherFiles != 0
}
