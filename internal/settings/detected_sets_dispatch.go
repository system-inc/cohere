package settings

// detectedSetsDispatch is a zero-config configuration's per-file dispatch.
type detectedSetsDispatch struct {
	detection DetectedSets
	variants  map[detectedSetsVariant]*Configuration
	applied   []AppliedSet
	// gatedReasons is why each rule a per-file set turns on is off where that set does not apply.
	gatedReasons map[string]OffReason
}

// variantOf is which per-file sets the file at path gets.
func (dispatch *detectedSetsDispatch) variantOf(path string) detectedSetsVariant {
	return detectedSetsVariant{
		react: dispatch.detection.ReactFiles[path],
		next:  dispatch.detection.NextFiles[path],
	}
}

// variantFor is the configuration a file resolves through under zero config.
func (dispatch *detectedSetsDispatch) variantFor(path string) *Configuration {
	return dispatch.variants[dispatch.variantOf(path)]
}
