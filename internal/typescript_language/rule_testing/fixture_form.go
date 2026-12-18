package rule_testing

// fixtureForm is how a fixture's files become a program: written exactly as given or trimmed by
// FixtureText, and each file a module or whatever TypeScript detects it as.
type fixtureForm struct {
	verbatim bool
	script   bool

	// projectFolder, when set, is the folder below the fixture's temporary directory the project is written into,
	// tsconfig and all, so the project's root sits under folders a test chooses (RunTypedUnderFolder).
	projectFolder string
}

// tsConfiguration is the tsconfig a fixture of this form is built under when it brings none.
func (form fixtureForm) tsConfiguration() string {
	if form.script {
		return scriptTsConfiguration
	}
	return defaultTsConfiguration
}
