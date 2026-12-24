In an Xcode project, a file edited since the last build is judged however slow the disk is (#fqr4fex). To judge one, cohere
reads how to compile it from a file its own `xcodebuild` leaves behind. Xcode writes that file in the background, so a
build could end before it was there. The edited file was then named as one cohere-swift could not finish, and the run
failed. cohere now has Xcode write it before the build ends.
