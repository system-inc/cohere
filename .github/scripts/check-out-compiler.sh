#!/bin/bash
# Checks out the vendored compiler at the commit this checkout pins, one commit deep, whatever an earlier try left.
#
#     check-out-compiler.sh        run from the checkout's root
#
# release.yml gives it five minutes and one more try (#1pc6gwf). A try cut short leaves a clone with no commit in it,
# which git takes for a finished one: the next `git submodule update` then stops at once with "Unable to find current
# revision in submodule path", as it did on all three systems in rehearsal 51285939730. So a clone that names no commit
# is moved out of the checkout first, and this starts from nothing.
set -euo pipefail

compiler=libraries/typescript_go
clone=$(git rev-parse --git-dir)/modules/TypeScript

if [ -e "$clone" ] && ! git --git-dir="$clone" rev-parse --quiet --verify 'HEAD^{commit}' > /dev/null 2>&1; then
    echo "an earlier try left a clone with no commit in it, so it is set aside"
    git submodule deinit --force "$compiler"
    mv "$clone" "$(mktemp -d)/half-made-clone"
fi
git submodule update --init --depth 1 "$compiler"
