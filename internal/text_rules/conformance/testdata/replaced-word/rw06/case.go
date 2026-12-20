package rw06

func fetchRemote(ormRows int, drizzled bool) int {
	if drizzled {
		return ormRows
	}
	return 0
}
