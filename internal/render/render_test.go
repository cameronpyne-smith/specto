package render

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cameronpyne-smith/specto/internal/demo"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

var update = flag.Bool("update", false, "rewrite the snapshot files")

const base = "https://github.com/example/lighthouse/issues/12"

func dumpColour(prefix string, c Color) string {
	if index, ok := c.Index(); ok {
		return fmt.Sprintf("%s%d", prefix, index)
	}
	if r, g, b, ok := c.RGB(); ok {
		return fmt.Sprintf("%s#%02x%02x%02x", prefix, r, g, b)
	}
	return ""
}

func dumpSpan(span Span) string {
	var attrs []string
	flags := []struct {
		on   bool
		name string
	}{
		{span.Style.Bold, "b"}, {span.Style.Dim, "d"}, {span.Style.Italic, "i"},
		{span.Style.Underline, "u"}, {span.Style.Strike, "s"}, {span.Style.Reverse, "r"},
	}
	for _, flag := range flags {
		if flag.on {
			attrs = append(attrs, flag.name)
		}
	}
	for _, colour := range []string{dumpColour("fg", span.Style.Fg), dumpColour("bg", span.Style.Bg)} {
		if colour != "" {
			attrs = append(attrs, colour)
		}
	}
	if span.Link != "" {
		attrs = append(attrs, "@"+span.Link)
	}
	if len(attrs) == 0 {
		return span.Text
	}
	return "⟦" + span.Text + "⟧(" + strings.Join(attrs, " ") + ")"
}

