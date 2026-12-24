A TypeScript file saved while cohere is running is checked by the next run, wherever you save it (#xnf5p6v). A new file
in a folder that held only folders, such as `source/`, or a whole new folder there, was missed when it arrived while a
run was going: the next run took the last one's answer as it stood and said clean, and so did each run after, until
something else in that folder changed. A run that finds one of its folders changed since it began now leaves no answer
for the next. Go projects already worked this way.
