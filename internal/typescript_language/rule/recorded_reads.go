package rule

// recordedReads holds one read for each path, with every answer given about it.
type recordedReads map[string]FileRead

// add joins read's answers with those already given about its path.
func (reads recordedReads) add(read FileRead) {
	joined, isSeen := reads[read.Path]
	if !isSeen {
		reads[read.Path] = read
		return
	}
	joined.Kinds &= read.Kinds
	if joined.IsRead && read.IsRead && joined.Text != read.Text {
		joined.Kinds = 0
	}
	if read.IsRead {
		joined.IsRead, joined.Text = true, read.Text
	}
	reads[read.Path] = joined
}
