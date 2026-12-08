package bootstrap

import (
	"strings"

	ateam "github.com/c360studio/ateam"
)

// The instruction files ateam init ships unchanged come from the repository's
// own copies, embedded by the root package (#619), so there is one copy to edit.
var (
	architectContract   = embedded(".agents/contracts/architect.md")
	coordinatorContract = embedded(".agents/contracts/coordinator.md")
	developerContract   = embedded(".agents/contracts/developer.md")
	judgeContract       = embedded(".agents/contracts/judge.md")
	reviewerContract    = embedded(".agents/contracts/reviewer.md")
	// reviewerContractBody is the reviewer contract without its default record
	// section; review_record: aip appends reviewerRecordAIP to it instead.
	reviewerContractBody = strings.TrimSuffix(reviewerContract, reviewerRecordPRComment)
	t3CardHTML           = embedded(t3CardPath)
)

// embedded returns a file the root package embeds. The go:embed directives
// list each path, so a file missing from the repository fails the build; a
// read error here means this package names a path the root package does not
// embed, a programming error caught by the first test or init that runs.
func embedded(path string) string {
	b, err := ateam.Templates.ReadFile(path)
	if err != nil {
		panic("bootstrap: " + path + " is not embedded by the root package: " + err.Error())
	}
	return string(b)
}
