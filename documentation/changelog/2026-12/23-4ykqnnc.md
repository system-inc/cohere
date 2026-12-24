`cohere --json` says what memory a run had (#4ykqnnc): `memory`, on the summary line, holds the limit it started
under, what was free as it started, and the highest limit it was raised to if it was. A run near its limit spends CPU
collecting that the same run with room doesn't, so compare two runs' times only when both had room. It is left out where
cohere sets no limit, as when `GOGC` or `GOMEMLIMIT` is set, and for a Go or Swift run.
