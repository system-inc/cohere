"""Asks SwiftPM's build server about one package, as cohere-swift does, and prints its answers and its standard error."""
import json
import pathlib
import subprocess
import sys
import tempfile

package, scratch = sys.argv[1:3]
command = ["swift", "package", "--package-path", package, "--scratch-path", scratch, "--build-system", "swiftbuild", "--disable-automatic-resolution", "experimental-build-server"]
errors = tempfile.TemporaryFile()
server = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=errors, cwd=package)


def send(message):
    body = json.dumps({"jsonrpc": "2.0", **message}).encode()
    server.stdin.write(b"Content-Length: %d\r\n\r\n" % len(body) + body)
    server.stdin.flush()


def read():
    length = 0
    while True:
        line = server.stdout.readline()
        if not line:
            return None
        if line == b"\r\n":
            return json.loads(server.stdout.read(length))
        if line.lower().startswith(b"content-length:"):
            length = int(line.split(b":")[1])


def ask(number, method, parameters):
    send({"id": number, "method": method, "params": parameters})
    while (answer := read()) is not None:
        if answer.get("id") == number:
            print("  server", method, json.dumps(answer.get("result", answer.get("error")))[:900])
            return
        print("  server said", answer.get("method"), json.dumps(answer.get("params"))[:500])
    print("  server ended before answering", method)


ask(1, "build/initialize", {"displayName": "probe", "version": "1", "bspVersion": "2.2.0", "rootUri": pathlib.Path(package).as_uri(), "capabilities": {"languageIds": ["swift", "c"]}})
send({"method": "build/initialized", "params": {}})
ask(2, "workspace/waitForBuildSystemUpdates", {})
ask(3, "workspace/buildTargets", {})
ask(4, "workspace/buildTargets", {})
ask(5, "build/shutdown", {})
send({"method": "build/exit", "params": {}})
server.stdin.close()
try:
    print("  server exit", server.wait(timeout=30))
except subprocess.TimeoutExpired:
    server.terminate()
    print("  server did not end by itself")
errors.seek(0)
for line in errors.read().decode(errors="replace").splitlines():
    print("  server standard error:", line)
