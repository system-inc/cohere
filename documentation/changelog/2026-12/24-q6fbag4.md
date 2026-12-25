A Go run after a small edit is faster (#q6fbag4): 1.61 s where it took 1.76 s, after a comment added to one file of
cohere's own Go on a Mac. cohere keeps the list of packages from one run to the next, and checks that nothing it was
read from has moved. It now makes that check while it works out which files and builds to judge, when most cores had
nothing to do. It saves about as much whenever that list still stands, so an edit that changes no import keeps it. The
first run in a new checkout, and a run narrowed to a path, take as long as before.
