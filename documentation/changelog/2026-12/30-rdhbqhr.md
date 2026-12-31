Building cohere from its source takes less than half the CPU it did, and Go's build cache keeps about 1.5 GB of it where
it kept 4.5 (#rdhbqhr). A run of cohere costs about 1% more CPU for it, a hundredth of a second or two on a project of
4,800 files. That goes away when cohere builds with Go 1.28. What it finds and what it writes don't change.
