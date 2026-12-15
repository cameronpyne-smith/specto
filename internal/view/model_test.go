package view

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cameronpyne-smith/specto/internal/demo"
	"github.com/cameronpyne-smith/specto/internal/term"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

func sample(paragraphs int) ticket.Ticket {
	var body strings.Builder
	for i := range paragraphs {
		fmt.Fprintf(&body, "<p>Paragraph %d</p>", i)
	}
	return ticket.Ticket{
		Ref:      ticket.Ref{Repo: ticket.Repo{Owner: "cam", Name: "specto"}, Number: 7},
		Title:    "A title",
		BodyHTML: body.String(),
		Timeline: ticket.CommentEntries([]ticket.Comment{
			{Author: "ann", BodyHTML: "<p>First comment</p>"},
			{Author: "bob", BodyHTML: "<p>Second comment</p>" + strings.Repeat("<p>More</p>", 10)},
		}...),
	}
}

func sized(cols, rows, paragraphs int) *model {
	m := newModel("cam/specto#7", func() time.Time { return time.Time{} }, modeOff)
	m.resize(cols, rows)
	m.setTicket(sample(paragraphs))
	return m
}

func keys(m *model, input string) action {
	var d term.Decoder
	last := actionNone
	for _, event := range d.Feed([]byte(input)) {
		last = m.handle(event)
	}
	return last
}