func dumpLines(lines []Line) string {
	var b strings.Builder
	for _, line := range lines {
		for _, span := range line.Spans {
			b.WriteString(dumpSpan(span))
		}
		if line.Image != nil {
			fmt.Fprintf(&b, "<image %d row %d>", line.Image.Image, line.Image.Row)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func plain(lines []Line) string {
	var b strings.Builder
	for _, line := range lines {
		b.WriteString(line.Text())
		if line.Image != nil {
			fmt.Fprintf(&b, "<image %d row %d>", line.Image.Image, line.Image.Row)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func dumpDocument(doc Document) string {
	var b strings.Builder
	b.WriteString(dumpLines(doc.Lines))
	b.WriteString("--- images\n")
	for i, image := range doc.Images {
		fmt.Fprintf(&b, "%d: line %d col %d size %dx%d alt %q url %s link %s\n",
			i, image.Line, image.Col, image.Cols, image.Rows, image.Alt, image.URL, image.Link)
	}
	fmt.Fprintf(&b, "--- comments at lines %v\n", doc.Comments)
	return b.String()
}

func read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func snapshot(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/render -update to create it)", err)
	}
	if got == string(want) {
		return
	}
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
	for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			t.Fatalf("%s differs at line %d\n got: %s\nwant: %s", name, i+1, g, w)
		}
	}
}

func body(source string, width int) []Line {
	l := &layouter{expand: true}
	return l.body(source, base, width)
}

func bodyText(source string, width int) string {
	return plain(body(source, width))
}

func expect(t *testing.T, source string, width int, want string) {
	t.Helper()
	want = strings.TrimPrefix(want, "\n")
	if got := bodyText(source, width); got != want {
		t.Errorf("rendering %q at width %d\n got:\n%s\nwant:\n%s", source, width, got, want)
	}
}

func TestKitchenSinkSnapshots(t *testing.T) {
	source := read(t, "kitchen-sink.html")
	for _, width := range []int{100, 60, 32} {
		snapshot(t, fmt.Sprintf("kitchen-sink.%d.golden", width), dumpLines(body(source, width)))
	}
}

func sampleTicket(t *testing.T) ticket.Ticket {
	t.Helper()
	created := time.Date(2026, 3, 4, 9, 15, 0, 0, time.UTC)
	return ticket.Ticket{
		Ref:       ticket.Ref{Repo: ticket.Repo{Owner: "example", Name: "lighthouse"}, Number: 12},
		Kind:      ticket.Issue,
		Title:     "Lighthouse lamp flickers at dusk, and the keeper would like it to stop doing that before the spring refit",
		URL:       base,
		State:     ticket.Open,
		Author:    "keeper",
		CreatedAt: created,
		Labels: []ticket.Label{
			{Name: "bug", Color: "d73a4a"}, {Name: "needs triage", Color: "ededed"}, {Name: "odd", Color: "nope"},
		},
		Assignees: []string{"keeper", "mate"},
		Milestone: "Spring refit",
		BodyHTML:  `<p dir="auto">The lamp <strong>flickers</strong>.</p><p><img src="https://example.com/lamp.png" alt="The lamp"></p>`,
		Timeline: ticket.CommentEntries([]ticket.Comment{
			{Author: "mate", CreatedAt: created.Add(45 * time.Minute), URL: base + "#issuecomment-1", BodyHTML: read(t, "comment-1.html")},
			{Author: "ghost", CreatedAt: created.Add(26 * time.Hour), URL: base + "#issuecomment-2", BodyHTML: `<p>Buy <a href="https://example.com">lamps</a></p>`, Hidden: true, HiddenReason: "spam"},
			{Author: "keeper", CreatedAt: created.Add(72 * time.Hour), URL: base + "#issuecomment-3", BodyHTML: ""},
		}...),
	}
}

func TestTicketSnapshot(t *testing.T) {
	now := time.Date(2026, 3, 8, 9, 15, 0, 0, time.UTC)
	doc := Ticket(sampleTicket(t), Options{Width: 72, Now: now})
	snapshot(t, "ticket.72.golden", dumpDocument(doc))

	withImages := Ticket(sampleTicket(t), Options{Width: 72, Now: now, ImageCells: func(ImageRequest) (int, int, bool) {
		return 30, 4, true
	}})
	snapshot(t, "ticket.images.72.golden", dumpDocument(withImages))
}

func TestTicketWidthIsCapped(t *testing.T) {
	doc := Ticket(sampleTicket(t), Options{Width: 400, Now: time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC)})
	for i, line := range doc.Lines {
		if line.Width() > MaxWidth {
			t.Errorf("line %d is %d columns wide: %q", i, line.Width(), line.Text())
		}
	}
}

func TestStates(t *testing.T) {
	cases := []struct {
		kind  ticket.Kind
		state ticket.State
		want  string
	}{
		{ticket.Issue, ticket.Open, "Open issue"},
		{ticket.Issue, ticket.Completed, "Closed issue"},
		{ticket.Issue, ticket.NotPlanned, "Closed issue (not planned)"},
		{ticket.PullRequest, ticket.Open, "Open pull request"},
		{ticket.PullRequest, ticket.Draft, "Draft pull request"},
		{ticket.PullRequest, ticket.Merged, "Merged pull request"},
		{ticket.PullRequest, ticket.Closed, "Closed pull request"},
	}
	for _, c := range cases {
		sample := sampleTicket(t)
		sample.Kind, sample.State = c.kind, c.state
		doc := Ticket(sample, Options{Width: 80, Now: sample.CreatedAt})
		if text := plain(doc.Lines); !strings.Contains(text, c.want+" · example/lighthouse#12") {
			t.Errorf("header does not say %q:\n%s", c.want, strings.SplitN(text, "──", 2)[0])
		}
	}
}

func TestNoLineIsWiderThanThePane(t *testing.T) {
	source := read(t, "kitchen-sink.html") + read(t, "comment-1.html")
	for width := 20; width <= 110; width++ {
		for i, line := range body(source, width) {
			if line.Width() > width {
				t.Fatalf("at width %d line %d is %d columns: %q", width, i, line.Width(), line.Text())
			}
		}
	}
}

func TestNoLineEndsWithASpace(t *testing.T) {
	source := read(t, "kitchen-sink.html")
	for _, width := range []int{30, 60, 100} {
		for i, line := range body(source, width) {
			text := line.Text()
			if strings.HasSuffix(text, " ") && !strings.HasPrefix(text, "│") {
				t.Errorf("at width %d line %d ends with a space: %q", width, i, text)
			}
		}
	}
}

func TestDetailsFoldUntilExpanded(t *testing.T) {
	source := `<p>Before</p><details><summary>Logs</summary><p>Outer</p><details><summary>More</summary><p>Inner</p></details></details><details open=""><summary>Shown</summary><p>Visible</p></details>`
	render := func(expand bool) Document {
		return Ticket(ticket.Ticket{BodyHTML: source}, Options{Width: 40, Expand: expand})
	}
	at := func(doc Document, fold int) string {
		return strings.TrimSpace(doc.Lines[doc.Folds[fold].Line].Text())
	}

	folded := render(false)
	text := plain(folded.Lines)
	for _, hidden := range []string{"Outer", "More", "Inner"} {
		if strings.Contains(text, hidden) {
			t.Errorf("folded details show %q:\n%s", hidden, text)
		}
	}
	if len(folded.Folds) != 2 || at(folded, 0) != "▸ Logs" || at(folded, 1) != "▾ Shown" || !strings.Contains(text, "Visible") {
		t.Fatalf("folded: folds %+v\n%s", folded.Folds, text)
	}

	open := render(true)
	if len(open.Folds) != 3 || at(open, 0) != "▾ Logs" || at(open, 1) != "▾ More" || at(open, 2) != "▾ Shown" {
		t.Fatalf("expanded: folds %+v\n%s", open.Folds, plain(open.Lines))
	}
	if folded.Folds[0].ID != open.Folds[0].ID || folded.Folds[1].ID != open.Folds[2].ID {
		t.Errorf("fold identities differ: %+v and %+v", folded.Folds, open.Folds)
	}
}

func TestNothingFromTheSourceIsDropped(t *testing.T) {
	squash := func(s string) string { return strings.Join(strings.Fields(s), "") }
	text := squash(bodyText(read(t, "kitchen-sink.html"), 100))
	for _, want := range []string{
		"Heading six", "inline code", "H₂O", "x²", "@cameronpyne-smith", "🚀", "日本語のテキスト",
		"Deeper bullet", "Another sub-step", "With a second paragraph.", "[x] Task done", "[ ] Task not done",
		"A nested quotation.", "Note", "Useful information.", "Caution", "Risky consequences.",
		"func greet(name string) {", "+added", "an indented code block", "12345",
		"Click to expand", "hidden list", "[image: A small test image]", "[image: inline image]",
		"graph TD;", "A-->B;", "$E = mc^2$", `\sum_{i=1}^{n} i = \frac{n(n+1)}{2}`,
		"A claim with a footnote.[1] Another.[2]", "The second footnote, with a link.",
		"Term", "Definition", "Centred paragraph", "HTML table", "second line", "<tag>", "ampersand &.",
	} {
		if !strings.Contains(text, squash(want)) {
			t.Errorf("rendered text does not contain %q", want)
		}
	}
	for _, unwanted := range []string{"Loading", "↩", "FootnotesFootnotes", "$$"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("rendered text contains %q", unwanted)
		}
	}
}

