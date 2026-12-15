package render

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

const threadContext = 4

func plural(n int, singular string) string {
	if n == 1 {
		return "1 " + singular
	}
	return strconv.Itoa(n) + " " + singular + "s"
}

func refText(ref, from ticket.Ref) string {
	if ticket.Key(ref.Repo) == ticket.Key(from.Repo) {
		return "#" + strconv.Itoa(ref.Number)
	}
	return ref.String()
}

func linkState(l ticket.Link) (string, Color) {
	label, colour := stateLabel(ticket.Ticket{Kind: l.Kind, State: l.State})
	word, _, _ := strings.Cut(label, " ")
	return strings.ToLower(word), colour
}

func linkCells(l ticket.Link, from ticket.Ref) []cell {
	cells := textCells(refText(l.Ref, from), Style{Fg: colourLink, Underline: true}, l.URL)
	if title := sanitiseLine(l.Title); title != "" {
		cells = append(cells, textCells(" "+title, Style{}, "")...)
	}
	state, colour := linkState(l)
	return append(cells, textCells(" ("+state+")", Style{Fg: colour}, "")...)
}

func reviewMark(state ticket.ReviewState) (string, Color) {
	switch state {
	case ticket.Approved:
		return "✓", colourAdded
	case ticket.ChangesRequested:
		return "✗", colourRemoved
	case ticket.Dismissed:
		return "–", colourMuted
	}
	return "●", colourMuted
}

func unresolved(threads []ticket.Thread) int {
	count := 0
	for _, thread := range threads {
		if !thread.Resolved {
			count++
		}
	}
	return count
}

func headerDetails(t ticket.Ticket, add func([]cell)) {
	muted := Style{Fg: colourMuted}
	separator := func(cells []cell) []cell {
		if len(cells) == 0 {
			return cells
		}
		return append(cells, textCells(" · ", muted, "")...)
	}
	if pr := t.PullRequest; pr != nil {
		head := sanitiseLine(pr.HeadRef)
		if pr.HeadOwner != "" {
			head = sanitiseLine(pr.HeadOwner) + ":" + head
		}
		cells := textCells(head, Style{Fg: colourCode}, "")
		cells = append(cells, textCells(" → ", muted, "")...)
		cells = append(cells, textCells(sanitiseLine(pr.BaseRef), Style{Fg: colourCode}, "")...)
		cells = append(cells, textCells(" · ", muted, "")...)
		cells = append(cells, textCells("+"+strconv.Itoa(pr.Additions), Style{Fg: colourAdded}, "")...)
		cells = append(cells, textCells(" −"+strconv.Itoa(pr.Deletions), Style{Fg: colourRemoved}, "")...)
		cells = append(cells, textCells(" · "+plural(pr.ChangedFiles, "file"), muted, "")...)
		add(cells)

		if len(pr.Reviewers) > 0 {
			cells := textCells("Reviews ", muted, "")
			for i, reviewer := range pr.Reviewers {
				if i > 0 {
					cells = append(cells, textCells(" · ", muted, "")...)
				}
				mark, colour := reviewMark(reviewer.State)
				cells = append(cells, textCells(mark+" ", Style{Fg: colour}, "")...)
				cells = append(cells, textCells(sanitiseLine(reviewer.Name), Style{}, "")...)
				if reviewer.State == ticket.Requested {
					cells = append(cells, textCells(" requested", muted, "")...)
				}
			}
			add(cells)
		}

		if t.State == ticket.Open || t.State == ticket.Draft {
			var cells []cell
			switch pr.Decision {
			case ticket.DecisionApproved:
				cells = textCells("Approved", Style{Fg: colourAdded}, "")
			case ticket.DecisionChangesRequested:
				cells = textCells("Changes requested", Style{Fg: colourRemoved}, "")
			case ticket.DecisionReviewRequired:
				cells = textCells("Review required", Style{Fg: colourWarning}, "")
			}
			base := sanitiseLine(pr.BaseRef)
			switch pr.Merge {
			case ticket.MergeConflicts:
				cells = append(separator(cells), textCells("Conflicts with "+base, Style{Fg: colourRemoved}, "")...)
			case ticket.MergeBehind:
				cells = append(separator(cells), textCells("Behind "+base, Style{Fg: colourWarning}, "")...)
			case ticket.MergeBlocked:
				cells = append(separator(cells), textCells("Merging is blocked", Style{Fg: colourWarning}, "")...)
			case ticket.MergeUnstable:
				cells = append(separator(cells), textCells("Can merge, but checks have not passed", Style{Fg: colourWarning}, "")...)
			case ticket.MergeClean:
				cells = append(separator(cells), textCells("Ready to merge", Style{Fg: colourAdded}, "")...)
			}
			if open := unresolved(pr.Threads); open > 0 {
				cells = append(separator(cells), textCells(plural(open, "unresolved thread"), Style{Fg: colourWarning}, "")...)
			}
			if len(cells) > 0 {
				add(append(textCells("Merge ", muted, ""), cells...))
			}
		}
	}
	if len(t.Links) > 0 {
		title := "Pull requests "
		if t.Kind == ticket.PullRequest {
			title = "Closes "
		}
		cells := textCells(title, muted, "")
		for i, l := range t.Links {
			if i > 0 {
				cells = append(cells, textCells(" · ", muted, "")...)
			}
			cells = append(cells, linkCells(l, t.Ref)...)
		}
		add(cells)
	}
}

