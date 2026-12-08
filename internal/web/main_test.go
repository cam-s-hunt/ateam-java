package web

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	// A Gitea Actions runner exports GITHUB_API_URL as its own API, which forge detection reads (#736).
	if err := os.Unsetenv("GITHUB_API_URL"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
