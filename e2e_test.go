package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

var (
	buildOnce sync.Once
	binary    string
	buildErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if binary != "" {
		os.RemoveAll(filepath.Dir(binary))
	}
	os.Exit(code)
}

func built(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "specto-e2e")
		if err != nil {
			buildErr = err
			return
		}
		binary = filepath.Join(dir, "specto")
		if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return binary
}

type pane struct {
	t   *testing.T
	env []string
}

func openPane(t *testing.T, cols, rows int, command string) *pane {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping terminal tests in short mode")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	p := &pane{t: t}
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "TMUX") {
			p.env = append(p.env, entry)
		}
	}
	p.env = append(p.env, "TMUX_TMPDIR="+t.TempDir(), "TERM=xterm-256color")
	t.Cleanup(func() { p.tmux("kill-server") })
	if out, err := p.tmux("-f", "/dev/null", "new-session", "-d", "-x", fmt.Sprint(cols), "-y", fmt.Sprint(rows),
		command+`; echo "exit:$?"; sleep 60`, ";", "set", "-g", "status", "off"); err != nil {
		t.Fatalf("cannot start tmux: %v\n%s", err, out)
	}
	return p
}

func (p *pane) tmux(args ...string) (string, error) {
	cmd := exec.Command("tmux", args...)
	cmd.Env = p.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (p *pane) screen() string {
	out, err := p.tmux("capture-pane", "-p")
	if err != nil {
		p.t.Fatalf("cannot read the pane: %v\n%s", err, out)
	}
	return strings.TrimSuffix(out, "\n")
}

func (p *pane) press(keys ...string) {
	p.t.Helper()
	for _, key := range keys {
		if out, err := p.tmux("send-keys", key); err != nil {
			p.t.Fatalf("cannot send %q: %v\n%s", key, err, out)
		}
	}
}

func (p *pane) wait(what string, ready func(rows []string) bool) []string {
	p.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		rows := strings.Split(p.screen(), "\n")
		if ready(rows) {
			return rows
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("timed out waiting for %s; the pane shows:\n%s", what, strings.Join(rows, "\n"))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func contains(text string) func([]string) bool {
	return func(rows []string) bool { return strings.Contains(strings.Join(rows, "\n"), text) }
}

func last(rows []string) string {
	return rows[len(rows)-1]
}

func TestViewerInATerminal(t *testing.T) {
	p := openPane(t, 80, 24, built(t)+" --demo")

	rows := p.wait("the demo ticket", contains("Rendering test ticket (kitchen sink)"))
	if rows[0] != " Rendering test ticket (kitchen sink)" {
		t.Errorf("first row %q", rows[0])
	}
	if !strings.Contains(rows[1], "Open issue · cameronpyne-smith/specto#1") {
		t.Errorf("second row %q", rows[1])
	}
	if status := last(rows); !strings.HasPrefix(status, " cameronpyne-smith/specto#1") || !strings.HasSuffix(status, "Top") {
		t.Errorf("status row %q", status)
	}

	p.press("j")
	p.wait("one line of scrolling", func(rows []string) bool { return strings.Contains(rows[0], "Open issue") })

	p.press("G")
	rows = p.wait("the end", contains("The last comment. Short."))
	if !strings.HasSuffix(last(rows), "End") {
		t.Errorf("status row at the end %q", last(rows))
	}

	p.press("g", "g")
	p.wait("the top again", func(rows []string) bool { return strings.Contains(rows[0], "Rendering test ticket") })

	p.press("]")
	p.wait("the first comment", contains(" ── octocat · 2 days ago"))

	p.press("[", "PageDown")
	p.wait("a page of scrolling", func(rows []string) bool { return !strings.Contains(rows[0], "Rendering test ticket") })

	p.press("q")
	rows = p.wait("the viewer to exit", contains("exit:0"))
	if strings.Contains(strings.Join(rows, "\n"), "Heading") {
		t.Errorf("ticket text left on the normal screen:\n%s", strings.Join(rows, "\n"))
	}
}

func TestViewerFollowsPaneSize(t *testing.T) {
	p := openPane(t, 100, 30, built(t)+" --demo")
	p.wait("the demo ticket", contains("Rendering test ticket"))

	for _, size := range [][2]int{{46, 12}, {120, 40}, {30, 8}} {
		cols, rows := size[0], size[1]
		if out, err := p.tmux("resize-window", "-x", fmt.Sprint(cols), "-y", fmt.Sprint(rows)); err != nil {
			t.Fatalf("cannot resize: %v\n%s", err, out)
		}
		got := p.wait(fmt.Sprintf("a redraw at %dx%d", cols, rows), func(got []string) bool {
			status := last(got)
			return len(got) == rows && strings.HasPrefix(status, " cameronpyne-smith/spect") && utf8.RuneCountInString(status) >= cols-1
		})
		for i, row := range got {
			if width := utf8.RuneCountInString(row); width > cols {
				t.Errorf("at %dx%d row %d is %d wide: %q", cols, rows, i, width, row)
			}
		}
	}
	p.press("q")
	p.wait("the viewer to exit", contains("exit:0"))
}

func TestViewerQuitsOnInterruptKey(t *testing.T) {
	p := openPane(t, 60, 12, built(t)+" --demo")
	p.wait("the demo ticket", contains("Rendering test ticket"))
	p.press("C-c")
	p.wait("the viewer to exit", contains("exit:0"))
}

func TestPullRequestViewsInATerminal(t *testing.T) {
	p := openPane(t, 110, 24, built(t)+" --demo pr")

	p.wait("the demo pull request", contains("Open pull request · cameronpyne-smith/specto#2"))
	p.wait("its checks", contains("✗ lint  CI · failed in 4s"))

	p.press("Tab")
	p.wait("the files view", contains("Files changed · 6 files · +2407 −17"))
	p.press("]", "n")
	rows := p.wait("the first hunk", func(rows []string) bool { return strings.HasPrefix(rows[0], " @@ -8,17 +8,21 @@") })
	if !strings.Contains(last(rows), "file 1/6") {
		t.Errorf("status row %q", last(rows))
	}

	p.press("Tab")
	p.wait("the conversation again", contains("rendering-test-pr → main"))
	p.press("l")
	p.wait("the links list", contains("› #1 Rendering test ticket (kitchen sink) · issue, open"))
	p.press("Enter")
	rows = p.wait("the linked ticket", contains("Open issue · cameronpyne-smith/specto#1"))
	if !strings.HasPrefix(last(rows), " ← 1 · cameronpyne-smith/specto#1") {
		t.Errorf("status row %q", last(rows))
	}
	p.press("BSpace")
	p.wait("the pull request again", contains("Open pull request · cameronpyne-smith/specto#2"))

	p.press("/", "w", "a", "r", "d", "e", "n", "Enter")
	rows = p.wait("a search", func(rows []string) bool { return strings.HasPrefix(last(rows), " /warden ") })
	if !strings.Contains(strings.Join(rows[:len(rows)-1], "\n"), "warden") {
		t.Errorf("no match on screen:\n%s", strings.Join(rows, "\n"))
	}
}
