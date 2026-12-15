# cohere's opening for a sealed Loom job, sourced after the image's own environment, from the root of a cohere tree:
#
#   source /opt/loom-proof/environment.sh && source ops/sandboxed-job.sh && <command>
#
# It changes two things and leaves everything else as the image set it:
#   - GOFLAGS is unset. The image exports -mod=vendor for Loom's vendored modules, and cohere has no vendor folder,
#     so a go command in cohere's workspace would refuse with "inconsistent vendoring" (J-2k25x10).
#   - When the runner installed the job's modules into a store of its own and names it in LOOM_JOB_GOMODCACHE, that
#     directory becomes GOMODCACHE, so go reads every module the commit's go.sum names offline (#n971r38, J-5gdn4n5).
#     A name that isn't a directory leaves GOMODCACHE as it was. Either way the choice is said once on standard error.
# Sourced, so it never exits: a job's command decides what a missing module means.

unset GOFLAGS
if [ -n "${LOOM_JOB_GOMODCACHE:-}" ] && [ -d "$LOOM_JOB_GOMODCACHE" ]; then
  export GOMODCACHE="$LOOM_JOB_GOMODCACHE"
  echo "cohere: modules from the runner's store, $GOMODCACHE" >&2
elif [ -n "${LOOM_JOB_GOMODCACHE:-}" ]; then
  echo "cohere: LOOM_JOB_GOMODCACHE names $LOOM_JOB_GOMODCACHE, which is no directory," \
    "so modules come from ${GOMODCACHE:-the default under GOPATH}" >&2
else
  echo "cohere: the runner names no module store, so modules come from ${GOMODCACHE:-the default under GOPATH}" >&2
fi
