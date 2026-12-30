A shortened word with two common meanings names both, and Go renames neither (#hnv0tmh). `cohere` listed one meaning
for `min`, `db`, `tx`, `cur`, `dst` and `succ`, so its Go fix turned `gainDb` into `gainDatabase`, `isDst` into
`isDestination` and the `min` of `hour, min, sec := moment.Clock()` into `minimum`: names that compile and say the
wrong thing. The finding now asks which you mean, in TypeScript, Go and Swift: minimum or minutes, database or
decibels, transaction or transmit, current or cursor, destination or daylight saving time, successor or success. Those
six are no longer renamed for you in Go, so you spell each one out by hand.

A database product keeps its name, as `InnoDb` did: `mongoDb`, `dynamoDb`, `rocksDb`, `mariaDb`, `couchDb`, `duckDb`
and `indexedDb`, and the same with a capital. A name holding one of them is also no longer told about a second
shortened word in its middle, so `mongoDbConn` goes quiet where it was told about `Db`. `levelDb` and `documentDb`
still ask, since the first is also a level in decibels and the second any database of documents.
