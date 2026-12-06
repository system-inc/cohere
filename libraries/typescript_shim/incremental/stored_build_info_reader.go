package incremental

import (
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
)

// StoredBuildInfoReader reads the build info from the text read returns, wherever it was kept, in place
// of the config's own build-info path. read answers false when there is none, a cold start. Text that
// does not parse is a cold start too, as upstream's own reader treats it.
func StoredBuildInfoReader(read func() ([]byte, bool)) BuildInfoReader {
	return storedBuildInfoReader{read: read}
}

type storedBuildInfoReader struct {
	read func() ([]byte, bool)
}

func (reader storedBuildInfoReader) ReadBuildInfo(_ *tsoptions.ParsedCommandLine) *BuildInfo {
	text, found := reader.read()
	if !found {
		return nil
	}
	var buildInfo BuildInfo
	if json.Unmarshal(text, &buildInfo) != nil {
		return nil
	}
	return &buildInfo
}
