A key a test's helper makes up, as `private` in `serialize({ private: true })`, was reported by
`nexus/consistency-require-boolean-name`, `nexus/consistency-require-time-unit` and
`nexus/consistency-no-duration-at-name` in every file but the test itself (#dbr04ax). They are now quiet on one in any
file of a `tests` folder that Next doesn't serve as a route, and in a scenes file.
