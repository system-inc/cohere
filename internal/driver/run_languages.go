package driver

import (
	"os"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// checkElsewhere runs what this process's TypeScript pipeline doesn't: a root of several projects, whose runs are its
// children, a named path another project owns, and a Go or Swift project, whose engine is another program. isOver says
// it did, and ending is how.
//
// Mutates: invocation what discovery listed, and what a child or the folder check found, is kept on it
func checkElsewhere(
	invocation *cohereInvocation,
	options *runOptions,
	given map[string]bool,
	flagValue func(name string) string,
	choice languageChoice,
	workingDirectory string,
	location projectLocation,
	locateError error,
) (ending runEnd, isOver bool, problem error) {
	// A root holding more than one project, TypeScript and Swift side by side or nested, checks each with
	// its own child and reports them as one (#f9nftxz). One project is checked here, as it always was.
	atNamedDirectory := namedDirectoryHoldsSeveral(invocation, given, options.paths, location, locateError, choice)
	discovers := discoveryApplies(given, options.paths) || atNamedDirectory
	if chooseError := chooseNamedRunLanguages(invocation, discovers, choice, location, locateError, options.paths,
		flagValue("stdin-filepath")); chooseError != nil {
		return runEnd{}, true, chooseError
	}
	// A lint config the command line named, absolute, which every project's run started here gets, since a path typed
	// here would resolve against each project's directory there.
	namedLintConfiguration := ""
	if given["lint-configuration"] {
		namedLintConfiguration = absoluteFrom(workingDirectory, options.lintConfigurationFileName)
	}
	// A run formats unless it names only the type check or the lint rules, or leaves formatting out.
	formats := !given["no-format"] && (given["format"] || given["format-all"] || given["format-only"] ||
		given["fix"] || !(given["types"] || given["lint"]))
	// Parsing stops at the first path, so the paths are the arguments' tail.
	flags := invocation.arguments[1 : len(invocation.arguments)-len(options.paths)]
	// A named path goes to the project that owns it, as the run naming none gives it (#sx0kc64). When that is the
	// located project for every one, the run goes on in this process below, as it always did.
	if !discovers && routesNamedPaths(invocation, given, options.paths, location, locateError, choice) {
		exitCode, routed, checkNamedPathOwnersError := checkNamedPathOwners(
			invocation,
			location,
			workingDirectory,
			namedLintConfiguration,
			formats,
			flags,
			options.paths,
		)
		if checkNamedPathOwnersError != nil {
			return runEnd{}, true, checkNamedPathOwnersError
		}
		if routed {
			return runEnd{exitCode: exitCode, skipsRunCache: true}, true, nil
		}
	}
	if discovers {
		exitCode, checked, checkDiscoveredProjectsError := checkDiscoveredProjects(
			invocation,
			location,
			locateError,
			workingDirectory,
			namedLintConfiguration,
			formats,
			given,
			flagValue,
			atNamedDirectory,
			choice,
		)
		if checkDiscoveredProjectsError != nil {
			return runEnd{}, true, checkDiscoveredProjectsError
		}
		if checked {
			return runEnd{exitCode: exitCode, skipsRunCache: true}, true, nil
		}
		// A test instrument: a file created in the moment after discovery listed the tree and before anything else
		// reads it, holding COHERE_TEST_CREATE_AFTER_DISCOVERY_TEXT when that is set. See
		// TestAFileCreatedAfterDiscoveryIsNeverReplayedOver and TestAFileCreatedAfterDiscoveryIsFormattedNextRun.
		if created := invocation.environmentValue("COHERE_TEST_CREATE_AFTER_DISCOVERY"); created != "" {
			text := "export const late: number = \"x\";\n"
			if given, set := invocation.lookupEnvironment("COHERE_TEST_CREATE_AFTER_DISCOVERY_TEXT"); set {
				text = given
			}
			if writeError := os.WriteFile(created, []byte(text), 0o644); writeError != nil {
				return runEnd{}, true, writeError
			}
		}
	} else if lintsWhole, formatsRoot := lintsWholeLocatedProject(
		invocation, given, options.paths, locateError, location,
	), formatsWholeLocatedRoot(
		invocation, given, options.paths, locateError, location, formats, choice,
	); lintsWhole || formatsRoot {
		// A narrowed run of a whole project judges its folders as discovery would (#zyq63kk), and so does one given
		// its root as its path, which is the bare run (#xd2q11d). One formatting the whole of a Go or Swift project
		// formats the root's other files with the format project discovery would add there (#gzngx0d).
		exitCode, reported, checkNarrowedProjectRootError := checkNarrowedProjectRoot(invocation, location,
			namedLintConfiguration, flags, given, flagValue, lintsWhole, formatsRoot)
		if checkNarrowedProjectRootError != nil {
			return runEnd{}, true, checkNarrowedProjectRootError
		}
		if reported {
			return runEnd{exitCode: exitCode, skipsRunCache: true}, true, nil
		}
	} else if len(options.paths) > 0 && lintsLocatedProject(invocation, given, locateError) {
		// Paths below the root: the folder check is skipped, and the summary names it (#xd2q11d).
		if noteFolderCheckSkippedError := noteFolderCheckSkipped(
			invocation,
			location,
		); noteFolderCheckSkippedError != nil {
			return runEnd{}, true, noteFolderCheckSkippedError
		}
	}

	if locateError == nil && location.Kind == projectKindSwiftPackage {
		// Through the run cache, which records a Swift verdict (see beginSwiftRunCache), as a Go run's exit goes.
		ending, problem = runSwiftProject(invocation, location, given, flagValue, options.paths)
		return ending, true, problem
	}
	if locateError == nil && location.Kind == projectKindGoModule {
		// Through the run cache, which records a Go verdict (see beginGoRunCache): a failing tree's exit is one, and
		// exiting around it would leave the run unrecorded and the last of its output in the tee's pipe.
		ending, problem = runGoProject(invocation, location, given, flagValue, options.paths)
		return ending, true, problem
	}
	if goOnlyError := refuseGoOnlySwitches(given, flagValue); goOnlyError != nil {
		return runEnd{}, true, goOnlyError
	}
	if noRulesLinkedError := refuseNoRulesLinked(registry.All()); noRulesLinkedError != nil {
		return runEnd{}, true, noRulesLinkedError
	}
	return runEnd{}, false, nil
}
