`nexus/consistency-require-time-unit` reads four more names as times: `resetAfter`, `retryAfter`, `timeStart` and
`timeEnd` (#pyeysjc). A number under one of them, or under a longer name ending in one, as `clipTimeStart` does, is
a new finding, and each asks for a Duration. A name that says its unit, `retryAfterInSeconds`, is left alone as
before.
