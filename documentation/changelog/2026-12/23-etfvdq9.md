One `cohere --fix` now finishes the job (#etfvdq9). On a project of 2,660 files, about a third still had something to fix
after one run, so fixing everything and pushing met a red check. Now none do. A fix can uncover another, and a rule that reads
types could be asked only once a run, so what it would have said next waited for the next `--fix`. cohere now goes over
the files it fixed again, and at the end over the whole project, until nothing is left. A run with nothing to fix costs
the same. With something to fix, a first run on a project of 400 files does more work: `cohere` up to 4% more with 40
files to fix and 28% with all 400, and `cohere --fix` 65 to 87% more, about what `cohere` costs. After 16 rounds that
each land a fix it stops, names the files still changing and the rules at work, under `fixUnsettled` in `--json`, and
says it is incomplete. A run that only checks still counts the first round's fixes.