func TestParagraphsWrapAtWords(t *testing.T) {
	expect(t, `<p>The quick brown fox jumps over the lazy dog</p>`, 16, `
The quick brown
fox jumps over
the lazy dog
`)
	expect(t, `<p>one<br>two</p><p>three</p>`, 20, `
one
two

three
`)
	expect(t, `<p>abcdefghijklmnopqrstuvwxyz</p>`, 10, `
abcdefghij
klmnopqrst
uvwxyz
`)
	expect(t, `<p>日本語のテキストです</p>`, 10, `
日本語のテ
キストです
`)
}

func TestWhitespaceCollapses(t *testing.T) {
	expect(t, "<p>  a \n\n  <strong> b </strong>  c  </p>", 40, "a b c\n")
	expect(t, "<div>loose text</div>\n\n<p>para</p>\n", 40, "loose text\n\npara\n")
}

func TestListsNestAndNumber(t *testing.T) {
	expect(t, `<ul><li>one<ul><li>two<ul><li>three</li></ul></li></ul></li><li>four</li></ul>`, 40, `
• one
  ◦ two
    ▪ three
• four
`)
	items := strings.Repeat("<li>x</li>", 10)
	got := bodyText(`<ol start="3">`+items+`</ol>`, 40)
	if !strings.HasPrefix(got, " 3. x\n 4. x\n") || !strings.HasSuffix(got, "\n12. x\n") {
		t.Errorf("ordered list numbering:\n%s", got)
	}
	expect(t, `<ul><li><p>one</p><p>more</p></li><li><p>two</p></li></ul>`, 40, `
• one

  more

• two
`)
	expect(t, `<ul><li>a long item that wraps around</li></ul>`, 14, `
• a long item
  that wraps
  around
`)
}

