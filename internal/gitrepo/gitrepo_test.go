package gitrepo

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

func TestParseRemote(t *testing.T) {
	want := ticket.Repo{Owner: "cam", Name: "specto"}
	valid := []string{
		"git@github.com:cam/specto.git",
		"git@github.com:cam/specto",
		"git@github-work:cam/specto.git",
		"github.com:cam/specto.git",
		"https://github.com/cam/specto.git",
		"https://github.com/cam/specto",
		"https://github.com/cam/specto/",
		"https://user:secret@github.com/cam/specto.git",
		"ssh://git@github.com/cam/specto.git",
		"ssh://git@github.com:22/cam/specto.git",
		"git://github.com/cam/specto.git",
	}
	for _, in := range valid {
		got, err := ParseRemote(in)
		if err != nil {
			t.Errorf("ParseRemote(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("ParseRemote(%q) = %v, want %v", in, got, want)
		}
	}

	invalid := []string{
		"", "/srv/git/specto.git", "../specto", "specto",
		"https://github.com/specto.git",
		"https://gitlab.com/group/sub/specto.git",
		"git@github.com:specto.git",
	}
	for _, in := range invalid {
		if got, err := ParseRemote(in); err == nil {
			t.Errorf("ParseRemote(%q) = %v, expected an error", in, got)
		}
	}
}

func TestParseRemoteErrorHidesCredentials(t *testing.T) {
	_, err := ParseRemote("https://user:secret@github.com/specto.git")
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("error leaks the password: %q", err)
	}
}

func repository(t *testing.T, remotes map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	for name, url := range remotes {
		run("remote", "add", name, url)
	}
	return dir
}

func TestDetect(t *testing.T) {
	cases := []struct {
		name    string
		remotes map[string]string
		want    ticket.Repo
	}{
		{
			"origin",
			map[string]string{"origin": "git@github.com:cam/specto.git"},
			ticket.Repo{Owner: "cam", Name: "specto"},
		},
		{
			"origin preferred over others",
			map[string]string{"upstream": "git@github.com:up/stream.git", "origin": "https://github.com/cam/fork.git"},
			ticket.Repo{Owner: "cam", Name: "fork"},
		},
		{
			"sole remote with another name",
			map[string]string{"github": "git@github.com:cam/specto.git"},
			ticket.Repo{Owner: "cam", Name: "specto"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Detect(repository(t, c.remotes))
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("Detect = %v, want %v", got, c.want)
			}
		})
	}
}

func TestDetectErrors(t *testing.T) {
	t.Run("no remotes", func(t *testing.T) {
		if got, err := Detect(repository(t, nil)); err == nil {
			t.Errorf("Detect = %v, expected an error", got)
		}
	})
	t.Run("several remotes without origin", func(t *testing.T) {
		dir := repository(t, map[string]string{
			"one": "git@github.com:a/b.git",
			"two": "git@github.com:c/d.git",
		})
		_, err := Detect(dir)
		if err == nil {
			t.Fatal("expected an error")
		}
		for _, name := range []string{"one", "two"} {
			if !strings.Contains(err.Error(), name) {
				t.Errorf("error %q does not list remote %q", err, name)
			}
		}
	})
	t.Run("not a repository", func(t *testing.T) {
		t.Setenv("GIT_CEILING_DIRECTORIES", "/")
		if got, err := Detect(t.TempDir()); err == nil {
			t.Errorf("Detect = %v, expected an error", got)
		}
	})
}