var (
	escapes  = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]|\x1b\][^\x1b]*\x1b\\`)
	rowStart = regexp.MustCompile(`\x1b\[(\d+);1H\x1b\[2K`)
)

func screen(m *model) []string {
	rows := make([]string, m.rows)
	frame := string(m.frame())
	starts := rowStart.FindAllStringSubmatchIndex(frame, -1)
	for i, start := range starts {
		end := len(frame)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		row, _ := strconv.Atoi(frame[start[2]:start[3]])
		rows[row-1] = escapes.ReplaceAllString(frame[start[1]:end], "")
	}
	return rows
}

func TestScrolling(t *testing.T) {
	m := sized(60, 11, 40)
	bottom := m.maxTop()
	if bottom < 50 {
		t.Fatalf("document is only %d lines past the pane", bottom)
	}
	steps := []struct {
		input string
		want  int
	}{
		{"k", 0}, {"j", 1}, {"jj", 3}, {"k", 2}, {"\x1b[B", 3}, {"\x1b[A", 2},
		{"\x04", 7}, {"\x15", 2}, {" ", 11}, {"b", 2}, {"\x1b[6~", 11}, {"\x1b[5~", 2},
		{"\x1b[<65;1;1M", 5}, {"\x1b[<64;1;1M", 2},
		{"G", bottom}, {"j", bottom}, {" ", bottom}, {"gg", 0}, {"\x1b[F", bottom}, {"\x1b[H", 0},
		{"gj", 1}, {"g", 1}, {"kg", 0},
	}
	for _, step := range steps {
		keys(m, step.input)
		if m.top != step.want {
			t.Fatalf("after %q top is %d, want %d", step.input, m.top, step.want)
		}
	}
}

func TestCommentJumps(t *testing.T) {
	m := sized(60, 8, 30)
	first, second := m.doc.Comments[0], m.doc.Comments[1]
	steps := []struct {
		input string
		want  int
	}{
		{"]", first}, {"]", second}, {"]", second}, {"[", first}, {"[", 0}, {"[", 0},
		{"]j[", first}, {"G[", second},
	}
	for _, step := range steps {
		keys(m, step.input)
		if m.top != step.want {
			t.Fatalf("after %q top is %d, want %d (comments at %v)", step.input, m.top, step.want, m.doc.Comments)
		}
	}
	keys(m, "gg]")
	if got := screen(m)[0]; !strings.Contains(got, "── ann") {
		t.Errorf("first row after ] is %q", got)
	}
}

func TestActions(t *testing.T) {
	m := sized(60, 10, 5)
	for input, want := range map[string]action{"q": actionQuit, "\x03": actionQuit, "r": actionReload, "j": actionNone, "x": actionNone} {
		if got := keys(m, input); got != want {
			t.Errorf("%q gave action %v, want %v", input, got, want)
		}
	}
}

func TestFrame(t *testing.T) {
	m := sized(60, 10, 40)
	rows := screen(m)
	if len(rows) != 10 || rows[0] != " A title" {
		t.Fatalf("first row %q of %d", rows[0], len(rows))
	}
	status := rows[9]
	if !strings.HasPrefix(status, " cam/specto#7") || !strings.HasSuffix(status, "Top ") || len([]rune(status)) != 60 {
		t.Errorf("status line %q", status)
	}
	keys(m, "G")
	rows = screen(m)
	if !strings.HasSuffix(rows[9], "End ") || !strings.Contains(strings.Join(rows, "\n"), "More") {
		t.Errorf("end of document:\n%s", strings.Join(rows, "\n"))
	}
	keys(m, "gg\x04\x04\x04")
	if status := screen(m)[9]; !regexp.MustCompile(`\d+% $`).MatchString(status) {
		t.Errorf("status line %q has no percentage", status)
	}
	frame := string(m.frame())
	if !strings.HasPrefix(frame, "\x1b[?2026h") || !strings.HasSuffix(frame, "\x1b[?2026l") {
		t.Error("frame is not wrapped in a synchronised update")
	}
}

func TestStatusHintsAppearWhenThereIsRoom(t *testing.T) {
	wide, narrow := sized(100, 10, 3), sized(40, 10, 3)
	if !strings.Contains(screen(wide)[9], "q quit") {
		t.Errorf("wide status %q", screen(wide)[9])
	}
	if strings.Contains(screen(narrow)[9], "j/k scroll") || !strings.Contains(screen(narrow)[9], "q quit") {
		t.Errorf("narrow status %q", screen(narrow)[9])
	}
	tall := sized(100, 80, 3)
	if !strings.HasSuffix(screen(tall)[79], "All ") {
		t.Errorf("short document status %q", screen(tall)[79])
	}
}

func TestLoadingScreen(t *testing.T) {
	m := newModel("cam/specto#7", time.Now, modeOff)
	m.resize(40, 6)
	rows := screen(m)
	if !strings.Contains(rows[1], "Loading cam/specto#7…") {
		t.Errorf("loading screen:\n%s", strings.Join(rows, "\n"))
	}
	keys(m, "jG]")
	if m.top != 0 {
		t.Errorf("scrolled an empty document to %d", m.top)
	}
}

func TestMessageShowsUntilNextKey(t *testing.T) {
	m := sized(80, 10, 3)
	m.message = "Reload failed: no network"
	if status := screen(m)[9]; !strings.Contains(status, "Reload failed: no network") {
		t.Errorf("status %q", status)
	}
	keys(m, "j")
	if status := screen(m)[9]; strings.Contains(status, "Reload failed") {
		t.Errorf("message still shown: %q", status)
	}
}

func TestResizeKeepsPlaceAndFits(t *testing.T) {
	m := sized(100, 20, 60)
	keys(m, "G")
	top := m.top
	m.resize(100, 10)
	if m.top != top {
		t.Errorf("after shrinking, top moved from %d to %d", top, m.top)
	}
	m.resize(100, 40)
	if m.top != m.maxTop() {
		t.Errorf("after growing, top %d is past the end %d", m.top, m.maxTop())
	}
	m.scrollTo(m.maxTop() / 2)
	m.resize(30, 10)
	if got, half := m.top, m.maxTop()/2; got < half-2 || got > half+2 {
		t.Errorf("after narrowing, top %d is not near the middle %d", got, half)
	}
	for _, size := range [][2]int{{30, 10}, {12, 3}, {5, 2}, {200, 50}} {
		m.resize(size[0], size[1])
		for i, row := range screen(m) {
			if width := len([]rune(row)); width > size[0] {
				t.Errorf("at %dx%d row %d is %d wide: %q", size[0], size[1], i, width, row)
			}
		}
	}
}

func TestFoldingKeepsTheDetailsInPlace(t *testing.T) {
	found := sample(0)
	found.BodyHTML = `<details><summary>First</summary>` + strings.Repeat("<p>Long</p>", 30) + `</details>` +
		strings.Repeat("<p>Between</p>", 30) +
		`<details><summary>Second</summary><p>Inside</p></details>` + strings.Repeat("<p>After</p>", 30)
	m := newModel("cam/specto#7", func() time.Time { return time.Time{} }, modeOff)
	m.resize(80, 12)
	m.setTicket(found)

	row := func(text string) int {
		for i, line := range screen(m) {
			if strings.Contains(line, text) {
				return i
			}
		}
		return -1
	}
	for row("▸ Second") != 3 {
		if m.top == m.maxTop() {
			t.Fatalf("never reached the second details:\n%s", strings.Join(screen(m), "\n"))
		}
		keys(m, "j")
	}
	if !strings.Contains(screen(m)[m.rows-1], "o fold") {
		t.Errorf("status line has no fold hint: %q", screen(m)[m.rows-1])
	}

	keys(m, "o")
	if row("▾ Second") != 3 || row("Inside") != 4 {
		t.Errorf("after unfolding:\n%s", strings.Join(screen(m), "\n"))
	}
	keys(m, "o")
	if row("▸ Second") != 3 || row("Inside") != -1 {
		t.Errorf("after folding again:\n%s", strings.Join(screen(m), "\n"))
	}
}

func TestEventsShowOnPullRequestsAndHideOnTickets(t *testing.T) {
	open := func(found ticket.Ticket) *model {
		m := newModel("demo", func() time.Time { return time.Time{} }, modeOff)
		m.resize(150, 400)
		m.setTicket(found)
		return m
	}
	shows := func(m *model, text string) bool {
		return strings.Contains(strings.Join(screen(m), "\n"), text)
	}

	pr := open(demo.PullRequest(time.Time{}))
	if !shows(pr, "force-pushed") || !shows(pr, "t events") {
		t.Fatalf("a pull request opens without its events:\n%s", strings.Join(screen(pr), "\n"))
	}
	keys(pr, "t")
	if shows(pr, "force-pushed") || !shows(pr, "warden requested changes") {
		t.Errorf("after t:\n%s", strings.Join(screen(pr), "\n"))
	}
	pr.setTicket(demo.PullRequest(time.Time{}))
	if shows(pr, "force-pushed") {
		t.Error("reloading brought the events back")
	}

	closed := sample(1)
	closed.Timeline = append(closed.Timeline, ticket.Entry{Event: &ticket.Event{Kind: ticket.EventClosed, Actor: "ann"}})
	issue := open(closed)
	if shows(issue, "closed this") || !shows(issue, "t events") {
		t.Fatalf("a ticket opens showing its events:\n%s", strings.Join(screen(issue), "\n"))
	}
	keys(issue, "t")
	if !shows(issue, "ann closed this") {
		t.Errorf("after t:\n%s", strings.Join(screen(issue), "\n"))
	}

	plain := open(sample(1))
	if shows(plain, "t events") {
		t.Error("a ticket without events offers to show them")
	}
}

func TestCommentJumpsStopAtReviewsAndOpenThreads(t *testing.T) {
	m := newModel("demo", func() time.Time { return time.Time{} }, modeOff)
	m.resize(100, 12)
	m.setTicket(demo.PullRequest(time.Time{}))
	var seen []string
	for range 5 {
		keys(m, "]")
		seen = append(seen, strings.TrimSpace(strings.Trim(screen(m)[0], "─ ")))
	}
	want := []string{"mate approved", "warden requested changes", "lamp.go:25 outdated", "lamp.go:45-48", "keeper ·"}
	for i, text := range want {
		if !strings.Contains(seen[i], text) {
			t.Errorf("stop %d is %q, want it to contain %q", i, seen[i], text)
		}
	}
}
