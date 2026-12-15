package github

import (
	"errors"
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestTokenPrefersEnvironment(t *testing.T) {
	got, err := Token(env(map[string]string{"GITHUB_TOKEN": " from-env\n"}), func() (string, error) {
		t.Fatal("gh was run")
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "from-env" {
		t.Errorf("token %q", got)
	}
}

func TestTokenFallsBackToGh(t *testing.T) {
	got, err := Token(env(nil), func() (string, error) { return "from-gh\n", nil })
	if err != nil {
		t.Fatal(err)
	}
	if got != "from-gh" {
		t.Errorf("token %q", got)
	}
}

func TestTokenUnavailable(t *testing.T) {
	sources := map[string]func() (string, error){
		"gh fails":          func() (string, error) { return "", errors.New("exit status 1") },
		"gh prints nothing": func() (string, error) { return "\n", nil },
	}
	for name, gh := range sources {
		_, err := Token(env(nil), gh)
		if err == nil {
			t.Errorf("%s: expected an error", name)
			continue
		}
		for _, hint := range []string{"GITHUB_TOKEN", "gh auth login"} {
			if !strings.Contains(err.Error(), hint) {
				t.Errorf("%s: error %q does not mention %s", name, err, hint)
			}
		}
	}
}