func TestQuotesAndAlerts(t *testing.T) {
	expect(t, `<blockquote><p>one</p><blockquote><p>two</p></blockquote></blockquote>`, 40, `
│ one
│
│ │ two
`)
	lines := body(`<div class="markdown-alert markdown-alert-warning"><p class="markdown-alert-title"><svg><path d="M0"></path></svg>Warning</p><p>Careful.</p></div>`, 40)
	if got := plain(lines); got != "┃ Warning\n┃ Careful.\n" {
		t.Errorf("alert:\n%s", got)
	}
	if lines[0].Spans[0].Style.Fg != ANSI(3) || !lines[0].Spans[1].Style.Bold {
		t.Errorf("alert title style: %+v", lines[0].Spans)
	}
}

func TestCodeBlocks(t *testing.T) {
	source := `<div class="highlight highlight-source-go"><pre><span class="pl-k">func</span> main() {
	x <span class="pl-c">// hi</span>

}</pre></div>`
	expect(t, source, 20, `
╭─ go ─────────────╮
│ func main() {    │
│     x // hi      │
│                  │
│ }                │
╰──────────────────╯
`)
	lines := body(source, 20)
	if lines[1].Spans[1].Text != "func" || lines[1].Spans[1].Style.Fg != ANSI(5) {
		t.Errorf("keyword not coloured: %+v", lines[1].Spans)
	}
	expect(t, `<pre><code>abcdefghijklmnopqrstuvwxyz</code></pre>`, 12, `
╭──────────╮
│ abcdefgh │
│ ↪ ijklmn │
│ ↪ opqrst │
│ ↪ uvwxyz │
╰──────────╯
`)
	expect(t, `<pre>one two three four five six</pre>`, 18, `
╭────────────────╮
│ one two three  │
│ ↪ four five    │
│ ↪ six          │
╰────────────────╯
`)
	expect(t, `<pre><code class="language-sh">ls
</code></pre>`, 12, `
╭─ sh ─────╮
│ ls       │
╰──────────╯
`)
}

func TestTables(t *testing.T) {
	source := `<table><thead><tr><th align="left">Name</th><th align="right">Count</th><th align="center">Ok</th></tr></thead>
<tbody><tr><td align="left">a</td><td align="right">1</td><td align="center">y</td></tr>
<tr><td align="left">bb</td><td align="right">22</td><td align="center">n</td></tr></tbody></table>`
	expect(t, source, 40, `
┌──────┬───────┬────┐
│ Name │ Count │ Ok │
├──────┼───────┼────┤
│ a    │     1 │ y  │
│ bb   │    22 │ n  │
└──────┴───────┴────┘
`)
	wide := `<table><thead><tr><th>Key</th><th>Value</th></tr></thead><tbody>
<tr><td>first</td><td>a value that is much too long to fit</td></tr>
<tr><td>second</td><td>short</td></tr></tbody></table>`
	expect(t, wide, 30, `
┌────────┬───────────────────┐
│ Key    │ Value             │
├────────┼───────────────────┤
│ first  │ a value that is   │
│        │ much too long to  │
│        │ fit               │
├────────┼───────────────────┤
│ second │ short             │
└────────┴───────────────────┘
`)
	expect(t, wide, 14, `
Key: first
Value: a value
that is much
too long to
fit

Key: second
Value: short
`)
}

func TestInlineStyles(t *testing.T) {
	lines := body(`<p>a <strong>b</strong> <em>c</em> <del>d</del> <code>e</code> <kbd>f</kbd> <ins>g</ins> <a href="/x/y">h</a></p>`, 60)
	styles := map[string]Span{}
	for _, span := range lines[0].Spans {
		styles[span.Text] = span
	}
	checks := []struct {
		text string
		ok   bool
	}{
		{"b", styles["b"].Style.Bold},
		{"c", styles["c"].Style.Italic},
		{"d", styles["d"].Style.Strike},
		{"e", styles["e"].Style.Fg == ANSI(3)},
		{"f", styles["f"].Style.Reverse},
		{"g", styles["g"].Style.Underline},
		{"h", styles["h"].Style.Underline && styles["h"].Link == "https://github.com/x/y"},
	}
	for _, check := range checks {
		if !check.ok {
			t.Errorf("%q is not styled as expected: %+v", check.text, styles[check.text])
		}
	}
}

