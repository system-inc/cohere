package release

import (
	"strings"
)

// launcherSource is the dispatcher script, with placeholders filled in by DispatcherLauncher.
//
// It is CommonJS rather than an ES module because a `bin` script has no package.json of its own to
// declare a type, and a `.js` file inside a package without `"type": "module"` is CommonJS. Writing
// it as ESM would work until someone added a type field, which is a trap rather than a design.
//
// Its dashes are spelled as escapes between the raw pieces, since a raw string cannot hold one, so the
// script ships the same bytes.
const launcherSource = `#!/usr/bin/env node
'use strict';

// The cohere launcher. It finds the binary for this platform and hands the process over to it.
//
// The one rule this file exists to hold: a missing binary exits non-zero naming the platform. It
// never falls through to a bare command name, never resolves a binary built for another platform,
// and never exits zero having run nothing. The gate cohere replaces printed a green checkmark over
// zero files for days because a resolver did exactly that, and an empty result is indistinguishable
// from a clean tree.
//
// The second rule: a binary that differs from the checksum this package was released with is never
// run. A CI that installs cohere executes it on every commit, which is a trust extended to us, so
// what it runs has to be what the release built.

const childProcess = require('node:child_process');
const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const platformPackagePrefix = '__PLATFORM_PACKAGE_PREFIX__';
const packageScope = '__PACKAGE_SCOPE__';
const overrideVariable = '__OVERRIDE_VARIABLE__';
const checksumsFileName = '__CHECKSUMS_FILE_NAME__';

// The prefix is the dispatcher's own name and a hyphen.
const dispatcherPackage = platformPackagePrefix.slice(0, -1);

// Node's process.arch and process.platform are already npm's spelling, which is the same spelling
// the platform packages publish under. No translation belongs here.
const platformPackage = platformPackagePrefix + process.platform + '-' + process.arch;
const binaryFileName = process.platform === 'win32' ? 'cohere.exe' : 'cohere';

function fail(message) {
    process.stderr.write('cohere: ' + message + '\n');
    process.exit(1);
}

// resolveOverride validates an explicitly requested binary.
//
// Every failure is fatal rather than a fallback. Someone who sets this has stated which binary they
// want to run, so quietly running a different one would hand them results they would read as their
// own build's. A stale export in a shell profile is exactly how that happens.
function resolveOverride(requested) {
    const resolved = path.resolve(requested);
    let information;
    try {
        information = fs.statSync(resolved);
    } catch {
        fail(overrideVariable + ' points at ' + resolved + ', and there is nothing there.');
    }
    if (information.isDirectory()) {
        fail(overrideVariable + ' points at ' + resolved + ', which is a directory rather than a binary.');
    }
    // An override that leads back to a launcher would run the launcher again with the same override, which
    // runs it again, in one process, until Node runs out of stack minutes later: a worktree's
    // node_modules/.bin/cohere did that to a commit gate. So the launcher itself, through any link, and any
    // script, which a cohere binary never is, are refused at once.
    let real = resolved;
    try {
        real = fs.realpathSync(resolved);
    } catch {
        // stat found it, so only a race could fail here, and the path as given is still the one to judge.
    }
    if (real === fs.realpathSync(__filename)) {
        fail(
            overrideVariable + ' points at ' + resolved + ', which is this cohere launcher, so it would run ' +
            'itself again rather than a build. Point it at a cohere binary you built, or unset it.',
        );
    }
    if (isScript(real)) {
        fail(
            overrideVariable + ' points at ' + resolved + ', which is a script rather than a cohere binary, ' +
            'such as an npm shim that runs a cohere launcher again. Point it at a cohere binary you built, or ' +
            'unset it.',
        );
    }
    if (!isProgram(real)) {
        fail(
            overrideVariable + ' points at ' + resolved + ', which is no program for this system, so nothing would ' +
            'be checked. Point it at a cohere binary you built, or unset it.',
        );
    }
    return resolved;
}

// isProgram says whether the file at path opens as a program for this system does: Mach-O on a Mac, one processor's or
// several's, and ELF on Linux. A file that is neither, an empty one above all, can't be left to the system to refuse:
// Linux's spawn hands it to a shell, which runs an empty file as a script that succeeds. Windows refuses it itself.
function isProgram(file) {
    const magics = { darwin: ['cffaedfe', 'cafebabe', 'cafebabf'], linux: ['7f454c46'] }[process.platform];
    if (magics === undefined) {
        return true;
    }
    const opening = Buffer.alloc(4);
    let descriptor;
    try {
        descriptor = fs.openSync(file, 'r');
        fs.readSync(descriptor, opening, 0, 4, 0);
        return magics.includes(opening.toString('hex'));
    } catch {
        // Unreadable: running it will say why, in the system's own words.
        return true;
    } finally {
        if (descriptor !== undefined) {
            fs.closeSync(descriptor);
        }
    }
}

// isScript says whether the file at path is a script rather than a native binary: one that opens with #!,
// or on Windows one whose extension a shell or Node runs.
function isScript(file) {
    if (process.platform === 'win32' && ['.cmd', '.bat', '.ps1', '.js', '.cjs', '.mjs'].includes(
        path.extname(file).toLowerCase(),
    )) {
        return true;
    }
    const opening = Buffer.alloc(2);
    let descriptor;
    try {
        descriptor = fs.openSync(file, 'r');
        return fs.readSync(descriptor, opening, 0, 2, 0) === 2 && opening.toString('latin1') === '#!';
    } catch {
        // Unreadable: running it will say why, in the binary's own failure.
        return false;
    } finally {
        if (descriptor !== undefined) {
            fs.closeSync(descriptor);
        }
    }
}

// resolvePlatformPackage asks the package manager where the platform package is.
//
// require.resolve is used rather than a walk up node_modules because it is the package manager's
// own answer: it understands pnpm's isolated store, npm's hoisting, and yarn's layouts without this
// file having to model any of them. The package.json is resolved rather than the package itself
// because the platform packages have no entry point ` + "\u2014" + ` they are a binary and a manifest.
function resolvePlatformPackage() {
    let manifestPath;
    try {
        manifestPath = require.resolve(platformPackage + '/package.json');
    } catch {
        return null;
    }
    return path.dirname(manifestPath);
}

// verifyPlatformPackage checks each file the platform package ships against the checksums this
// dispatcher was published with, and runs nothing when one differs.
//
// The dispatcher pins its platform packages to its own exact version, so its SHA256SUMS describe the
// only binaries it is ever installed beside. A binary that differs changed after the release built
// it: a corrupted download or cache, a mirror serving something else, or a compromised registry.
// Each is refused, naming the file, and none falls back to running the binary anyway.
//
// Hashing the binaries costs tens of milliseconds, which every run would pay, so a passing verdict is
// remembered in the user cache. It holds each file's device, inode, size, and modification and change
// times, beside the hash it was checked against, and is honored only when all of them still match. Any
// write to a file moves its change time, which no unprivileged process can set back, and a replaced file
// has a new inode, so a remembered verdict only ever describes the bytes it was reached on. The files are
// stat'ed before they are hashed, so a write landing during the hash leaves a verdict that no longer
// matches. This guards what reaches the machine, not against someone who can already write to
// node_modules: they could edit this file instead.
function verifyPlatformPackage(packageDirectory) {
    const checksumsPath = path.join(__dirname, '..', checksumsFileName);
    let checksums;
    try {
        checksums = fs.readFileSync(checksumsPath, 'utf8');
    } catch {
        fail(
            checksumsPath + ' is missing, so ' + platformPackage + ' cannot be checked against the release.\n' +
            '  The ' + dispatcherPackage + ' package is incomplete ` + "\u2014" + ` reinstall it.',
        );
    }

    // Lines name files from the directory holding the packages, as "cohere-darwin-arm64/bin/cohere":
    // the package name without its scope, which is how node_modules lays a scope out.
    const directoryName = platformPackage.slice(packageScope.length + 1);
    const expected = [];
    for (const line of checksums.split('\n')) {
        const match = /^([0-9a-f]{64}) {2}(.+)$/.exec(line);
        if (match !== null && match[2].startsWith(directoryName + '/')) {
            expected.push({ hash: match[1], file: path.join(packageDirectory, match[2].slice(directoryName.length + 1)) });
        }
    }
    if (expected.length === 0) {
        fail(
            checksumsPath + ' lists no binary for ' + platformPackage + ', so it cannot be checked against the release.\n' +
            '  Reinstall ' + dispatcherPackage + '.',
        );
    }

    const identities = expected.map((entry) => {
        let information;
        try {
            information = fs.statSync(entry.file, { bigint: true });
        } catch {
            fail(
                platformPackage + ' is installed but ' + entry.file + ', which the release shipped, is missing.\n' +
                '  The package is incomplete ` + "\u2014" + ` reinstall it.',
            );
        }
        return [entry.hash, information.dev, information.ino, information.size, information.mtimeNs, information.ctimeNs].join(' ');
    });
    const verdict = identities.join('\n');
    const verdictPath = rememberedVerdictPath(packageDirectory);
    if (verdictPath !== null && readQuietly(verdictPath) === verdict) {
        return;
    }

    for (const entry of expected) {
        let actual;
        try {
            actual = crypto.createHash('sha256').update(fs.readFileSync(entry.file)).digest('hex');
        } catch (error) {
            fail('could not read ' + entry.file + ' to check it against the release: ' + error.message);
        }
        if (actual !== entry.hash) {
            fail(
                entry.file + ' does not match the checksum ' + dispatcherPackage + ' was released with, so it was not run.\n' +
                '  expected ' + entry.hash + '\n' +
                '  found    ' + actual + '\n' +
                '  It changed after the release built it: a corrupted download or cache, or tampering.\n' +
                '  Reinstall ' + platformPackage + '. To run a build of your own on purpose, set ' + overrideVariable + '.',
            );
        }
    }

    if (verdictPath !== null) {
        rememberQuietly(verdictPath, verdict);
    }
}

// userCacheDirectory is the user cache directory Go's os.UserCacheDir names, or null when this machine has
// none.
function userCacheDirectory() {
    let cacheDirectory;
    try {
        if (process.platform === 'win32') {
            cacheDirectory = process.env.LOCALAPPDATA;
        } else if (process.platform === 'darwin') {
            cacheDirectory = path.join(os.homedir(), 'Library', 'Caches');
        } else {
            const configured = process.env.XDG_CACHE_HOME;
            cacheDirectory = configured && path.isAbsolute(configured) ? configured : path.join(os.homedir(), '.cache');
        }
    } catch {
        return null;
    }
    return cacheDirectory || null;
}

// rememberedVerdictPath is where a passing verdict for one installed package is kept, in the user cache,
// or null when this machine has none.
function rememberedVerdictPath(packageDirectory) {
    const cacheDirectory = userCacheDirectory();
    if (cacheDirectory === null) {
        return null;
    }
    const key = crypto.createHash('sha256').update(packageDirectory).digest('hex');
    return path.join(cacheDirectory, 'cohere', 'verified-binaries', key);
}

function readQuietly(file) {
    try {
        return fs.readFileSync(file, 'utf8');
    } catch {
        return null;
    }
}

// rememberQuietly keeps a verdict, written beside its place and renamed in, so two runs at once never
// read half of one. A cache that cannot be written costs the next run a hash and nothing else, so
// failures here are ignored: the binary was already checked.
function rememberQuietly(file, verdict) {
    const temporary = file + '.' + process.pid + '.tmp';
    try {
        fs.mkdirSync(path.dirname(file), { recursive: true });
        fs.writeFileSync(temporary, verdict);
        fs.renameSync(temporary, file);
    } catch {
        try {
            fs.unlinkSync(temporary);
        } catch {
            // Never written.
        }
    }
}

function resolveBinary() {
    // An override is not checked: whoever sets it has named the binary they mean to run, which is
    // usually one they built, and no release checksum describes it.
    const requested = (process.env[overrideVariable] || '').trim();
    if (requested) {
        return resolveOverride(requested);
    }

    const packageDirectory = resolvePlatformPackage();
    if (packageDirectory === null) {
        fail(
            'no binary for ' + process.platform + '/' + process.arch + '.\n' +
            '  ' + platformPackage + ' is not installed.\n' +
            '  If your package manager skipped optional dependencies, reinstall without that flag.\n' +
            '  To point at a local build instead, set ' + overrideVariable + '.',
        );
    }

    const candidate = path.join(packageDirectory, 'bin', binaryFileName);
    if (!fs.existsSync(candidate)) {
        // The package resolved but its binary is absent. This is a packaging failure rather than an
        // unsupported platform, and it is named separately so nobody goes hunting the wrong bug.
        fail(
            platformPackage + ' is installed but its binary is missing at ' + candidate + '.\n' +
            '  The package is incomplete ` + "\u2014" + ` reinstall it.',
        );
    }

    verifyPlatformPackage(packageDirectory);
    return candidate;
}

// The update notice: a global install says when a newer release is out, and never installs one.
//
// A project pins its cohere on purpose and moves it by a pull request, and CI, a pipe or a hook must never
// touch the network, so only a global install run at a terminal, with CI unset, says anything. The check
// itself never holds a run: at most once a day a detached child asks the registry for the latest release
// and records it, and the next run reads the record before it hands over to the binary, so a run's time
// and its exit code never depend on the registry. A registry that doesn't answer is asked again the next
// day, since the attempt is recorded before the child starts. updateCheckOptOut turns it off.
const updateCheckOptOut = 'COHERE_NO_UPDATE_CHECK';
const updateCheckInterval = 24 * 60 * 60 * 1000;

// globalPrefixes are where npm's global prefix may be when no .npmrc says otherwise: the prefix setting from
// the environment, else the directory holding Node's bin, and for Homebrew's Node, whose path resolves into
// its Cellar, the directory above the Cellar, which is Homebrew's prefix and npm's. A prefix only an .npmrc
// names reads as not global, which leaves the notice silent rather than wrong.
function globalPrefixes() {
    const configured = process.env.npm_config_prefix;
    if (configured) {
        return [path.resolve(configured)];
    }
    const prefixes = [path.dirname(path.dirname(process.execPath))];
    const cellar = process.execPath.lastIndexOf(path.sep + 'Cellar' + path.sep);
    if (cellar > 0) {
        prefixes.push(process.execPath.slice(0, cellar));
    }
    return prefixes;
}

// isGlobalInstall reports whether this launcher's package is the one npm installed globally.
function isGlobalInstall() {
    const packageDirectory = fs.realpathSync(path.join(__dirname, '..'));
    return globalPrefixes().some((prefix) => {
        const modules = process.platform === 'win32' ? path.join(prefix, 'node_modules') : path.join(prefix, 'lib', 'node_modules');
        try {
            return fs.realpathSync(path.join(modules, dispatcherPackage)) === packageDirectory;
        } catch {
            return false;
        }
    });
}

// releaseNumbers reads a release version's three numbers, or null for anything else, a prerelease included.
function releaseNumbers(version) {
    const match = /^(\d+)\.(\d+)\.(\d+)$/.exec(String(version));
    return match === null ? null : [Number(match[1]), Number(match[2]), Number(match[3])];
}

function isNewer(latest, current) {
    const latestNumbers = releaseNumbers(latest);
    const currentNumbers = releaseNumbers(current);
    if (latestNumbers === null || currentNumbers === null) {
        return false;
    }
    for (let index = 0; index < 3; index++) {
        if (latestNumbers[index] !== currentNumbers[index]) {
            return latestNumbers[index] > currentNumbers[index];
        }
    }
    return false;
}

// updateCheckSource is what the detached child runs: it asks the registry for the latest release and
// records it beside the time, and records nothing on any failure, so the attempt the launcher wrote stands.
const updateCheckSource = [
    "const fs = require('node:fs');",
    'const [recordPath, registry, name] = process.argv.slice(1);',
    "fetch(registry.replace(/\\/+$/, '') + '/' + name.replace('/', '%2F'), {",
    "    headers: { accept: 'application/vnd.npm.install-v1+json' },",
    '    signal: AbortSignal.timeout(15000),',
    '})',
    '    .then((response) => (response.ok ? response.json() : null))',
    '    .then((document) => {',
    "        const latest = document && document['dist-tags'] && document['dist-tags'].latest;",
    "        if (typeof latest !== 'string') {",
    '            return;',
    '        }',
    "        const temporary = recordPath + '.' + process.pid + '.tmp';",
    '        fs.writeFileSync(temporary, JSON.stringify({ checkedAt: Date.now(), latest }));',
    '        fs.renameSync(temporary, recordPath);',
    '    })',
    '    .catch(() => {});',
].join('\n');

// noticeUpdate prints the notice from the last check's record, and starts the next check when a day has
// passed since the last attempt. Every failure here is ignored, whatever it is, since the notice is a
// courtesy and never a gate: a record another tool left as anything at all still runs the binary.
function noticeUpdate() {
    try {
        noticeUpdateFromRecord();
    } catch {
        // The notice is left out, and the binary runs.
    }
}

function noticeUpdateFromRecord() {
    if (process.env[updateCheckOptOut] || process.env.CI || process.env[overrideVariable]) {
        return;
    }
    if (!process.stdout.isTTY || !process.stderr.isTTY || !isGlobalInstall()) {
        return;
    }
    const cacheRoot = userCacheDirectory();
    if (cacheRoot === null) {
        return;
    }
    const recordPath = path.join(cacheRoot, 'cohere', 'update-check.json');
    let record = {};
    try {
        const parsed = JSON.parse(fs.readFileSync(recordPath, 'utf8'));
        // Only a plain object is a record: JSON as valid as null, a number or a list is someone else's.
        if (parsed !== null && typeof parsed === 'object' && !Array.isArray(parsed)) {
            record = parsed;
        }
    } catch {
        // No check yet, or one written by something else: start afresh.
    }

    let current = null;
    try {
        current = JSON.parse(fs.readFileSync(path.join(__dirname, '..', 'package.json'), 'utf8')).version;
    } catch {
        // A dispatcher without its manifest names no version to compare, so it says nothing.
    }
    if (current !== null && isNewer(record.latest, current)) {
        process.stderr.write(
            'cohere: ' + record.latest + ' is out, and this is ' + current + '. Update with: npm install -g ' +
            dispatcherPackage + '\n',
        );
    }

    if (typeof record.checkedAt === 'number' && Date.now() - record.checkedAt < updateCheckInterval) {
        return;
    }
    try {
        rememberQuietly(recordPath, JSON.stringify({ checkedAt: Date.now(), latest: record.latest }));
        const registry = process.env.npm_config_registry || 'https://registry.npmjs.org';
        childProcess
            .spawn(process.execPath, ['-e', updateCheckSource, recordPath, registry, dispatcherPackage], {
                detached: true,
                stdio: 'ignore',
                windowsHide: true,
            })
            .unref();
    } catch {
        // A check that couldn't start is tried again tomorrow.
    }
}

// waitIsRequested says whether the environment asks the launcher to stay until cohere has finished everything, its
// cache write included, rather than return when the verdict is out. CI always waits: a job that ends while its
// cache is still being written can lose the write to the runner tearing down.
function waitIsRequested() {
    const wait = process.env.COHERE_WAIT;
    return process.env.CI === 'true' || Boolean(wait && wait !== '0' && wait !== 'false');
}

// failToRun reports that the binary never started.
function failToRun(error) {
    fail('could not run ' + binary + ': ' + error.message);
}

// runUntilVerdict runs cohere as a child and exits with its exit code as soon as cohere writes it to the verdict
// descriptor, leaving the child to finish alone.
//
// After its report cohere still records the run and writes its cache, about a tenth of a run after an edit, which a
// caller has no reason to wait for. Every byte the caller reads comes from the child's own inherited stdout and
// stderr, which cohere lets go of once it answers. A child that ends without a verdict, crashing or killed, answers
// with its own status, never a zero in its place.
//
// No signal is taken here. One that ends this process before the answer ends it as it would any program, so a script
// stops when its person interrupts it, and cohere stops too: it watches for this end of the descriptor to close, which
// comes however this process ends, a kill that can't be passed on included.
function runUntilVerdict() {
    let child;
    try {
        child = childProcess.spawn(binary, forwarded, {
            stdio: ['inherit', 'inherit', 'inherit', 'pipe'],
            env: { ...process.env, COHERE_VERDICT_FD: '3' },
        });
    } catch (error) {
        failToRun(error);
    }
    child.on('error', failToRun);
    // A child that never started may have no streams, and its error above is the answer.
    const verdict = child.stdio && child.stdio[3];
    if (verdict) {
        verdict.on('data', (bytes) => process.exit(bytes[0]));
        // A descriptor that can't be read gave no verdict, so the child's own status answers.
        verdict.on('error', () => {});
    }
    // 'close' rather than 'exit', since it comes only once the verdict's descriptor has been read to its end.
    child.on('close', exitAsChild);
}

// exitAsChild ends this process with the status the child ended with.
//
// A process killed by a signal reports a null status. Exiting zero there would report success for a run that was
// terminated, so the conventional 128 + signal encoding is used instead, which is what a shell reports of it. This
// is the case the obvious implementation gets wrong, because null is falsy and reads as "fine".
function exitAsChild(status, signalName) {
    if (status !== null) {
        process.exit(status);
    }
    const signalNumber = os.constants.signals[signalName] || 0;
    process.exit(signalNumber ? 128 + signalNumber : 1);
}

// runWhole runs cohere to its end. Where the platform allows it, cohere replaces this process, so the binary
// inherits the terminal directly and its exit status is the one the caller sees, with no layer in between able to
// lose it. Losing a non-zero exit is how a gate goes quietly green, which is the failure this whole tool exists to
// make impossible.
function runWhole() {
    // Nobody listens for a verdict here, so a descriptor the variable named before this ran is not this run's, and
    // cohere would stop as soon as its other end closed.
    delete process.env.COHERE_VERDICT_FD;
    if (process.platform !== 'win32' && typeof process.execve === 'function') {
        try {
            process.execve(binary, [binary, ...forwarded], process.env);
        } catch {
            // Older Node, or a platform that will not execve. The spawn below is the real path.
        }
    }

    const result = childProcess.spawnSync(binary, forwarded, { stdio: 'inherit' });
    if (result.error) {
        failToRun(result.error);
    }
    exitAsChild(result.status, result.signal);
}

const binary = resolveBinary();
noticeUpdate();
const forwarded = process.argv.slice(2);

// On Windows cohere has no descriptor to answer on, so the launcher always waits there. It does as the first process
// of a container too: Linux gives that one no signal it doesn't handle, so docker stop would wait for its limit and
// then kill it, and the container ends with it, which leaves cohere nothing to finish afterward.
if (process.platform === 'win32' || process.pid === 1 || waitIsRequested()) {
    runWhole();
} else {
    runUntilVerdict();
}
`

