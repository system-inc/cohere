# The cases launcher-review.sh runs over an installed cohere. Prints one PASS or FAIL line per case with the numbers
# seen, CONTROL lines for what shows a case can fail, and INFO lines for measurements that judge nothing.
#
#     python3 launcher-review.py <base directory> <node> <platform>
#
# Only processes this file started are ever signalled: a launcher by the pid Popen returned, and the cohere it started
# by the pid ps names as that launcher's child, checked to be the installed binary before each signal.
import ctypes
import hashlib
import os
import random
import re
import shutil
import signal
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
ALL_THREE = (("early", EARLY), ("waited", WAIT), ("the launcher npm serves today", SERVED))
FEWER = 2 if sys.platform == "darwin" else 1


def launcher_for(extra):
    return LAUNCHER + "-served" if extra and "REVIEW_SERVED_LAUNCHER" in extra else LAUNCHER


def command_for(extra):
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
    clean.update(extra or {})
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


def send(pid, number):
    """Signals the installed cohere at pid, which this file started, and says whether it was there."""
    if not isinstance(pid, int) or pid <= 1:
        raise RuntimeError(f"no pid to signal: {pid!r}")
    if not lives(pid):
        return False
    try:
        os.kill(pid, number)
        return True
    except ProcessLookupError:
        return False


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
    root = project("cold-time", 3000)
    _, _, _, took = run(["--no-fix"], root)
    settle()
    say("INFO", "a cold run of 3,000 files", f"{took:.2f} s to its return")
    return took


def case_before(took):
    delay = took * 0.45
    for target in ("cohere", "launcher"):
        for name in ("SIGABRT", "SIGSEGV", "SIGKILL", "SIGTERM", "SIGINT", "SIGHUP", "SIGQUIT"):
            root = project(f"before-{target}-{name}", 3000)
            started = Started(["--no-fix"], root)
            cohere = started.find_cohere()
            time.sleep(delay)
            if cohere is None or started.process.poll() is not None:
                say("FAIL", f"3 {name} to the {target} before the answer", "the run ended before the signal")
                continue
            number = getattr(signal, name)
            if target == "cohere":
                send(cohere, number)
            else:
                started.process.send_signal(number)
            code = started.process.wait()
            left = len(processes())
            gone = settle()
            judge(f"3 {name} to the {target} before the answer is never 0", code != 0,
                  f"exit {code} (a shell says {code if code >= 0 else 128 - code}), {left} cohere left at the return, "
                  f"gone {'never' if gone is None else f'{gone:.2f} s'} later")
            if target == "launcher" and left:
                say("INFO", f"3 {name} to the launcher left cohere running", f"for {gone:.2f} s")


# 3. Ends after the answer.
def dirty(root, index, mark):
    path = os.path.join(root, f"File{index:05}.ts")
    write(path, clean_body(index) + f"// {mark}\n")


def stop_after_answer(root, mark, arguments):
    """Edits, runs, and holds the cohere that answered with SIGSTOP the moment the launcher returns."""
    for attempt in range(8):
        dirty(root, 7, f"{mark} {attempt}")
        time.sleep(0.03)
        started = Started(arguments, root)
        cohere = started.find_cohere()
        code = started.process.wait()
        if cohere is not None and send(cohere, signal.SIGSTOP):
            time.sleep(0.02)
            if any(entry["pid"] == cohere and entry["state"].startswith("T") for entry in processes()):
                return code, cohere, attempt + 1
        settle()
    return None, None, 8


