package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/cameronpyne-smith/specto/internal/config"
	"github.com/cameronpyne-smith/specto/internal/gitrepo"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

var version = "dev"

const usage = `usage: specto <ticket>

A ticket is one of:
  123                                        number, repository worked out from
                                             the config file or this folder
  owner/repo#123
  https://github.com/owner/repo/issues/123   issue or pull request address

options:
  --help      show this help
  --version   show the version
`

const (
	exitOK = iota
	exitFailure
	exitUsage
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("specto", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	showVersion := flags.Bool("version", false, "")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usage)
			return exitOK
		}
		fmt.Fprintf(stderr, "specto: %v\n\n%s", err, usage)
		return exitUsage
	}
	if *showVersion {
		fmt.Fprintf(stdout, "specto %s\n", version)
		return exitOK
	}
	if flags.NArg() != 1 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	parsed, err := ticket.Parse(flags.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "specto: %v\n", err)
		return exitUsage
	}
	ref, err := resolve(parsed)
	if err != nil {
		fmt.Fprintf(stderr, "specto: %v\n", err)
		return exitFailure
	}
	fmt.Fprintln(stdout, ref)
	return exitOK
}

func resolve(parsed ticket.Ref) (ticket.Ref, error) {
	path, err := config.Path()
	if err != nil {
		return ticket.Ref{}, err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return ticket.Ref{}, err
	}
	return ticket.Resolve(parsed, cfg.Tickets, func() (ticket.Repo, error) {
		return gitrepo.Detect("")
	})
}