func TestUnsafeContentIsNeutralised(t *testing.T) {
	lines := body("<p>before \x1b[31mred\x1b]8;;https://evil.example\x07 after\u009b2J</p>"+
		`<p><a href="javascript:alert(1)">script</a> <a href="file:///etc/passwd">file</a> <a href="https://ok.example/`+"\x1b"+`">escape</a></p>`+
		"<pre>code \x1b[2J</pre>", 80)
	for _, line := range lines {
		for _, span := range line.Spans {
			for _, r := range span.Text + span.Link {
				if r < 0x20 || (r >= 0x7f && r < 0xa0) {
					t.Fatalf("control character %U survived in %q (link %q)", r, span.Text, span.Link)
				}
			}
			if span.Link != "" {
				t.Errorf("unsafe link kept: %q -> %q", span.Text, span.Link)
			}
		}
	}
	if text := plain(lines); !strings.Contains(text, "before [31mred") || !strings.Contains(text, "script file escape") {
		t.Errorf("text lost:\n%s", text)
	}
}

func TestImagesBecomeBlocksOnceTheirSizeIsKnown(t *testing.T) {
	source := `<p>Before <a href="https://example.com/full"><img src="https://example.com/a.png" alt="A"></a> after.</p>
<table><tr><td><img src="https://example.com/b.png" alt="B"></td></tr></table>
<blockquote><p><img src="https://example.com/c.png" width="300" height="20px"></p></blockquote>`
	sample := ticket.Ticket{BodyHTML: source, URL: base}

	unknown := Ticket(sample, Options{Width: 40})
	if len(unknown.Images) != 3 {
		t.Fatalf("found %d images, want 3", len(unknown.Images))
	}
	text := plain(unknown.Lines)
	for _, want := range []string{"Before [image: A] after.", "[image: B]", "│ [image]"} {
		if !strings.Contains(text, want) {
			t.Errorf("placeholder %q missing:\n%s", want, text)
		}
	}
	for i, image := range unknown.Images {
		if image.Rows != 0 || !strings.Contains(unknown.Lines[image.Line].Text(), "[image") {
			t.Errorf("image %d: %+v on line %q", i, image, unknown.Lines[image.Line].Text())
		}
	}

	asked, hints := map[string]int{}, map[string][2]int{}
	known := Ticket(sample, Options{Width: 40, ImageCells: func(request ImageRequest) (int, int, bool) {
		asked[request.URL] = request.MaxCols
		hints[request.URL] = [2]int{request.Width, request.Height}
		return 12, 3, true
	}})
	if asked["https://example.com/a.png"] != 40 || asked["https://example.com/c.png"] != 38 {
		t.Errorf("widths offered: %v", asked)
	}
	if hints["https://example.com/c.png"] != [2]int{300, 20} || hints["https://example.com/a.png"] != [2]int{} {
		t.Errorf("size hints: %v", hints)
	}
	if _, ok := asked["https://example.com/b.png"]; ok {
		t.Error("an image inside a table was offered block layout")
	}
	body := plain(known.Lines)
	want := "\nBefore\n<image 0 row 0>\n<image 0 row 1>\n<image 0 row 2>\nafter.\n\n"
	if !strings.Contains(body, want) {
		t.Errorf("block image layout:\n%s", body)
	}
	first, quoted := known.Images[0], known.Images[2]
	if first.Link != "https://example.com/full" || first.Cols != 12 || first.Rows != 3 || first.Col != 0 {
		t.Errorf("first image: %+v", first)
	}
	if known.Lines[first.Line].Image == nil || known.Lines[first.Line].Image.Row != 0 {
		t.Errorf("first image line %d is not its first row", first.Line)
	}
	if quoted.Col != 2 || quoted.Link != "https://example.com/c.png" {
		t.Errorf("quoted image: %+v", quoted)
	}
}

func TestVideosBecomeLinks(t *testing.T) {
	lines := body(`<details open="" class="details-reset border rounded-2"><summary class="px-3 py-2"><svg></svg> <span class="m-1">demo.mp4</span> <span class="dropdown-caret"></span></summary><video src="https://example.com/v.mp4" controls="controls"></video></details>`, 40)
	if len(lines) != 1 || lines[0].Text() != "▶ demo.mp4" || lines[0].Spans[0].Link != "https://example.com/v.mp4" {
		t.Errorf("video: %+v", lines)
	}
}

