# steward-canary

The smallest Go project kept by a steward-go v2 steward, run by Loom's door as the canary: an integrate job here proves Loom launches a change's own `go tool steward verify` with the `STEWARD_` variables and reads its report, and every steward-go bump runs here first.

```
go tool steward verify      the build, go vet and the tests
go tool steward describe    what this project checks and needs
```

Copied from steward-go's own `example/` (verified there on every change), with its module path renamed.
