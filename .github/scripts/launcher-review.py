# The cases launcher-review.sh runs over an installed cohere. Prints one PASS or FAIL line per case with the numbers
# seen, CONTROL lines for what shows a case can fail, and INFO lines for measurements that judge nothing.
#
#     python3 launcher-review.py <base directory> <node> <platform>
#
# Every signal goes to a process this file started itself, through the Popen that started it. A case that needs cohere
# signalled rather than its launcher starts cohere directly and plays the launcher, holding the verdict's other end.
import ctypes
import hashlib
import os
import random
import re
import shutil
import signal
import socket
import statistics
import subprocess
import sys
import threading
import time
import traceback

BASE = os.path.realpath(sys.argv[1])
NODE = sys.argv[2]
PLATFORM = sys.argv[3]
WINDOWS = sys.platform == "win32"
LINUX = sys.platform.startswith("linux")
SCOPE = os.path.join(BASE, "node_modules", "@system-inc")
LAUNCHER = os.path.join(SCOPE, "cohere", "bin", "cohere")
BINARY = os.path.join(SCOPE, "cohere-" + PLATFORM, "bin", "cohere.exe" if WINDOWS else "cohere")
HOME = os.path.join(BASE, "home")
PROJECTS = os.path.join(BASE, "projects")
LOGS = os.path.join(BASE, "logs")
for made in (HOME, PROJECTS, LOGS):
    os.makedirs(made, exist_ok=True)

EARLY = {}
WAIT = {"COHERE_WAIT": "1"}
# The launcher npm serves today, from before the change, put beside the one under review.
SERVED = {"REVIEW_SERVED_LAUNCHER": "1"}
DISPATCH = {"REVIEW_DISPATCH": "1"}
ALL_THREE = (("early", EARLY), ("waited", WAIT), ("the launcher npm serves today", SERVED))
FEWER = 2 if sys.platform == "darwin" else 1


def launcher_for(extra):
    return LAUNCHER + "-served" if extra and "REVIEW_SERVED_LAUNCHER" in extra else LAUNCHER


def command_for(extra):
    if extra and "REVIEW_DISPATCH" in extra:
        return [os.path.join(SCOPE, "cohere-dispatch")]
    return [NODE, launcher_for(extra)]


totals = {"PASS": 0, "FAIL": 0}
counter = [0]


def say(kind, name, numbers=""):
    if kind in totals:
        totals[kind] += 1
    print(f"{kind} {name}" + (f": {numbers}" if numbers else ""), flush=True)


def judge(name, held, numbers=""):
    say("PASS" if held else "FAIL", name, numbers)


def environment(extra=None):
    clean = {
        key: value
        for key, value in os.environ.items()
        if key not in ("CI", "XDG_CACHE_HOME", "NODE_OPTIONS") and not key.startswith("COHERE_")
    }
    clean["HOME"] = HOME
    clean["GOTOOLCHAIN"] = "local"
    clean.update(extra or {})
    if extra and "REVIEW_DISPATCH" in extra:
        clean["COHERE_BINARY"] = BINARY
    return clean


def write(path, text):
    # In place, never a rename, since that is the write a cache is likeliest to miss.
    with open(path, "w", newline="\n", encoding="utf-8") as file:
        file.write(text)


def read(path):
    with open(path, encoding="utf-8", errors="replace") as file:
        return file.read()


def project(name, files=1, body=None, rules="'no-debugger': 'error'"):
    root = os.path.join(PROJECTS, name)
    os.makedirs(root)
    write(os.path.join(root, "tsconfig.json"),
          '{\n    "compilerOptions": {\n        "target": "ES2022",\n        "module": "esnext",\n'
          '        "moduleResolution": "bundler",\n        "strict": true,\n        "noEmit": true\n    },\n'
          '    "include": ["*.ts"]\n}\n')
    write(os.path.join(root, "Cohere.ts"),
          "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n"
          "export default {\n    rules: { " + rules + " },\n} satisfies CohereConfigurationInterface;\n")
    write(os.path.join(root, ".gitignore"), ".cache/\n")
    for index in range(files):
        write(os.path.join(root, f"File{index:05}.ts"), (body or clean_body)(index))
    return root


def clean_body(index):
    lines = []
    if index:
        lines += [f"import {{ value{index - 1:05} }} from './File{index - 1:05}';", ""]
    lines.append(f"export const value{index:05} = {index}" + (f" + value{index - 1:05} * 0;" if index % 40 else ";")
                 if index and index % 40 else f"export const value{index:05} = {index};")
    if index and index % 40 == 0:
        lines = [f"export const value{index:05} = {index};"]
    for number in range(6):
        lines += ["", f"export function add{index:05}n{number}(left: number, right: number): number {{",
                  "    return left + right;", "}"]
    return "\n".join(lines) + "\n"


def edited_body(value):
    return f"export function edited(): number {{\n    return {value};\n}}\n"


def noisy_body(index):
    lines = []
    for number in range(20):
        lines += [f"export function stop{index:05}n{number:02}() {{", "    debugger;", "}", ""]
    return "\n".join(lines[:-1]) + "\n"


def fixable_body(index):
    # no-inferrable-types is on by default and its fix removes the annotation.
    return f"export const kept{index:05}: number = {index};\n"


def run(arguments, root, extra=None, **options):
    """Runs the launcher to its return, its output through files so nothing waits on a pipe."""
    counter[0] += 1
    out_path = os.path.join(LOGS, f"{counter[0]}.out")
    err_path = os.path.join(LOGS, f"{counter[0]}.err")
    with open(out_path, "wb") as out, open(err_path, "wb") as err:
        started = time.monotonic()
        code = subprocess.call(command_for(extra) + arguments, cwd=root, env=environment(extra), stdout=out, stderr=err,
                               stdin=options.get("stdin", subprocess.DEVNULL))
        took = time.monotonic() - started
    return code, read(out_path), read(err_path), took


class Started:
    """A launcher still running, and the cohere it started."""

    def __init__(self, arguments, root, extra=None):
        counter[0] += 1
        self.out_path = os.path.join(LOGS, f"{counter[0]}.out")
        self.err_path = os.path.join(LOGS, f"{counter[0]}.err")
        with open(self.out_path, "wb") as out, open(self.err_path, "wb") as err:
            self.process = subprocess.Popen(command_for(extra) + arguments, cwd=root, env=environment(extra), stdout=out,
                                            stderr=err, stdin=subprocess.DEVNULL)
        self.cohere = None

    def find_cohere(self, limit=10):
        deadline = time.monotonic() + limit
        while time.monotonic() < deadline and self.process.poll() is None:
            for entry in processes():
                if entry["parent"] == self.process.pid:
                    self.cohere = entry["pid"]
                    return self.cohere
        return None


def processes():
    """Every live cohere of this install, by the installed binary's own path."""
    found = []
    if WINDOWS:
        listing = subprocess.run(["tasklist", "/FI", "IMAGENAME eq cohere.exe", "/FO", "CSV", "/NH"],
                                 capture_output=True, text=True).stdout
        for line in listing.splitlines():
            fields = [field.strip('"') for field in line.split('","')]
            if fields[0].strip('"').lower() == "cohere.exe":
                found.append({"pid": int(fields[1]), "parent": 0, "rss": 0, "state": "?"})
        return found
    listing = subprocess.run(["ps", "-axo", "pid=,ppid=,rss=,stat=,command="], capture_output=True, text=True).stdout
    for line in listing.splitlines():
        fields = line.split(None, 4)
        if len(fields) == 5 and fields[4].startswith(BINARY) and not fields[3].startswith("Z"):
            found.append({"pid": int(fields[0]), "parent": int(fields[1]), "rss": int(fields[2]), "state": fields[3]})
    return found


def lives(pid):
    """Whether pid is still the installed cohere, asked as cheaply as the system allows."""
    if LINUX:
        try:
            return os.readlink(f"/proc/{pid}/exe") == BINARY and read(f"/proc/{pid}/stat").rsplit(")", 1)[1].split()[0] != "Z"
        except OSError:
            return False
    if sys.platform == "darwin":
        path = ctypes.create_string_buffer(4096)
        return ctypes.CDLL("/usr/lib/libproc.dylib").proc_pidpath(pid, path, 4096) > 0 and path.value.decode() == BINARY
    return any(entry["pid"] == pid for entry in processes())


def settle(limit=60):
    """Waits until no cohere of this install is left, and says how long that took, or None past limit."""
    started = time.monotonic()
    while processes():
        if time.monotonic() - started > limit:
            return None
        time.sleep(0.005)
    return time.monotonic() - started


def comparable(text, root):
    text = text.replace(root, "ROOT").replace(root.replace("\\", "/"), "ROOT")
    text = re.sub(r"\d+(\.\d+)?(ms|s|µs| GB)\b", "D", text)
    text = re.sub(r"\d{2}:\d{2}:\d{2}", "T", text)
    return "\n".join(line for line in text.splitlines() if not re.match(r" *(total|memory:) ", line))


def cached_whole(text):
    return "replayed the run at" in text


