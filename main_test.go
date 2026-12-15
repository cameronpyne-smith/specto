package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

type result struct {
	code   int
	stdout string
	stderr string
}

func specto(t *testing.T, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := environment{stdout: &stdout, stderr: &stderr, fetch: func(_ context.Context, ref ticket.Ref) (ticket.Ticket, error) {
		if ref.Number == 404 {
			return ticket.Ticket{}, errors.New("cam/specto#404: not found")
		}
		return ticket.Ticket{Ref: ref, Title: "A title", BodyHTML: "<p>The <em>body</em>.</p>"}, nil
	}}
	env.find = func(_ context.Context, repo ticket.Repo, branch string) (int, error) {
		if branch != "feature/login" {
			return 0, fmt.Errorf("no pull request for branch %s of %s", branch, repo)
		}
		return 77, nil
	}
	code := run(context.Background(), args, env)
	return result{code, stdout.String(), stderr.String()}
}

func isolate(t *testing.T) (configDir string) {
	t.Helper()
	configDir = t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", "/")
	t.Chdir(t.TempDir())
	return configDir
}

func writeConfig(t *testing.T, configDir, content string) {
	t.Helper()
	dir := filepath.Join(configDir, "specto")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func cloneOf(t *testing.T, remote string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", remote}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func TestExplicitTicket(t *testing.T) {
	isolate(t)
	for _, arg := range []string{"cam/specto#12", "https://github.com/cam/specto/pull/12"} {
		got := specto(t, arg)
		if got.code != 0 || !strings.Contains(got.stdout, "Open issue · cam/specto#12 ·") || !strings.Contains(got.stdout, "\nThe body.\n") || got.stderr != "" {
			t.Errorf("specto %s = %+v", arg, got)
		}
	}
}

func TestNumberUsesFolderRemote(t *testing.T) {
	isolate(t)
	cloneOf(t, "git@github.com:cam/app.git")
	got := specto(t, "12")
	if got.code != 0 || !strings.Contains(got.stdout, " · cam/app#12 · ") {
		t.Errorf("got %+v", got)
	}
}

func TestNumberUsesConfigBeforeFolderRemote(t *testing.T) {
	configDir := isolate(t)
	cloneOf(t, "git@github.com:cam/app.git")
	writeConfig(t, configDir, `{"tickets": {"*": "work-org/platform", "cam/app": "cam/app-tickets"}}`)
	got := specto(t, "12")
	if got.code != 0 || !strings.Contains(got.stdout, " · cam/app-tickets#12 · ") {
		t.Errorf("got %+v", got)
	}
}

func TestNumberUsesGlobalOutsideRepository(t *testing.T) {
	configDir := isolate(t)
	writeConfig(t, configDir, `{"tickets": {"*": "work-org/platform"}}`)
	got := specto(t, "12")
	if got.code != 0 || !strings.Contains(got.stdout, " · work-org/platform#12 · ") {
		t.Errorf("got %+v", got)
	}
}

func TestFailures(t *testing.T) {
	cases := []struct {
		name   string
		config string
		args   []string
		code   int
		stderr string
	}{
		{"no ticket", "", nil, 2, "usage: specto"},
		{"demo with a ticket", "", []string{"--demo", "1"}, 2, "usage: specto"},
		{"two tickets", "", []string{"1", "2"}, 2, "usage: specto"},
		{"unknown flag", "", []string{"--nope"}, 2, "usage: specto"},
		{"unreadable ticket", "", []string{"abc"}, 2, `cannot read "abc"`},
		{"nowhere to look", "", []string{"12"}, 1, "not inside a git repository"},
		{"fetch fails", "", []string{"cam/specto#404"}, 1, "cam/specto#404: not found"},
		{"broken config", `{"tickets": `, []string{"cam/specto#12"}, 1, "config.json"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			configDir := isolate(t)
			if c.config != "" {
				writeConfig(t, configDir, c.config)
			}
			got := specto(t, c.args...)
			if got.code != c.code || got.stdout != "" || !strings.Contains(got.stderr, c.stderr) {
				t.Errorf("got %+v, want code %d and stderr containing %q", got, c.code, c.stderr)
			}
		})
	}
}

