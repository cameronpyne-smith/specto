package github

import (
	"errors"
	"os/exec"
	"strings"
)

func Token(getenv func(string) string, gh func() (string, error)) (string, error) {
	if token := strings.TrimSpace(getenv("GITHUB_TOKEN")); token != "" {
		return token, nil
	}
	out, err := gh()
	if token := strings.TrimSpace(out); err == nil && token != "" {
		return token, nil
	}
	return "", errors.New("no GitHub token: set GITHUB_TOKEN or sign in with gh auth login")
}

func GhAuthToken() (string, error) {
	out, err := exec.Command("gh", "auth", "token").Output()
	return string(out), err
}
