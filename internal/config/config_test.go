package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadMissingFileIsEmpty(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Tickets) != 0 {
		t.Errorf("Tickets = %v, want empty", cfg.Tickets)
	}
}

func TestLoadTickets(t *testing.T) {
	path := write(t, `{
		"tickets": {
			"*": "work-org/platform",
			"Cam/Some-App": "cam/some-app-tickets"
		}
	}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]ticket.Repo{
		"*":            {Owner: "work-org", Name: "platform"},
		"cam/some-app": {Owner: "cam", Name: "some-app-tickets"},
	}
	if len(cfg.Tickets) != len(want) {
		t.Fatalf("Tickets = %v, want %v", cfg.Tickets, want)
	}
	for key, repo := range want {
		if cfg.Tickets[key] != repo {
			t.Errorf("Tickets[%q] = %v, want %v", key, cfg.Tickets[key], repo)
		}
	}
}

func TestLoadEmptyObject(t *testing.T) {
	cfg, err := Load(write(t, `{}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Tickets) != 0 {
		t.Errorf("Tickets = %v, want empty", cfg.Tickets)
	}
}

func TestLoadRejects(t *testing.T) {
	cases := map[string]string{
		"malformed JSON":              `{"tickets": `,
		"unknown setting":             `{"ticket": {}}`,
		"trailing content":            `{} {}`,
		"bad target":                  `{"tickets": {"*": "platform"}}`,
		"bad source":                  `{"tickets": {"some-app": "cam/tickets"}}`,
		"sources differ only by case": `{"tickets": {"cam/app": "a/b", "Cam/App": "c/d"}}`,
		"wrong type":                  `{"tickets": ["a/b"]}`,
		"unknown image mode":          `{"images": "kitty"}`,
	}
	for name, content := range cases {
		path := write(t, content)
		_, err := Load(path)
		if err == nil {
			t.Errorf("%s: expected an error", name)
			continue
		}
		if !strings.Contains(err.Error(), path) {
			t.Errorf("%s: error %q does not name the file", name, err)
		}
	}
}

func TestPathFollowsXDG(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "specto", "config.json"); got != want {
		t.Errorf("Path() = %q, want %q", got, want)
	}
}

func TestPathDefaultsToDotConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", home)
	got, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".config", "specto", "config.json"); got != want {
		t.Errorf("Path() = %q, want %q", got, want)
	}
}

func TestLoadImages(t *testing.T) {
	missing, err := Load(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil || missing.Images != ImagesAuto {
		t.Errorf("missing file: %q, %v", missing.Images, err)
	}
	for content, want := range map[string]string{
		`{}`:                   ImagesAuto,
		`{"images": "auto"}`:   ImagesAuto,
		`{"images": "sixel"}`:  ImagesSixel,
		`{"images": "blocks"}`: ImagesBlocks,
		`{"images": "off"}`:    ImagesOff,
	} {
		cfg, err := Load(write(t, content))
		if err != nil || cfg.Images != want {
			t.Errorf("%s: %q, %v", content, cfg.Images, err)
		}
	}
}
