"""Prints what one run said, one fact a line, the project's folder written <root> and times left out."""
import json
import pathlib
import re
import sys

mode, root, log = sys.argv[1:4]
spellings = sorted({root, root.replace("/private/", "/", 1), "/private" + root}, key=len, reverse=True)


def plain(text):
    for spelling in spellings:
        text = text.replace(spelling, "<root>")
    return text


def cut(text, length=330):
    text = plain(text).replace("\n", " / ")
    return text if len(text) <= length else text[:length] + "..."


def say(*words):
    print(f"  {mode:6}", *words)


def finding(record):
    place = f'{plain(record.get("path") or record.get("file") or "")}:{record.get("line")}:{record.get("column")}'
    name = record.get("rule") or "(no rule)"
    source = f' source={record["source"]}' if "source" in record else ""
    say("finding", place, record.get("severity"), name, record.get("messageId", "-") + source, "|", cut(record.get("message", ""), 3000 if "buildFailed" in str(record.get("messageId")) else 110))


def store():
    folder = pathlib.Path(root)
    for file in sorted(folder.rglob("*")):
        if not file.is_file() or file.stat().st_size > 80_000_000:
            continue
        data = file.read_bytes()
        counts = {word: data.count(word.encode()) for word in ("builtin-SwiftDriver", "builtin-Swift-Compilation", "-module-name", "swiftc")}
        name = re.sub(r"[0-9a-f]{32}", "<id>", str(file.relative_to(folder)))
        say(name, file.stat().st_size, counts)
        if name.endswith("task-store.msgpack") or (counts["builtin-SwiftDriver"] and not name.endswith("manifest.json")):
            for match in list(re.finditer(b"builtin-Swift(?:Driver|-Compilation)\\b", data))[:3]:
                say("  at", match.start(), repr(data[max(0, match.start() - 8):match.start() + 130]))


if mode == "store":
    store()
    sys.exit()

for line in open(log, encoding="utf-8", errors="replace"):
    line = line.rstrip("\n")
    if not line.strip():
        continue
    if mode == "text":
        line = re.sub(r"\b\d+(\.\d+)?(ms|s)\b", "<time>", line)
        if "memory:" not in line and " <time>: package" not in line:
            say(cut(line))
        continue
    try:
        record = json.loads(line)
    except ValueError:
        say("words", cut(line))
        continue
    kind = record.get("kind")
    if kind == "finding":
        finding(record)
    elif kind == "summary" and mode == "json":
        phases = " ".join(f'{phase["name"]}={phase["outcome"]}' + (f' ({cut(phase["detail"])})' if phase.get("detail") else "") for phase in record.get("phases", []))
        say("summary", "verdict=" + str(record.get("verdict")), phases)
        kept = {key: value for key, value in record.items() if key not in ("kind", "phases", "verdict", "schemaVersion", "language") and "econds" not in key}
        say("summary", cut(json.dumps(kept, sort_keys=True), 3500))
    elif kind in ("rule", "provenance", "inputs"):
        continue
    else:
        kept = {key: value for key, value in record.items() if key != "kind" and "econds" not in key and not (kind == "lint" and key in ("rulesSilent", "rulesNotConfigured", "configNote"))}
        say(str(kind), cut(json.dumps(kept, sort_keys=True), 3500))