func TestAge(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	cases := map[time.Duration]string{
		-time.Hour:           "just now",
		30 * time.Second:     "just now",
		time.Minute:          "1 minute ago",
		59 * time.Minute:     "59 minutes ago",
		time.Hour:            "1 hour ago",
		23 * time.Hour:       "23 hours ago",
		24 * time.Hour:       "1 day ago",
		29 * 24 * time.Hour:  "29 days ago",
		30 * 24 * time.Hour:  "on 16 May 2026",
		400 * 24 * time.Hour: "on 11 May 2025",
	}
	for elapsed, want := range cases {
		if got := age(now.Add(-elapsed), now); got != want {
			t.Errorf("age(%v) = %q, want %q", elapsed, got, want)
		}
	}
}

func TestStringWidth(t *testing.T) {
	cases := map[string]int{
		"":                0,
		"abc":             3,
		"日本":              4,
		"e\u0301":         1,
		"🚀":               2,
		"👍🏽":              2,
		"👨\u200d👩\u200d👧": 2,
		"a\u200bb":        2,
		"│─╭":             3,
		"x²₂":             3,
	}
	for text, want := range cases {
		if got := StringWidth(text); got != want {
			t.Errorf("StringWidth(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestPullRequestSnapshot(t *testing.T) {
	now := time.Date(2026, 3, 8, 9, 15, 0, 0, time.UTC)
	doc := Ticket(demo.PullRequest(now), Options{Width: 72, Now: now, Events: true})
	snapshot(t, "pull-request.72.golden", dumpDocument(doc))
}

func TestPullRequestConversation(t *testing.T) {
	now := time.Date(2026, 3, 8, 9, 15, 0, 0, time.UTC)
	pr := demo.PullRequest(now)
	render := func(opts Options) (Document, string) {
		opts.Width, opts.Now = 90, now
		doc := Ticket(pr, opts)
		return doc, plain(doc.Lines)
	}

	doc, text := render(Options{Events: true})
	for _, want := range []string{
		"rendering-test-pr → main · +2407 −17 · 6 files",
		"Reviews ✓ mate · ✗ warden · ● pilot requested",
		"Merge Changes requested · Merging is blocked · 2 unresolved threads",
		"Closes #1 Rendering test ticket (kitchen sink) (open)",
		"Checks  ✗ 1 failed  ● 1 running  ◌ 1 queued  ✓ 2 passed  – 1 skipped",
		"✗ lint  CI · failed in 4s",
		"▸ 2 passed, 1 skipped",
		"▸ coverage-bot commented · 1 day ago · bot",
		"── mate approved · 1 day ago ─",
		"── warden requested changes · 1 day ago ─",
		"lamp.go:25 outdated",
		"     25 +     l.Colour = \"white\"",
		"│ +   l.Colour = colour",
		"lamp.go:45-48",
		"  ┃ keeper · 1 day ago",
		"▸ ✓ resolved · internal/demo/testdata/sample/lamp.go:14 · warden, keeper · 1 reply",
		"● 2 commits pushed · 5 hours ago",
		"  d7bc82e Say shift, not watch, in the greeting · keeper",
		"● keeper force-pushed 5a676b4 → d7bc82e · 5 hours ago",
		"● mate mentioned this in cameronpyne-smith/tickets#31 Wiring audit (closed) · 4 hours ago",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("conversation lacks %q", want)
		}
	}
	for _, hidden := range []string{"✓ build", "Coverage is", "Nothing matches on the text"} {
		if strings.Contains(text, hidden) {
			t.Errorf("folded content %q is showing", hidden)
		}
	}
	if doc.Events != 6 || len(doc.Folds) != 3 {
		t.Errorf("%d events and %d folds, want 6 and 3", doc.Events, len(doc.Folds))
	}
	var stops []string
	for _, line := range doc.Comments {
		stops = append(stops, strings.TrimSpace(strings.Trim(doc.Lines[line].Text(), "─ ")))
	}
	wantStops := "mate approved · 1 day ago | warden requested changes · 1 day ago | internal/demo/testdata/sample/lamp.go:25 outdated | internal/demo/testdata/sample/lamp.go:45-48 | keeper · 20 hours ago"
	if got := strings.Join(stops, " | "); got != wantStops {
		t.Errorf("comment stops\n got %s\nwant %s", got, wantStops)
	}
	for i, line := range doc.Lines {
		if line.Width() > 90 {
			t.Errorf("line %d is %d wide: %q", i, line.Width(), line.Text())
		}
	}

	quiet, text := render(Options{})
	if strings.Contains(text, "commits pushed") || strings.Contains(text, "force-pushed") || quiet.Events != 6 {
		t.Errorf("events show without being asked for (%d counted):\n%s", quiet.Events, text)
	}
	if !strings.Contains(text, "── warden requested changes") {
		t.Error("reviews are hidden along with events")
	}

	_, text = render(Options{Events: true, Expand: true})
	for _, want := range []string{"✓ build  CI · passed in 2m 30s", "Coverage is 82%", "Nothing matches on the text"} {
		if !strings.Contains(text, want) {
			t.Errorf("expanded conversation lacks %q", want)
		}
	}
}

func TestChangedWordsAreMarked(t *testing.T) {
	hunks := parseHunks("@@ -1,3 +1,3 @@ func f() {\n same\n-\tl.Brightness = 100\n+\tl.Brightness = maxBrightness\n-gone entirely\n+something else\n\\ No newline at end of file")
	if len(hunks) != 1 || len(hunks[0].lines) != 6 {
		t.Fatalf("hunks %+v", hunks)
	}
	marked := func(line diffLine) string {
		var b strings.Builder
		for i, r := range []rune(line.text) {
			if i < len(line.changed) && line.changed[i] {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	lines := hunks[0].lines
	if lines[0].old != 1 || lines[0].new != 1 || lines[1].old != 2 || lines[2].new != 2 || lines[4].new != 3 {
		t.Errorf("line numbers %+v", lines)
	}
	if marked(lines[1]) != "100" || marked(lines[2]) != "maxBrightness" {
		t.Errorf("marked %q and %q", marked(lines[1]), marked(lines[2]))
	}
	if lines[3].changed != nil || lines[4].changed != nil {
		t.Errorf("lines with nothing in common are marked: %v %v", lines[3].changed, lines[4].changed)
	}
	if lines[5].kind != diffNote || lines[5].text != "No newline at end of file" {
		t.Errorf("note line %+v", lines[5])
	}
	rendered := diffLines(lines, 40, 1)
	var reversed string
	for _, span := range rendered[2].Spans {
		if span.Style.Reverse {
			reversed += span.Text
		}
	}
	if reversed != "maxBrightness" || rendered[2].Text() != "  2 +     l.Brightness = maxBrightness" {
		t.Errorf("rendered %q with %q reversed", rendered[2].Text(), reversed)
	}
}

func TestFilesView(t *testing.T) {
	now := time.Date(2026, 3, 8, 9, 15, 0, 0, time.UTC)
	files, err := demo.Files()
	if err != nil {
		t.Fatal(err)
	}
	doc := Files(demo.PullRequest(now), files, Options{Width: 90, Now: now})
	text := plain(doc.Lines)
	for _, want := range []string{
		"Files changed · 6 files · +2407 −17",
		"  A internal/demo/testdata/sample/signal.go +20 · ✓ viewed",
		"── ▾ M internal/demo/testdata/sample/lamp.go +14 −10 ─",
		"── ▸ A internal/demo/testdata/sample/package-lock.json +211 · generated ─",
		"── ▸ A internal/demo/testdata/sample/tides.csv +2161 · large ─",
		"internal/demo/testdata/sample/keeper.go → internal/demo/testdata/sample/watch.go +1 −1",
		"@@ -8,17 +8,21 @@ import (",
		"14    - var ErrNoOil = errors.New(\"the lamp has no oil\")\n    ▸ ✓ resolved · internal/demo/testdata/sample/lamp.go:14",
		"45 48           }\n      internal/demo/testdata/sample/lamp.go:45-48\n      ┃ warden · 1 day ago",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("files view lacks %q", want)
		}
	}
	for _, hidden := range []string{"lamp.go:25", "day,hour,height_m", "lockfileVersion"} {
		if strings.Contains(text, hidden) {
			t.Errorf("files view shows %q", hidden)
		}
	}
	if len(doc.Files) != 6 || !doc.Files[0].Open || doc.Files[2].Open || !doc.Files[2].Foldable || len(doc.Hunks) < 4 {
		t.Errorf("sections %+v, %d hunks", doc.Files, len(doc.Hunks))
	}
	for i, section := range doc.Files {
		if !strings.Contains(doc.Lines[section.Line].Text(), section.Path) || doc.Comments[i] != section.Line {
			t.Errorf("section %d does not point at its header: %q", i, doc.Lines[section.Line].Text())
		}
	}
	for _, line := range doc.Hunks {
		if !strings.HasPrefix(doc.Lines[line].Text(), "@@ ") {
			t.Errorf("hunk stop at %q", doc.Lines[line].Text())
		}
	}
	for i, line := range doc.Lines {
		if line.Width() > 90 {
			t.Errorf("line %d is %d wide: %q", i, line.Width(), line.Text())
		}
	}

	lock := "internal/demo/testdata/sample/package-lock.json"
	lamp := "internal/demo/testdata/sample/lamp.go"
	chosen := Files(demo.PullRequest(now), files, Options{Width: 90, Now: now, Open: map[string]bool{lock: true, lamp: false}})
	text = plain(chosen.Lines)
	if !strings.Contains(text, "lockfileVersion") || strings.Contains(text, "type Lamp struct") {
		t.Error("the open choices were not followed")
	}

	files[0].Patch = ""
	bare := Files(demo.PullRequest(now), files, Options{Width: 90, Now: now})
	if bare.Files[0].Open || bare.Files[0].Foldable || !strings.Contains(plain(bare.Lines), "lamp.go +14 −10 · no diff to show") {
		t.Errorf("a file without a patch: %+v", bare.Files[0])
	}
}

func TestReferences(t *testing.T) {
	now := time.Date(2026, 3, 8, 9, 15, 0, 0, time.UTC)
	pr := demo.PullRequest(now)
	pr.BodyHTML += `<p>Same cause as <a class="issue-link" href="https://github.com/cameronpyne-smith/specto/issues/7">#7</a>,
		see <a href="https://github.com/Other/Repo/pull/9#discussion_r1">the earlier attempt</a>, <a href="https://example.com/x/y/issues/3">elsewhere</a>,
		itself <a href="https://github.com/cameronpyne-smith/specto/pull/2">#2</a> and again <a href="https://github.com/cameronpyne-smith/SPECTO/issues/7#issuecomment-4">#7</a>.</p>`
	pr.Timeline[5].Comment.BodyHTML += `<p><a href="https://github.com/cameronpyne-smith/specto/issues/8">cameronpyne-smith/specto#8</a></p>`
	var got []string
	for _, r := range References(pr) {
		kind := "issue"
		if r.Link.Kind == ticket.PullRequest {
			kind = "pull"
		}
		got = append(got, fmt.Sprintf("%s: %s %s %q known=%v", r.Group, kind, r.Link.Ref, r.Link.Title, r.Known))
	}
	want := []string{
		`Closes: issue cameronpyne-smith/specto#1 "Rendering test ticket (kitchen sink)" known=true`,
		`Mentioned: issue cameronpyne-smith/tickets#31 "Wiring audit" known=true`,
		`Mentioned: issue cameronpyne-smith/specto#7 "" known=false`,
		`Mentioned: pull Other/Repo#9 "the earlier attempt" known=false`,
		`Mentioned: issue cameronpyne-smith/specto#8 "" known=false`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("references\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	refs := References(pr)
	if line := ReferenceLine(refs[0], pr.Ref, true, 80).Text(); line != "› #1 Rendering test ticket (kitchen sink) · issue, open" {
		t.Errorf("selected line %q", line)
	}
	if line := ReferenceLine(refs[3], pr.Ref, false, 80).Text(); line != "  Other/Repo#9 the earlier attempt · pull request" {
		t.Errorf("plain line %q", line)
	}
	if found := References(demo.Ticket(now)); len(found) != 0 {
		t.Errorf("the demo ticket mentions %+v", found)
	}
}