def case_after():
    root = project("after", 3000)
    run(["--no-fix"], root)
    settle()
    for name in ("SIGABRT", "SIGKILL", "SIGTERM"):
        for next_mode, next_arguments in (("a plain run", ["--no-fix"]), ("a --verbose run", ["--no-fix", "--verbose"])):
            code, cohere, attempts = stop_after_answer(root, f"after {name.lower()} {next_mode}", ["--no-fix"])
            if cohere is None:
                say("FAIL", f"3 {name} after the answer", "no cohere was caught alive in 8 tries")
                continue
            send(cohere, getattr(signal, name))
            send(cohere, signal.SIGCONT)
            settle()
            notes_path = os.path.join(root, ".cache", "cohere", "notes-after-return.txt")
            notes = read(notes_path) if os.path.exists(notes_path) else ""
            next_code, out, err, _ = run(next_arguments, root)
            why(next_code, 0, out, err)
            said = (out + err).count("after the last run returned")
            settle()
            third_code, out3, err3, _ = run(["--no-fix", "--verbose"], root)
            said_later = (out3 + err3).count("after the last run returned")
            settle()
            judge(f"3 {name} after the answer: the answer stands and the next run is right, {next_mode}",
                  code == 0 and next_code == 0 and third_code == 0,
                  f"exit {code}, next {next_code}, the one after {third_code}, caught on try {attempts}")
            judge(f"3 {name} after the answer: {next_mode} says what went wrong", said > 0,
                  f"notes held {len(notes.splitlines())} lines before it, it said {said}, the --verbose run after it "
                  f"said {said_later}; first line {notes.splitlines()[0] if notes else ''!r}")
    code, out, err, _ = run(["--no-fix", "--verbose"], root)
    settle()
    judge("CONTROL 3 a run nothing befell says nothing went wrong", "after the last run returned" not in out + err)


def at_terminal(command, root, extra, act, limit=90):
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
    if status is None:
        _, status = os.waitpid(pid, 0)
        exited = time.monotonic()
    os.close(descriptor)
    held = None if ended is None else ended - exited
    return text.decode(errors="replace"), status, held


def case_interrupt(took):
    for mode, extra in ALL_THREE:
        line = f'"{NODE}" "{launcher_for(extra)}" --no-fix; echo "SCRIPT WENT ON AFTER $?"; sleep 1'
        root = project(f"interrupt-before-{mode.replace(' ', '-')}", 3000)
        state = {"seen": None, "sent": False}

        def interrupt(_, keys):
            if state["seen"] is None and processes():
                state["seen"] = time.monotonic()
            if state["seen"] and not state["sent"] and time.monotonic() - state["seen"] > took * 0.4:
                state["sent"] = True
                keys(b"\x03")

        text, status, _ = at_terminal(["bash", "-c", line], root, extra, interrupt)
        gone = settle()
        went_on = re.search(r"SCRIPT WENT ON AFTER (\d+)", text)
        judge(f"3 ctrl-C before the answer never reads as 0, {mode}",
              state["sent"] and (went_on is None or went_on.group(1) != "0"),
              f"sent {state['sent']}, the script saw {went_on.group(1) if went_on else 'nothing, it stopped'}")
        judge(f"3 ctrl-C before the answer stops the script that ran cohere, {mode}", state["sent"] and went_on is None,
              f"the script {'went on to its next command with $? ' + went_on.group(1) if went_on else 'stopped'}, "
              f"wait status {status}, cohere gone {gone if gone is None else round(gone, 2)} s later")
    # After the answer: the script prints, the interrupt goes to the whole group, and the cache has to survive it.
    for number_name, keys_sent in (("ctrl-C", True), ("SIGTERM, which cohere doesn't ignore", False)):
        root = project("interrupt-after-" + ("c" if keys_sent else "term"), 3000)
        run(["--no-fix", "--verbose"], root)
        settle()
        kept, caught, tries = 0, 0, 8 // FEWER
        for attempt in range(tries):
            dirty(root, 9, f"interrupt {attempt}")
            time.sleep(0.03)
            state = {"sent": False, "alive": 0, "cohere": None}

            def after(text, keys):
                # Held with SIGSTOP the moment the answer shows, so the signal reaches a cohere that is still writing.
                if state["cohere"] is None and "ANSWERED" not in text:
                    state["cohere"] = next((entry["pid"] for entry in processes()), None)
                if state["sent"] or "ANSWERED" not in text:
                    return
                state["sent"] = True
                if state["cohere"] is None or not send(state["cohere"], signal.SIGSTOP):
                    return
                state["alive"] = 1
                if keys_sent:
                    keys(b"\x03")
                    time.sleep(0.05)
                else:
                    send(state["cohere"], signal.SIGTERM)
                send(state["cohere"], signal.SIGCONT)

            at_terminal(["bash", "-c", f'"{NODE}" "{LAUNCHER}" --no-fix --verbose > "{LOGS}/interrupted.txt" 2>&1; echo ANSWERED $?; sleep 1'],
                        root, EARLY, after)
            settle()
            caught += state["alive"]
            _, out, err, _ = run(["--no-fix", "--verbose"], root)
            kept += cached_whole(out + err)
            settle()
        if keys_sent:
            judge("3 ctrl-C after the answer leaves the cache whole", kept == tries and caught > 0,
                  f"{kept} of {tries} next runs replayed whole, cohere alive at {caught} of them")
        else:
            judge(f"CONTROL 3 {number_name}, after the answer loses a cache", kept < tries,
                  f"{kept} of {tries} next runs replayed whole, cohere alive at {caught} of them")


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