# 1. A failing run with much output into a slow pipe.
def slow_reader(root, extra):
    process = subprocess.Popen(command_for({}) + ["--no-fix"], cwd=root, env=environment(extra), stdin=subprocess.DEVNULL,
                               stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    pieces = []
    while True:
        piece = os.read(process.stdout.fileno(), 4096)
        if not piece:
            break
        pieces.append(piece)
        time.sleep(0.0005)
    ended = time.monotonic()
    code = process.wait()
    return code, b"".join(pieces).decode("utf-8", "replace"), time.monotonic() - ended


def case_output():
    files = 300 if WINDOWS else 1000
    results = {}
    for mode, extra in (("waited", WAIT), ("early", EARLY)):
        root = project(f"noisy-{mode}", files, noisy_body)
        for turn in ("cold", "again"):
            code, text, _ = slow_reader(root, extra)
            settle()
            results[mode, turn] = (code, comparable(text, root), len(text.encode()), text.count("no-debugger"))
    for turn in ("cold", "again"):
        waited, early = results["waited", turn], results["early", turn]
        same = waited[1] == early[1]
        ordered = sorted(waited[1].splitlines()) == sorted(early[1].splitlines())
        judge(f"1 a slow reader gets every byte, {turn}", same and early[0] == waited[0] == 1 and early[3] > 1000,
              f"early exit {early[0]}, {early[2]} bytes, {early[3]} no-debugger; waited exit {waited[0]}, {waited[2]} "
              f"bytes, {waited[3]}; same text {same}, same lines in any order {ordered}")
        if not same:
            for left, right in zip(waited[1].splitlines(), early[1].splitlines()):
                if left != right:
                    say("INFO", "1 the first line that differs", f"waited {left!r}, early {right!r}")
                    break
    lost = "\n".join(results["early", "cold"][1].splitlines()[:-1])
    judge("CONTROL 1 the comparison refuses one lost line", lost != results["waited", "cold"][1])


# 2. --fix is on disk before the launcher returns.
def snapshot(root):
    held = {}
    for name in sorted(os.listdir(root)):
        if name.endswith(".ts"):
            path = os.path.join(root, name)
            with open(path, "rb") as file:
                held[name] = (hashlib.sha256(file.read()).hexdigest(), os.stat(path).st_mtime_ns)
    return held


def case_fix():
    files = 300 if WINDOWS else 1500
    for mode, extra in (("early", EARLY), ("waited", WAIT)):
        root = project(f"fixable-{mode}", files, fixable_body)
        before = snapshot(root)
        code, out, err, _ = run(["--fix"], root, extra)
        alive = len(processes()) if mode == "early" else 0
        at_return = snapshot(root)
        left = sum(": number" in read(os.path.join(root, name)) for name in at_return)
        settle()
        later = snapshot(root)
        changed = sum(before[name] != at_return[name] for name in before)
        judge(f"2 every fix is on disk at the return, {mode}", at_return == later and left == 0 and changed >= files,
              f"exit {code}, {changed} of {files} files rewritten at the return, {left} left unfixed, "
              f"{sum(at_return[name] != later[name] for name in later)} moved after it, {alive} cohere alive at the return")
        if code != 0:
            say("INFO", f"2 the {mode} fix said", (out + err)[-300:])
        code, _, _, _ = run(["--no-fix"], root, extra)
        judge(f"2 a check started at once after the fix, {mode}", code == 0, f"exit {code}")
        settle()
    fresh = project("fixable-control", 3, fixable_body)
    left = sum(": number" in read(os.path.join(fresh, name)) for name in snapshot(fresh))
    code, _, _, _ = run(["--no-fix"], fresh)
    judge("CONTROL 2 unfixed files are seen as unfixed", left == 3 and code == 1, f"{left} of 3, exit {code}")
    settle()


# 3. Ends before the answer.
def cold_time():
    run(["--no-fix"], project("cold-time-first", 3000))
    settle()
    root = project("cold-time", 3000)
    _, _, _, took = run(["--no-fix"], root)
    settle()
    say("INFO", "a cold run of 3,000 files", f"{took:.2f} s to its return")
    return took


# 3. Ends after the answer.
def dirty(root, index, mark):
    path = os.path.join(root, f"File{index:05}.ts")
    write(path, clean_body(index) + f"// {mark}\n")


def at_terminal(command, root, extra, act, limit=40):
    """Runs command as the leader of a new pseudo-terminal, calling act(text, write) as output arrives."""
    import pty
    import select
    pid, descriptor = pty.fork()
    if pid == 0:
        os.chdir(root)
        os.execvpe(command[0], command, environment(extra))
    text, exited, status, ended = b"", None, None, None
    started = time.monotonic()
    while time.monotonic() - started < limit:
        ready, _, _ = select.select([descriptor], [], [], 0.002)
        if ready:
            try:
                piece = os.read(descriptor, 65536)
            except OSError:
                piece = b""
            if not piece:
                ended = time.monotonic()
                break
            text += piece
        if exited is None:
            done, result = os.waitpid(pid, os.WNOHANG)
            if done:
                exited, status = time.monotonic(), result
        act(text.decode(errors="replace"), lambda keys: os.write(descriptor, keys))
    until = time.monotonic() + 10
    while status is None and time.monotonic() < until:
        done, result = os.waitpid(pid, os.WNOHANG)
        if done:
            exited, status = time.monotonic(), result
        time.sleep(0.005)
    if status is None:
        if pid <= 1:
            raise RuntimeError(f"no program to end: {pid}")
        say("INFO", "a program at a terminal outlived its limit", str(command)[-80:])
        os.kill(pid, signal.SIGKILL)  # signal: own-child
        _, status = os.waitpid(pid, 0)
        exited = time.monotonic()
    os.close(descriptor)
    held = None if ended is None else ended - exited
    return text.decode(errors="replace"), status, held


# 4. What stays behind.
class Sampler:
    def __enter__(self):
        self.most, self.most_rss, self.samples, self.on = 0, 0, 0, True
        self.thread = threading.Thread(target=self.watch)
        self.thread.start()
        return self

    def watch(self):
        while self.on:
            live = processes()
            self.samples += 1
            self.most = max(self.most, len(live))
            self.most_rss = max(self.most_rss, sum(entry["rss"] for entry in live))
            time.sleep(0.01)

    def __exit__(self, *_):
        self.on = False
        self.thread.join()


def case_left_behind():
    for mode, extra in (("early", EARLY), ("waited", WAIT)):
        root = project(f"ten-{mode}", 3000)
        run(["--no-fix"], root, extra)
        settle()
        wrong, at_return = 0, []
        with Sampler() as sampler:
            for turn in range(10):
                broken = turn % 2 == 0
                write(os.path.join(root, "Edited.ts"),
                      edited_body("'12'" if broken else "1234"))
                code, _, _, _ = run(["--no-fix"], root, extra)
                live = processes()
                at_return.append(len(live))
                wrong += code != (1 if broken else 0)
            last = processes()
            gone = settle()
        judge(f"4 ten runs as fast as they go, {mode}", wrong == 0 and gone is not None and sampler.most <= 3,
              f"{wrong} wrong exits; alive at each return {at_return}; at most {sampler.most} at once holding "
              f"{sampler.most_rss / 1024:.0f} MB over {sampler.samples} samples; after the last return "
              f"{len(last)} alive with {sum(entry['rss'] for entry in last) / 1024:.0f} MB, all gone in "
              f"{'never' if gone is None else f'{gone * 1000:.0f} ms'}")
    times = {}
    root = project("timed", 3000)
    run(["--no-fix"], root)
    settle()
    for turn in range(9):
        for mode, extra in (("early", EARLY), ("waited", WAIT)):
            dirty(root, 11, f"timed {mode} {turn}")
            time.sleep(0.03)
            _, _, _, took = run(["--no-fix"], root, extra)
            times.setdefault(mode, []).append(took)
            left = settle()
            if mode == "early":
                times.setdefault("left", []).append(left)
    say("INFO", "4 after one edit in 3,000 files, medians of 9",
        f"early {statistics.median(times['early']) * 1000:.0f} ms, waited {statistics.median(times['waited']) * 1000:.0f} "
        f"ms, cohere gone {statistics.median(times['left']) * 1000:.0f} ms after the return, at most "
        f"{max(times['left']) * 1000:.0f}")


def why(code, want, out, err):
    if code != want:
        say("INFO", f"exit {code}, wanted {want}", repr((out + err)[-400:]))


def case_stale():
    """An edit of the same size, in place, in the moment the last run is still writing its cache."""
    root = project("stale", 1200)
    path = os.path.join(root, "Edited.ts")
    texts = {0: edited_body("1234"), 1: edited_body("'12'")}
    write(path, texts[0])
    code, out, err, _ = run(["--no-fix"], root)
    why(code, 0, out, err)
    random.seed(7)
    wrong, alive, turns, cohere = [], 0, 40 if WINDOWS else 120 // FEWER, None
    for turn in range(turns):
        want = (turn + 1) % 2
        time.sleep(random.choice([0, 0, 0, 0.001, 0.002, 0.005, 0.01, 0.02, 0.04, 0.08]))
        write(path, texts[want])
        alive += cohere is not None and lives(cohere)
        if WINDOWS:
            code, out, _, _ = run(["--no-fix"], root)
        else:
            started = Started(["--no-fix"], root)
            cohere = started.find_cohere()
            code = started.process.wait()
            out = read(started.out_path)
        if code != want or (want == 1) != ("TS2322" in out):
            wrong.append((turn, want, code))
    settle()
    judge("4 an edit while the last run still writes is never answered from the cache", not wrong,
          f"{len(wrong)} wrong of {turns} {wrong[:5]}, the last cohere still alive at {alive} of the edits")
    code, _, _, _ = run(["--no-fix"], root)
    judge("CONTROL 4 a run with no edit gives the last answer, not the next one", code == want, f"exit {code}")
    settle()


# 5. The whole run waited for, and the cache folder taken away.
def case_waited():
    root = project("waited", 3000)
    cache = os.path.join(root, ".cache", "cohere")
    for turn, (name, extra) in enumerate((("CI=true", {"CI": "true"}), ("COHERE_WAIT=1", WAIT), ("neither", EARLY),
                                          ("CI=1", {"CI": "1"}), ("CI=True", {"CI": "True"}))):
        dirty(root, 13, f"waited {turn}")
        time.sleep(0.03)
        code, _, err, _ = run(["--no-fix"], root, extra)
        alive = len(processes())
        os.rename(cache, os.path.join(root, ".cache", f"away-{turn}"))
        settle()
        time.sleep(0.3)
        back = os.path.exists(cache)
        numbers = f"exit {code}, {alive} cohere alive at the return, the folder came back {back}, stderr {err!r}"
        if name in ("CI=true", "COHERE_WAIT=1") or WINDOWS:
            judge(f"5 {name} returns with everything finished", code == 0 and alive == 0 and not back and not err, numbers)
        elif name == "neither":
            judge("CONTROL 5 a run that isn't waited for is seen still working", alive > 0, numbers)
        else:
            say("INFO", f"5 {name}", numbers)
        next_code, _, next_err, _ = run(["--no-fix"], root, extra)
        judge(f"5 the run after the folder went, {name}", next_code == 0 and not next_err,
              f"exit {next_code}, stderr {next_err!r}")
        settle()


def case_removed():
    root = project("removed", 1200)
    path = os.path.join(root, "Edited.ts")
    texts = {0: edited_body("1234"), 1: edited_body("'12'")}
    wrong, said, back, turns = [], [], 0, 24
    random.seed(3)
    for turn in range(turns):
        want = turn % 2
        write(path, texts[want])
        code, _, err, _ = run(["--no-fix"], root)
        time.sleep(random.choice([0, 0, 0.003, 0.01, 0.02]))
        cache = os.path.join(root, ".cache", "cohere")
        if os.path.isdir(cache):
            os.rename(cache, os.path.join(root, ".cache", f"away-{turn}"))
        if turn % 3 == 0:
            settle()
        back += os.path.isdir(cache)
        again, _, err_again, _ = run(["--no-fix", "--verbose"], root)
        said += [line for line in (err + err_again).splitlines() if "note" in line or "warn" in line or "cohere:" in line]
        if code != want or again != want:
            wrong.append((turn, want, code, again))
        settle()
    judge("5 the cache folder taken away at the return does no harm", not wrong,
          f"{len(wrong)} wrong of {turns} {wrong[:5]}, the folder was back {back} times, said {sorted(set(said))[:4]}")


# 6. Windows, and the same small runs everywhere.
def case_small():
    texts = {"clean": ("export const clean = 1;\n", 0), "finding": ("export function stop() {\n    debugger;\n}\n", 1),
             "type error": ("export const broken: number = 'text';\n", 1)}
    for name, (text, want) in texts.items():
        said = {}
        for mode, extra in (("early", EARLY), ("waited", WAIT), ("CI", {"CI": "true"})):
            root = project(f"small-{name.replace(' ', '-')}-{mode}", 1, lambda _: text)
            code, out, err, _ = run(["--no-fix"], root, extra)
            alive = len(processes())
            said[mode] = (code, comparable(out + err, root))
            if WINDOWS:
                judge(f"6 Windows waits, {name}, {mode}", alive == 0 and code == want, f"exit {code}, {alive} alive")
            settle()
        judge(f"6 {name}: early, waited and CI agree", len(set(said.values())) == 1 and said["early"][0] == want,
              f"exits {[held[0] for held in said.values()]}, {len(said['early'][1])} characters")
    script = "console.log('fd=' + process.env.COHERE_VERDICT_FD); process.exit(3)"
    for mode, extra in (("early", EARLY), ("waited", WAIT)):
        code, out, _, _ = run(["-e", script], BASE, {**extra, "COHERE_BINARY": NODE})
        want = "fd=undefined" if WINDOWS or mode == "waited" else "fd=3"
        judge(f"6 what the child is handed, {mode}", code == 3 and out.strip() == want, f"exit {code}, {out.strip()}")
    code, _, _, _ = run(["-e", "process.abort()"], BASE, {"COHERE_BINARY": NODE})
    judge("6 a child that aborts is never 0", code != 0, f"exit {code}")


# Extras.
def case_closed_output():
    root = project("closed", 1000, noisy_body)
    codes = {}
    for mode, extra in (("early", EARLY), ("waited", WAIT)):
        for turn in ("cold", "replayed"):
            line = f'"{NODE}" "{LAUNCHER}" --no-fix 2>err.txt | head -1 > /dev/null; echo "${{PIPESTATUS[0]}}"'
            done = subprocess.run(["bash", "-c", line], cwd=root, env=environment(extra), capture_output=True, text=True,
                                  timeout=120)
            codes[mode, turn] = done.stdout.strip()
            settle()
            say("INFO", f"x head -1, {mode}, {turn}", f"exit {done.stdout.strip()}, stderr {read(os.path.join(root, 'err.txt'))[-200:]!r}")
    judge("x stdout closed early is never 0", all(code != "0" for code in codes.values()), str(codes))
    clean = project("closed-clean", 1)
    for shape in (">&-", "2>&-", "<&-", "> /dev/full" if LINUX else ">&-"):
        seen = {}
        for mode, extra in (("early", EARLY), ("waited", WAIT)):
            done = subprocess.run(["bash", "-c", f'"{NODE}" "{LAUNCHER}" --no-fix {shape}'], cwd=clean,
                                  env=environment(extra), capture_output=True, text=True, timeout=60)
            seen[mode] = done.returncode
            settle()
        judge(f"x a clean run with {shape}", seen["early"] == seen["waited"], str(seen))


def case_stdin():
    root = project("stdin", 2, fixable_body)
    seen = {}
    for mode, extra in (("early", EARLY), ("waited", WAIT)):
        done = subprocess.run(command_for({}) + ["--fix", "--stdin-filepath", "File00001.ts"], cwd=root, env=environment(extra),
                              input=fixable_body(1), capture_output=True, text=True, timeout=60)
        seen[mode] = (done.returncode, done.stdout, done.stderr)
        settle()
    judge("x a file's text through stdin", seen["early"] == seen["waited"] and "kept00001 = 1;" in seen["early"][1],
          f"exit {seen['early'][0]}, {seen['early'][1][:90]!r}")


def case_descriptor():
    root = project("descriptor", 1)
    line = f'"{NODE}" "{LAUNCHER}" --no-fix > out.txt 2>&1 3>three.txt 9>nine.txt; echo "$? $(wc -c < three.txt) $(wc -c < nine.txt)"'
    for name, extra in (("3 open", {}), ("3 open and COHERE_VERDICT_FD=3", {"COHERE_VERDICT_FD": "3"}),
                        ("COHERE_VERDICT_FD=9", {"COHERE_VERDICT_FD": "9"}), ("COHERE_VERDICT_FD=1", {"COHERE_VERDICT_FD": "1"}),
                        ("COHERE_VERDICT_FD=3 waited", {"COHERE_VERDICT_FD": "3", **WAIT})):
        done = subprocess.run(["bash", "-c", line], cwd=root, env=environment(extra), capture_output=True, text=True)
        settle()
        judge(f"x a caller with {name}", done.stdout.split() == ["0", "0", "0"], f"exit, bytes in 3 and 9: {done.stdout.strip()}")
    for name, extra in (("early", {}), ("waited", WAIT)):
        pipe = f'("{NODE}" "{LAUNCHER}" --no-fix 3>&1 > /dev/null 2>&1) | wc -c'
        done = subprocess.run(["bash", "-c", pipe], cwd=root, env=environment({"COHERE_VERDICT_FD": "3", **extra}),
                              capture_output=True, text=True)
        settle()
        judge(f"x a caller whose 3 is a pipe, COHERE_VERDICT_FD=3, {name}", done.stdout.strip() == "0",
              f"{done.stdout.strip()} bytes in the pipe")
    direct = subprocess.run(["bash", "-c", f'("{BINARY}" --no-fix 3>&1 > /dev/null 2>&1) | wc -c'], cwd=root,
                            env=environment({"COHERE_VERDICT_FD": "3"}), capture_output=True, text=True)
    settle()
    judge("CONTROL x cohere itself writes its byte to that pipe", direct.stdout.strip() == "1", direct.stdout.strip())


def case_nested():
    root = project("nested", 1, noisy_body)
    bash = shutil.which("bash")
    inner = f'COHERE_BINARY= "{NODE}" "{LAUNCHER}" --no-fix > inner.txt 2>&1; echo inner $?; exit 7'
    for mode, extra in (("early", {}), ("waited", WAIT)):
        code, out, err, _ = run(["-c", inner], root, {**extra, "COHERE_BINARY": bash})
        settle()
        judge(f"x a launcher inside a launcher, {mode}", code == 7 and "inner 1" in out, f"outer {code}, {out.strip()} {err.strip()}")


def captured_ends(arguments, root, extra):
    import select
    process = subprocess.Popen(command_for(extra) + arguments, cwd=root, env=environment(extra), stdin=subprocess.DEVNULL,
                               stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    open_ends = {process.stdout.fileno(): "stdout", process.stderr.fileno(): "stderr"}
    ends, exited = {}, None
    while open_ends or exited is None:
        ready, _, _ = select.select(list(open_ends), [], [], 0.0005)
        for descriptor in ready:
            if not os.read(descriptor, 65536):
                ends[open_ends.pop(descriptor)] = time.monotonic()
        if exited is None and process.poll() is not None:
            exited = time.monotonic()
    alive = len(processes())
    return {name: (ended - exited) * 1000 for name, ended in ends.items()}, alive


def case_captured():
    root = project("captured", 3000)
    run(["--no-fix"], root)
    settle()
    for name, arguments in (("a run with its cache", ["--no-fix"]), ("--no-cache", ["--no-fix", "--no-cache"])):
        lags, alive = [], 0
        for turn in range(5):
            dirty(root, 15, f"captured {turn} {name}")
            time.sleep(0.03)
            ends, still = captured_ends(arguments, root, EARLY)
            lags.append(max(ends.values()))
            alive += still
            settle()
        judge(f"x a caller that captures both streams isn't held, {name}", statistics.median(lags) < 15,
              f"the streams ended {', '.join(f'{lag:.0f}' for lag in lags)} ms after the launcher, cohere alive at {alive} of 5")


def case_terminal():
    lost = {}
    for mode, extra in (("early", EARLY), ("waited", WAIT)):
        root = project(f"terminal-{mode}", 3000)
        held, kept = [], 0
        for turn in range(10):
            dirty(root, 17, f"terminal {turn}")
            time.sleep(0.03)
            _, status, lag = at_terminal([NODE, LAUNCHER, "--no-fix", "--verbose"], root, extra, lambda *_: None)
            held.append(-1 if lag is None else lag * 1000)
            settle()
            text, _, _ = at_terminal([NODE, LAUNCHER, "--no-fix", "--verbose"], root, WAIT, lambda *_: None)
            kept += cached_whole(text)
            settle()
        lost[mode] = 10 - kept
        judge(f"x a run that owns its terminal keeps its cache when the terminal goes, {mode}", kept == 10, f"{kept} of 10 replayed whole")
        judge(f"x whoever reads the terminal isn't held, {mode}", statistics.median(held) < 15,
              f"the terminal ended {', '.join(f'{lag:.0f}' for lag in held)} ms after the launcher")


def case_container():
    if not LINUX or not shutil.which("docker"):
        say("INFO", "x a container whose first process reaps nothing", "left out here")
        return
    image = "node:24-slim"
    pulled = subprocess.run(["docker", "pull", "-q", image], capture_output=True, text=True)
    if pulled.returncode != 0:
        say("INFO", "x a container whose first process reaps nothing", "the image did not come: " + pulled.stderr[-200:])
        return
    for name, extra, init in (("early", [], []), ("waited", ["-e", "COHERE_WAIT=1"], []), ("early under --init", [], ["--init"])):
        root = project("container-" + name.replace(" ", "-"), 200)
        container = subprocess.run(["docker", "run", "-d", *init, "--user", f"{os.getuid()}:{os.getgid()}", "-v", f"{BASE}:{BASE}",
                                    image, "sleep", "600"], capture_output=True, text=True).stdout.strip()
        codes = []
        for turn in range(6):
            codes.append(subprocess.run(["docker", "exec", "-e", f"HOME={HOME}", *extra, "-w", root, container, "node", LAUNCHER, "--no-fix"],
                                        capture_output=True).returncode)
        time.sleep(2)
        states = subprocess.run(["docker", "exec", container, "sh", "-c", "cat /proc/[0-9]*/stat"], capture_output=True, text=True).stdout
        zombies = len(re.findall(r"\(cohere\) Z", states))
        subprocess.run(["docker", "stop", "-t", "1", container], capture_output=True)
        judge(f"x six runs in a container whose first process is sleep leave nothing, {name}", zombies == 0,
              f"exits {codes}, {zombies} dead cohere processes never reaped")


def case_together():
    """Four runs of one project at once, with an edit between each round."""
    root = project("together", 1200)
    path = os.path.join(root, "Edited.ts")
    wrong, rounds = [], 12
    for turn in range(rounds):
        want = turn % 2
        write(path, edited_body("'12'" if want else "1234"))
        together = [Started(["--no-fix"], root) for _ in range(4)]
        codes = [started.process.wait() for started in together]
        if codes != [want] * 4:
            wrong.append((turn, want, codes))
    left = len(processes())
    gone = settle()
    judge("x four runs at once agree", not wrong, f"{len(wrong)} wrong of {rounds} rounds {wrong[:3]}, {left} alive at the end, "
          f"gone {gone if gone is None else round(gone * 1000)} ms later")


def case_blocking():
    """Node sets a pipe it writes to non-blocking, and the flag belongs to every process that shares the pipe."""
    import fcntl
    root = project("blocking", 1)
    seen = {}
    for mode, extra in (("early", EARLY), ("waited", WAIT)):
        reader, writer = os.pipe()
        subprocess.call(command_for({}) + ["--no-fix"], cwd=root, env=environment(extra), stdin=subprocess.DEVNULL, stdout=writer,
                        stderr=subprocess.DEVNULL)
        seen[mode] = bool(fcntl.fcntl(writer, fcntl.F_GETFL) & os.O_NONBLOCK)
        os.close(reader)
        os.close(writer)
        settle()
    judge("x the caller's pipe is left blocking, early", not seen["early"], f"non-blocking afterward: {seen}")


def case_launcher_memory():
    root = project("memory", 3000)
    started = Started(["--no-fix"], root)
    started.find_cohere()
    time.sleep(0.2)
    held = subprocess.run(["ps", "-o", "rss=", "-p", str(started.process.pid)], capture_output=True, text=True).stdout.strip()
    started.process.wait()
    settle()
    say("INFO", "x the launcher's own memory while cohere runs", f"{int(held or 0) / 1024:.0f} MB")


# The second review: a run whose launcher is gone stops, a crash after the answer is said, and no run that somebody
# waits for is ever ended.
import glob
import json
from concurrent.futures import ThreadPoolExecutor

MAC = sys.platform == "darwin"
CRASHED = "cohere crashed after the last run had returned"
GO_TOOLS = ("go", "compile", "vet", "asm", "link", "buildid")


def strays():
    """Every live cohere of this install, cohere-go among them, and every tool of a go command."""
    listing = subprocess.run(["ps", "-axo", "pid=,ppid=,stat=,command="], capture_output=True, text=True).stdout
    found = []
    for line in listing.splitlines():
        fields = line.split(None, 3)
        if len(fields) < 4 or fields[2].startswith("Z"):
            continue
        name = os.path.basename(fields[3].split(" ", 1)[0])
        if fields[3].startswith(BINARY) or name in GO_TOOLS:
            found.append((name, fields[3][-60:]))
    return found


def settle_strays(limit=20):
    started = time.monotonic()
    while True:
        left = strays()
        if not left:
            return time.monotonic() - started, []
        if time.monotonic() - started > limit:
            return None, left
        time.sleep(0.01)


# Projects of three shapes, each with something for --fix to rewrite in every file.
def typescript_into(root, files):
    os.makedirs(root, exist_ok=True)
    made = project("seed-" + hashlib.sha256(root.encode()).hexdigest()[:12], files, fixable_body)
    for name in os.listdir(made):
        os.rename(os.path.join(made, name), os.path.join(root, name))
    os.rmdir(made)


def go_into(root, packages):
    os.makedirs(root, exist_ok=True)
    write(os.path.join(root, "go.mod"), "module example.com/review\n\ngo 1.27\n")
    for index in range(packages):
        directory = os.path.join(root, f"part{index:03}")
        os.makedirs(directory)
        lines = [f"// Package part{index:03} is one of many.", f"package part{index:03}", ""]
        for number in range(25):
            lines += [f"// Add{number} adds.", f"func  Add{number}( left int,right int ) int  {{", "return left+right", "}", ""]
        write(os.path.join(directory, "part.go"), "\n".join(lines))


SHAPES = {
    "TypeScript": lambda root: typescript_into(root, 1500),
    "Go": lambda root: go_into(root, 150),
    "several projects": lambda root: (typescript_into(os.path.join(root, "one"), 700),
                                      typescript_into(os.path.join(root, "two"), 700),
                                      go_into(os.path.join(root, "three"), 80)),
}


def busy_go_into(root, packages):
    """A module whose check compiles much of the standard library, given an empty build cache."""
    os.makedirs(root, exist_ok=True)
    write(os.path.join(root, "go.mod"), "module example.com/busy\n\ngo 1.27\n")
    for index in range(packages):
        directory = os.path.join(root, f"part{index:03}")
        os.makedirs(directory)
        write(os.path.join(directory, "part.go"),
              f"// Package part{index:03} is one of many.\npackage part{index:03}\n\nimport \"net/http\"\n\n"
              f"// Status says the status of a response.\nfunc Status(response *http.Response) int {{\n\treturn response.StatusCode\n}}\n")


SHAPES["a busy Go module"] = lambda root: busy_go_into(root, 30)
SHAPES["busy several projects"] = lambda root: (typescript_into(os.path.join(root, "one"), 300),
                                                busy_go_into(os.path.join(root, "two"), 30),
                                                busy_go_into(os.path.join(root, "three"), 30))


def shaped(name, shape):
    root = os.path.join(PROJECTS, name)
    os.makedirs(root)
    SHAPES[shape](root)
    write(os.path.join(root, ".gitignore"), ".cache/\n")
    return root


def files_of(root):
    for directory, names, held in os.walk(root):
        names[:] = [name for name in names if name != ".cache"]
        for name in held:
            yield os.path.join(directory, name)


def written_after(root, moment):
    late = 0
    for path in files_of(root):
        try:
            status = os.stat(path)
        except FileNotFoundError:
            continue
        late += max(status.st_mtime_ns, status.st_ctime_ns) > moment
    return late


SWEEP = []


def stop_trial(shape, mode, extra, number, moment, arguments=("--fix",), settings=None):
    root = shaped(f"stop-{len(SWEEP)}", shape)
    temporary = os.path.join(BASE, "temporary", str(len(SWEEP)))
    os.makedirs(temporary)
    SWEEP.append(root)
    with open(os.path.join(LOGS, f"sweep-{len(SWEEP)}.txt"), "wb") as out:
        process = subprocess.Popen(command_for(extra) + list(arguments), cwd=root, stdin=subprocess.DEVNULL, stdout=out,
                                   stderr=out, env=environment({**extra, "TMPDIR": temporary, **(settings or {})}))
        time.sleep(moment)
        if process.poll() is not None:
            settle_strays()
            return None
        process.send_signal(number)  # signal: own-child
        code = process.wait()
        moment_back = time.time_ns()
    before = strays()
    alive = len(before)
    gone, left = settle_strays(8)
    late = written_after(root, moment_back)
    return {
        "code": code, "alive": alive, "tools": sum(name in GO_TOOLS for name, _ in before), "gone": gone, "left": left, "late": late,
        "temporaries": sum(".cohere-" in os.path.basename(path) for path in files_of(root)),
        "finished": written_after(root, 0) > 0 and not any(": number" in read(path) or "func  Add" in read(path) for path in files_of(root)),
        "directories": len(glob.glob(os.path.join(temporary, "cohere-*"))), "root": root,
    }


def full_times():
    times = {}
    for shape in list(SHAPES)[:3]:
        for turn in range(2):
            root = shaped(f"full-{shape.replace(' ', '-')}-{turn}", shape)
            before = time.time_ns()
            code, out, err, took = run(["--fix"], root)
            settle_strays()
            changed = written_after(root, before)
        times[shape] = took
        say("INFO", f"a whole --fix of {shape}", f"{took:.2f} s, exit {code}, {changed} files written, ends {(out + err).strip()[-150:]!r}")
    return times


def case_stopped(times):
    fractions = [0.3, 0.65, 0.8] if MAC else [0.1, 0.25, 0.4, 0.55, 0.65, 0.75, 0.82, 0.9]
    fewer = [0.45, 0.8]
    kinds = [("the npm launcher", EARLY, ("SIGKILL", "SIGTERM", "SIGINT"), fractions)]
    if not MAC:
        kinds += [("cohere-dispatch", DISPATCH, ("SIGKILL", "SIGTERM"), fewer + [0.6])]
        kinds += [("the launcher npm serves today", SERVED, ("SIGKILL", "SIGTERM"), fewer)]
    for shape in list(SHAPES)[:3]:
        for mode, extra, names, moments in kinds:
            for name in names:
                if MAC and name == "SIGINT" and shape != "several projects":
                    continue
                seen = [stop_trial(shape, mode, extra, getattr(signal, name), times[shape] * moment) for moment in moments]
                seen = [one for one in seen if one is not None]
                if not seen:
                    say("INFO", f"stopped: {shape}, {name} to {mode}", "every run ended before the signal")
                    continue
                stuck = [one["left"] for one in seen if one["left"]]
                slowest = max((one["gone"] for one in seen if one["gone"] is not None), default=0)
                late = [one["late"] for one in seen]
                numbers = (f"{len(seen)} runs, wait status {sorted({one['code'] for one in seen})}, processes left at the return "
                           f"{[one['alive'] for one in seen]}, the last gone {slowest * 1000:.0f} ms after it at most, never gone "
                           f"{len(stuck)} {stuck[:1]}, files written after the return {late}, half-written files left "
                           f"{[one['temporaries'] for one in seen]}, temporary directories left {[one['directories'] for one in seen]}")
                name_said = f"stopped: {shape}, {name} to {mode}"
                if extra is SERVED:
                    say("INFO", name_said, numbers)
                else:
                    judge(name_said, not stuck and slowest < 2.5 and max(late) < 60
                          and all(one["code"] != 0 or one["finished"] for one in seen), numbers)
                if shape == "TypeScript" and extra is EARLY:
                    right = 0
                    for one in seen:
                        unfixed = sum(": number" in read(path) for path in files_of(one["root"]) if os.path.basename(path).startswith("File"))
                        code, _, _, _ = run(["--no-fix"], one["root"], WAIT)
                        right += code == (1 if unfixed else 0)
                    judge(f"stopped: the check after it is right, {name}", right == len(seen), f"{right} of {len(seen)}")


def empty_build_cache():
    made = os.path.join(BASE, "build-caches", str(time.monotonic_ns()))
    os.makedirs(made)
    return {"GOCACHE": made}


def case_busy():
    """Stopped while cohere-go has go commands and compilers running."""
    # cohere lists in process for the go it was built with alone, so this go is another patch.
    took = {}
    for turn in range(2):
        for shape in list(SHAPES)[3:]:
            root = shaped(f"busy-whole-{shape.replace(' ', '-')}-{turn}", shape)
            code, out, err, took[shape] = run(["--no-fix"], root, empty_build_cache())
            settle_strays()
    for shape in took:
        say("INFO", f"a whole --no-fix of {shape}", f"{took[shape]:.1f} s")
    say("INFO", "it ended", f"exit {code}, {(out + err).strip()[-200:]!r}")
    shapes = list(SHAPES)[4:] if MAC else list(SHAPES)[3:]
    seen_tools = False
    parts = (0.3, 0.6) if MAC else (0.15, 0.3, 0.45, 0.6, 0.8)
    kinds = [("the npm launcher", EARLY, ("SIGKILL", "SIGTERM", "SIGINT"))]
    if not MAC:
        kinds += [("cohere-dispatch", DISPATCH, ("SIGKILL", "SIGTERM")), ("the launcher npm serves today", SERVED, ("SIGKILL", "SIGTERM"))]
    for shape in shapes:
        for mode, extra, names in kinds:
            for name in names:
                seen = [stop_trial(shape, mode, extra, getattr(signal, name), took[shape] * part, ("--no-fix",), empty_build_cache()) for part in parts]
                seen = [one for one in seen if one is not None]
                stuck = [one["left"] for one in seen if one["left"]]
                seen_tools = seen_tools or any(one["tools"] for one in seen)
                gone = [round((one["gone"] or -1) * 1000) for one in seen]
                numbers = (f"{len(seen)} runs, wait status {sorted({one['code'] for one in seen})}, processes at the return "
                           f"{[one['alive'] for one in seen]}, go tools among them {[one['tools'] for one in seen]}, all gone after {gone} ms "
                           f"(-1 is never in 20 s), still there {stuck[:1]}, temporary directories left {[one['directories'] for one in seen]}")
                if extra is SERVED:
                    say("INFO", f"busy: {shape}, {name} to {mode}", numbers)
                else:
                    judge(f"busy: {shape}, {name} to {mode}", bool(seen) and not stuck and max(gone, default=0) < 2500, numbers)
    for shape in shapes:
        for mode, extra in (("early", EARLY),) if MAC else (("early", EARLY), ("waited", WAIT)):
            for how in ("ctrl-C", "timeout"):
                if how == "timeout" and not shutil.which("timeout"):
                    continue
                stuck, gone, most = [], [], []
                for turn in range(2 if MAC else 6):
                    root = shaped(f"busy-{how}-{mode}-{shape.replace(' ', '-')}-{turn}", shape)
                    settings = {**extra, **empty_build_cache()}
                    moment = took[shape] * (0.2 + 0.12 * turn)
                    if how == "ctrl-C":
                        state = {"seen": None, "sent": False}

                        def interrupt(_, keys):
                            state["seen"] = state["seen"] or time.monotonic()
                            if not state["sent"] and time.monotonic() - state["seen"] > moment:
                                state["sent"] = True
                                keys(b"\x03")

                        at_terminal(command_for(extra) + ["--no-fix"], root, settings, interrupt)
                    else:
                        subprocess.call(["timeout", "-s", "TERM", f"{moment:.2f}"] + command_for(extra) + ["--no-fix"], cwd=root,
                                        env=environment(settings), stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                    most.append(len(strays()))
                    ended, left = settle_strays()
                    gone.append(-1 if ended is None else round(ended * 1000))
                    stuck += left[:2]
                judge(f"busy: {how}, {shape}, {mode}", not stuck and max(gone) < 2500,
                      f"processes at the return {most}, all gone after {gone} ms (-1 is never in 20 s), still there {stuck[:2]}")
    judge("CONTROL busy: go tools are seen running", seen_tools)


def case_zero():
    """A stopped run that ends 0 has to be one that had finished: its output is the whole run's, word for word."""
    for shape in ("a busy Go module", "TypeScript"):
        arguments = ["--no-fix"] if shape == "a busy Go module" else ["--fix", "--verbose"]
        whole = shaped(f"zero-whole-{shape.replace(' ', '-')}", shape)
        for _ in range(2):
            wanted, out, err, took = run(["--no-fix"] if shape == "a busy Go module" else ["--fix"], whole, {**WAIT, **empty_build_cache()})
        settle_strays()
        say("INFO", f"zero: a whole run of {shape}", f"exit {wanted}, {took:.2f} s, {(out + err).strip()[-100:]!r}")
        first = shaped(f"zero-first-{shape.replace(' ', '-')}", shape)
        wanted, out, err, took = run(arguments[:1], first, {**WAIT, **empty_build_cache()})
        text = steady(out + err, first)
        for mode, extra in (("the npm launcher", EARLY), ("the npm launcher waiting", WAIT), ("cohere-dispatch", DISPATCH)):
            for name in ("SIGTERM", "SIGINT", "SIGKILL"):
                codes, unfinished = {}, []
                tries = 25
                for turn in range(tries):
                    root = shaped(f"zero-{len(SWEEP)}-{turn}-{mode.replace(' ', '-')}-{name}-{shape.replace(' ', '-')}", shape)
                    out_path = os.path.join(LOGS, "zero.txt")
                    with open(out_path, "wb") as out_file:
                        process = subprocess.Popen(command_for(extra) + arguments[:1], cwd=root, stdin=subprocess.DEVNULL, stdout=out_file,
                                                   stderr=out_file, env=environment({**extra, **empty_build_cache()}))
                        time.sleep(took * (0.3 + 0.75 * turn / tries))
                        process.send_signal(getattr(signal, name))  # signal: own-child
                        code = process.wait()
                    settle_strays()
                    codes[code] = codes.get(code, 0) + 1
                    if code == 0 and steady(read(out_path), root) != text:
                        unfinished.append((turn, read(out_path)[-200:]))
                judge(f"zero: {shape}, {name} to {mode}", not unfinished and len(codes) > 1,
                      f"wait statuses {codes}, zeros whose output isn't the whole run's {len(unfinished)} {unfinished[:1]}")


def steady(text, root):
    """comparable, with the lines in one order and the times gone, since files are reported as they finish."""
    text = re.sub(r"\d+(\.\d+)?s\b", "D", comparable(text, root))
    return sorted(text.splitlines())


def case_stopped_unlistened(times):
    """--profile drops the verdict descriptor unanswered, so nothing watches the launcher from there on."""
    for mode, extra in (("the npm launcher", EARLY), ("the launcher npm serves today", SERVED)):
        for name in ("SIGKILL", "SIGTERM"):
            one = stop_trial("TypeScript", mode, extra, getattr(signal, name), times["TypeScript"] * 0.55,
                             ("--fix", "--profile", os.path.join(BASE, "profile")))
            if one is None:
                say("INFO", f"stopped: --fix --profile, {name} to {mode}", "the run ended before the signal")
                continue
            judge(f"stopped: --fix --profile, {name} to {mode}", one["gone"] is not None and one["late"] < 60,
                  f"wait status {one['code']}, {one['alive']} left at the return, gone {one['gone'] or -1:.2f} s later, "
                  f"{one['late']} files written after the return")


def case_time_limit(times):
    """timeout signals its child and then its whole process group, so cohere hears it twice."""
    if not shutil.which("timeout"):
        return
    for mode, extra in (("early", EARLY), ("waited", WAIT)):
        for shape in ("Go", "several projects"):
            stuck, slowest, codes = [], 0, set()
            for turn, fraction in enumerate((0.3, 0.5, 0.7)):
                root = shaped(f"limit-{mode}-{shape.replace(' ', '-')}-{turn}", shape)
                codes.add(subprocess.call(["timeout", "-s", "TERM", f"{times[shape] * fraction:.2f}"] + command_for(extra) + ["--fix"],
                                          cwd=root, env=environment(extra), stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                                          stderr=subprocess.DEVNULL))
                gone, left = settle_strays()
                stuck += left
                slowest = max(slowest, gone or 0)
            judge(f"stopped: timeout around {shape}, {mode}", not stuck and slowest < 2.5 and 0 not in codes,
                  f"exits {codes}, the last process gone {slowest * 1000:.0f} ms after, never gone {stuck[:2]}")


def case_interrupted(times):
    modes = (("early", EARLY),) if MAC else ALL_THREE[:2] + (("cohere-dispatch", DISPATCH),)
    for shape in list(SHAPES)[:3]:
        for mode, extra in modes:
            went_on, stuck, slowest, late, sent = 0, [], 0, [], 0
            for turn, fraction in enumerate((0.35, 0.6) if MAC else (0.25, 0.45, 0.65)):
                root = shaped(f"interrupt-{mode.replace(' ', '-')}-{shape.replace(' ', '-')}-{turn}", shape)
                line = " ".join(f'"{part}"' for part in command_for(extra)) + ' --fix; echo "SCRIPT WENT ON AFTER $?"'
                state = {"seen": None, "sent": None}

                def interrupt(_, keys):
                    if state["seen"] is None:
                        state["seen"] = time.monotonic()
                    if state["sent"] is None and time.monotonic() - state["seen"] > times[shape] * fraction:
                        keys(b"\x03")
                        state["sent"] = time.time_ns()

                text, _, _ = at_terminal(["bash", "-c", line], root, extra, interrupt)
                if state["sent"] is None:
                    settle_strays()
                    continue
                back = time.time_ns()
                gone, left = settle_strays(8)
                sent += 1
                trace(f"ctrl-C, {shape}, {mode}, at {fraction}: went on {'SCRIPT WENT ON' in text}, gone {gone}, still there {left[:2]}")
                went_on += "SCRIPT WENT ON" in text
                stuck += left
                slowest = max(slowest, gone or 0)
                late.append(written_after(root, back))
            numbers = (f"{sent} runs interrupted, the script went on {went_on} times, the last process gone {slowest * 1000:.0f} ms "
                       f"after the terminal ended, never gone {stuck[:2]}, files written after {late}")
            judge(f"ctrl-C in a script, {shape}, {mode}", sent > 0 and went_on == 0 and not stuck and slowest < 2.5, numbers)


# cohere started by this file, which holds the other end of its verdict descriptor as a launcher does.
class Direct:
    def __init__(self, arguments, root, extra=None, pipe=False):
        counter[0] += 1
        self.out_path = os.path.join(LOGS, f"{counter[0]}.out")
        self.err_path = os.path.join(LOGS, f"{counter[0]}.err")
        if pipe:
            self.ours, theirs = os.pipe()
        else:
            ours, other = socket.socketpair()
            self.ours, theirs = ours.detach(), other.detach()
        with open(self.out_path, "wb") as out, open(self.err_path, "wb") as err:
            self.process = subprocess.Popen([BINARY] + arguments, cwd=root, pass_fds=(theirs,), stdin=subprocess.DEVNULL,
                                            env=environment({"COHERE_VERDICT_FD": str(theirs), **(extra or {})}),
                                            stdout=out, stderr=err)
        os.close(theirs)

    def answer(self):
        byte = os.read(self.ours, 1)
        return byte[0] if byte else None

    def leave(self):
        os.close(self.ours)

    def signal_held(self, number):
        """Holds cohere the moment it has answered, so the signal reaches it before its work after the answer is done."""
        self.process.send_signal(signal.SIGSTOP)  # signal: own-child
        held = self.process.poll() is None
        self.process.send_signal(number)  # signal: own-child
        self.process.send_signal(signal.SIGCONT)  # signal: own-child
        return held


def case_listener(took):
    """The descriptor's other end, a socket and a pipe: left before the answer, after it, and never."""
    for pipe in (False, True):
        kind = "a pipe" if pipe else "a socket"
        root = project(f"listener-{'pipe' if pipe else 'socket'}", 1500)
        run(["--no-fix"], root)
        settle()
        waits, codes = [], set()
        for turn in range(6):
            dirty(root, 5, f"left before {turn}")
            direct = Direct(["--no-fix"], root, pipe=pipe)
            time.sleep(0.02 * turn)
            direct.leave()
            began = time.monotonic()
            codes.add(direct.process.wait(timeout=60))
            waits.append(time.monotonic() - began)
            trace(f"{kind} left {20 * turn} ms after the start: gone {waits[-1] * 1000:.0f} ms later, {direct.process.returncode}")
        judge(f"listener: {kind} left before the answer ends cohere", codes == {143} and max(waits) < 0.5,
              f"its exits {codes}, gone after {[round(wait * 1000) for wait in waits]} ms")
        kept, right, tries = 0, 0, 10 if MAC else 25
        for turn in range(tries):
            dirty(root, 5, f"left after {turn}")
            time.sleep(0.03)
            direct = Direct(["--no-fix", "--verbose"], root, pipe=pipe)
            code = direct.answer()
            direct.leave()
            own = direct.process.wait()
            right += code == 0 and own == 0
            _, out, err, _ = run(["--no-fix", "--verbose"], root)
            kept += cached_whole(out + err)
            settle()
        judge(f"listener: {kind} left after the answer lets cohere finish", kept == right == tries,
              f"{right} of {tries} answered 0 and ended 0, {kept} next runs replayed whole")


def case_after():
    root = project("after", 3000)
    run(["--no-fix"], root)
    settle()
    kept = os.path.join(root, ".cache", "cohere", "last-crash.txt")
    views = (("a plain run", ["--no-fix"]), ("--verbose", ["--no-fix", "--verbose"]), ("--json", ["--no-fix", "--json"]))
    for first, arguments in views if MAC else views * 5:
        dirty(root, 7, f"after a crash {first}")
        time.sleep(0.03)
        direct = Direct(["--no-fix"], root)
        code = direct.answer()
        held = direct.signal_held(signal.SIGABRT)
        direct.leave()
        ended = direct.process.wait()
        next_code, out, err, _ = run(arguments, root)
        settle()
        again_code, out2, err2, _ = run(arguments, root)
        settle()
        lines = [json.loads(line) for line in out.splitlines()] if first == "--json" else []
        whole = read(kept) if os.path.exists(kept) else ""
        judge(f"3 a crash after the answer is said once by {first}",
              held and code == 0 and next_code == 0 and again_code == 0 and CRASHED not in out
              and CRASHED not in out2 + err2 and (err.count(CRASHED) == 1 and "SIGABRT" in whole or "SIGABRT" in read(direct.err_path)),
              f"its caller's stderr had it {'SIGABRT' in read(direct.err_path)}, answer {code}, its own end {ended}, next {next_code} said it {err.count(CRASHED)} times, the one after "
              f"{again_code} said it {(out2 + err2).count(CRASHED)}, {len(lines)} JSON lines, {len(whole.splitlines())} lines "
              f"kept; {err.strip()[:210]!r}")
    for name in ("SIGKILL", "SIGTERM", "SIGINT", "SIGHUP"):
        whole = 0
        for turn in range(5):
            dirty(root, 7, f"after {name.lower()} {turn}")
            time.sleep(0.03)
            direct = Direct(["--no-fix", "--verbose"], root)
            direct.answer()
            direct.signal_held(getattr(signal, name))
            direct.leave()
            direct.process.wait()
            code, out, err, _ = run(["--no-fix", "--verbose"], root)
            whole += cached_whole(out + err) and code == 0
            settle()
        if name in ("SIGINT", "SIGHUP"):
            judge(f"3 {name} after the answer leaves the cache whole", whole == 5, f"{whole} of 5 next runs replayed whole")
        else:
            judge(f"CONTROL 3 {name} after the answer loses the cache", whole < 5, f"{whole} of 5 next runs replayed whole")
    small = project("collector-trace", 1)
    run(["--no-fix"], small, {"GODEBUG": "gctrace=1"})
    settle()
    dirty(small, 0, "again")
    _, out, err, _ = run(["--no-fix"], small)
    settle()
    judge("3 no crash is claimed where none was, after GODEBUG=gctrace=1", CRASHED not in out + err, repr((out + err)[:240]))


def case_many(count):
    """Many fast runs, eight at once: one that ended early would give another code or say less."""
    clean = project("many-clean", 1)
    found = project("many-finding", 1, noisy_body)
    wanted = (("--version", ["--version"], clean, 0, "platform:"), ("a clean project", ["--no-fix"], clean, 0, "\u2713"),
              ("a finding", ["--no-fix"], found, 1, "no-debugger"), ("nothing cached", ["--no-fix", "--no-cache"], found, 1, "no-debugger"))
    kinds = (("the npm launcher", EARLY),) + ((("cohere-dispatch", DISPATCH),) if not MAC else ())

    busy = shaped("many-several", "busy several projects")
    run(["--no-fix"], busy)
    settle_strays()
    several, out, err, _ = run(["--no-fix"], busy, WAIT)
    settle_strays()
    say("INFO", "many: several projects, waited for", f"exit {several}, {(out + err).strip()[-120:]!r}")
    wanted += (("several projects", ["--no-fix"], busy, several, "\u2713" if several == 0 else "\u2717"),)

    def once(arguments, root, extra):
        done = subprocess.run(command_for(extra) + arguments, cwd=root, env=environment(extra), stdin=subprocess.DEVNULL,
                              capture_output=True)
        return done.returncode, done.stdout.decode("utf-8", "replace"), done.stderr.decode("utf-8", "replace")

    for mode, extra in kinds:
        for name, arguments, root, code, says in wanted:
            with ThreadPoolExecutor(8) as pool:
                results = list(pool.map(lambda _: once(arguments, root, extra), range(count // 4 if root == busy else count)))
            settle()
            odd = [result for result in results if result[0] != code or says not in result[1] + result[2]
                   or (code == 1 and result[1].count("no-debugger") != results[0][1].count("no-debugger"))]
            sizes = {len(result[1]) for result in results}
            judge(f"many: {name} through {mode}", not odd, f"{len(odd)} odd of {len(results)}, output sizes {sorted(sizes)[:6]} {repr(odd[:1])[:260]}")


def case_preset():
    """COHERE_VERDICT_FD set by somebody else, naming a pipe that has already ended, for a caller still waiting."""
    root = project("preset", 1, noisy_body)
    ends = {"a pipe whose reader is gone": "exec 3> >(exit 0)", "a pipe whose writer is gone": "exec 3< <(exit 0)",
            "a pipe with a reader": "exec 3> >(cat > /dev/null)"}
    ways = {"cohere itself": (f'"{BINARY}"', {}), "the npm launcher": (f'"{NODE}" "{LAUNCHER}"', {}),
            "the npm launcher waiting": (f'"{NODE}" "{LAUNCHER}"', WAIT),
            "cohere-dispatch": (f'"{SCOPE}/cohere-dispatch"', {"COHERE_BINARY": BINARY}),
            "cohere-dispatch waiting": (f'"{SCOPE}/cohere-dispatch"', {"COHERE_BINARY": BINARY, **WAIT}),
            "cohere-dispatch --wait": (f'"{SCOPE}/cohere-dispatch" --wait', {"COHERE_BINARY": BINARY}),
            "cohere-dispatch under CI": (f'"{SCOPE}/cohere-dispatch"', {"COHERE_BINARY": BINARY, "CI": "true"})}
    for way, (command, extra) in ways.items():
        if "dispatch" in way and MAC:
            continue
        for end, line in ends.items():
            done = subprocess.run(["bash", "-c", f"{line}; sleep 0.2; {command} --no-fix"], cwd=root, capture_output=True, text=True,
                                  env=environment({"COHERE_VERDICT_FD": "3", **extra}), stdin=subprocess.DEVNULL, timeout=60)
            settle()
            judge(f"preset: {way}, 3 is {end}", done.returncode == 1 and "no-debugger" in done.stdout,
                  f"exit {done.returncode}, {len(done.stdout)} characters out, {done.stderr.strip()[:80]!r}")


def case_override():
    root = project("override", 1, noisy_body)
    with open(BINARY, "rb") as file:
        whole = file.read()
    other = whole[:18] + (b"\x3e\x00" if whole[18:20] == b"\xb7\x00" else b"\xb7\x00") + whole[20:]
    shapes = {"an empty file": b"", "a text file with no #!": b"true\n", "four right bytes and no more": whole[:4],
              "four right bytes and a script": whole[:4] + b"\ntrue\n", "the first 4 KB of cohere": whole[:4096],
              "the first half of cohere": whole[: len(whole) // 2]}
    if LINUX:
        shapes["another processor's program"] = other
    for number, (name, text) in enumerate(shapes.items()):
        path = os.path.join(root, f"override-{number}" + (".exe" if WINDOWS else ""))
        with open(path, "wb") as file:
            file.write(text)
        os.chmod(path, 0o755)
        for mode, extra in (("early", EARLY), ("waited", WAIT)):
            code, out, err, _ = run(["--no-fix"], root, {**extra, "COHERE_BINARY": path})
            judge(f"override: {name} is never 0, {mode}", code != 0, f"exit {code}, said {(out + err).strip()[-150:]!r}")
    code, _, _, _ = run(["--no-fix"], root, {"COHERE_BINARY": BINARY})
    judge("override: a real cohere still runs", code == 1, f"exit {code}")
    settle()


def case_first_process():
    """The launcher as a container's first process, whose unhandled signals the kernel drops."""
    if not LINUX or not shutil.which("docker") or not os.environ.get("REVIEW_CONTAINER"):
        return
    image = "node:24-slim"
    subprocess.run(["docker", "pull", "-q", image], capture_output=True)
    for mode, extra in ALL_THREE:
        for name in ("TERM", "INT"):
            root = project(f"first-{mode.replace(' ', '-')}-{name}", 3000)
            settings = [part for key, value in extra.items() if key.startswith("COHERE_") for part in ("-e", f"{key}={value}")]
            container = subprocess.run(["docker", "run", "-d", "--cpus", "0.2", "--user", f"{os.getuid()}:{os.getgid()}", "-e", f"HOME={HOME}",
                                        *settings, "-v", f"{BASE}:{BASE}", "-w", root, image, "node", launcher_for(extra), "--no-fix"],
                                       capture_output=True, text=True).stdout.strip()
            time.sleep(4)
            running = subprocess.run(["docker", "inspect", "-f", "{{.State.Running}}", container], capture_output=True, text=True).stdout.strip()
            began = time.monotonic()
            subprocess.run(["docker", "stop", "--signal", f"SIG{name}", "-t", "8", container], capture_output=True)
            took = time.monotonic() - began
            code = subprocess.run(["docker", "inspect", "-f", "{{.State.ExitCode}}", container], capture_output=True, text=True).stdout.strip()
            judge(f"container: docker stop with SIG{name} ends the launcher as first process, {mode}", running == "true" and took < 5,
                  f"running before it {running}, stopped after {took:.1f} s, exit {code} (137 is the kill after 8 s)")


# The last round: a container's first process, a profiled run stopped and let live, a preset descriptor, and the Mac.
import faulthandler
import gzip

LAST_ROUND_LIMIT = 13 * 60
STARTED_AT = time.monotonic()


def trace(text):
    print(f"     [{time.monotonic() - STARTED_AT:5.0f} s] {text}", flush=True)


def shorter_times():
    times = {}
    for shape in ("TypeScript", "several projects"):
        root = shaped(f"full-{shape.replace(' ', '-')}", shape)
        code, _, _, times[shape] = run(["--fix"], root)
        gone, left = settle_strays(8)
        trace(f"a whole --fix of {shape}: {times[shape]:.2f} s, exit {code}, nothing left after {gone} {left[:2]}")
    root = shaped("full-again", "TypeScript")
    _, _, _, times["TypeScript"] = run(["--fix"], root)
    settle_strays(8)
    trace(f"TypeScript again: {times['TypeScript']:.2f} s")
    return times


def case_stopped_again(times, arguments=("--fix",), label="--fix", served=False, shapes=("TypeScript", "several projects")):
    moments = (0.35, 0.65, 0.85) if MAC else (0.2, 0.4, 0.55, 0.7, 0.8, 0.9)
    kinds = [("the npm launcher", EARLY)] + ([] if MAC else [("cohere-dispatch", DISPATCH)]) + ([("npm's 0.2.1692", SERVED)] if served else [])
    for shape in shapes:
        for mode, extra in kinds:
            for name in ("SIGKILL", "SIGTERM"):
                seen = []
                for moment in moments:
                    one = stop_trial(shape, mode, extra, getattr(signal, name), times[shape] * moment, arguments)
                    if one is None:
                        trace(f"{label}, {shape}, {name} to {mode} at {moment}: it ended first")
                        continue
                    seen.append(one)
                    if MAC:
                        trace(f"{label}, {shape}, {name} to {mode} at {moment}: status {one['code']}, {one['alive']} left at the return, "
                              f"gone {one['gone']}, {one['late']} files after it, still there {one['left'][:2]}")
                late = [one["late"] for one in seen]
                gone = [-1 if one["gone"] is None else round(one["gone"] * 1000) for one in seen]
                numbers = (f"{len(seen)} runs, wait status {sorted({one['code'] for one in seen})}, files written after the return {late}, "
                           f"all gone after {gone} ms (-1 is never)")
                if extra is SERVED:
                    say("INFO", f"stopped {label}: {shape}, {name} to {mode}", numbers)
                else:
                    judge(f"stopped {label}: {shape}, {name} to {mode}", bool(seen) and max(late) < 60 and -1 not in gone and max(gone) < 2500
                          and all(one["code"] != 0 or one["finished"] for one in seen), numbers)


def whole_profile(path):
    """A profile is a gzip stream: cut short, it doesn't read to its end. go tool pprof then reads what it holds."""
    try:
        with gzip.open(path, "rb") as file:
            size = len(file.read())
    except (OSError, EOFError) as failure:
        return False, f"{type(failure).__name__}: {failure}"
    if shutil.which("go"):
        done = subprocess.run(["go", "tool", "pprof", "-top", "-nodecount=3", path], capture_output=True, text=True, env=environment())
        if done.returncode != 0 or "flat%" not in done.stdout:
            return False, "pprof refuses it: " + done.stderr[-120:]
    return True, f"{size} bytes"


def case_profiled():
    """A profiled run whose launcher lives: the right code, a whole profile the moment it returns, and nothing left."""
    clean, found = project("profiled-clean", 600), project("profiled-finding", 200, noisy_body)
    modes = [("the npm launcher", EARLY), ("waited", WAIT)] + ([] if MAC else [("cohere-dispatch", DISPATCH)])
    for mode, extra in modes:
        for name, root, want, says in (("clean", clean, 0, "\u2713"), ("findings", found, 1, "no-debugger")):
            seen, wrong = [], []
            for turn in range(3 if MAC else 8):
                path = os.path.join(BASE, f"profile-{mode.replace(' ', '-')}-{name}-{turn}")
                code, out, err, _ = run(["--no-fix", "--profile", path], root, extra)
                whole, detail = whole_profile(path)
                alive = len(processes())
                seen.append((code, detail, alive))
                if code != want or not whole or alive or says not in out + err:
                    wrong.append((turn, code, detail, alive, (out + err)[-80:]))
            judge(f"profiled: {name} through {mode}", not wrong, f"{len(seen)} runs, codes {[one[0] for one in seen]}, profiles "
                  f"{[one[1] for one in seen]}, wrong {wrong[:1]}")
            settle()
    # A Go project's work is its child's, which writes a profile of its own beside the run's.
    if not MAC:
        root = shaped("profiled-go", "Go")
        for mode, extra in modes:
            path = os.path.join(BASE, f"profile-go-{mode.replace(' ', '-')}.pprof")
            code, _, _, _ = run(["--no-fix", "--profile", path], root, extra)
            made = sorted(glob.glob(path[:-6] + "*"))
            read_back = [whole_profile(one) for one in made]
            judge(f"profiled: a Go project through {mode}", code == 1 and len(made) == 2 and all(one[0] for one in read_back),
                  f"exit {code}, {[os.path.basename(one) for one in made]} {read_back}")
            settle_strays(8)
    path = os.path.join(BASE, "profile-cut")
    with open(os.path.join(BASE, "profile-waited-clean-0"), "rb") as whole, open(path, "wb") as cut:
        contents = whole.read()
        cut.write(contents[: len(contents) // 2])
    judge("CONTROL profiled: half a profile is seen as cut short", not whole_profile(path)[0], whole_profile(path)[1])
    # The fix is written, and the profile whole, for a caller that reads both at once.
    for mode, extra in modes:
        root = shaped(f"profiled-fix-{mode.replace(' ', '-')}", "TypeScript")
        path = os.path.join(BASE, f"profile-fix-{mode.replace(' ', '-')}")
        code, _, _, _ = run(["--fix", "--profile", path], root, extra)
        left = sum(": number =" in read(one) for one in files_of(root) if one.endswith(".ts"))
        whole, detail = whole_profile(path)
        judge(f"profiled: --fix through {mode}", code == 0 and left == 0 and whole, f"exit {code}, {left} unfixed at the return, {detail}")
        settle_strays(8)


def case_open():
    """--open never answers either, and hands the files to an editor, here a script that writes down what it was given."""
    tools = os.path.join(BASE, "tools")
    os.makedirs(tools)
    record = os.path.join(BASE, "opened.txt")
    write(os.path.join(tools, "code"), f'#!/bin/sh\necho "$#" >> "{record}"\nsleep 0.3\n')
    os.chmod(os.path.join(tools, "code"), 0o755)
    settings = {"PATH": tools + os.pathsep + os.environ["PATH"]}
    root = project("open", 1, noisy_body)
    for mode, extra in (("the npm launcher", EARLY), ("waited", WAIT)):
        write(record, "")
        code, out, _, took = run(["--no-fix", "--open"], root, {**extra, **settings})
        alive = len(processes())
        judge(f"open: findings through {mode}", code == 1 and "no-debugger" in out and read(record).strip() == "2" and alive == 0,
              f"exit {code}, the editor was given {read(record).split()} arguments, {took:.2f} s, {alive} cohere left")
        settle()


def case_window():
    """An interrupt or a hangup in the instant after the answer."""
    root = project("window", 1500)
    run(["--no-fix", "--verbose"], root)
    settle()
    for name in ("SIGINT", "SIGHUP", "SIGTERM"):
        kept, held, tries = 0, 0, (8 if MAC else 60) if name != "SIGTERM" else 5
        for turn in range(tries):
            dirty(root, 7, f"window {name.lower()} {turn}")
            time.sleep(0.03)
            direct = Direct(["--no-fix", "--verbose"], root)
            direct.answer()
            held += direct.signal_held(getattr(signal, name))
            direct.leave()
            direct.process.wait(timeout=60)
            _, out, err, _ = run(["--no-fix", "--verbose"], root)
            kept += cached_whole(out + err)
            settle()
        if name == "SIGTERM":
            judge("CONTROL window: SIGTERM loses the cache", kept < tries, f"{kept} of {tries} replayed whole")
        else:
            judge(f"window: {name} right after the answer leaves the cache whole", kept == tries, f"{kept} of {tries} replayed whole, {held} held")


def container_run(image, root, extra, arguments, *options):
    settings = [part for key, value in extra.items() if key.startswith("COHERE_") for part in ("-e", f"{key}={value}")]
    return ["docker", "run", *options, "--user", f"{os.getuid()}:{os.getgid()}", "-e", f"HOME={HOME}", *settings, "-v", f"{BASE}:{BASE}",
            "-w", root, image, "node", launcher_for(extra), *arguments]


def case_containers():
    if not LINUX or not shutil.which("docker"):
        return
    for image in ("node:24-slim", "node:18-slim"):
        subprocess.run(["docker", "pull", "-q", image], capture_output=True)
        short = image.split("-")[0].replace(":", "-")
        for mode, extra in ALL_THREE:
            for name in ("TERM", "INT"):
                root = project(f"stopped-{short}-{mode.replace(' ', '-')}-{name}", 3000)
                container = subprocess.run(container_run(image, root, extra, ["--no-fix"], "-d", "--cpus", "0.2"), capture_output=True, text=True).stdout.strip()
                time.sleep(4)
                running = subprocess.run(["docker", "inspect", "-f", "{{.State.Running}}", container], capture_output=True, text=True).stdout.strip()
                began = time.monotonic()
                subprocess.run(["docker", "stop", "--signal", f"SIG{name}", "-t", "8", container], capture_output=True)
                took = time.monotonic() - began
                code = subprocess.run(["docker", "inspect", "-f", "{{.State.ExitCode}}", container], capture_output=True, text=True).stdout.strip()
                numbers = f"running before it {running}, stopped after {took:.1f} s, exit {code}"
                if mode == "early" and image.startswith("node:24"):
                    judge(f"container: docker stop with SIG{name}, {image}, {mode}", running == "true" and took < 5, numbers)
                else:
                    say("INFO", f"container: docker stop with SIG{name}, {image}, {mode}", numbers)
        # As a first process it still gives the whole report and the right code, and leaves a cache the next one replays.
        for name, body, want, says in (("clean", clean_body, 0, "\u2713"), ("findings", noisy_body, 1, "no-debugger")):
            root = project(f"first-{short}-{name}", 200, body)
            texts, codes = [], []
            for extra in (EARLY, WAIT, EARLY):
                done = subprocess.run(container_run(image, root, extra, ["--no-fix"], "--rm"), capture_output=True, text=True)
                texts.append(done.stdout.count(says))
                codes.append(done.returncode)
            replay = subprocess.run(container_run(image, root, EARLY, ["--no-fix", "--verbose"], "--rm"), capture_output=True, text=True)
            again = subprocess.run(container_run(image, root, EARLY, ["--no-fix", "--verbose"], "--rm"), capture_output=True, text=True)
            judge(f"container: {name} as the first process, {image}", codes == [want] * 3 and len(set(texts)) == 1 and texts[0] > 0
                  and replay.returncode == want and cached_whole(again.stdout + again.stderr),
                  f"exits {codes}, {says!r} said {texts} times, the --verbose run's second replayed whole {cached_whole(again.stdout + again.stderr)}")


def case_swift():
    """cohere-swift as the child, on a Mac alone. npm's own is beside this commit's cohere, which may refuse it."""
    def package(name):
        root = os.path.join(PROJECTS, name)
        os.makedirs(os.path.join(root, "Sources", "Review"))
        write(os.path.join(root, "Package.swift"), '// swift-tools-version: 6.0\nimport PackageDescription\n\nlet package = Package(\n    name: "Review",\n'
              '    targets: [\n        .target(name: "Review")\n    ]\n)\n')
        for index in range(20):
            write(os.path.join(root, "Sources", "Review", f"Part{index}.swift"),
                  f"/// Adds.\npublic func add{index}(left: Int, right: Int) -> Int {{\n    left + right\n}}\n")
        return root

    code, out, err, took = run(["--no-fix"], package("swift-whole"))
    say("INFO", "swift: a whole run", f"exit {code}, {took:.1f} s, {(out + err).strip()[-260:]!r}")
    for name in ("SIGKILL", "SIGTERM"):
        root = package(f"swift-{name}")
        with open(os.path.join(LOGS, f"swift-{name}.txt"), "wb") as held:
            process = subprocess.Popen(command_for(EARLY) + ["--no-fix"], cwd=root, stdin=subprocess.DEVNULL, stdout=held, stderr=held, env=environment())
            time.sleep(min(took * 0.4, 20))
            ended = process.poll()
            if ended is None:
                process.send_signal(getattr(signal, name))  # signal: own-child
            code = process.wait()

        def swift_left():
            listing = subprocess.run(["ps", "-axo", "stat=,command="], capture_output=True, text=True).stdout
            return [line[-90:] for line in listing.splitlines() if not line.startswith("Z") and (SCOPE in line or root in line)]

        at_once, until = swift_left(), time.monotonic() + 15
        while swift_left() and time.monotonic() < until:
            time.sleep(0.1)
        left = swift_left()
        judge(f"swift: {name} to the launcher leaves nothing", ended is None and not left,
              f"ended first {ended}, wait status {code}, {len(at_once)} processes at the return {at_once[:2]}, after {15 - until + time.monotonic():.1f} s {left[:2]}")


def main():
    faulthandler.enable()
    if MAC:
        # Says where it stands and ends, before the step's own limit, so a case that hangs is named.
        faulthandler.dump_traceback_later(LAST_ROUND_LIMIT + 60, exit=True)
    say("INFO", "machine", f"{PLATFORM}, {os.cpu_count()} cores, node {subprocess.check_output([NODE, '-v'], text=True).strip()}, "
        f"{subprocess.run(['go', 'version'], capture_output=True, text=True).stdout.strip()}")
    times = shorter_times()
    profile = ("--fix", "--profile", os.path.join(BASE, "profile-stopped"))
    cases = [
        ("the listener", lambda: case_listener(0)),
        ("stopped", lambda: case_stopped_again(times)),
        ("stopped with a profile", lambda: case_stopped_again(times, profile, "--fix --profile", served=not MAC, shapes=("TypeScript",))),
        ("profiled", case_profiled),
        ("a crash after the answer", case_after),
        ("ctrl-C", lambda: case_interrupted({**times, "Go": times["several projects"] * 0.5})),
        ("the window", case_window),
        ("preset", case_preset),
        ("small", case_small),
        ("open", case_open),
        ("an override", case_override),
        ("many", lambda: case_many(40 if MAC else 200)),
    ]
    cases += [("swift", case_swift)] if MAC else [("containers", case_containers), ("--fix", case_fix), ("output", case_output)]
    if os.environ.get("REVIEW_ONLY") == "changed":
        cases = [one for one in cases if one[0] in ("stopped with a profile", "profiled", "a crash after the answer")]
    for name, case in cases:
        if MAC and time.monotonic() - STARTED_AT > LAST_ROUND_LIMIT - 60:
            say("INFO", "left out, since the time is up", name)
            continue
        trace(f"case: {name}")
        try:
            case()
        except Exception:
            say("FAIL", f"{name} broke off", traceback.format_exc().replace("\n", " | "))
            settle_strays(8)
    faulthandler.cancel_dump_traceback_later()
    trace("done")
    print(f"{totals['PASS']} passed, {totals['FAIL']} failed", flush=True)


main()
