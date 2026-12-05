// Command nginx-ssl-confgen generates an nginx HTTPS site config, optionally
// obtaining a Let's Encrypt certificate for it, and restarts nginx.
package main

import (
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr, execCommand))
}

// run executes the tool and returns the process exit code.
func run(args []string, stderr io.Writer, runCmd runFunc) int {
	logger := slog.New(slog.NewTextHandler(stderr, nil))

	opts, err := parseFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		logger.Error("invalid flags", "error", err)
		return 2
	}
	logger.Info("flags checked successfully")

	g := &generator{
		opts:          opts,
		log:           logger,
		runCmd:        runCmd,
		challengeBase: defaultChallengeBase,
	}
	if err := g.generate(); err != nil {
		logger.Error("failed", "error", err)
		return 1
	}

	logger.Info("completed!")
	return 0
}
