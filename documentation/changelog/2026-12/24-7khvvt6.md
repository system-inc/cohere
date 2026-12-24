A folder link pointed somewhere else while cohere is running no longer hides what it leads to now from the runs after it
(#7khvvt6). Move `shared/current` from one version to the next as a run reads through it, and that run's answer was kept
for the new version's files. They were older than the run and hadn't changed, so they looked like the ones it had read,
and every cached run after repeated what it said of the old version. A folder moved into another's place did the same.
Of every link and folder on the way to what it read, a run now asks whether it was put there since the run began, and
one that was leaves no answer for the next. On Windows only a moved folder is noticed so far, not a link.