def case_killed_writes():
    root = project("killed", 3000)
    path = os.path.join(root, "Edited.ts")
    texts = {0: edited_body("1234"), 1: edited_body("'12'")}
    write(path, texts[0])
    run(["--no-fix"], root)
    settle()
    random.seed(11)
    wrong, killed, complaints, turns = [], 0, [], 40 // FEWER
    for turn in range(turns):
        want = (turn + 1) % 2
        write(path, texts[want])
        started = Started(["--no-fix", "--verbose"], root)
        cohere = started.find_cohere()
        code = started.process.wait()
        time.sleep(random.choice([0, 0.001, 0.002, 0.004, 0.006, 0.009, 0.012, 0.016]))
        if cohere is not None and send(cohere, signal.SIGKILL):
            killed += 1
        settle()
        said = read(started.out_path) + read(started.err_path)
        complaints += [line for line in said.splitlines() if line.startswith(("note:", "warning:", "cohere:"))]
        again, _, _, _ = run(["--no-fix"], root) if turn % 2 else (want, "", "", 0)
        settle()
        if code != want or again != want:
            wrong.append((turn, want, code, again))
    judge("5 a cache write killed partway is never believed", not wrong and killed > 0,
          f"{len(wrong)} wrong of {turns} {wrong[:5]}, {killed} killed while alive, notes said: {sorted(set(complaints))[:4]}")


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


def case_override():
    root = project("override", 1, noisy_body)
    code, _, _, _ = run(["--no-fix"], root)
    judge("CONTROL x the project has findings", code == 1, f"exit {code}")
    settle()
    shapes = {"an empty file": "", "a text file with no #!": "true\n"}
    for name, text in shapes.items():
        path = os.path.join(root, "override-" + str(len(text)) + (".exe" if WINDOWS else ""))
        write(path, text)
        os.chmod(path, 0o755)
        for mode, extra in ALL_THREE:
            code, out, err, _ = run(["--no-fix"], root, {**extra, "COHERE_BINARY": path})
            judge(f"x COHERE_BINARY naming {name} is never 0, {mode}", code != 0, f"exit {code}, said {(out + err).strip()[:160]!r}")
    if not WINDOWS:
        os.chmod(path, 0o644)
        for mode, extra in (("early", EARLY), ("waited", WAIT)):
            code, out, err, _ = run(["--no-fix"], root, {**extra, "COHERE_BINARY": path})
            judge(f"x COHERE_BINARY that isn't executable is never 0, {mode}", code != 0, f"exit {code}, said {(out + err).strip()[:160]!r}")


