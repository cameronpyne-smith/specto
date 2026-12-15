package render

import (
	"strconv"
	"strings"
	"time"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

const MaxWidth = 100

type Options struct {
	Width      int
	Now        time.Time
	ImageCells func(ImageRequest) (cols, rows int, ok bool)
	Expand     bool
}

func Ticket(t ticket.Ticket, opts Options) Document {
	width := min(max(opts.Width, minWidth), MaxWidth)
	l := &layouter{imageCells: opts.ImageCells, expand: opts.Expand}
	muted := Style{Fg: colourMuted}
	ruleLine := Line{Spans: []Span{{Text: strings.Repeat("─", width), Style: muted}}}

	var doc Document
	doc.Lines = append(doc.Lines, header(t, width, opts.Now)...)
	doc.Lines = append(doc.Lines, ruleLine, Line{})
	doc.Lines = append(doc.Lines, l.body(t.BodyHTML, t.URL, width)...)

	for _, comment := range t.Comments() {
		doc.Lines = append(doc.Lines, Line{})
		doc.Comments = append(doc.Comments, len(doc.Lines))
		doc.Lines = append(doc.Lines, commentHeader(comment, width, opts.Now), Line{})
		body := l.body(comment.BodyHTML, t.URL, width)
		if comment.Hidden {
			for i := range body {
				for j := range body[i].Spans {
					body[i].Spans[j].Style.Dim = true
				}
			}
		}
		doc.Lines = append(doc.Lines, body...)
	}

	doc.Images = l.images
	for i, line := range doc.Lines {
		if line.Image != nil && line.Image.Row == 0 {
			doc.Images[line.Image.Image].Line = i
			doc.Images[line.Image.Image].Col = line.Width()
		}
		if line.fold > 0 {
			doc.Folds = append(doc.Folds, Fold{ID: line.fold, Line: i})
		}
		for _, index := range line.placeholders {
			doc.Images[index].Line = i
		}
	}
	return doc
}

func (l *layouter) body(source, base string, width int) []Line {
	lines := l.blocks(parseHTML(source, base), width, true)
	if len(lines) == 0 {
		return []Line{{Spans: []Span{{Text: "No description provided.", Style: Style{Fg: colourMuted, Italic: true}}}}}
	}
	return lines
}

func stateLabel(t ticket.Ticket) (string, Color) {
	kind := "issue"
	if t.Kind == ticket.PullRequest {
		kind = "pull request"
	}
	switch t.State {
	case ticket.Open:
		return "Open " + kind, colourOpen
	case ticket.Draft:
		return "Draft " + kind, colourNeutral
	case ticket.Merged:
		return "Merged " + kind, colourMerged
	case ticket.Completed:
		return "Closed " + kind, colourMerged
	case ticket.NotPlanned:
		return "Closed " + kind + " (not planned)", colourNeutral
	}
	return "Closed " + kind, colourClosed
}

func header(t ticket.Ticket, width int, now time.Time) []Line {
	muted := Style{Fg: colourMuted}
	var lines []Line
	add := func(cells []cell) {
		for _, wrapped := range wrap(cells, width) {
			lines = append(lines, toLine(wrapped))
		}
	}

	add(textCells(sanitiseLine(t.Title), Style{Bold: true}, t.URL))

	label, colour := stateLabel(t)
	meta := textCells(label, Style{Fg: colour, Bold: true}, "")
	meta = append(meta, textCells(" · "+t.Ref.String()+" · ", muted, "")...)
	meta = append(meta, textCells(sanitiseLine(t.Author), Style{Bold: true}, "")...)
	meta = append(meta, textCells(" opened "+age(t.CreatedAt, now), muted, "")...)
	add(meta)

	if len(t.Labels) > 0 {
		var chips []cell
		for i, label := range t.Labels {
			if i > 0 {
				chips = append(chips, textCells(" ", Style{}, "")...)
			}
			chips = append(chips, solidCells(" "+sanitiseLine(label.Name)+" ", chipStyle(label.Color), "")...)
		}
		add(chips)
	}
	if len(t.Assignees) > 0 {
		cells := textCells("Assigned to ", muted, "")
		add(append(cells, textCells(sanitiseLine(strings.Join(t.Assignees, ", ")), Style{}, "")...))
	}
	if t.Milestone != "" {
		cells := textCells("Milestone ", muted, "")
		add(append(cells, textCells(sanitiseLine(t.Milestone), Style{}, "")...))
	}
	return lines
}

func commentHeader(c ticket.Comment, width int, now time.Time) Line {
	muted := Style{Fg: colourMuted}
	cells := textCells("── ", muted, "")
	cells = append(cells, textCells(sanitiseLine(c.Author), Style{Bold: true}, "")...)
	cells = append(cells, textCells(" · ", muted, "")...)
	cells = append(cells, textCells(age(c.CreatedAt, now), muted, c.URL)...)
	if c.Hidden {
		note := " · hidden"
		if c.HiddenReason != "" {
			note += " as " + strings.ToLower(strings.ReplaceAll(sanitiseLine(c.HiddenReason), "_", " "))
		}
		cells = append(cells, textCells(note, muted, "")...)
	}
	cells = append(cells, textCells(" ", muted, "")...)
	if used := cellsWidth(cells); used < width {
		cells = append(cells, textCells(strings.Repeat("─", width-used), muted, "")...)
	} else {
		cells = chunk(cells, width, width)[0]
	}
	return toLine(cells)
}

func sanitiseLine(s string) string {
	return strings.Join(strings.Fields(sanitise(s)), " ")
}

func age(then, now time.Time) string {
	elapsed := now.Sub(then)
	plural := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit + " ago"
		}
		return strconv.Itoa(n) + " " + unit + "s ago"
	}
	switch {
	case elapsed < time.Minute:
		return "just now"
	case elapsed < time.Hour:
		return plural(int(elapsed/time.Minute), "minute")
	case elapsed < 24*time.Hour:
		return plural(int(elapsed/time.Hour), "hour")
	case elapsed < 30*24*time.Hour:
		return plural(int(elapsed/(24*time.Hour)), "day")
	}
	return "on " + then.In(now.Location()).Format("2 Jan 2006")
}
