package gitrepo

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"slices"
	"strings"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

func ParseRemote(remote string) (ticket.Repo, error) {
	path, ok := remotePath(remote)
	if !ok {
		return ticket.Repo{}, errors.New("remote is not a GitHub repository address")
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	repo, err := ticket.ParseRepo(path)
	if err != nil {
		return ticket.Repo{}, fmt.Errorf("remote path %w", err)
	}
	return repo, nil
}

func remotePath(remote string) (string, bool) {
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil || u.Host == "" {
			return "", false
		}
		return u.Path, true
	}
	host, path, found := strings.Cut(remote, ":")
	if !found || host == "" || strings.Contains(host, "/") {
		return "", false
	}
	return path, true
}

func Detect(dir string) (ticket.Repo, error) {
	out, err := git(dir, "remote")
	if err != nil {
		return ticket.Repo{}, errors.New("not inside a git repository")
	}
	names := strings.Fields(out)
	var name string
	switch {
	case len(names) == 0:
		return ticket.Repo{}, errors.New("this git repository has no remotes")
	case slices.Contains(names, "origin"):
		name = "origin"
	case len(names) == 1:
		name = names[0]
	default:
		return ticket.Repo{}, fmt.Errorf("this git repository has several remotes and none is origin (%s)", strings.Join(names, ", "))
	}
	remote, err := git(dir, "remote", "get-url", name)
	if err != nil {
		return ticket.Repo{}, fmt.Errorf("cannot read git remote %s: %w", name, err)
	}
	repo, err := ParseRemote(strings.TrimSpace(remote))
	if err != nil {
		return ticket.Repo{}, fmt.Errorf("git remote %s: %w", name, err)
	}
	return repo, nil
}

func Branch(dir string) (string, error) {
	out, err := git(dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if branch := strings.TrimSpace(out); err == nil && branch != "" {
		return branch, nil
	}
	if _, err := git(dir, "rev-parse", "--git-dir"); err != nil {
		return "", errors.New("not inside a git repository")
	}
	return "", errors.New("no branch is checked out")
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return string(out), err
}