// DispatcherLauncher returns the Node script published as the `cohere` command.
//
// The launcher is Node rather than Go, which is a deliberate reversal of the obvious design. A Go
// dispatcher would have to be cross-compiled per platform, which makes it a seventh platform
// package rather than one package everyone installs, and the whole point of the dispatcher package
// is that a consumer runs one `pnpm add -D @system-inc/cohere` and gets the right binary. Node is
// already present by construction (this is an npm install), and `require.resolve` asks the package
// manager where a package actually is, which is more reliable than any filesystem walk: it
// understands pnpm's isolated store, npm's hoisting, and yarn's layouts without having to model any
// of them.
//
// The script embeds here rather than living as a checked-in `.js` file so that the platform names,
// the package prefix, and the binary names have exactly one definition. A launcher whose idea of the
// package name drifted from the manifest's would resolve nothing on every machine, and that failure
// looks identical to an unsupported platform.
func DispatcherLauncher() string {
	replacements := []string{
		"__PLATFORM_PACKAGE_PREFIX__", PlatformPackagePrefix,
		"__PACKAGE_SCOPE__", PackageScope,
		"__OVERRIDE_VARIABLE__", BinaryOverrideVariable,
		"__CHECKSUMS_FILE_NAME__", ChecksumsFileName,
	}
	return strings.NewReplacer(replacements...).Replace(launcherSource)
}
