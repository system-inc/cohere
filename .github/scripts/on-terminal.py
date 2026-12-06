# Runs a command with its standard output and standard error on a pseudo-terminal, prints what it wrote with the
# terminal's carriage returns taken out, and exits with its exit code.
#
#     python3 on-terminal.py <command> [<argument>...]
#
# check-launcher.sh runs the launcher through it, since the launcher's update notice speaks only at a terminal and a
# CI step's output is a pipe. Python's pty works with no terminal of its own on standard input, where `script` refuses
# on macOS, and Node opens no pseudo-terminal without a native module.
import os
import pty
import sys

pid, descriptor = pty.fork()
if pid == 0:
    os.execvp(sys.argv[1], sys.argv[1:])
output = b""
while True:
    try:
        chunk = os.read(descriptor, 4096)
    except OSError:
        # The terminal closes with an error once the command and everything holding it have exited.
        break
    if not chunk:
        break
    output += chunk
_, status = os.waitpid(pid, 0)
sys.stdout.write(output.decode(errors="replace").replace("\r", ""))
sys.exit(os.waitstatus_to_exitcode(status))