func checkMark(state ticket.CheckState) (mark, word string, colour Color) {
	switch state {
	case ticket.CheckPassed:
		return "✓", "passed", colourAdded
	case ticket.CheckFailed:
		return "✗", "failed", colourRemoved
	case ticket.CheckRunning:
		return "●", "running", colourWarning
	case ticket.CheckQueued:
		return "◌", "queued", colourMuted
	case ticket.CheckSkipped:
		return "–", "skipped", colourMuted
	case ticket.CheckCancelled:
		return "✗", "cancelled", colourMuted
	}
	return "–", "neutral", colourMuted
}

func duration(d time.Duration) string {
	seconds := int(d.Round(time.Second) / time.Second)
	switch {
	case seconds < 60:
		return strconv.Itoa(seconds) + "s"
	case seconds < 3600:
		return fmt.Sprintf("%dm %ds", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%dh %dm", seconds/3600, seconds%3600/60)
}

func checkLine(check ticket.Check, width int) Line {
	muted := Style{Fg: colourMuted}
	mark, word, colour := checkMark(check.State)
	cells := textCells(mark+" ", Style{Fg: colour}, "")
	style := Style{}
	if check.URL != "" {
		style = Style{Fg: colourLink, Underline: true}
	}
	cells = append(cells, textCells(sanitiseLine(check.Name), style, check.URL)...)
	note := word
	if check.Workflow != "" {
		note = sanitiseLine(check.Workflow) + " · " + note
	}
	if !check.Started.IsZero() && check.Completed.After(check.Started) {
		note += " in " + duration(check.Completed.Sub(check.Started))
	}
	if description := sanitiseLine(check.Description); description != "" {
		note += " · " + description
	}
	cells = append(cells, textCells("  "+note, muted, "")...)
	return toLine(chunk(cells, width, width)[0])
}

func (l *layouter) checks(t ticket.Ticket, width int) []Line {
	if t.PullRequest == nil || len(t.PullRequest.Checks) == 0 {
		return nil
	}
	muted := Style{Fg: colourMuted}
	order := []ticket.CheckState{
		ticket.CheckFailed, ticket.CheckCancelled, ticket.CheckRunning, ticket.CheckQueued,
		ticket.CheckPassed, ticket.CheckSkipped, ticket.CheckNeutral,
	}
	quiet := func(state ticket.CheckState) bool {
		return state == ticket.CheckPassed || state == ticket.CheckSkipped || state == ticket.CheckNeutral
	}
	groups := map[ticket.CheckState][]ticket.Check{}
	for _, check := range t.PullRequest.Checks {
		groups[check.State] = append(groups[check.State], check)
	}
	summary := textCells("Checks", Style{Bold: true}, "")
	var quietSummary []cell
	var loud, hushed []Line
	for _, state := range order {
		found := groups[state]
		if len(found) == 0 {
			continue
		}
		mark, word, colour := checkMark(state)
		count := textCells(mark+" "+strconv.Itoa(len(found))+" "+word, Style{Fg: colour}, "")
		summary = append(summary, textCells("  ", muted, "")...)
		summary = append(summary, count...)
		for _, check := range found {
			if quiet(state) {
				hushed = append(hushed, checkLine(check, width-2))
			} else {
				loud = append(loud, checkLine(check, width))
			}
		}
		if quiet(state) {
			if len(quietSummary) > 0 {
				quietSummary = append(quietSummary, textCells(", ", muted, "")...)
			}
			quietSummary = append(quietSummary, textCells(strconv.Itoa(len(found))+" "+word, muted, "")...)
		}
	}
	var lines []Line
	for _, wrapped := range wrap(summary, width) {
		lines = append(lines, toLine(wrapped))
	}
	lines = append(lines, loud...)
	if len(hushed) > 0 {
		lines = append(lines, l.folded(quietSummary, false, width, func() []Line {
			return prefixed(hushed, []Span{{Text: "  "}}, []Span{{Text: "  "}})
		})...)
	}
	return lines
}

type conversation struct {
	l     *layouter
	base  string
	width int
	now   time.Time
	lines []Line
}

func ruled(cells []cell, width int) Line {
	muted := Style{Fg: colourMuted}
	cells = append(textCells("── ", muted, ""), cells...)
	cells = append(cells, textCells(" ", muted, "")...)
	if used := cellsWidth(cells); used < width {
		cells = append(cells, textCells(strings.Repeat("─", width-used), muted, "")...)
	} else {
		cells = chunk(cells, width, width)[0]
	}
	line := toLine(cells)
	line.stop = true
	return line
}

func byline(author, verb string, verbStyle Style, at time.Time, url string, now time.Time) []cell {
	muted := Style{Fg: colourMuted}
	cells := textCells(sanitiseLine(author), Style{Bold: true}, "")
	if verb != "" {
		cells = append(cells, textCells(" "+verb, verbStyle, "")...)
	}
	cells = append(cells, textCells(" · ", muted, "")...)
	return append(cells, textCells(age(at, now), muted, url)...)
}

func hiddenNote(c ticket.Comment) string {
	if !c.Hidden {
		return ""
	}
	note := " · hidden"
	if c.HiddenReason != "" {
		note += " as " + strings.ToLower(strings.ReplaceAll(sanitiseLine(c.HiddenReason), "_", " "))
	}
	return note
}

func dim(lines []Line) {
	for i := range lines {
		for j := range lines[i].Spans {
			lines[i].Spans[j].Style.Dim = true
		}
	}
}

func (c *conversation) commentBody(comment ticket.Comment, width int) []Line {
	body := c.l.body(comment.BodyHTML, c.base, width)
	if comment.Hidden {
		dim(body)
	}
	return body
}

func (c *conversation) entry(entry ticket.Entry) {
	muted := Style{Fg: colourMuted}
	switch {
	case entry.Comment != nil && entry.Comment.Bot:
		comment := *entry.Comment
		summary := byline(comment.Author, "commented", muted, comment.CreatedAt, comment.URL, c.now)
		summary = append(summary, textCells(" · bot"+hiddenNote(comment), muted, "")...)
		c.lines = append(c.lines, Line{})
		c.lines = append(c.lines, c.l.folded(summary, false, c.width, func() []Line {
			body := c.commentBody(comment, c.width-2)
			return prefixed(body, []Span{{Text: "  "}}, []Span{{Text: "  "}})
		})...)
	case entry.Comment != nil:
		comment := *entry.Comment
		cells := byline(comment.Author, "", muted, comment.CreatedAt, comment.URL, c.now)
		cells = append(cells, textCells(hiddenNote(comment), muted, "")...)
		c.lines = append(c.lines, Line{}, ruled(cells, c.width), Line{})
		c.lines = append(c.lines, c.commentBody(comment, c.width)...)
	case entry.Review != nil:
		c.review(*entry.Review, entry.At)
	case entry.Commits != nil:
		c.commits(entry.Commits, entry.At)
	case entry.Event != nil:
		c.event(*entry.Event, entry.At)
	}
}

func (c *conversation) review(review ticket.Review, at time.Time) {
	verb, style := "reviewed", Style{Fg: colourMuted}
	switch review.State {
	case ticket.Approved:
		verb, style = "approved", Style{Fg: colourAdded, Bold: true}
	case ticket.ChangesRequested:
		verb, style = "requested changes", Style{Fg: colourRemoved, Bold: true}
	case ticket.Dismissed:
		verb = "reviewed (dismissed)"
	case ticket.Pending:
		verb = "has a pending review"
	}
	c.lines = append(c.lines, Line{}, ruled(byline(review.Author, verb, style, at, review.URL, c.now), c.width))
	if review.BodyHTML != "" {
		c.lines = append(c.lines, Line{})
		c.lines = append(c.lines, c.l.body(review.BodyHTML, c.base, c.width)...)
	}
	for _, thread := range review.Threads {
		c.lines = append(c.lines, Line{})
		c.lines = append(c.lines, c.l.thread(thread, c.base, c.width, c.now, true)...)
	}
}

func threadLocation(thread ticket.Thread) string {
	location := sanitiseLine(thread.Path)
	switch {
	case thread.Line == 0:
	case thread.StartLine > 0 && thread.StartLine != thread.Line:
		location += ":" + strconv.Itoa(thread.StartLine) + "-" + strconv.Itoa(thread.Line)
	default:
		location += ":" + strconv.Itoa(thread.Line)
	}
	return location
}

func threadSnippet(thread ticket.Thread) []diffLine {
	hunks := parseHunks(thread.Hunk)
	if len(hunks) == 0 {
		return nil
	}
	lines := hunks[len(hunks)-1].lines
	start := max(len(lines)-threadContext, 0)
	if thread.StartLine > 0 {
		for i, line := range lines {
			number := line.new
			if thread.Side == ticket.Left {
				number = line.old
			}
			wrongSide := (thread.Side == ticket.Left && line.kind == diffAdded) || (thread.Side != ticket.Left && line.kind == diffRemoved)
			if !wrongSide && number == thread.StartLine {
				start = i
				break
			}
		}
	}
	return lines[start:]
}

func (l *layouter) thread(thread ticket.Thread, base string, width int, now time.Time, withCode bool) []Line {
	muted := Style{Fg: colourMuted}
	first := thread.Comments[0]
	people := []string{}
	for _, comment := range thread.Comments {
		author := sanitiseLine(comment.Author)
		known := false
		for _, name := range people {
			known = known || name == author
		}
		if !known {
			people = append(people, author)
		}
	}
	location := textCells(threadLocation(thread), Style{Fg: colourCode}, first.URL)
	if thread.Outdated {
		location = append(location, textCells(" outdated", Style{Fg: colourWarning}, "")...)
	}
	body := func() []Line {
		var lines []Line
		if snippet := threadSnippet(thread); withCode && len(snippet) > 0 {
			lines = append(lines, diffLines(snippet, width-2, numberWidth(snippet))...)
		}
		for _, comment := range thread.Comments {
			cells := byline(comment.Author, "", muted, comment.CreatedAt, comment.URL, now)
			cells = append(cells, textCells(hiddenNote(comment), muted, "")...)
			said := []Line{toLine(chunk(cells, width-4, width-4)[0])}
			text := l.body(comment.BodyHTML, base, width-4)
			if comment.Hidden {
				dim(text)
			}
			said = append(said, text...)
			lines = append(lines, prefixed(said, []Span{{Text: "┃ ", Style: muted}}, []Span{{Text: "┃ ", Style: muted}})...)
		}
		return prefixed(lines, []Span{{Text: "  "}}, []Span{{Text: "  "}})
	}
	if thread.Resolved {
		summary := textCells("✓ resolved", Style{Fg: colourAdded}, "")
		summary = append(summary, textCells(" · ", muted, "")...)
		summary = append(summary, location...)
		summary = append(summary, textCells(" · "+strings.Join(people, ", "), muted, "")...)
		if replies := len(thread.Comments) - 1; replies > 0 {
			summary = append(summary, textCells(" · "+plural(replies, "reply"), muted, "")...)
		}
		return l.folded(summary, false, width, body)
	}
	head := toLine(chunk(append(textCells("  ", Style{}, ""), location...), width, width)[0])
	head.stop = true
	return append([]Line{head}, body()...)
}

func (c *conversation) note(cells []cell, at time.Time) {
	muted := Style{Fg: colourMuted}
	cells = append(textCells("● ", muted, ""), cells...)
	cells = append(cells, textCells(" · "+age(at, c.now), muted, "")...)
	for i, wrapped := range wrap(cells, c.width) {
		line := toLine(wrapped)
		if i > 0 {
			line.Spans = append([]Span{{Text: "  "}}, line.Spans...)
		}
		c.lines = append(c.lines, line)
	}
}

func (c *conversation) spaced() {
	last := len(c.lines) - 1
	if last < 0 || !c.lines[last].event {
		c.lines = append(c.lines, Line{})
	}
}

func (c *conversation) mark(from int) {
	for i := from; i < len(c.lines); i++ {
		c.lines[i].event = true
	}
}

func (c *conversation) commits(commits []ticket.Commit, at time.Time) {
	muted := Style{Fg: colourMuted}
	c.spaced()
	from := len(c.lines)
	c.note(textCells(plural(len(commits), "commit")+" pushed", muted, ""), at)
	for _, commit := range commits {
		cells := textCells("  ", Style{}, "")
		cells = append(cells, textCells(sanitiseLine(commit.Hash), Style{Fg: colourCode}, commit.URL)...)
		cells = append(cells, textCells(" "+sanitiseLine(commit.Subject), Style{}, "")...)
		if author := sanitiseLine(commit.Author); author != "" {
			cells = append(cells, textCells(" · "+author, muted, "")...)
		}
		c.lines = append(c.lines, toLine(chunk(cells, c.width, c.width)[0]))
	}
	c.mark(from)
}

func (c *conversation) event(event ticket.Event, at time.Time) {
	muted := Style{Fg: colourMuted}
	actor := textCells(sanitiseLine(event.Actor), Style{Bold: true}, "")
	said := func(text string) []cell { return append(actor, textCells(" "+text, muted, "")...) }
	var cells []cell
	switch event.Kind {
	case ticket.EventClosed:
		cells = said("closed this")
		if event.NotPlanned {
			cells = said("closed this as not planned")
		}
	case ticket.EventReopened:
		cells = said("reopened this")
	case ticket.EventMerged:
		text := "merged this"
		if event.Subject != "" {
			text += " into " + sanitiseLine(event.Subject)
		}
		cells = append(actor, textCells(" "+text, Style{Fg: colourMerged}, "")...)
	case ticket.EventForcePushed:
		text := "force-pushed"
		if event.Before != "" && event.After != "" {
			text += " " + sanitiseLine(event.Before) + " → " + sanitiseLine(event.After)
		}
		cells = append(actor, textCells(" "+text, Style{Fg: colourWarning}, "")...)
	case ticket.EventReadyForReview:
		cells = said("marked this ready for review")
	case ticket.EventConvertedToDraft:
		cells = said("converted this to a draft")
	case ticket.EventReviewRequested:
		cells = said("requested a review from " + sanitiseLine(event.Subject))
	case ticket.EventReviewDismissed:
		text := "dismissed a review"
		if event.Subject != "" {
			text = "dismissed the review from " + sanitiseLine(event.Subject)
		}
		if event.After != "" {
			text += ": " + sanitiseLine(event.After)
		}
		cells = said(text)
	case ticket.EventReferenced:
		if event.Link == nil {
			return
		}
		text := "mentioned this in "
		if event.Closes {
			text = "linked a pull request that will close this: "
		}
		cells = append(said(text), linkCells(*event.Link, ticket.Ref{})...)
	default:
		return
	}
	c.spaced()
	from := len(c.lines)
	c.note(cells, at)
	c.mark(from)
}
