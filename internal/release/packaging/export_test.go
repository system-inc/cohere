package release

// StageDispatcherPackage builds the dispatcher package from a module into an output directory, with
// placeholder checksums, and returns the package's directory. For tests outside this package: the consumer
// type check imports the compiler, which imports this package, so it can't live inside it.
func StageDispatcherPackage(moduleDirectory string, outputDirectory string) (string, error) {
	staged, buildDispatcherPackageError := buildDispatcherPackage(
		Options{ModuleDirectory: moduleDirectory, OutputDirectory: outputDirectory, Version: "1.0.0"},
		placeholderChecksums,
	)
	return staged.Directory, buildDispatcherPackageError
}
