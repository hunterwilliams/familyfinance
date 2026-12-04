package version

import (
	"os"
	"strings"
)

// Commit is the git SHA baked in at build time (ldflags). Override with GIT_COMMIT.
var Commit = "dev"

func Current() string {
	c := strings.TrimSpace(os.Getenv("GIT_COMMIT"))
	if c == "" {
		c = Commit
	}
	return Short(c)
}

func Short(c string) string {
	c = strings.TrimSpace(c)
	if c == "" {
		return "dev"
	}
	if len(c) > 7 {
		return c[:7]
	}
	return c
}
