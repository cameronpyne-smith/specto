package view

import (
	"encoding/base64"
	"errors"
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

func openDemoPullRequest(t *testing.T, cols, rows int) *model {
	t.Helper()
	m := newModel("demo", func() time.Time { return time.Time{} }, modeOff)
	m.changes.available = true
	m.resize(cols, rows)
	m.setTicket(demo.PullRequest(time.Time{}))
	return m
}

func deliverFiles(t *testing.T, m *model) {
	t.Helper()
	jobs := m.takeJobs()
	if len(jobs) != 1 || !jobs[0].files || jobs[0].ref != m.ticket.Ref {
		t.Fatalf("jobs %+v, want one request for the files", jobs)
	}
	files, err := demo.Files()
	m.filesLoaded(jobs[0].ref, files, err)
}

func TestFilesViewLoadsOnTabAndRemembersBothPlaces(t *testing.T) {
	m := openDemoPullRequest(t, 100, 20)
	keys(m, "jjj")
	keys(m, "\t")
	if got := strings.Join(screen(m), "\n"); !strings.Contains(got, "Loading files…") {
		t.Fatalf("before the files arrive:\n%s", got)
	}
	deliverFiles(t, m)
	if got := screen(m); !strings.Contains(got[0], "Files changed · 6 files") || !strings.Contains(got[len(got)-1], "file 1/6") {
		t.Fatalf("files view:\n%s", strings.Join(got, "\n"))
	}
	keys(m, "]]")
	if got := screen(m); !strings.Contains(got[0], "old_log.md") || !strings.Contains(got[len(got)-1], "file 2/6") {
		t.Fatalf("after ]]:\n%s", strings.Join(got, "\n"))
	}
	filesTop := m.top
	keys(m, "\t")
	if m.top != 3 || !strings.Contains(strings.Join(screen(m), "\n"), "rendering-test-pr → main") {
		t.Errorf("back in the conversation at %d:\n%s", m.top, strings.Join(screen(m), "\n"))
	}
	keys(m, "\t")
	if m.top != filesTop || len(m.takeJobs()) != 0 {
		t.Errorf("returning to the files view: top %d, want %d", m.top, filesTop)
	}
}

func TestFilesViewFolding(t *testing.T) {
	m := openDemoPullRequest(t, 100, 20)
	keys(m, "\t")
	deliverFiles(t, m)
	first := func() string { return screen(m)[0] }

	keys(m, "]")
	if !strings.Contains(first(), "▾ M internal/demo/testdata/sample/lamp.go") {
		t.Fatalf("first file header: %q", first())
	}
	keys(m, "n")
	if !strings.HasPrefix(strings.TrimSpace(first()), "@@ -8,17 +8,21 @@") {
		t.Errorf("after n: %q", first())
	}
	keys(m, "n")
	if !strings.HasPrefix(strings.TrimSpace(first()), "@@ -37,12 +41,12 @@") {
		t.Errorf("after nn: %q", first())
	}
	keys(m, "N")
	if !strings.HasPrefix(strings.TrimSpace(first()), "@@ -8,17 +8,21 @@") {
		t.Errorf("after nnN: %q", first())
	}
	keys(m, "jj\r")
	if !strings.Contains(first(), "▸ M internal/demo/testdata/sample/lamp.go") || strings.Contains(strings.Join(screen(m), "\n"), "type Lamp struct") {
		t.Errorf("after folding from inside the file:\n%s", strings.Join(screen(m), "\n"))
	}
	keys(m, "\r")
	if !strings.Contains(first(), "▾ M internal/demo/testdata/sample/lamp.go") {
		t.Errorf("after unfolding: %q", first())
	}

	keys(m, "o")
	if got := strings.Join(screen(m), "\n"); strings.Contains(got, "▾") || !strings.Contains(got, "▸ M internal/demo/testdata/sample/lamp.go") {
		t.Errorf("after folding everything:\n%s", got)
	}
	keys(m, "o")
	open := 0
	for _, section := range m.doc.Files {
		if section.Open {
			open++
		}
	}
	if open != 6 {
		t.Errorf("%d files open after unfolding everything", open)
	}
}

func TestFilesViewIsOnlyForPullRequests(t *testing.T) {
	m := sized(100, 20, 3)
	m.changes.available = true
	keys(m, "\t")
	if m.changes.showing || len(m.takeJobs()) != 0 || !strings.Contains(screen(m)[m.rows-1], "Only pull requests have a files view") {
		t.Errorf("status %q", screen(m)[m.rows-1])
	}

	pr := openDemoPullRequest(t, 100, 20)
	keys(pr, "\t")
	jobs := pr.takeJobs()
	pr.filesLoaded(jobs[0].ref, nil, errors.New("no network"))
	if got := screen(pr)[0]; !strings.Contains(got, "Could not load the files: no network") {
		t.Errorf("after a failure: %q", got)
	}
	pr.setTicket(demo.PullRequest(time.Time{}))
	deliverFiles(t, pr)
	if got := screen(pr)[0]; !strings.Contains(got, "Files changed") {
		t.Errorf("after reloading: %q", got)
	}
}

func TestLinksListOpensInPlaceAndBackspaceReturns(t *testing.T) {
	m := openDemoPullRequest(t, 110, 20)
	if !strings.Contains(screen(m)[m.rows-1], "l links") {
		t.Errorf("status %q", screen(m)[m.rows-1])
	}
	keys(m, "jjjj")
	keys(m, "l")
	got := screen(m)
	if !strings.Contains(got[0], "Linked and mentioned in cameronpyne-smith/specto#2") || !strings.Contains(got[2], "Closes") ||
		!strings.Contains(got[3], "› #1 Rendering test ticket") || !strings.Contains(got[6], "  cameronpyne-smith/tickets#31 Wiring audit · issue, closed") {
		t.Fatalf("links list:\n%s", strings.Join(got, "\n"))
	}
	if !strings.Contains(got[m.rows-1], "Enter open") {
		t.Errorf("status %q", got[m.rows-1])
	}
	keys(m, "jjj")
	if !strings.Contains(screen(m)[6], "› cameronpyne-smith/tickets#31") {
		t.Errorf("after moving down:\n%s", strings.Join(screen(m), "\n"))
	}
	keys(m, "k")
	if act := keys(m, "\r"); act != actionOpen || m.target.String() != "cameronpyne-smith/specto#1" || m.picker != nil {
		t.Fatalf("Enter gave action %v for %v", act, m.target)
	}

	m.opened(demo.Ticket(time.Time{}))
	got = screen(m)
	if m.top != 0 || !strings.Contains(got[0], "Rendering test ticket (kitchen sink)") || !strings.HasPrefix(got[m.rows-1], " ← 1 · cameronpyne-smith/specto#1") {
		t.Fatalf("after opening:\n%s", strings.Join(got, "\n"))
	}
	keys(m, "jj\x7f")
	got = screen(m)
	if m.top != 4 || len(m.history) != 0 || !strings.HasPrefix(got[m.rows-1], " cameronpyne-smith/specto#2") || m.ticket.Kind != ticket.PullRequest {
		t.Errorf("after going back, top %d:\n%s", m.top, strings.Join(got, "\n"))
	}
	keys(m, "\x7f")
	if !strings.Contains(screen(m)[m.rows-1], "Nothing to go back to") {
		t.Errorf("status %q", screen(m)[m.rows-1])
	}

	keys(m, "l")
	keys(m, "q")
	if m.picker != nil || m.ticket.Kind != ticket.PullRequest {
		t.Error("q did not close the links list")
	}
	plain := sized(100, 20, 3)
	keys(plain, "l")
	if plain.picker != nil || !strings.Contains(screen(plain)[plain.rows-1], "Nothing is linked or mentioned here") {
		t.Errorf("status %q", screen(plain)[plain.rows-1])
	}
}

func TestGoingBackRestoresTheFilesView(t *testing.T) {
	m := openDemoPullRequest(t, 110, 20)
	keys(m, "\t")
	deliverFiles(t, m)
	keys(m, "]]")
	top := m.top
	m.opened(demo.Ticket(time.Time{}))
	if m.changes.showing || len(m.takeJobs()) != 0 {
		t.Fatal("the files view carried over to a ticket")
	}
	keys(m, "\x7f")
	if !m.changes.showing {
		t.Fatal("going back did not return to the files view")
	}
	deliverFiles(t, m)
	if m.top != top || !strings.Contains(screen(m)[0], "old_log.md") {
		t.Errorf("top %d, want %d:\n%s", m.top, top, strings.Join(screen(m), "\n"))
	}
}

func TestSearchJumpsBetweenMatchesAndMarksThem(t *testing.T) {
	m := sized(100, 10, 40)
	keys(m, "/")
	keys(m, "PARAGRAPH 3")
	if got := screen(m)[m.rows-1]; !strings.HasPrefix(got, " /PARAGRAPH 3▏") || !strings.Contains(got, "Enter search") {
		t.Fatalf("while typing: %q", got)
	}
	keys(m, "\x7f\x7f 2\r")
	first := screen(m)
	if !strings.Contains(first[0], "Paragraph 2") || !strings.HasPrefix(first[m.rows-1], " /PARAGRAPH 2 ") || !strings.Contains(first[m.rows-1], "n/N match") {
		t.Fatalf("after searching:\n%s", strings.Join(first, "\n"))
	}
	if frame := string(m.frame()); !strings.Contains(frame, "\x1b[0;1;7mParagraph 2\x1b[0m") {
		t.Errorf("the match is not marked in %q", frame)
	}
	var tops []string
	for range 11 {
		keys(m, "n")
		tops = append(tops, strings.TrimSpace(screen(m)[0]))
	}
	if tops[0] != "Paragraph 20" || tops[9] != "Paragraph 29" || tops[10] != "Paragraph 29" {
		t.Errorf("n went through %v", tops)
	}
	keys(m, "N")
	if got := strings.TrimSpace(screen(m)[0]); got != "Paragraph 28" {
		t.Errorf("N went to %q", got)
	}
	m.resize(60, 10)
	keys(m, "N")
	if got := strings.TrimSpace(screen(m)[0]); got != "Paragraph 27" {
		t.Errorf("after a resize N went to %q", got)
	}

	var d term.Decoder
	d.Feed([]byte("\x1b"))
	for _, event := range d.Flush() {
		m.handle(event)
	}
	if m.search.query != "" || strings.Contains(string(m.frame()), "\x1b[0;1;7m") {
		t.Error("Esc did not clear the search")
	}

	keys(m, "/nothing like this\r")
	if got := screen(m)[m.rows-1]; !strings.Contains(got, "No match for nothing like this") || m.search.query != "" {
		t.Errorf("status %q", got)
	}
	keys(m, "/q\x7f\x7f")
	if m.search.typing || keys(m, "q") != actionQuit {
		t.Error("backspacing past the start did not leave search entry")
	}
}

func TestCopyingTheBranchOrAddress(t *testing.T) {
	copied := func(m *model) string {
		frame := string(m.frame())
		_, rest, found := strings.Cut(frame, "\x1b]52;c;")
		if !found {
			return ""
		}
		encoded, _, _ := strings.Cut(rest, "\x07")
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		return string(decoded)
	}
	pr := openDemoPullRequest(t, 100, 20)
	keys(pr, "y")
	if !strings.Contains(screen(pr)[pr.rows-1], "Copied rendering-test-pr") {
		t.Errorf("status %q", screen(pr)[pr.rows-1])
	}
	keys(pr, "y")
	if got := copied(pr); got != "rendering-test-pr" {
		t.Errorf("y copied %q", got)
	}
	if got := copied(pr); got != "" {
		t.Errorf("the next frame copied %q again", got)
	}
	keys(pr, "Y")
	if got := copied(pr); got != "https://github.com/cameronpyne-smith/specto/pull/2" {
		t.Errorf("Y copied %q", got)
	}
	issue := sized(100, 20, 2)
	issue.ticket.URL = "https://github.com/cam/specto/issues/7"
	keys(issue, "y")
	if got := copied(issue); got != "https://github.com/cam/specto/issues/7" {
		t.Errorf("y on a ticket copied %q", got)
	}
}
