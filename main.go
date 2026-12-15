package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cameronpyne-smith/specto/internal/config"
	"github.com/cameronpyne-smith/specto/internal/demo"
	"github.com/cameronpyne-smith/specto/internal/github"
	"github.com/cameronpyne-smith/specto/internal/gitrepo"
	"github.com/cameronpyne-smith/specto/internal/picture"
	"github.com/cameronpyne-smith/specto/internal/render"
	"github.com/cameronpyne-smith/specto/internal/term"
	"github.com/cameronpyne-smith/specto/internal/ticket"
	"github.com/cameronpyne-smith/specto/internal/view"
)

var version = "dev"

const usage = `usage: specto <ticket>
       specto pr [pull request]

A ticket is one of:
  123                                        number, repository worked out from
                                             the config file or this folder
  repo#123                                   owner taken from "*" in the config
                                             file, or else from this folder
  owner/repo#123
  https://github.com/owner/repo/issues/123   issue or pull request address

specto pr shows the pull request of the branch checked out in this folder;
specto pr 45 shows pull request 45 of this folder's repository. A pull request
that names its repository (specto pr api#45) is opened from there.

options:
  --demo      show a built-in sample ticket, without using the network;
              --demo pr shows a sample pull request
  --help      show this help
  --version   show the version
`

const (
	exitOK = iota
	exitFailure
	exitUsage
)

type fetcher func(context.Context, ticket.Ref) (ticket.Ticket, error)

type finder func(context.Context, ticket.Repo, string) (int, error)

type viewer func(context.Context, view.Options) error

type environment struct {
	stdout io.Writer
	stderr io.Writer
	fetch  fetcher
	find   finder
	files  func(context.Context, ticket.Ref) ([]ticket.File, error)
	view   viewer
}

const plainWidth = 80

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	env := environment{stdout: os.Stdout, stderr: os.Stderr, fetch: fetchFromGitHub, find: findOnGitHub, files: filesFromGitHub}
	if term.IsTerminal(os.Stdout) {
		env.view = viewOnTerminal
	}
	code := run(ctx, os.Args[1:], env)
	stop()
	os.Exit(code)
}

func fetchFromGitHub(ctx context.Context, ref ticket.Ref) (ticket.Ticket, error) {
	token, err := github.Token(os.Getenv, github.GhAuthToken)
	if err != nil {
		return ticket.Ticket{}, err
	}
	return github.New(token).Fetch(ctx, ref)
}

func findOnGitHub(ctx context.Context, repo ticket.Repo, branch string) (int, error) {
	token, err := github.Token(os.Getenv, github.GhAuthToken)
	if err != nil {
		return 0, err
	}
	return github.New(token).FindPullRequest(ctx, repo, branch)
}

func filesFromGitHub(ctx context.Context, ref ticket.Ref) ([]ticket.File, error) {
	token, err := github.Token(os.Getenv, github.GhAuthToken)
	if err != nil {
		return nil, err
	}
	return github.New(token).Files(ctx, ref)
}

func viewOnTerminal(ctx context.Context, opts view.Options) error {
	tty, err := term.Open()
	if err != nil {
		return err
	}
	defer tty.Close()
	return view.Run(ctx, tty, opts)
}

