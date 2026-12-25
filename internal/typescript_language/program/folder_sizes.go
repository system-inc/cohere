package program

// FolderSizes is what one of a run's readers knows of the folders the run listed: DirectoryListings of those discovery
// and the submodule scan read, InputRecorder of those the build did, and StatSnapshot of those the last run listed,
// which this run's check statted before anything but discovery read one.
type FolderSizes interface {
	// SizeListed is a size directory had before that reader, or one after it, listed it, and whether it knows one.
	SizeListed(directory string) (size int64, isKnown bool)
}
