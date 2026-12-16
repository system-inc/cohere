package incremental

import (
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
)

// StoredBuildInformationReader reads the build info from the text read returns, wherever it was kept, in place
// of the config's own build-info path. read answers false when there is none, a cold start. Text that
// does not parse is a cold start too, as upstream's own reader treats it.
func StoredBuildInformationReader(read func() ([]byte, bool)) BuildInfoReader {
	return storedBuildInformationReader{read: read}
}

type storedBuildInformationReader struct {
	read func() ([]byte, bool)
}

func (reader storedBuildInformationReader) ReadBuildInfo(_ *tsoptions.ParsedCommandLine) *BuildInfo {
	text, found := reader.read()
	if !found {
		return nil
	}
	var buildInformation BuildInfo
	if json.Unmarshal(text, &buildInformation) != nil {
		return nil
	}
	return &buildInformation
}