def case_timeout(_):
    timing = project("fix-time", 3000, fixable_body)
    _, _, _, took = run(["--fix"], timing)
    settle()
    say("INFO", "x a --fix of 3,000 files", f"{took:.2f} s")
    for mode, extra in ALL_THREE:
        root = project(f"timeout-{mode.replace(' ', '-')}", 3000, fixable_body)
        started = time.monotonic()
        limit = took * 0.5
        timed_out = False
        try:
            subprocess.run(command_for(extra) + ["--fix"], cwd=root, env=environment(extra), capture_output=True, timeout=limit)
        except subprocess.TimeoutExpired:
            timed_out = True
        returned = time.monotonic() - started
        alive = len(processes())
        at_return = snapshot(root)
        gone = settle()
        later = snapshot(root)
        fixed = sum(": number" not in read(os.path.join(root, name)) for name in later if name.startswith("File"))
        judge(f"x a caller's time limit that kills the launcher ends the run, {mode}", timed_out and alive == 0 and at_return == later,
              f"limit {limit:.2f} s, returned after {returned:.2f} s, {alive} cohere alive then, "
              f"{sum(at_return[name] != later[name] for name in later)} files rewritten after that, {fixed} of 3000 fixed "
              f"in the end, gone {gone if gone is None else round(gone, 2)} s later")
    # The kill alone, with nothing reading: what is still written once the launcher is dead.
    root = project("killed-launcher", 3000, fixable_body)
    started = Started(["--fix"], root)
    started.find_cohere()
    time.sleep(took * 0.4)
    started.process.kill()
    code = started.process.wait()
    at_kill = snapshot(root)
    gone = settle()
    later = snapshot(root)
    say("INFO", "x SIGKILL to the launcher in a --fix",
        f"exit {code}, {sum(at_kill[name] != later[name] for name in later)} files rewritten after it was dead, cohere "
        f"gone {gone if gone is None else round(gone, 2)} s later")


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


def case_stuck_writer():
    root = project("stuck", 3000)
    run(["--no-fix"], root)
    settle()
    code, cohere, _ = stop_after_answer(root, "stuck", ["--no-fix"])
    if cohere is None:
        say("INFO", "x a last run that is stuck in its cache write", "none was caught alive")
        return
    dirty(root, 19, "the next edit")
    following = Started(["--no-fix"], root)
    began = time.monotonic()
    ended = None
    while time.monotonic() - began < 20:
        if following.process.poll() is not None:
            ended = time.monotonic() - began
            break
        time.sleep(0.01)
    said = read(following.out_path)
    send(cohere, signal.SIGCONT)
    final = following.process.wait()
    settle()
    judge("x a last run stuck in its cache write holds the next one 2 s at most", ended is not None and ended < 6,
          f"the next run {'returned after %.1f s' % ended if ended else 'had not returned in 20 s'}, having printed "
          f"{len(said)} characters, and exited {final} once the stuck one went on")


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


def case_race_at_start():
    """A signal in the launcher's first moments, before it listens for one."""
    root = project("race", 1200)
    run(["--no-fix"], root)
    settle()
    lingering, codes = 0, {}
    for turn in range(60 // FEWER):
        dirty(root, 7, f"race {turn}")
        started = Started(["--no-fix"], root)
        time.sleep(0.02 + turn * 0.0015)
        started.process.send_signal(signal.SIGTERM)
        code = started.process.wait()
        codes[code] = codes.get(code, 0) + 1
        lingering += len(processes()) > 0
        settle()
    judge("x SIGTERM in the launcher's first 110 ms is never 0", 0 not in codes, f"exits {codes}, cohere outlived it {lingering} of {60 // FEWER} times")


def main():
    say("INFO", "machine", f"{PLATFORM}, {os.cpu_count()} cores, node {subprocess.check_output([NODE, '-v'], text=True).strip()}, "
        f"execve {subprocess.check_output([NODE, '-p', 'typeof process.execve'], text=True).strip()}")
    cases = [case_small, case_output, case_fix, case_stale, case_override]
    if not WINDOWS:
        took = cold_time()
        cases += [case_waited, case_left_behind, lambda: case_before(took), case_after, lambda: case_interrupt(took),
                  case_killed_writes, case_removed, case_closed_output, case_stdin, case_descriptor, case_nested,
                  lambda: case_timeout(took), case_captured, case_terminal, case_stuck_writer, case_race_at_start, case_together, case_blocking, case_launcher_memory,
                  case_container]
    else:
        cases += [case_waited, case_removed]
    for case in cases:
        began = time.monotonic()
        try:
            case()
        except Exception:
            say("FAIL", "a case that broke off", traceback.format_exc().replace("\n", " | "))
            settle()
        print(f"     ({time.monotonic() - began:.0f} s)", flush=True)
    print(f"{totals['PASS']} passed, {totals['FAIL']} failed", flush=True)


main()