func run(ctx context.Context, args []string, env environment) int {
	stdout, stderr := env.stdout, env.stderr
	flags := flag.NewFlagSet("specto", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	showVersion := flags.Bool("version", false, "")
	showDemo := flags.Bool("demo", false, "")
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

	var parsed ticket.Ref
	pullRequest := !*showDemo && flags.NArg() > 0 && flags.Arg(0) == "pr"
	switch {
	case *showDemo && (flags.NArg() == 0 || (flags.NArg() == 1 && flags.Arg(0) == "pr")):
	case pullRequest && flags.NArg() == 1:
	case pullRequest && flags.NArg() == 2:
		var err error
		if parsed, err = ticket.Parse(flags.Arg(1)); err != nil {
			fmt.Fprintf(stderr, "specto: %v\n", err)
			return exitUsage
		}
	case !*showDemo && !pullRequest && flags.NArg() == 1:
		var err error
		if parsed, err = ticket.Parse(flags.Arg(0)); err != nil {
			fmt.Fprintf(stderr, "specto: %v\n", err)
			return exitUsage
		}
	default:
		fmt.Fprint(stderr, usage)
		return exitUsage
	}

	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(stderr, "specto: %v\n", err)
		return exitFailure
	}
	opts := view.Options{Images: cfg.Images}
	if *showDemo {
		opts.Label = "demo"
		opts.Fetch = func(context.Context) (ticket.Ticket, error) {
			if flags.NArg() == 1 {
				return demo.PullRequest(time.Now()), nil
			}
			return demo.Ticket(time.Now()), nil
		}
		opts.LoadImage = demo.LoadImage
		opts.Files = func(context.Context, ticket.Ref) ([]ticket.File, error) { return demo.Files() }
		opts.Open = func(_ context.Context, ref ticket.Ref) (ticket.Ticket, error) {
			switch {
			case ref.Repo.Name == "specto" && ref.Number == 1:
				return demo.Ticket(time.Now()), nil
			case ref.Repo.Name == "specto" && ref.Number == 2:
				return demo.PullRequest(time.Now()), nil
			}
			return ticket.Ticket{}, fmt.Errorf("the demo has no %s", ref)
		}
	} else {
		ref, branch, err := resolve(parsed, pullRequest, cfg)
		if err != nil {
			fmt.Fprintf(stderr, "specto: %v\n", err)
			return exitFailure
		}
		client := &http.Client{Timeout: time.Minute}
		opts.Label = ref.String()
		if branch != "" {
			opts.Label = fmt.Sprintf("%s pull request for %s", ref.Repo, branch)
		}
		opts.Fetch = func(ctx context.Context) (ticket.Ticket, error) {
			target := ref
			if branch != "" {
				number, err := env.find(ctx, ref.Repo, branch)
				if err != nil {
					return ticket.Ticket{}, err
				}
				target.Number = number
			}
			return env.fetch(ctx, target)
		}
		opts.Files = env.files
		opts.Open = env.fetch
		opts.LoadImage = func(ctx context.Context, url string) ([]byte, error) { return picture.Download(ctx, client, url) }
	}

	show := env.view
	if show == nil {
		show = func(ctx context.Context, opts view.Options) error { return printPlain(ctx, stdout, opts) }
	}
	if err := show(ctx, opts); err != nil {
		fmt.Fprintf(stderr, "specto: %v\n", err)
		return exitFailure
	}
	return exitOK
}

func resolve(parsed ticket.Ref, pullRequest bool, cfg config.Config) (ref ticket.Ref, branch string, err error) {
	folder := func() (ticket.Repo, error) { return gitrepo.Detect("") }
	if !pullRequest || parsed.Repo != (ticket.Repo{}) {
		ref, err = ticket.Resolve(parsed, cfg.Tickets, folder)
		return ref, "", err
	}
	repo, err := folder()
	if err != nil {
		return ticket.Ref{}, "", fmt.Errorf("no repository for the pull request: %w", err)
	}
	if parsed.Number == 0 {
		if branch, err = gitrepo.Branch(""); err != nil {
			return ticket.Ref{}, "", fmt.Errorf("no branch to find a pull request for: %w", err)
		}
	}
	return ticket.Ref{Repo: repo, Number: parsed.Number}, branch, nil
}

func printPlain(ctx context.Context, stdout io.Writer, opts view.Options) error {
	found, err := opts.Fetch(ctx)
	if err != nil {
		return err
	}
	doc := render.Ticket(found, render.Options{Width: plainWidth, Now: time.Now(), Expand: true, Events: found.Kind == ticket.PullRequest})
	for _, line := range doc.Lines {
		if _, err := fmt.Fprintln(stdout, line.Text()); err != nil {
			return err
		}
	}
	return nil
}

func loadConfig() (config.Config, error) {
	path, err := config.Path()
	if err != nil {
		return config.Config{}, err
	}
	return config.Load(path)
}
