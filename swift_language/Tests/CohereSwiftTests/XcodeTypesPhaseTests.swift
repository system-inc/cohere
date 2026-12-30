import Foundation
import Testing

@testable import CohereSwift

/*
 The parts of the Xcode types phase that need no xcodebuild: which targets it builds and how, what it says when a
 build fails, which package pins it builds from and keeps, and the local packages it reads from a build's package
 state. The builds themselves are `XcodeProjectPipelineTests`'.
 */
@Suite
struct XcodeTypesPhaseTests {
    /* A fresh folder for one test, removed after it. */
    static func withFolder(_ body: (URL) throws -> Void) throws {
        let folder = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-xcode-types-\(UUID().uuidString)",
            isDirectory: true,
        )
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        defer { TemporaryFolder.remove(folder) }
        try body(folder.resolvingSymlinksInPath())
    }

    static func target(_ name: String, _ productType: String, sdkRoot: String?) -> XcodeProjectFile.Target {
        XcodeProjectFile.Target(
            name: name,
            productType: "com.apple.product-type.\(productType)",
            sources: [],
            swiftVersion: "6.0",
            sdkRoot: sdkRoot,
        )
    }

    /*
     A phase over these targets, each owning one file, with its scratch under `folder`. A generated project's bundle
     is in the scratch, as `XcodeGeneration` makes it; a committed one stands in `folder`. Outside a job's sandbox
     unless `installedResolvedSet` says otherwise, whatever this process's environment names, so its arguments are the
     same in a job and out of one.
     */
    static func phase(
        _ targets: [XcodeProjectFile.Target],
        in folder: URL,
        resolutionAllowed: Bool = true,
        kind: PackageModel.ProjectKind = .xcodeGen,
        installedResolvedSet: InstalledResolvedSet = InstalledResolvedSet(environment: [:]),
    ) -> XcodeTypesPhase {
        let bundle = (kind == .xcodeGen ? folder.appendingPathComponent("scratch/xcode") : folder)
            .appendingPathComponent("Fixture.xcodeproj", isDirectory: true)
        let projectFile = XcodeProjectFile(sourceRoot: folder, targets: targets, localPackages: [])
        var model = PackageModel(name: "Fixture", root: folder, toolsVersion: "", targets: [])
        model.projectKind = kind
        return XcodeTypesPhase(
            package: model,
            project: XcodeProject.Loaded(
                model: model,
                bundle: bundle,
                projectFile: projectFile,
                definition: folder.appendingPathComponent("project.yml"),
            ),
            files: targets.map {
                FileSet.OwnedFile(
                    url: folder.appendingPathComponent("\($0.name)/File.swift"),
                    targetName: $0.name,
                    targetKind: XcodeProject.kind(of: $0.productType),
                    packageRoot: folder,
                )
            },
            scratchPath: folder.appendingPathComponent("scratch", isDirectory: true),
            resolutionAllowed: resolutionAllowed,
            toolchain: "swiftlang-test",
            runner: ProcessRunner(),
            installedResolvedSet: installedResolvedSet,
        )
    }

    /*
     Applications and tools build before the test bundles that host in them, each for its SDK's platform, and a test
     bundle builds for testing. A target whose `SDKROOT` names no platform, or that sets none, is not built and says why.
     */
    @Test func plansOneBuildPerTargetForItsPlatform() throws {
        try Self.withFolder { folder in
            let phase = Self.phase(
                [
                    Self.target("AppTests", "bundle.unit-test", sdkRoot: "iphoneos"),
                    Self.target("App", "application", sdkRoot: "iphoneos"),
                    Self.target("Odd", "framework", sdkRoot: "auto"),
                    Self.target("Bare", "framework", sdkRoot: nil),
                    Self.target("Tool", "tool", sdkRoot: "macosx"),
                    Self.target("Vision", "application", sdkRoot: "xros"),
                ],
                in: folder,
            )
            let plan = phase.buildPlan
            #expect(
                plan.builds.map { "\($0.target):\($0.platform):\($0.action)" } == [
                    "App:iOS:build", "Tool:macOS:build", "Vision:visionOS:build", "AppTests:iOS:build-for-testing",
                ]
            )
            #expect(
                plan.unbuilt.map { "\($0.target): \($0.reason)" } == [
                    "Odd: its SDKROOT auto names no platform cohere-swift builds for",
                    "Bare: it sets no SDKROOT, so there is no platform to build it for",
                ]
            )
        }
    }

    /* Every write in the scratch, nothing signed, run scripts held to their declared files, and the SDK's stat cache off. */
    @Test func buildsIntoTheScratchWithoutSigning() throws {
        try Self.withFolder { folder in
            let phase = Self.phase([Self.target("App", "application", sdkRoot: "iphoneos")], in: folder)
            let build = try #require(phase.buildPlan.builds.first)
            let scratch = folder.appendingPathComponent("scratch").path
            #expect(
                phase.arguments(for: build) == [
                    "-project", scratch + "/xcode/Fixture.xcodeproj", "-scheme", "App", "-destination",
                    "generic/platform=iOS", "-derivedDataPath", scratch + "/xcode-build",
                    "-clonedSourcePackagesDirPath",
                    scratch + "/xcode-packages", "-configuration", "Debug", "CODE_SIGNING_ALLOWED=NO",
                    "ENABLE_USER_SCRIPT_SANDBOXING=YES", "SDK_STAT_CACHE_ENABLE=NO", "build",
                ]
            )
        }
    }

    /*
     Inside a job's sandbox, a set named, every xcodebuild resolves packages and expands macros without a sandbox of
     its own, which cannot start there (#k13mq0x): the build and the settings asked of it alike, since both are this
     invocation. A set named but not installed still means the job's sandbox. Unset, the arguments are as they were.
     */
    @Test func everyXcodebuildInAJobRunsWithoutItsOwnSandboxes() throws {
        try Self.withFolder { folder in
            let app = [Self.target("App", "application", sdkRoot: "iphoneos")]
            let named = InstalledResolvedSet(environment: [
                InstalledResolvedSet.variable: folder.path + "/not-installed"
            ])
            let inJob = Self.phase(app, in: folder, installedResolvedSet: named)
            let outside = Self.phase(app, in: folder)
            let build = try #require(inJob.buildPlan.builds.first)
            let options = [
                "-IDEPackageSupportDisableManifestSandbox=1", "OTHER_SWIFT_FLAGS=$(inherited) -disable-sandbox",
            ]
            #expect(named.xcodebuildSandboxOptions == options)
            #expect(InstalledResolvedSet(environment: [:]).xcodebuildSandboxOptions.isEmpty)
            let built = outside.invocation(of: build, configuration: "Debug") + options + ["build"]
            #expect(inJob.arguments(for: build) == built)
            #expect(inJob.invocation(of: build, configuration: "Release").suffix(2) == options[...])
            for option in options {
                #expect(!outside.arguments(for: build).contains(option))
                #expect(!outside.invocation(of: build, configuration: "Release").contains(option))
            }
        }
    }

    /*
     Inside a job's sandbox, a set named, every xcodebuild's home is a folder in the scratch, since the job's account
     may not write its own (#k13mq0x), and the runner adds it to the environment the tool inherits rather than replacing
     that. The folder is made before xcodebuild runs. A set named but not installed still means the job's sandbox.
     Unset, no home is added and no folder is made. In a job and out of one, xcodebuild is told to have its build
     description on disk before it ends (#fqr4fex), which a run on a fast disk can't show missing: red when either
     environment lacks it.
     */
    @Test func everyXcodebuildInAJobKeepsItsHomeInTheScratch() throws {
        try Self.withFolder { folder in
            let app = [Self.target("App", "application", sdkRoot: "iphoneos")]
            let named = InstalledResolvedSet(environment: [
                InstalledResolvedSet.variable: folder.path + "/not-installed"
            ])
            let inJob = Self.phase(app, in: folder, installedResolvedSet: named)
            let outside = Self.phase(app, in: folder)
            let home = folder.appendingPathComponent("scratch/xcode-home").path
            #expect(inJob.xcodebuildHome.path == home)
            #expect(
                inJob.xcodebuildEnvironment == [
                    "CFFIXED_USER_HOME": home, "UseSynchronousBuildDescriptionSerialization": "YES",
                ]
            )
            #expect(outside.xcodebuildEnvironment == ["UseSynchronousBuildDescriptionSerialization": "YES"])

            #expect(try outside.runXcodebuild(["-version"]).succeeded)
            #expect(!FileManager.default.fileExists(atPath: home))
            #expect(try inJob.runXcodebuild(["-version"]).succeeded)
            #expect(IgnoreRules.isDirectory(inJob.xcodebuildHome))

            let printed = try ProcessRunner().run("env", [], in: folder, adding: inJob.xcodebuildEnvironment)
            let environment = String(decoding: printed.standardOutput, as: UTF8.self).split(separator: "\n")
                .map(String.init)
            #expect(environment.contains("CFFIXED_USER_HOME=\(home)"))
            #expect(environment.contains("PATH=\(ProcessInfo.processInfo.environment["PATH"] ?? "")"))
        }
    }

    /*
     `--no-fix` resolves into the scratch (#s8p20fe): a generated bundle is built as it is, since it is in the
     scratch, and a committed one through the scratch's workspace, so its pins land there. Only a resolution the
     repository commits holds the build to it. A plain run builds a committed bundle where it stands.
     */
    @Test func noFixResolvesIntoTheScratchUnlessTheRepositoryCommitsPins() throws {
        try Self.withFolder { folder in
            let app = [Self.target("App", "application", sdkRoot: "iphoneos")]
            let generated = Self.phase(app, in: folder, resolutionAllowed: false)
            let build = try #require(generated.buildPlan.builds.first)
            #expect(generated.arguments(for: build).prefix(2) == ["-project", generated.project.bundle.path])
            #expect(!generated.arguments(for: build).contains("-disableAutomaticPackageResolution"))

            let committed = Self.phase(app, in: folder, resolutionAllowed: false, kind: .xcodeProject)
            let workspace = folder.appendingPathComponent("scratch/xcode-workspace/Fixture.xcworkspace").path
            #expect(committed.arguments(for: build).prefix(2) == ["-workspace", workspace])
            #expect(!committed.arguments(for: build).contains("-disableAutomaticPackageResolution"))
            #expect(committed.resolvedInBuild.path == workspace + "/xcshareddata/swiftpm/Package.resolved")

            let fixing = Self.phase(app, in: folder, kind: .xcodeProject)
            #expect(fixing.arguments(for: build).prefix(2) == ["-project", folder.path + "/Fixture.xcodeproj"])
            #expect(fixing.resolvedInBuild == fixing.resolvedInBundle)

            try Self.write("{}", to: committed.resolvedInBundle)
            #expect(
                committed.committedResolved == committed.resolvedInBundle,
                "outside a repository a bundle's pins are its own",
            )
            #expect(committed.arguments(for: build).contains("-disableAutomaticPackageResolution"))
            #expect(!fixing.arguments(for: build).contains("-disableAutomaticPackageResolution"))
        }
    }

    static func write(_ text: String, to file: URL) throws {
        try FileManager.default.createDirectory(
            at: file.deletingLastPathComponent(),
            withIntermediateDirectories: true,
        )
        try text.write(to: file, atomically: true, encoding: .utf8)
    }

    /*
     Committed means git would list it. The pins in the bundle beside a spec are read only from a repository that
     does not ignore them, never from a folder with no repository, where that bundle is the last generation's output.
     A committed bundle's pins an ignore rule covers are a developer's own, and are not read either.
     */
    @Test func readsOnlyTheResolutionARepositoryCommits() throws {
        try Self.withFolder { folder in
            let generated = Self.phase([], in: folder, resolutionAllowed: false)
            let besideSpec = folder.appendingPathComponent(
                "Fixture.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved"
            )
            try Self.write("{}", to: besideSpec)
            #expect(generated.committedResolved == nil, "no repository")

            try FileManager.default.createDirectory(
                at: folder.appendingPathComponent(".git"),
                withIntermediateDirectories: true,
            )
            try Self.write("*.xcodeproj/\n", to: folder.appendingPathComponent(".gitignore"))
            #expect(generated.committedResolved == nil, "ignored")

            try Self.write(
                "*.xcodeproj/*\n!*.xcodeproj/project.xcworkspace/\n",
                to: folder.appendingPathComponent(".gitignore"),
            )
            #expect(generated.committedResolved?.path == besideSpec.path)

            let committed = Self.phase([], in: folder, resolutionAllowed: false, kind: .xcodeProject)
            #expect(committed.committedResolved?.path == besideSpec.path)
            try Self.write("Package.resolved\n", to: folder.appendingPathComponent(".gitignore"))
            #expect(committed.committedResolved == nil, "a developer's own pins")
        }
    }

    /*
     The pins a build starts from and keeps are inputs of the run's record (`RunInputs.pinsRead`), so a run that finds
     them as the last one left them writes neither: the kept copy and the workspace's keep their modification date and
     identity across a second unchanged run, and a pin that did change is still written.
     */
    @Test func unchangedPinsAreNeitherKeptNorRestoredAgain() throws {
        try Self.withFolder { folder in
            let app = [Self.target("App", "application", sdkRoot: "iphoneos")]
            let signature = { (file: URL) -> String in
                let values = try file.resourceValues(forKeys: [
                    .contentModificationDateKey, .attributeModificationDateKey, .fileResourceIdentifierKey,
                ])
                return "\(String(describing: values.contentModificationDate?.timeIntervalSinceReferenceDate)) "
                    + "\(String(describing: values.attributeModificationDate?.timeIntervalSinceReferenceDate)) "
                    + "\(String(describing: values.fileResourceIdentifier))"
            }
            let generated = Self.phase(app, in: folder)
            try Self.write("{\"pins\":[\"a\"]}", to: generated.resolvedInBundle)
            generated.keepResolved()
            let kept = try signature(generated.keptResolved)
            Thread.sleep(forTimeInterval: 0.01)
            generated.keepResolved()
            #expect(try signature(generated.keptResolved) == kept, "unchanged pins were kept again")
            try Self.write("{\"pins\":[\"b\"]}", to: generated.resolvedInBundle)
            generated.keepResolved()
            #expect(try Data(contentsOf: generated.keptResolved) == Data(contentsOf: generated.resolvedInBundle))

            let committed = Self.phase(app, in: folder, resolutionAllowed: false, kind: .xcodeProject)
            try Self.write("{}", to: committed.resolvedInBundle)
            committed.restoreResolved()
            let restored = try signature(committed.resolvedInBuild)
            Thread.sleep(forTimeInterval: 0.01)
            committed.restoreResolved()
            #expect(try signature(committed.resolvedInBuild) == restored, "unchanged pins were restored again")
        }
    }

    /* The workspace names the committed bundle by its absolute path, escaped for XML. */
    @Test func writesAWorkspaceNamingTheCommittedBundle() throws {
        try Self.withFolder { folder in
            let odd = folder.appendingPathComponent("R&D \"one\"", isDirectory: true)
            try FileManager.default.createDirectory(at: odd, withIntermediateDirectories: true)
            let phase = Self.phase([], in: odd, resolutionAllowed: false, kind: .xcodeProject)
            try phase.writeWorkspace()
            let contents = try String(
                contentsOf: phase.workspace.appendingPathComponent("contents.xcworkspacedata"),
                encoding: .utf8,
            )
            #expect(
                contents.contains("location = \"absolute:\(folder.path)/R&amp;D &quot;one&quot;/Fixture.xcodeproj\"")
            )
        }
    }

    /* The build directory of each built target, by its SDK: `Debug-iphoneos`, and plain `Debug` for macOS. */
    @Test func readsEachTargetsRecordsFromItsSdksConfiguration() throws {
        try Self.withFolder { folder in
            let phase = Self.phase(
                [
                    Self.target("App", "application", sdkRoot: "iphoneos"),
                    Self.target("Tool", "tool", sdkRoot: "macosx"),
                ],
                in: folder,
            )
            let intermediates = "scratch/xcode-build/Build/Intermediates.noindex/Fixture.build"
            for directory in ["Debug-iphoneos/App.build", "Debug/Tool.build", "Debug-iphoneos/Tool.build"] {
                try FileManager.default.createDirectory(
                    at: folder.appendingPathComponent("\(intermediates)/\(directory)"),
                    withIntermediateDirectories: true,
                )
            }
            let directories = phase.targetDirectories(builds: phase.buildPlan.builds)
            #expect(
                directories.map { "\($0.0):\($0.1.path.dropFirst(folder.path.count + intermediates.count + 2))" } == [
                    "App:Debug-iphoneos/App.build", "Tool:Debug/Tool.build",
                ]
            )
        }
    }

    static func result(_ output: String, exitCode: Int32 = 65) -> ProcessRunner.Result {
        ProcessRunner.Result(exitCode: exitCode, standardOutput: Data(output.utf8), standardError: "")
    }

    /*
     The failed build commands xcodebuild lists, or its own error with the lines under it, never only "it failed", and
     how it ended.
     */
    @Test func namesTheStepThatFailed() throws {
        try Self.withFolder { folder in
            let phase = Self.phase([], in: folder)
            let linked = Self.result(
                """
                ** BUILD FAILED **

                The following build commands failed:
                	Ld /dd/Build/Products/Debug-iphoneos/App.app/App normal (in target 'App' from project 'Fixture')
                	Building project Fixture with scheme App
                (2 failures)

                """
            )
            #expect(
                phase.failedStep(of: linked)
                    == "Ld /dd/Build/Products/Debug-iphoneos/App.app/App normal (in target 'App' from project 'Fixture') / Building project Fixture with scheme App; xcodebuild exited with status 65"
            )
            let scheme = Self.result(
                "xcodebuild: error: The project named \"Fixture\" does not contain a scheme named \"App\".\n"
            )
            #expect(
                phase.failedStep(of: scheme)
                    == "xcodebuild: error: The project named \"Fixture\" does not contain a scheme named \"App\".; xcodebuild exited with status 65"
            )
        }
    }

    /*
     A resolve that fails is said in xcodebuild's words. Under `--no-fix`, held to a resolution the repository
     commits, the words name that file, since the build was held to it.
     */
    @Test func aResolutionThatFailsIsNamed() throws {
        try Self.withFolder { folder in
            let stale = Self.result(
                """
                xcodebuild: error: Could not resolve package dependencies:
                  an out-of-date resolved file was detected at /scratch/Package.resolved, which is not allowed when automatic dependency resolution is disabled

                """,
                exitCode: 74,
            )
            let checking = Self.phase([], in: folder, resolutionAllowed: false, kind: .xcodeProject)
            let said =
                "xcodebuild: error: Could not resolve package dependencies: an out-of-date resolved file was detected at /scratch/Package.resolved, which is not allowed when automatic dependency resolution is disabled"
            let ended = "; xcodebuild exited with status 74"
            #expect(checking.failedStep(of: stale) == said + ended)
            try Self.write("{}", to: checking.resolvedInBundle)
            #expect(
                checking.failedStep(of: stale)
                    == "\(said) (under --no-fix the build is held to the resolution the repository commits, \(checking.resolvedInBundle.path), and a check never moves it)\(ended)"
            )
            #expect(Self.phase([], in: folder, kind: .xcodeProject).failedStep(of: stale) == said + ended)
        }
    }

    /*
     J-5w2pkw0's build, as Shackler's job ran it (#e0nbrqs): xcodebuild stopped 0.7s in, right after echoing the
     settings it was given, where a build of the fixture next prints `Resolve Package Graph`, and wrote only the
     simulator's lines to standard error. The record quoted the last line of its standard output and these four lines
     of standard error, byte for byte; the output above that last line is the echo every build of the fixture begins
     with (J-w70172q).
     */
    static let jobBuildOutput = """
        Command line invocation:
            /Applications/Xcode.app/Contents/Developer/usr/bin/xcodebuild -project /scratch/xcode/Fixture.xcodeproj -scheme App -destination generic/platform=iOS build

        Build settings from command line:
            CODE_SIGNING_ALLOWED = NO
            ENABLE_USER_SCRIPT_SANDBOXING = YES
            OTHER_SWIFT_FLAGS = $(inherited) -disable-sandbox

        """

    static let jobBuildErrors =
        [
            #"2026-12-07 14:25:25.829 xcodebuild[42888:171318937] Error Domain=com.apple.CoreSimulator.SimError Code=400 "Unable to determine SimDeviceSet for subscriptions, set_path=/var/empty/Library/Developer/CoreSimulator/Devices" UserInfo={NSLocalizedDescription=Unable to determine SimDeviceSet for subscriptions, set_path=/var/empty/Library/Developer/CoreSimulator/Devices, NSUnderlyingError=0x790774c5a0 {Error Domain=NSPOSIXErrorDomain Code=12 "Cannot allocate memory" UserInfo={NSLocalizedFailureReason=Allocation or initialization failed., NSLocalizedDescription=Failed to initialize simulator device set.}}}"#,
            #"2026-12-07 14:25:25.830 xcodebuild[42888:171318937]  IDESimulatorAvailability: startObservingSimulatorUpdates() FAILED to register SimDeviceSet observer"#,
            #"2026-12-07 14:25:25.831 xcodebuild[42888:171319005] Error Domain=com.apple.CoreSimulator.SimError Code=400 "Unable to determine SimDeviceSet for subscriptions, set_path=/var/empty/Library/Developer/CoreSimulator/Devices" UserInfo={NSLocalizedDescription=Unable to determine SimDeviceSet for subscriptions, set_path=/var/empty/Library/Developer/CoreSimulator/Devices, NSUnderlyingError=0x790774c0f0 {Error Domain=NSPOSIXErrorDomain Code=12 "Cannot allocate memory" UserInfo={NSLocalizedFailureReason=Allocation or initialization failed., NSLocalizedDescription=Failed to initialize simulator device set.}}}"#,
            #"2026-12-07 14:25:25.832 xcodebuild[42888:171319005]  iOSSimulator: [SimServiceContext defaultDeviceSetWithError:] returned nil (Error Domain=com.apple.CoreSimulator.SimError Code=400 "Failed to initialize simulator device set." UserInfo={NSLocalizedFailureReason=Failed to subscribe to notifications from CoreSimulatorService., NSLocalizedDescription=Failed to initialize simulator device set., NSUnderlyingError=0x790774c270 {Error Domain=com.apple.CoreSimulator.SimError Code=400 "Unable to determine SimDeviceSet for subscriptions, set_path=/var/empty/Library/Developer/CoreSimulator/Devices" UserInfo={NSLocalizedDescription=Unable to determine SimDeviceSet for subscriptions, set_path=/var/empty/Library/Developer/CoreSimulator/Devices, NSUnderlyingError=0x790774c0f0 {Error Domain=NSPOSIXErrorDomain Code=12 "Cannot allocate memory" UserInfo={NSLocalizedFailureReason=Allocation or initialization failed., NSLocalizedDescription=Failed to initialize simulator device set.}}}}}). Simulator device support disabled."#,
        ].joined(separator: "\n") + "\n"

    /*
     A build that printed no error says how xcodebuild ended, its exit status or the signal that ended it, and how far
     it got, and never quotes the simulator's lines in its place.
     */
    @Test func aBuildThatSaidNoErrorNamesHowItEndedAndHowFarItGot() {
        let reached =
            "its last output: Build settings from command line, its last line OTHER_SWIFT_FLAGS = $(inherited) -disable-sandbox"
        let exited = ProcessRunner.Result(
            exitCode: 1,
            standardOutput: Data(Self.jobBuildOutput.utf8),
            standardError: Self.jobBuildErrors,
            elapsedSeconds: 0.7,
        )
        #expect(
            XcodeTypesPhase.failedStep(of: exited, heldTo: nil)
                == "xcodebuild exited with status 1 after 0.7s and printed no error; \(reached)"
        )
        /* Foundation reports a signal's number as the exit code too. */
        let killed = ProcessRunner.Result(
            exitCode: 9,
            standardOutput: Data(Self.jobBuildOutput.utf8),
            standardError: Self.jobBuildErrors,
            terminatingSignal: 9,
            elapsedSeconds: 0.7,
        )
        #expect(
            XcodeTypesPhase.failedStep(of: killed, heldTo: nil)
                == "xcodebuild was ended by signal 9 (killed) after 0.7s and printed no error; \(reached)"
        )
        let crashed = ProcessRunner.Result(
            exitCode: 6,
            standardOutput: Data(),
            standardError: Self.jobBuildErrors + "Assertion failed: (graph != nil)\n",
            terminatingSignal: 6,
        )
        #expect(
            XcodeTypesPhase.failedStep(of: crashed, heldTo: nil)
                == "xcodebuild was ended by signal 6 (abort) and printed no error; it printed nothing on standard output; on standard error: Assertion failed: (graph != nil)"
        )
    }

    /*
     A build ended because it stood still says so and what it was waiting on, in place of the signal cohere sent it,
     which would read as one ended from outside.
     */
    @Test func aBuildThatStoodStillSaysWhatItWaitedOn() {
        let still = ProcessRunner.Result(
            exitCode: 15,
            standardOutput: Data("ClangStatCache clang-stat-cache MacOSX.sdk\n".utf8),
            standardError: "",
            terminatingSignal: 15,
            elapsedSeconds: 200,
            processIdentifier: 4242,
            stoodStill: Stillness(seconds: 180, waitingOn: ["clang-stat-cache (pid 4250)"]),
        )
        #expect(
            XcodeTypesPhase.failedStep(of: still, heldTo: nil)
                == "xcodebuild (pid 4242) stood still for 180.0s, with no processor time used, no disk read or written and nothing printed, so cohere ended it after 200.0s, while it waited on clang-stat-cache (pid 4250), and printed no error; its last output: ClangStatCache clang-stat-cache MacOSX.sdk"
        )
    }

    /*
     A run that recorded xcodebuild's pid names it, so the signal that ended it can be matched in the system log
     (J-pxnz33z). A result no run produced has no pid, and its words name none.
     */
    @Test func namesThePidOfAnXcodebuildThatFailedWhenTheRunRecordedOne() {
        let killed = ProcessRunner.Result(
            exitCode: 9,
            standardOutput: Data(),
            standardError: "",
            terminatingSignal: 9,
            elapsedSeconds: 0.7,
            processIdentifier: 4242,
        )
        #expect(XcodeTypesPhase.ending(of: killed) == "xcodebuild (pid 4242) was ended by signal 9 (killed) after 0.7s")
        let exited = ProcessRunner.Result(
            exitCode: 1,
            standardOutput: Data(),
            standardError: "",
            elapsedSeconds: 0.7,
            processIdentifier: 4242,
        )
        #expect(XcodeTypesPhase.ending(of: exited) == "xcodebuild (pid 4242) exited with status 1 after 0.7s")
        let unrecorded = ProcessRunner.Result(
            exitCode: 1,
            standardOutput: Data(),
            standardError: "",
            elapsedSeconds: 0.7,
        )
        #expect(XcodeTypesPhase.ending(of: unrecorded) == "xcodebuild exited with status 1 after 0.7s")
    }

    /*
     With no failed commands listed and no error of xcodebuild's own, its `error:` lines and failure lines are quoted,
     a few of them, and the simulator's lines never are, even one that holds `error:`.
     */
    @Test func quotesErrorsAndFailureLinesWithoutTheSimulatorsLines() {
        let archive = ProcessRunner.Result(
            exitCode: 65,
            standardOutput: Data(Self.jobBuildOutput.utf8),
            standardError: Self.jobBuildErrors + "\n** ARCHIVE FAILED **\n",
        )
        #expect(
            XcodeTypesPhase.failedStep(of: archive, heldTo: nil)
                == "** ARCHIVE FAILED **; xcodebuild exited with status 65"
        )
        let simulatorError = "2026-12-07 14:25:25.833 xcodebuild[42888:171319005]  iOSSimulator: error: no device set\n"
        let one = ProcessRunner.Result(
            exitCode: 65,
            standardOutput: Data("/src/File.swift:1:1: error: cannot find 'x' in scope\n\n** BUILD FAILED **\n".utf8),
            standardError: Self.jobBuildErrors + simulatorError,
        )
        #expect(
            XcodeTypesPhase.failedStep(of: one, heldTo: nil)
                == "/src/File.swift:1:1: error: cannot find 'x' in scope / ** BUILD FAILED **; xcodebuild exited with status 65"
        )
        let errors = (1...7).map { "/src/File\($0).swift:1:1: error: cannot find 'x\($0)' in scope" }
        let compiled = ProcessRunner.Result(
            exitCode: 65,
            standardOutput: Data((errors + ["", "** BUILD FAILED **", ""]).joined(separator: "\n").utf8),
            standardError: Self.jobBuildErrors + simulatorError,
            elapsedSeconds: 12.34,
        )
        #expect(
            XcodeTypesPhase.failedStep(of: compiled, heldTo: nil)
                == (errors.prefix(5) + ["** BUILD FAILED **"]).joined(separator: " / ")
                + "; xcodebuild exited with status 65 after 12.3s"
        )
    }

    /*
     A generated bundle is made afresh each run, so the pins a build wrote are kept in the scratch and put back into
     the next bundle. A bundle that has pins of its own keeps them, unless the repository commits pins, which replace
     whatever the bundle holds.
     */
    @Test func keepsAGeneratedBundlesPinsAcrossGeneration() throws {
        try Self.withFolder { folder in
            let phase = Self.phase([], in: folder)
            try FileManager.default.createDirectory(at: phase.scratchPath, withIntermediateDirectories: true)
            try FileManager.default.createDirectory(
                at: phase.resolvedInBundle.deletingLastPathComponent(),
                withIntermediateDirectories: true,
            )
            try "pins one".write(to: phase.resolvedInBundle, atomically: true, encoding: .utf8)
            phase.keepResolved()

            try FileManager.default.removeItem(at: phase.project.bundle)
            phase.restoreResolved()
            #expect(try String(contentsOf: phase.resolvedInBundle, encoding: .utf8) == "pins one")

            try "pins two".write(to: phase.resolvedInBundle, atomically: true, encoding: .utf8)
            phase.restoreResolved()
            #expect(try String(contentsOf: phase.resolvedInBundle, encoding: .utf8) == "pins two")

            try FileManager.default.createDirectory(
                at: folder.appendingPathComponent(".git"),
                withIntermediateDirectories: true,
            )
            try Self.write(
                "committed pins",
                to: folder.appendingPathComponent(
                    "Fixture.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved"
                ),
            )
            phase.restoreResolved()
            #expect(try String(contentsOf: phase.resolvedInBundle, encoding: .utf8) == "committed pins")
        }
    }

    /* The local packages a build's package state names, which reach beyond what the project file links; remote ones are not. */
    @Test func readsTheLocalPackagesABuildResolved() throws {
        try Self.withFolder { folder in
            let state = """
                {"object": {"dependencies": [
                  {"packageRef": {"identity": "labeltext", "kind": "fileSystem", "location": "/work/Libraries/LabelText"}},
                  {"packageRef": {"identity": "charts", "kind": "remoteSourceControl", "location": "https://github.com/example/charts"}}
                ]}, "version": 7}
                """
            try state.write(
                to: folder.appendingPathComponent("workspace-state.json"),
                atomically: true,
                encoding: .utf8,
            )
            #expect(try XcodeTypesPhase.localPackages(stateIn: folder).map(\.path) == ["/work/Libraries/LabelText"])
            #expect(try XcodeTypesPhase.localPackages(stateIn: folder.appendingPathComponent("absent")).isEmpty)
        }
    }

    /*
     Package state that is there and is not the shape this reads, or names a package of a kind not known here, is an
     error naming the file, never no packages. A phase over it keeps no snapshot of its build, so the next run builds
     again, says why in its words, and leaves the settings Xcode gave unkept; over a state it can read it keeps both
     and says nothing. No target here is built, so no xcodebuild runs. Red with any of it read as no packages: the
     snapshot is stored, and the next run reads its records over an edit to a package nobody named.
     */
    @Test(arguments: [
        "not a property list or JSON", "{}", #"{"object":{"dependencies":[{"package":"LabelText"}]}}"#,
        #"{"object":{"dependencies":[{"packageRef":{"kind":"onDisk","location":"/work/LabelText"}}]}}"#,
    ])
    func packageStateItCannotReadKeepsNoAnswer(state: String) throws {
        try Self.withFolder { folder in
            let phase = Self.phase([], in: folder)
            let file = phase.clonedPackages.appendingPathComponent("workspace-state.json")
            let settings = XcodeBuildSettings.storeFile(scratchPath: phase.scratchPath)
            func answered() throws -> String {
                _ = XcodeBuildSettings.read(
                    phase: phase,
                    definition: phase.project.definition,
                    targetLines: [:],
                    specification: nil,
                )
                return try phase.run().record.build
            }
            try Self.write(#"{"object":{"dependencies":[]},"version":7}"#, to: file)
            #expect(!(try answered().contains("workspace-state.json")))
            #expect(
                BuildInputSnapshot.stored(scratchPath: phase.derivedData) != nil,
                "the premise: a snapshot is kept",
            )
            #expect(FileManager.default.fileExists(atPath: settings.path), "the premise: the settings are kept")

            try FileManager.default.removeItem(at: settings)
            try Self.write(state, to: file)
            #expect(throws: XcodeTypesPhase.UnreadPackageState.self) {
                try XcodeTypesPhase.localPackages(stateIn: phase.clonedPackages)
            }
            let words = try answered()
            #expect(
                words.contains("\(file.path), which names the packages the last build read, could not be read"),
                "\(words)",
            )
            #expect(BuildInputSnapshot.stored(scratchPath: phase.derivedData) == nil)
            #expect(!FileManager.default.fileExists(atPath: settings.path))
        }
    }

    /*
     After a build, the empty folders xcodebuild made in a linked package are judged one by one (#8f8vy1n): its
     `.swiftpm/xcode` and `.swiftpm/configuration` stay, and so does `.swiftpm`, which holds them; any other empty
     folder it made there is removed, innermost first; and a folder older than the build is not this build's.
     */
    @Test func leavesOnlyTheFoldersXcodebuildMakesInALinkedPackage() throws {
        try Self.withFolder { folder in
            let olderPackage = folder.appendingPathComponent("Older", isDirectory: true)
            try FileManager.default.createDirectory(
                at: olderPackage.appendingPathComponent(".swiftpm/stale", isDirectory: true),
                withIntermediateDirectories: true,
            )
            /* Creation times are fine-grained, and the build must start after the older folder was made. */
            Thread.sleep(forTimeInterval: 0.01)
            let buildStart = Date()
            let package = folder.appendingPathComponent("Lib", isDirectory: true)
            for made in [".swiftpm/xcode", ".swiftpm/configuration", ".swiftpm/other/inner"] {
                try FileManager.default.createDirectory(
                    at: package.appendingPathComponent(made, isDirectory: true),
                    withIntermediateDirectories: true,
                )
            }

            XcodeTypesPhase.removeFoldersMade(in: [package, olderPackage], since: buildStart)

            func exists(_ path: String, in root: URL = package) -> Bool {
                IgnoreRules.isDirectory(root.appendingPathComponent(path))
            }
            #expect(
                exists(".swiftpm/xcode") && exists(".swiftpm/configuration"),
                "a folder a check leaves was removed",
            )
            #expect(!exists(".swiftpm/other"), "an empty folder of another name the build made was left")
            #expect(exists(".swiftpm/stale", in: olderPackage), "a folder older than the build was removed")
            #expect(XcodeTypesPhase.packagesHoldingFoldersLeft(in: [package, package]).map(\.path) == [package.path])
        }
    }

    /* A file in a folder xcodebuild makes is never the check's to delete, nor the folder holding it, whoever wrote it. */
    @Test func neverDeletesAFileInAPackagesSwiftpmFolder() throws {
        try Self.withFolder { folder in
            let buildStart = Date()
            let package = folder.appendingPathComponent("Lib", isDirectory: true)
            let planted = package.appendingPathComponent(".swiftpm/xcode/xcshareddata/Lib.xcscheme")
            let other = package.appendingPathComponent(".swiftpm/other/Kept.txt")
            for file in [planted, other] {
                try FileManager.default.createDirectory(
                    at: file.deletingLastPathComponent(),
                    withIntermediateDirectories: true,
                )
                try "<Scheme/>\n".write(to: file, atomically: true, encoding: .utf8)
            }

            XcodeTypesPhase.removeFoldersMade(in: [package], since: buildStart)

            #expect(try String(contentsOf: planted, encoding: .utf8) == "<Scheme/>\n")
            #expect(try String(contentsOf: other, encoding: .utf8) == "<Scheme/>\n")
        }
    }
}