func TestHelpAndVersion(t *testing.T) {
	isolate(t)
	help := specto(t, "--help")
	if help.code != 0 || !strings.Contains(help.stdout, "usage: specto") || help.stderr != "" {
		t.Errorf("--help = %+v", help)
	}
	version := specto(t, "--version")
	if version.code != 0 || !strings.HasPrefix(version.stdout, "specto ") || version.stderr != "" {
		t.Errorf("--version = %+v", version)
	}
}

func TestDemoNeedsNoNetworkOrConfig(t *testing.T) {
	isolate(t)
	got := specto(t, "--demo")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("got code %d, stderr %q", got.code, got.stderr)
	}
	for _, want := range []string{"Rendering test ticket (kitchen sink)", "Heading one", "The last comment. Short."} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("output does not contain %q", want)
		}
	}
}

func TestBareRepoTakesOwnerFromGlobalOrFolder(t *testing.T) {
	configDir := isolate(t)
	cloneOf(t, "git@github.com:cam/app.git")
	if got := specto(t, "Api#12"); got.code != 0 || !strings.Contains(got.stdout, " · cam/Api#12 · ") {
		t.Errorf("without config: %+v", got)
	}
	writeConfig(t, configDir, `{"tickets": {"*": "work-org/platform"}}`)
	if got := specto(t, "Api#12"); got.code != 0 || !strings.Contains(got.stdout, " · work-org/Api#12 · ") {
		t.Errorf("with global: %+v", got)
	}
}

func TestPullRequestOfThisFolder(t *testing.T) {
	configDir := isolate(t)
	cloneOf(t, "git@github.com:cam/app.git")
	writeConfig(t, configDir, `{"tickets": {"*": "work-org/platform", "cam/app": "cam/app-tickets"}}`)
	if got := specto(t, "pr", "45"); got.code != 0 || !strings.Contains(got.stdout, " · cam/app#45 · ") {
		t.Errorf("pr 45: %+v", got)
	}

	for _, named := range []string{"Api#45", "other/api#45", "https://github.com/other/api/pull/45"} {
		want := map[bool]string{true: " · work-org/Api#45 · ", false: " · other/api#45 · "}[named == "Api#45"]
		if got := specto(t, "pr", named); got.code != 0 || !strings.Contains(got.stdout, want) {
			t.Errorf("pr %s: %+v", named, got)
		}
	}

	checkout := func(branch string) {
		if out, err := exec.Command("git", "symbolic-ref", "HEAD", "refs/heads/"+branch).CombinedOutput(); err != nil {
			t.Fatalf("git: %v\n%s", err, out)
		}
	}
	checkout("feature/login")
	if got := specto(t, "pr"); got.code != 0 || !strings.Contains(got.stdout, " · cam/app#77 · ") {
		t.Errorf("pr on a branch with a pull request: %+v", got)
	}
	checkout("other")
	if got := specto(t, "pr"); got.code != 1 || !strings.Contains(got.stderr, "no pull request for branch other of cam/app") {
		t.Errorf("pr on a branch without one: %+v", got)
	}
}

func TestPullRequestCommandFailures(t *testing.T) {
	isolate(t)
	if got := specto(t, "pr"); got.code != 1 || !strings.Contains(got.stderr, "not inside a git repository") {
		t.Errorf("outside a repository: %+v", got)
	}
	for _, args := range [][]string{{"pr", "x"}, {"pr", "4", "5"}} {
		if got := specto(t, args...); got.code != 2 {
			t.Errorf("specto %v: %+v", args, got)
		}
	}
}

func TestDemoPullRequest(t *testing.T) {
	isolate(t)
	got := specto(t, "--demo", "pr")
	if got.code != 0 || !strings.Contains(got.stdout, "Open pull request · cameronpyne-smith/specto#2") || !strings.Contains(got.stdout, "force-pushed") {
		t.Errorf("got %+v", got)
	}
	if got := specto(t, "--demo", "other"); got.code != 2 {
		t.Errorf("--demo other: %+v", got)
	}
}
