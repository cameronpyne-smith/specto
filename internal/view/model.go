package view

import (
	"strconv"
	"strings"
	"time"

	"github.com/cameronpyne-smith/specto/internal/picture"
	"github.com/cameronpyne-smith/specto/internal/render"
	"github.com/cameronpyne-smith/specto/internal/term"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

type action int

const (
	actionNone action = iota
	actionQuit
	actionReload
	actionOpen
)

const wheelLines = 3

type model struct {
	label     string
	now       func() time.Time
	cols      int
	rows      int
	ticket    *ticket.Ticket
	doc       render.Document
	top       int
	message   string
	chord     bool
	expand    bool
	events    bool
	chosen    bool
	changes   changes
	refs      []render.Reference
	picker    *picker
	history   []visit
	target    ticket.Ref
	search    search
	clipboard string

	mode       imageMode
	cellWidth  int
	cellHeight int
	sources    map[string]*source
	pictures   map[pictureKey]*drawable
	placed     map[placeKey]picture.Placement
	jobs       []job
	selected   int
	full       *fullView
	encoded    map[cropKey][]byte
}

func newModel(label string, now func() time.Time, mode imageMode) *model {
	return &model{
		label:    label,
		now:      now,
		mode:     mode,
		sources:  map[string]*source{},
		pictures: map[pictureKey]*drawable{},
		placed:   map[placeKey]picture.Placement{},
		encoded:  map[cropKey][]byte{},
		selected: -1,
		changes:  changes{open: map[string]bool{}},
	}
}

func (m *model) margin() int {
	if m.cols >= 24 {
		return 1
	}
	return 0
}

func (m *model) width() int {
	return min(m.cols-2*m.margin(), render.MaxWidth)
}

func (m *model) height() int {
	return max(m.rows-1, 1)
}

func (m *model) maxTop() int {
	return max(len(m.doc.Lines)-m.height(), 0)
}

func (m *model) scrollTo(top int) {
	m.top = min(max(top, 0), m.maxTop())
}

func span(im render.Image) int {
	return max(im.Rows, 1)
}

func (m *model) layout() {
	if m.ticket == nil {
		return
	}
	if m.changes.showing {
		m.layoutFiles()
		return
	}
	before := m.doc.Images
	m.placed = map[placeKey]picture.Placement{}
	m.doc = render.Ticket(*m.ticket, render.Options{Width: m.width(), Now: m.now(), ImageCells: m.imageCells, Expand: m.expand, Events: m.events})
	if len(before) == len(m.doc.Images) {
		shift := 0
		for i, old := range before {
			if old.Line < m.top {
				shift += span(m.doc.Images[i]) - span(old)
			}
		}
		m.top += shift
	}
	if m.selected >= len(m.doc.Images) {
		m.selected = -1
	}
	m.scrollTo(m.top)
	m.fitFull()
	m.plan()
	m.findMatches()
}

func (m *model) resize(cols, rows int) {
	if cols == m.cols && rows == m.rows {
		return
	}
	before, position := m.maxTop(), m.top
	widthChanged := cols != m.cols
	m.cols, m.rows = cols, rows
	m.layout()
	if widthChanged && before > 0 {
		position = (position*m.maxTop() + before/2) / before
		m.scrollTo(position)
	}
}

func (m *model) setTicket(t ticket.Ticket) {
	m.ticket = &t
	if t.Ref.Number > 0 {
		m.label = t.Ref.String()
	}
	if !m.chosen {
		m.events = t.Kind == ticket.PullRequest
	}
	m.refs = render.References(t)
	m.picker = nil
	m.changes.state, m.changes.files = filesNone, nil
	if t.Kind != ticket.PullRequest {
		m.changes.showing = false
	}
	if m.changes.showing {
		m.requestFiles()
	}
	m.layout()
}

func (m *model) toggleEvents() {
	if m.doc.Events == 0 {
		return
	}
	m.events, m.chosen = !m.events, true
	m.relayout(func() { m.layout() })
}

func (m *model) relayout(change func()) {
	anchor, offset := -1, 0
	for i, line := range m.doc.Comments {
		if line >= m.top {
			anchor, offset = i, line-m.top
			break
		}
	}
	fromEnd := len(m.doc.Comments) - anchor
	m.selected = -1
	m.doc.Images = nil
	change()
	if at := len(m.doc.Comments) - fromEnd; anchor >= 0 && at >= 0 && at < len(m.doc.Comments) {
		m.scrollTo(m.doc.Comments[at] - offset)
	}
}

func (m *model) toggleFolds() {
	if len(m.doc.Folds) == 0 {
		return
	}
	anchor := m.doc.Folds[len(m.doc.Folds)-1]
	for _, fold := range m.doc.Folds {
		if fold.Line >= m.top {
			anchor = fold
			break
		}
	}
	m.expand = !m.expand
	m.selected = -1
	m.doc.Images = nil
	m.layout()
	for _, fold := range m.doc.Folds {
		if fold.ID == anchor.ID {
			m.scrollTo(m.top + fold.Line - anchor.Line)
			break
		}
	}
}

func (m *model) comment(direction int) {
	if direction > 0 {
		for _, line := range m.doc.Comments {
			if line > m.top {
				m.scrollTo(line)
				return
			}
		}
		return
	}
	for i := len(m.doc.Comments) - 1; i >= 0; i-- {
		if m.doc.Comments[i] < m.top {
			m.scrollTo(m.doc.Comments[i])
			return
		}
	}
	m.scrollTo(0)
}

func (m *model) handle(event term.Event) action {
	if event.Kind == term.Report {
		m.report(event.Report)
		return actionNone
	}
	chord := m.chord
	m.chord = false
	m.message = ""
	if event.Kind == term.Ctrl && event.Rune == 'c' {
		return actionQuit
	}
	if m.full != nil {
		switch {
		case event.Kind == term.Escape, event.Kind == term.Enter, event.Kind == term.Backspace,
			event.Kind == term.Rune && event.Rune == 'q':
			m.full = nil
			m.plan()
		case event.Kind == term.Left:
			m.pan(-1, 0)
		case event.Kind == term.Right:
			m.pan(1, 0)
		case event.Kind == term.Up, event.Kind == term.WheelUp:
			m.pan(0, -1)
		case event.Kind == term.Down, event.Kind == term.WheelDown:
			m.pan(0, 1)
		case event.Kind == term.Rune:
			switch event.Rune {
			case '+', '=':
				m.zoom(1)
			case '-', '_':
				m.zoom(-1)
			case '0':
				m.resetZoom()
			case 'h':
				m.pan(-1, 0)
			case 'l':
				m.pan(1, 0)
			case 'k':
				m.pan(0, -1)
			case 'j':
				m.pan(0, 1)
			}
		}
		return actionNone
	}
	if m.picker != nil {
		return m.handlePicker(event)
	}
	if m.search.typing {
		m.handleSearchInput(event)
		return actionNone
	}
	page, half := max(m.height()-1, 1), max(m.height()/2, 1)
	switch event.Kind {
	case term.Down:
		m.scrollTo(m.top + 1)
	case term.Up:
		m.scrollTo(m.top - 1)
	case term.WheelDown:
		m.scrollTo(m.top + wheelLines)
	case term.WheelUp:
		m.scrollTo(m.top - wheelLines)
	case term.PageDown:
		m.scrollTo(m.top + page)
	case term.PageUp:
		m.scrollTo(m.top - page)
	case term.Home:
		m.scrollTo(0)
	case term.End:
		m.scrollTo(m.maxTop())
	case term.Tab:
		m.switchView()
	case term.Backspace:
		m.back()
	case term.Escape:
		m.search = search{}
	case term.Enter:
		if m.changes.showing {
			m.toggleFile()
		} else {
			m.openImage()
		}
	case term.Ctrl:
		switch event.Rune {
		case 'd':
			m.scrollTo(m.top + half)
		case 'u':
			m.scrollTo(m.top - half)
		case 'f':
			m.scrollTo(m.top + page)
		case 'b':
			m.scrollTo(m.top - page)
		}
	case term.Rune:
		switch event.Rune {
		case 'q':
			return actionQuit
		case 'j':
			m.scrollTo(m.top + 1)
		case 'k':
			m.scrollTo(m.top - 1)
		case ' ':
			m.scrollTo(m.top + page)
		case 'b':
			m.scrollTo(m.top - page)
		case 'g':
			if chord {
				m.scrollTo(0)
			} else {
				m.chord = true
			}
		case 'G':
			m.scrollTo(m.maxTop())
		case ']':
			m.comment(1)
		case '[':
			m.comment(-1)
		case '/':
			m.search.typing, m.search.draft = true, ""
		case 'y':
			m.copy(false)
		case 'Y':
			m.copy(true)
		case 'n':
			if m.search.query != "" {
				m.match(1)
			} else if m.changes.showing {
				m.hunk(1)
			} else {
				m.selectImage(1)
			}
		case 'N':
			if m.search.query != "" {
				m.match(-1)
			} else if m.changes.showing {
				m.hunk(-1)
			} else {
				m.selectImage(-1)
			}
		case 'o':
			if m.changes.showing {
				m.toggleAllFiles()
			} else {
				m.toggleFolds()
			}
		case 't':
			if !m.changes.showing {
				m.toggleEvents()
			}
		case 'l':
			m.openPicker()
		case 'r':
			return actionReload
		}
	}
	return actionNone
}

func (m *model) position() string {
	switch {
	case m.ticket == nil || m.full != nil || m.picker != nil:
		return ""
	case m.maxTop() == 0:
		return "All"
	case m.top == 0:
		return "Top"
	case m.top == m.maxTop():
		return "End"
	}
	return strconv.Itoa(m.top*100/m.maxTop()) + "%"
}

func (m *model) hints() []string {
	if m.full != nil {
		return []string{"+/- zoom · hjkl move · 0 fit · Esc back", "+/- zoom · Esc back", "Esc back"}
	}
	if m.picker != nil {
		return []string{"j/k move · Enter open · Esc back", "Enter open · Esc back"}
	}
	if m.search.typing {
		return []string{"Enter search · Esc cancel"}
	}
	if m.search.query != "" {
		return []string{"n/N match · Esc clear search · q quit", "n/N match · Esc clear"}
	}
	if m.changes.showing {
		return []string{
			"j/k scroll · ]/[ file · n/N hunk · Enter fold file · o fold all · Tab conversation · q quit",
			"]/[ file · Enter fold · o fold all · Tab conversation · q quit",
			"Tab conversation · q quit",
		}
	}
	var keys []string
	if len(m.doc.Images) > 0 {
		keys = append(keys, "n/N image", "Enter open")
	}
	if len(m.doc.Folds) > 0 {
		keys = append(keys, "o fold")
	}
	if m.doc.Events > 0 {
		keys = append(keys, "t events")
	}
	if len(m.refs) > 0 {
		keys = append(keys, "l links")
	}
	var moves []string
	if len(m.history) > 0 {
		moves = append(moves, "Backspace back")
	}
	if m.ticket != nil && m.ticket.Kind == ticket.PullRequest && m.changes.available {
		moves = append(moves, "Tab files")
	}
	join := func(groups ...[]string) string {
		var all []string
		for _, group := range groups {
			all = append(all, group...)
		}
		return strings.Join(all, " · ")
	}
	quit := []string{"q quit"}
	return []string{
		join([]string{"j/k scroll", "]/[ comment"}, keys, moves, []string{"r reload"}, quit),
		join(keys, moves, quit),
		join(moves, quit),
	}
}

func (m *model) status() []render.Span {
	muted := render.Style{Fg: render.ANSI(8)}
	left := " " + m.trail() + m.label
	if m.changes.showing {
		left += " · " + m.fileLabel()
	}
	style := muted
	switch {
	case m.full != nil:
		left = " " + m.describe(m.full.image) + " · " + strconv.Itoa(m.zoomPercent()) + "%"
	case m.message != "":
		left += " · " + strings.Join(strings.Fields(m.message), " ")
		style = render.Style{}
	case m.searchLabel() != "":
		left = " " + m.searchLabel()
		style = render.Style{}
	}
	right := m.position() + " "
	room := m.cols - render.StringWidth(right) - 1
	left = render.Truncate(left, room)
	gap := room - render.StringWidth(left)
	middle := ""
	if m.message == "" || m.full != nil {
		for _, candidate := range m.hints() {
			if gap >= render.StringWidth(candidate)+4 {
				middle = candidate
				break
			}
		}
	}
	padLeft := (gap - render.StringWidth(middle)) / 2
	padRight := gap - render.StringWidth(middle) - padLeft
	return []render.Span{
		{Text: left, Style: style},
		{Text: pad(padLeft) + middle + pad(padRight+1) + right, Style: muted},
	}
}

func pad(n int) string {
	return strings.Repeat(" ", max(n, 0))
}

func moveTo(buf []byte, row, col int) []byte {
	buf = append(buf, "\x1b["...)
	buf = strconv.AppendInt(buf, int64(row+1), 10)
	buf = append(buf, ';')
	buf = strconv.AppendInt(buf, int64(col+1), 10)
	return append(buf, 'H')
}

func clearRow(buf []byte, row int) []byte {
	return append(moveTo(buf, row, 0), "\x1b[2K"...)
}

type sixelRun struct {
	key         pictureKey
	indexed     *picture.Indexed
	row, col    int
	first, last int
	lastRow     int
}

func (m *model) frame() []byte {
	buf := []byte("\x1b[?2026h")
	muted := render.Style{Fg: render.ANSI(8)}
	var runs []sixelRun
	const loadingText = "loading image…"
	var picked []render.Line

	for row := range m.height() {
		buf = clearRow(buf, row)
		switch {
		case m.ticket == nil:
			if row == 1 {
				text := render.Truncate("  Loading "+m.label+"…", m.cols)
				buf = render.AppendANSI(buf, []render.Span{{Text: text, Style: muted}})
			}
		case m.full != nil:
			key, placement := m.full.key, m.full.placement
			if m.pictures[key] == nil && m.pictures[m.full.shown] != nil {
				key, placement = m.full.shown, m.full.shownAt
			}
			left, top := (m.cols-placement.Cols)/2, (m.height()-placement.Rows)/2
			if row < top || row >= top+placement.Rows {
				continue
			}
			d := m.pictures[key]
			switch {
			case d == nil:
				if row == top {
					buf = render.AppendANSI(buf, []render.Span{{Text: pad(left) + render.Truncate(loadingText, m.cols-left), Style: muted}})
				}
			case d.pixels != nil:
				buf = append(buf, pad(left)...)
				buf = render.AppendANSI(buf, halfBlocks(d.pixels, row-top))
			case d.indexed != nil && row == top:
				runs = append(runs, sixelRun{key: key, indexed: d.indexed, row: row, col: left, last: placement.Rows - 1})
			}
		case m.picker != nil:
			if row == 0 {
				picked = m.pickerLines()
			}
			if index := m.pickerTop() + row; index < len(picked) {
				buf = append(buf, pad(m.margin())...)
				buf = render.AppendANSI(buf, picked[index].Spans)
			}
		default:
			index := m.top + row
			if index >= len(m.doc.Lines) {
				continue
			}
			line := m.doc.Lines[index]
			buf = append(buf, pad(m.margin())...)
			buf = render.AppendANSI(buf, render.Highlight(line.Spans, line.Find(m.search.query), len(m.search.query)))
			if line.Image == nil {
				continue
			}
			im := m.doc.Images[line.Image.Image]
			key, _ := m.keyFor(im)
			d := m.pictures[key]
			switch {
			case d == nil:
				if line.Image.Row == 0 {
					buf = render.AppendANSI(buf, []render.Span{{Text: render.Truncate(loadingText, im.Cols), Style: muted}})
				}
			case d.pixels != nil:
				buf = render.AppendANSI(buf, halfBlocks(d.pixels, line.Image.Row))
			case d.indexed != nil:
				if last := len(runs) - 1; last >= 0 && runs[last].key == key && runs[last].last == line.Image.Row-1 && runs[last].lastRow == row-1 {
					runs[last].last, runs[last].lastRow = line.Image.Row, row
					continue
				}
				runs = append(runs, sixelRun{
					key: key, indexed: d.indexed, row: row, col: m.margin() + line.Width(),
					first: line.Image.Row, last: line.Image.Row, lastRow: row,
				})
			}
		}
	}
	if m.rows > 1 {
		buf = clearRow(buf, m.rows-1)
		buf = render.AppendANSI(buf, m.status())
	}

	encoded := map[cropKey][]byte{}
	for _, run := range runs {
		crop := cropKey{run.key, run.first * m.cellHeight, (run.last + 1) * m.cellHeight}
		data, cached := m.encoded[crop]
		if !cached {
			data = run.indexed.Sixel(crop.top, crop.bottom)
		}
		encoded[crop] = data
		buf = moveTo(buf, run.row, run.col)
		buf = append(buf, data...)
	}
	m.encoded = encoded
	buf = append(buf, m.clipboard...)
	m.clipboard = ""
	return append(buf, "\x1b[?2026l"...)
}
