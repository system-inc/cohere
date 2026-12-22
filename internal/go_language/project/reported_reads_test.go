package project

import (
	"testing"

	"github.com/system-inc/cohere/internal/testing/disk_reads_testing"
)

// Reading a workspace and taking its census ask the disk through the workspace's reads, so a run that may be replayed
// names every path they were decided by (#954wsqn). What they call in other packages is held to the same by
// check's TestEveryPathTheReadersAskIsNamed, which reads what the process asked.
func TestTheWorkspaceAndCensusAskTheDiskThroughTheirReads(test *testing.T) {
	test.Parallel()
	disk_reads_testing.RequireReported(test, "census.go", "gitlink.go", "workspace.go")
}
