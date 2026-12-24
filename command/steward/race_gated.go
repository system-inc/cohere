package main

import (
	"os"
	"path/filepath"
	"strings"
)

// raceGated are the packages whose tests the integrate job runs a second time under -race (#bnabymg). A concurrency
// test catches its race only under the race detector, and the gate's go test runs without it, so a change that put back
// the race the test was written for landed green: TestDependenceSetsComputedAtOnceOverOneHostAgree was red with 26
// races with its lock removed, but only by hand.
//
// The run is the tests' script's, after the module's plain run passes there (box_verdict.go): measured on Kirk's Mac
// on 2026-11-12, the five heaviest of these took 591s of wall and about 1,050 CPU-seconds under -race one after
// another with their race build cached, against a gate of about seven minutes, so not on every landing there.
//
// Every package holding a test whose name or file says it runs code at once is here, which internal/testing/guard's
// TestEveryConcurrencyTestIsRaceGated holds, and a package may be here for a reason its test names don't show. An
// entry runs its whole package unless it names a run, which TestEveryRaceRunSelectsItsPackagesConcurrencyTests holds
// to every test of its package the guard calls concurrent.
var raceGated = []raceEntry{
	{
		directory: "command/steward",
		reason: "the bounded run's wait and watchdog, the scope holds' readers, the kept index's proving and the " +
			"leftovers' removals run side by side. Its -race run keeps the tests the guard calls concurrent and two " +
			"for each place the package's own code starts goroutines, each driving it at least two goroutines wide, " +
			"by the census's count (#fk3108s): the whole package took about 185 s under -race on Shackler. The " +
			"package-wide streams, which two parallel tests raced on Home (#bnabymg), are held by " +
			"TestNoParallelTestReachesThePackageWideStreams: no test that runs in parallel reaches them. The " +
			"integrate job's own goroutine and those of the checks it runs beside its steps are recorded rather " +
			"than claimed, since only the built binary reaches them. " +
			"The pool's token, borrowing and quiet-window tests it leaves out are left out on purpose: those that " +
			"run the steward binary, as most do, run it as a child built without -race, which no -race leg sees " +
			"into, and the rest drive the pool's files from the test's own goroutine, beside no goroutine of the " +
			"package's own",
		kept: &raceKept{
			census: "J-ktjzb16",
			concurrent: []raceKeptTest{
				{
					test:   "TestABoundedRunsDeadlineStopsOnlyItsOwnGroupBesideAnotherRun",
					reason: "it starts goroutines itself (bound_unix_test.go)",
				},
				{
					test:   "TestACommitGateTakesTheNextTokenFreedAndTheRunItPassedSaysSo",
					reason: "it starts goroutines itself (commit_gate_test.go)",
				},
				{
					test:   "TestABorrowedTokenGoesToAWaitingGateAtItsSlotsNextBatch",
					reason: "it starts goroutines itself, and its slots run side by side (lanes_test.go)",
				},
				{
					test:   "TestAWaitingGateGetsTheBorrowedTokenThatFreesFirst",
					reason: "it starts goroutines itself, and its slots run side by side (lanes_test.go)",
				},
				{
					test:   "TestARunInLanesEndsWithItsWorstBatchsCode",
					reason: "it starts goroutines itself, and its slots run side by side (lanes_test.go)",
				},
				{
					test:   "TestABatchASignalKilledEndsTheRunInLanesRed",
					reason: "it starts goroutines itself, and its slots run side by side (lanes_test.go)",
				},
				{
					test:   "TestTheOwnTokensSlotsTakeTheirBatchesFourAtATime",
					reason: "it starts goroutines itself, and its slots run side by side (lanes_test.go)",
				},
				{
					test:   "TestARunThatBorrowsNothingRunsOneGoTest",
					reason: "it starts goroutines itself (lanes_test.go)",
				},
				{
					test:   "TestAWaiterTakingItsTokenSendsNoSecondOneBack",
					reason: "it starts goroutines itself (lane_look_test.go)",
				},
				{
					test:   "TestARunWaitingBehindOneTakingItsTokenIsGivenOne",
					reason: "it starts goroutines itself (lane_look_test.go)",
				},
				{
					test:   "TestARunStoppedTakingItsTokenHoldsASlotOnlySoLong",
					reason: "it starts goroutines itself (lane_look_test.go)",
				},
				{
					test: "TestTwoHandsMakingOnePinAtOnceShareOneCheckout",
					reason: "its name says it runs code at once: two steward worktree processes make one shared " +
						"checkout side by side (worktree_shared_test.go)",
				},
				{
					test:   "TestALandAndAFillNeverWaitOnAFullPool",
					reason: "it starts goroutines itself (integrate_job_run_whole_box_test.go)",
				},
				{
					test:   "TestAFreedTokenGoesToTheFrontOfTheLine",
					reason: "it starts goroutines itself (line_turn_test.go)",
				},
				{
					test: "TestAListingAnswersItsReadersAtOnce",
					reason: "its name or file says it runs code at once and it starts goroutines itself " +
						"(tree_listing_concurrency_test.go)",
				},
				{
					test:   "TestANearlyFullDiskRunsOneJobAtATime",
					reason: "it starts goroutines itself (pool_free_space_test.go)",
				},
				{
					test:   "TestAQuietWindowOpenedDuringTheTrimHoldsToo",
					reason: "it starts goroutines itself (cache_trim_test.go)",
				},
				{
					test:   "TestARunStoppedAtTheFrontHoldsNoOneUp",
					reason: "it starts goroutines itself (line_turn_test.go)",
				},
				{
					test:   "TestASecondWholeModuleRunWaitsAndSaysForWhom",
					reason: "it starts goroutines itself (main_test.go)",
				},
				{
					test:   "TestAStewardACommitGateStartsIsNotAGate",
					reason: "it starts goroutines itself (commit_gate_test.go)",
				},
				{
					test:   "TestAnInterruptReachesABoundedRunsGroup",
					reason: "it starts goroutines itself (bound_unix_test.go)",
				},
				{
					test:   "TestConcurrencySitesAndBodyConcurrentTestsAreReadFromTheCode",
					reason: "its name or file says it runs code at once (race_gated_test.go)",
				},
				{
					test: "TestRunsEndingAtOnceWriteWholeLines",
					reason: "its name or file says it runs code at once and it starts goroutines itself " +
						"(run_record_test.go)",
				},
				{
					test: "TestTwoBoundedRunsAtOnceKeepTheirOwnCommandsCodeAndOutput",
					reason: "its name or file says it runs code at once and it starts goroutines itself " +
						"(bound_unix_test.go)",
				},
				{
					test:   "TestTwoJobsSetAsideReadOnlyLeftoversAtOnceAndEachRemoveTheirsWhole",
					reason: "its name or file says it runs code at once (integrate_job_run_leftovers_test.go)",
				},
				{
					test:   "TestTwoJobsSettingTheirLeftoversAsideAtOnceEachRemoveTheirOwn",
					reason: "its name or file says it runs code at once (integrate_job_run_leftovers_test.go)",
				},
				{
					test:   "TestTwoScopesHeldAtOnceEachReadTheirOwnReport",
					reason: "its name or file says it runs code at once (scope_hold_test.go)",
				},
			},
			sites: []raceSite{
				{site: "bound.go:bound.run#1", digest: "0a185c82",
					claims: []raceClaim{
						{test: "TestTwoBoundedRunsAtOnceKeepTheirOwnCommandsCodeAndOutput", width: 2},
						{test: "TestABoundedRunsDeadlineStopsOnlyItsOwnGroupBesideAnotherRun", width: 2},
					}},
				{site: "bound.go:bound.run#2", digest: "c9622f41",
					claims: []raceClaim{
						{test: "TestTwoBoundedRunsAtOnceKeepTheirOwnCommandsCodeAndOutput", width: 2},
						{test: "TestABoundedRunsDeadlineStopsOnlyItsOwnGroupBesideAnotherRun", width: 2},
					}},
				{site: "across_cores.go:acrossCores#1", digest: "f0c1ba81",
					claims: []raceClaim{
						{test: "TestEveryFileOfABulkCheckoutIsProvenInItsIndex", width: 8},
						{test: "TestAChangedFileAmongABulkCheckoutsIsUnproven", width: 8},
					}},
				{site: "lanes.go:lanes.start#1", digest: "9e1f087d",
					claims: []raceClaim{
						{test: "TestABorrowedTokenGoesToAWaitingGateAtItsSlotsNextBatch", width: 2},
						{test: "TestARunInLanesEndsWithItsWorstBatchsCode", width: 2},
						{test: "TestAWaitingGateGetsTheBorrowedTokenThatFreesFirst", width: 2},
					}},
				{site: "integrate_job_run_leftovers.go:integrateJobRun.setAsideLeftovers#1", digest: "0a185c82",
					claims: []raceClaim{
						{test: "TestTwoJobsSettingTheirLeftoversAsideAtOnceEachRemoveTheirOwn", width: 2},
						{test: "TestTwoJobsSetAsideReadOnlyLeftoversAtOnceAndEachRemoveTheirsWhole", width: 2},
					}},
				{site: "scope_hold.go:scopeHold.started#1", digest: "0a185c82",
					claims: []raceClaim{
						{test: "TestTwoScopesHeldAtOnceEachReadTheirOwnReport", width: 2},
						{test: "TestAScopeThatReportsNothingIsSaidUnreadBesideOneThatReports", width: 2},
					}},
			},
			childOnly: []raceChildSite{
				{
					site:   "integrate_job_run.go:startIntegrateJob#1",
					digest: "0a185c82",
					reason: "reached only in a child built without -race: every integrate-job test runs the built " +
						"steward binary",
				},
				{
					site:   "integrate_job_run_beside.go:integrateJobRun.startBeside#1",
					digest: "0a185c82",
					reason: "reached only in a child built without -race: the checks beside the steps start in the " +
						"first check's step, which every integrate-job test reaches through the built steward binary",
				},
			},
		},
	},
	{directory: "internal/edit", reason: "TestConcurrentReadersNeverSeeAPartialFile reads while a write replaces " +
		"the file"},
	{
		directory: "internal/edit/write_root",
		reason:    "TestCopiesAskedAtOnceAgree asks for one copy from several goroutines",
	},
	{
		directory: "internal/executable_file",
		reason: "TestAProgramWrittenWhileOthersForkRunsAtOnce writes and runs programs while other goroutines fork " +
			"(#xwx60nx)",
	},
	{
		directory: "internal/driver",
		reason: "TestFormatInParallelLeavesTheRulesToTheSerialPath formats files at once (fix_parallel_test.go). Its " +
			"-race run is the whole package, which found two real races in three weeks in tests nobody would call " +
			"concurrency tests (#800's parallel streams, #1302's shared fake formatter). A change to a rule reruns " +
			"only the tagged race job (race-tagged:internal/driver:cohere_rules), which holds the tests that run the " +
			"real rules on many workers",
	},
	{
		directory: "internal/go_language",
		// The guard's own words (concurrency_tests.Name), so the run selects every test whose name says it runs code at
		// once, and the tests that start goroutines in their own bodies, which the guard reads from the code
		// (bodyConcurrentTests, #q1v0ern), and none of the package's others.
		run: "Concurrent|AtOnce|InParallel|Simultaneous|SideBySide|BesideTheLoad|^(" + strings.Join([]string{
			"TestABuildAfterOneThatFailedIsRefusedAtTheShareGate",
			"TestABuildsWaitAtTheShareGateIsNotItsLoadTime",
			"TestAFailingMiddleBuildWritesWhatOneAtATimeWrites",
			"TestAReloadingBuildIsAdmittedAtTheShareGateOnce",
			"TestAWaitThatTimesOutShowsEveryGoroutinesStack",
			"TestBuildsPassTheShareGateInTheOrderTheyStarted",
			"TestEachBuildWritesItsMustCheckSet",
			"TestEachBuildsDependenceIsTheLibrarysJudgment",
			"TestTheBuildsReadFromTheDescriptionsReadsAreTheDisks",
			"TestTheBuildsSelectionReturnsWhenAReadNeverComes",
			"TestTheExtraBuildsReadTheHostsReadsWhole",
		}, "|") + ")$",
		reason: "the early start writes the host's go env while a load it was handed reads it (early_start_test.go: " +
			"TestTheHostsGoEnvironmentIsWholeWhenALoadReadsItAtOnceWithTheEarlyStart, #e8w514b), extra builds run " +
			"side by side (pipeline_builds_beside_test.go), and the lint runs beside the load " +
			"(overlap_test.go, #2xddz1z). It runs only those tests, the ones whose names say they run code " +
			"at once: the whole package under -race takes about 28 minutes on 2 to 3 threads, past the box's " +
			"30-minute timeout (sharedBoxTestTimeout)",
	},
	{directory: "internal/go_language/bounded", reason: "its worker pool runs a function on every index at once, as " +
		"many as there are cores"},
	{
		directory: "internal/go_language/build_dependence",
		reason: "TestPackagesAddedAtOnceWriteTheRecordsOfASerialBuild " +
			"adds packages from many goroutines, each through a scratch of the shared pool (scratch_test.go, #86qvr6b)",
	},
	{directory: "internal/go_language/build_reads", reason: "TestOneRecordReadByManyAtOnceIsJudgedOnce reads one " +
		"package's record of function uses from several goroutines, each asking first for the judgment it makes " +
		"once (function_uses_judgment_test.go, #kr1m304)"},
	{
		directory: "internal/go_language/cache",
		reason: "TestConcurrentPutsOfOneKeyLeaveAWholeEntry writes one key from " +
			"several goroutines",
	},
	{
		directory: "internal/go_language/check",
		reason: "dependence sets and type graph digests are computed at once over one host " +
			"(dependence_concurrency_test.go, type_graph_concurrency_test.go), a run beside the load saves and keeps " +
			"only what the load has made final (cache_session_beside_load_test.go, #641hyrh), and the cache " +
			"session fans its restores, decides and writes out over the run's pool. Its -race run keeps the tests " +
			"the guard calls concurrent and two for each place check starts goroutines, each driving it at least " +
			"two goroutines wide, by the census's count (#q1v0ern): the whole package took about 800 s under -race " +
			"on Shackler",
		kept: &raceKept{
			census: "J-jt23dev",
			concurrent: []raceKeptTest{
				{
					test:   "TestADependenceSetIsComputedOncePerPackage",
					reason: "it starts goroutines itself (reads_build_dependence_test.go)",
				},
				{
					test:   "TestALoadThatFindsNothingFailsTheObjectDifferential",
					reason: "it starts goroutines itself (object_broken_load_test.go)",
				},
				{
					test:   "TestAPackageLoadedWithErrorsFailsTheObjectDifferential",
					reason: "it starts goroutines itself (object_broken_load_test.go)",
				},
				{
					test:   "TestARunBesideTheLoadKeepsAPackageOnlyOnceTheLoadHasMadeItFinal",
					reason: "its name or file says it runs code at once and it starts goroutines itself (cache_session_beside_load_test.go)",
				},
				{
					test:   "TestARunBesideTheLoadSavesAPackageOnlyOnceTheLoadHasMadeItFinal",
					reason: "its name or file says it runs code at once and it starts goroutines itself (cache_session_beside_load_test.go)",
				},
				{
					test:   "TestBlockOnesWalkEndsOverAnInstanceThatExpandsWithoutEnd",
					reason: "it starts goroutines itself (object_architecture_test.go)",
				},
				{
					test:   "TestDependenceSetsComputedAtOnceOverOneHostAgree",
					reason: "its name or file says it runs code at once and it starts goroutines itself (dependence_concurrency_test.go)",
				},
				{
					test:   "TestEveryObjectWhoseLinesDifferByArchitectureHasItsBitSet",
					reason: "it starts goroutines itself (object_architecture_test.go)",
				},
				{
					test:   "TestEveryObjectWhoseLinesDifferHasItsBitSet",
					reason: "it starts goroutines itself (object_differential_test.go)",
				},
				{
					test:   "TestEveryStandardLibraryObjectWhoseLinesDifferHasItsBitSet",
					reason: "it starts goroutines itself (object_differential_test.go)",
				},
				{
					test:   "TestKeptExportDataHoldsOnlyThePackagesTypes",
					reason: "it starts goroutines itself (host_run_test.go)",
				},
				{
					test:   "TestStandingBodiesTakenAndCountedAtOnceCountAsOneAfterAnother",
					reason: "its name or file says it runs code at once and it starts goroutines itself (host_standing_test.go)",
				},
				{
					test:   "TestTheClosureDigestLegFailsWhereNoNameItReachesHasABit",
					reason: "it starts goroutines itself (object_differential_test.go)",
				},
				{
					test:   "TestTheClosureIndexAnswersAsTheWalks",
					reason: "it starts goroutines itself (closure_index_test.go)",
				},
				{
					test:   "TestTheDecideIsGrantedSlotsBeforeAnalysis",
					reason: "it starts goroutines itself (cache_session_fan_out_deciding_test.go)",
				},
				{
					test:   "TestTheFieldSetLegFailsWhereAPromotedFieldMovesUnderAnUnsetNameBit",
					reason: "it starts goroutines itself (object_differential_test.go)",
				},
				{
					test:   "TestTheFixturesJudgmentReportsABuildTheFixtureIsBrokenUnder",
					reason: "it starts goroutines itself (object_broken_load_test.go)",
				},
				{
					test:   "TestVerdictsDigestingAtOnceFinishWithTheDigestsOfOne",
					reason: "its name or file says it runs code at once and it starts goroutines itself (type_graph_concurrency_test.go)",
				},
			},
			sites: []raceSite{
				{site: "cache_session.go:CacheSession.fanOut#1", digest: "1a45d416",
					claims: []raceClaim{
						{test: "TestAPackageAboveADeclinedOneIsJudgedAgainstItsOwnRendering", width: 4},
						{test: "TestTheHostRestoresDecidedOnEveryCoreAreTheOnesDecidedOnOne", width: 8},
					}},
				{site: "cache_session.go:CacheSession.fanOut#2", digest: "46b03b78",
					claims: []raceClaim{
						{test: "TestADeclineForAnswersSaysWhetherOneDiffersOrWentUnnamed", width: 6},
						{test: "TestAHitIsAMissForEveryColumnPlacedRefuses", width: 2},
					}},
				{site: "cache_session.go:CacheSession.fanOutDeciding#1", digest: "ac703b30",
					claims: []raceClaim{
						{test: "TestTheHostRestoresDecidedOnEveryCoreAreTheOnesDecidedOnOne", width: 8},
						{test: "TestEveryReaderOfAnAnswerTheBuildCannotAskIsDeclinedOnEverySlot", width: 4},
						{test: "TestEveryRestoreThatHoldsIsWrittenThroughOnEverySlot", width: 4},
					}},
				{site: "cache_session.go:CacheSession.fanOutDeciding#2", digest: "46b03b78",
					claims: []raceClaim{
						{test: "TestARecordWrittenThroughWhoseHostRecordMovedIsAMiss", width: 8},
						{test: "TestARestoreReadingAnOwnerTheBuildRanNothingOnIsDeclined", width: 6},
					}},
				{site: "cache_session.go:CacheSession.fanOutWriting#1", digest: "019d1cbf",
					claims: []raceClaim{
						{test: "TestEveryEntryRewrittenWithItsAnswersIsReadWholeBesideTheOthers", width: 4},
						{test: "TestEveryEntryWhosePlacedAnswersGrewIsWrittenAgainBesideTheOthers", width: 4},
						{test: "TestEveryRestoreThatHoldsIsWrittenThroughOnEverySlot", width: 2},
					}},
				{site: "cache_session.go:CacheSession.fanOutWriting#2", digest: "3c1d7b73",
					claims: []raceClaim{
						{test: "TestADeclineForAnswersSaysWhetherOneDiffersOrWentUnnamed", width: 8},
						{test: "TestAPackageWithoutReadsIsUntouchedOnlyWhenItsClosureIsClean", width: 2},
					}},
				{site: "cache_session_answers.go:CacheSession.rewriteEarlier#1", digest: "e8d86a9b",
					claims: []raceClaim{
						{test: "TestEveryEntryRewrittenWithItsAnswersIsReadWholeBesideTheOthers", width: 8},
						{test: "TestEveryEntryWhosePlacedAnswersGrewIsWrittenAgainBesideTheOthers", width: 8},
					}},
				{site: "check.go:recordUnreachedTypes#1", digest: "00741cb1",
					claims: []raceClaim{
						{test: "TestEveryNeverMarkedDependencyNoActionReachedIsHandedItsDeclarations", width: 2},
						{test: "TestEveryNeverMarkedRootTheRunDoesNotAnalyzeIsHandedItsDeclarations", width: 2},
					}},
				{site: "check.go:recordUnreachedTypes#2", digest: "019322bc",
					claims: []raceClaim{
						{test: "TestAPackagesTypeReadsAreEveryForeignObjectItReached", width: 8},
						{test: "TestARunBesideTheLoadKeepsAPackageOnlyOnceTheLoadHasMadeItFinal", width: 8},
					}},
				{site: "host_run.go:HostRun.computeDependence#1", digest: "b8e89650",
					claims: []raceClaim{
						{test: "TestADeclineForAnswersSaysWhetherOneDiffersOrWentUnnamed", width: 77},
						{test: "TestAPackageWithoutReadsIsUntouchedOnlyWhenItsClosureIsClean", width: 3},
					}},
			},
		},
	},
	{directory: "internal/go_language/check/checker", reason: "the scheduler runs groups and actions at once, up to " +
		"its slots and workers"},
	{
		directory: "internal/go_language/fact_resolver",
		reason: "TestObjectsAskedAtOnceAreNamedAsObjectpathNamesThem asks the resolver's objectpath encoders from " +
			"several goroutines while each indexes its package (object_path_test.go, #8d9r2rh). The resolver's own " +
			"code starts no goroutines, so its -race run is that test alone (#q1v0ern)",
		kept: &raceKept{
			census: "J-yqn9arq",
			concurrent: []raceKeptTest{
				{
					test:   "TestObjectsAskedAtOnceAreNamedAsObjectpathNamesThem",
					reason: "its encoders are asked from several goroutines at once (object_path_test.go)",
				},
			},
		},
	},
	{
		directory: "internal/go_language/intermediate_representation",
		reason: "the intermediate representation is built " +
			"in parallel (parallel_build_test.go)",
	},
	{
		directory: "internal/go_language/load",
		reason: "the loader lists, reads and parses packages side by side, and its in-process lister fans out over " +
			"directories and the standard library. Its -race run keeps the tests the guard calls concurrent and two " +
			"for each place the loader starts goroutines, each driving it at least two goroutines wide, by the " +
			"census's count (#q1v0ern): the whole package took about 600 s under -race on Shackler",
		kept: &raceKept{
			census: "J-yqn9arq",
			concurrent: []raceKeptTest{
				{
					test:   "TestAListingFingerprintIsReadOnceARunForEachSetOfInputs",
					reason: "it starts goroutines itself (listing_share_test.go)",
				},
				{
					test:   "TestALoadsInputsAreCollectedWithEverySlotHeld",
					reason: "it starts goroutines itself (inputs_beside_test.go)",
				},
				{
					test:   "TestASharedHeadIsNeverWrittenOverByALaterRead",
					reason: "it starts goroutines itself (shared_file_test.go)",
				},
				{
					test:   "TestATakenReadIsGoBuildsOwn",
					reason: "it starts goroutines itself (package_reads_test.go)",
				},
				{
					test:   "TestATestVariantKeepsItsPackagesOrderWhicheverClaimsFirst",
					reason: "it starts goroutines itself (file_positions_test.go)",
				},
				{
					test:   "TestAWalkIsGrantedALoadSlotOnlyAfterEveryPackagesWork",
					reason: "it starts goroutines itself (walk_slots_test.go)",
				},
				{
					test:   "TestABatchOfADirectoryWithNoGoFileReadsAsGoBuildReadsIt",
					reason: "it starts goroutines itself (header_share_test.go)",
				},
				{
					test:   "TestEveryDirectoryReadsAsGoBuildReadsItOnCoheresBuilds",
					reason: "it starts goroutines itself (header_share_test.go)",
				},
				{
					test: "TestItsWalkPassesByUnjudgedNames",
					reason: "it starts goroutines itself, reading its directories as the builds' shared reads do " +
						"(unjudged_names_test.go)",
				},
				{
					test:   "TestTheLoadParsesTheLongestPathFirst",
					reason: "it starts goroutines itself (load_order_test.go)",
				},
				{
					test:   "TestTheInstallationsDigestsAreHashedOnceAndKeepOnlyWhatSucceeded",
					reason: "it starts goroutines itself (toolchain_reads_digests_test.go)",
				},
				{
					test: "TestTwoImportersCheckedAtOnceShareNoInstanceLeftToExpand",
					reason: "its name says it runs code at once: two importers of one package are checked side " +
						"by side, where go/types races on an instance left to expand (shared_instance_test.go, " +
						"#bd31yd3)",
				},
			},
			sites: []raceSite{
				{site: "in_process_lister.go:inProcessLister.match#1", digest: "e8d86a9b",
					claims: []raceClaim{
						{test: "TestInProcessListingIsGoListsAnswer", width: 3},
						{test: "TestAListingFingerprintIsReadOnceARunForEachSetOfInputs", width: 2},
					}},
				{site: "in_process_lister.go:inProcessLister.packagesIn#1", digest: "dd9ed177",
					claims: []raceClaim{
						{test: "TestADeclinedRestoreLeavesItsImportsScopesAsChecked", width: 4},
						{test: "TestAModuleFileTheRunsGoCanRewriteIsReadAgainAtEveryAsk", width: 3},
					}},
				{site: "in_process_lister.go:inProcessLister.prefetchStandardLibrary#1", digest: "b7badf93",
					claims: []raceClaim{
						{test: "TestAListingFingerprintIsReadOnceARunForEachSetOfInputs", width: 4},
						{test: "TestEveryDirectoryReadsAsGoBuildReadsItOnCoheresBuilds", width: 7},
					}},
				{site: "in_process_lister.go:inProcessLister.prefetchDirectory#1", digest: "b7badf93",
					claims: []raceClaim{
						{test: "TestADeclinedRestoreLeavesItsImportsScopesAsChecked", width: 13},
						{test: "TestAModuleFileTheRunsGoCanRewriteIsReadAgainAtEveryAsk", width: 189},
					}},
				{site: "in_process_lister.go:inProcessLister.load#1", digest: "ec4541fe",
					claims: []raceClaim{
						{test: "TestADeclinedRestoreLeavesItsImportsScopesAsChecked", width: 2},
						{test: "TestAModuleFileTheRunsGoCanRewriteIsReadAgainAtEveryAsk", width: 12},
					}},
				{site: "kept_listing.go:steadyFingerprint#1", digest: "0a185c82",
					claims: []raceClaim{
						{test: "TestAModuleFileTheRunsGoCanRewriteIsReadAgainAtEveryAsk", width: 3},
						{test: "TestASteadyFingerprintIsKeyedByEachListAlone", width: 2},
					}},
				{site: "lister_state.go:listerState.fetch#1", digest: "e8d86a9b",
					claims: []raceClaim{
						{test: "TestADeclinedRestoreLeavesItsImportsScopesAsChecked", width: 2},
						{test: "TestAGoCommandThatCannotRunAsideSaysItMayRewriteTheSum", width: 2},
					}},
				{site: "loader.go:loader.load#1", digest: "0a185c82",
					claims: []raceClaim{
						{test: "TestACgoProjectsPackageIsRestoredFromExportData", width: 2},
						{test: "TestRestoredPackagesCheckedFromSourceClaimInTheSameOrderEveryLoad", width: 2},
						// Both claimants above may skip on a gate box, one without cgo translation and one on one
						// core, so check's restores, which drive the same restore here under check's own run, hold it.
						{test: "TestADeclineForAnswersSaysWhetherOneDiffersOrWentUnnamed", width: 32,
							from:   "internal/go_language/check",
							census: "J-jt23dev"},
						{test: "TestARecordWrittenThroughWhoseHostRecordMovedIsAMiss", width: 33,
							from:   "internal/go_language/check",
							census: "J-jt23dev"},
					}},
				{site: "load.go:loadUnder#1", digest: "6393497a",
					claims: []raceClaim{
						// bounded.Beside starts one goroutine and returns at once, so its caller goes on beside it: two
						// live, the census's one started there and the load returning. Each claimant's collection runs
						// there, once its beforeInputs lets it go, while the test's own goroutines wait on it.
						{test: "TestALoadReturnsBeforeItsInputsAreCollected", width: 2},
						{test: "TestALoadsInputsAreCollectedWithEverySlotHeld", width: 2},
					}},
				{site: "loader.go:loader.load#2", digest: "0a185c82",
					claims: []raceClaim{
						{test: "TestADeclinedRestoreLeavesItsImportsScopesAsChecked", width: 2},
						{test: "TestAGoCommandThatCannotRunAsideSaysItMayRewriteTheSum", width: 2},
					}},
				{site: "loader.go:loader.parseClaimed#1", digest: "986defc1",
					claims: []raceClaim{
						{test: "TestADeclinedRestoreLeavesItsImportsScopesAsChecked", width: 2},
						{test: "TestAGoCommandThatCannotRunAsideSaysItMayRewriteTheSum", width: 2},
					}},
				{site: "loader.go:loader.parseClaimed#2", digest: "0a185c82",
					claims: []raceClaim{
						{test: "TestADeclinedRestoreLeavesItsImportsScopesAsChecked", width: 2},
						{test: "TestAGoCommandThatCannotRunAsideSaysItMayRewriteTheSum", width: 2},
					}},
			},
		},
	},
	{
		directory: "internal/go_language/load_analyzed",
		run:       "^TestAnAnalysisBesideTheLoadMeetsADependencysCgoDeclarationsWithheld$",
		reason: "TestAnAnalysisBesideTheLoadMeetsADependencysCgoDeclarationsWithheld analyzes a dependency beside " +
			"the load, gated by its readiness, while the load still checks the project (overlap_test.go, #w6qcnfz). " +
			"It runs that test alone, the one load's own -race run kept before it moved here: the others analyze a " +
			"load after it returns, and run nothing at once of their own",
	},
	{directory: "internal/go_language/rename/global_rename", reason: "a load is fingerprinted, its doors into an " +
		"interface read and the build files searched for stamps on every core (fingerprint_spelling.go, " +
		"interface_doors.go, build_stamps.go, #2w1kt0r)"},
	{
		directory: "internal/go_language/rules/marker",
		reason: "TestAnIndexAskedAtOnceAnswersAsOneBuiltUpFront asks one " +
			"file's lazily built comment index from several goroutines, as rules and a package's shards do (#fex6s0v)",
	},
	{directory: "internal/go_language/suppression", reason: "TestBuildConcurrently builds suppression tables from " +
		"several goroutines"},
	{
		directory: "internal/typescript_language/rules/nexus",
		reason: "TestProgramCachesAskedAtOnceAnswerAsTheyDoAlone asks five caches the rules keep of a whole " +
			"program, which a walk's workers share, from sixteen goroutines each (program_caches_at_once_test.go, " +
			"#c1krx1y). Its -race run is the whole package, about 17 s on a house Mac: the package keeps six more " +
			"caches so, and its other tests, running beside each other, raced in each of the six with its lock " +
			"taken out, in every run of three (J-m8z8d6b)",
	},
	{
		directory: "internal/typescript_language/rules/typescript",
		reason: "TestNoDupeClassMembersAndACheckerReadTheClassAtOnce runs " +
			"the rule beside a checker's read of the class it lints (no_dupe_class_members_concurrency_test.go, " +
			"#72kn826)",
	},
	{
		directory: "internal/release/dispatch",
		reason: "TestInstallingTheSwiftBinaryConcurrentlyLeavesOneBinary installs " +
			"from two runs at once",
	},
	{
		directory: "internal/release/packaging",
		run:       "AtOnce",
		reason: "TestBuildAtOnceRunsTheGoAndSwiftBuildsTogether runs a platform's Go and Swift builds side by side, " +
			"as a Mac release stages them (build_at_once_test.go). It runs only the at-once tests: the package's " +
			"others run Node and read recorded tool answers, and start nothing at once",
	},
	{
		directory: "internal/testing/executable_testing",
		reason: "TestAScriptWrittenWhileOthersForkRunsAtOnce writes and runs " +
			"scripts while other goroutines fork (#g93ts58)",
	},
	{
		directory: "internal/testing/go_types",
		run:       "AtOnce",
		reason: "TestTwoImportersCheckedAtOnceShareNoTypeLeftToExpand checks two importers of one package side by " +
			"side, where go/types races on a type it expands lazily unless the load expands it first (#v42qbm3)",
	},
	{
		directory: "internal/testing/library_entry",
		run:       "AtOnce",
		reason: "TestTwoRunsAtOnceReadTheSetsTheyInstall starts two cohere.Runs in one process, each installing the " +
			"sets as it starts, which raced write against write before the install wrote once (#fhsb5ay). It runs " +
			"only the at-once tests: the package's others run the built binaries as children, built without -race",
	},
	{
		directory: "internal/typescript_language/program",
		reason: "programs check, parse libraries and record their run cache at " +
			"once, and every rule walks a file while a checker and a reader read its tree " +
			"(checker_concurrency_test.go, library_parses_test.go, run_cache_test.go, " +
			"rule_walk_concurrency_test.go, #qb5xxj1)",
	},
}

// raceRunSeparator divides a race token's directory from its run, as racePatterns writes it and the gate's scripts
// read it.
const raceRunSeparator = "@"

// racePatterns is the race tokens of the raceGated packages that exist in the tree at root, so a tree that holds none
// of them, a fixture's, runs no -race at all. A token is `./<directory>`, a package whose tests all run, or
// `./<directory>@<run>`, one whose -race run is only the tests its run selects. The gate's scripts take them
// comma-separated and run the plain ones in one go test, and each with a run in a go test of its own after it.
func racePatterns(root string) []string {
	patterns := []string{}
	for _, entry := range raceGated {
		if information, statError := os.Stat(filepath.Join(root, entry.directory)); statError == nil &&
			information.IsDir() {
			token := "./" + entry.directory
			if run := entry.keptRun(); run != "" {
				token += raceRunSeparator + run
			}
			patterns = append(patterns, token)
		}
	}
	return patterns
}
