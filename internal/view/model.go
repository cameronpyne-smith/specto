package view

import (
	"strconv"
	"strings"
	"time"

	"github.com/cameronpyne-smith/specto/internal/render"
	"github.com/cameronpyne-smith/specto/internal/term"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

type action int

const (
	actionNone action = iota
	actionQuit
	actionReload
)

const wheelLines = 3

type model struct {
	label   string
	now     func() time.Time
	cols    int
	rows    int
	ticket  *ticket.Ticket
	doc     render.Document
	top     int
	message string
	chord   bool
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

func (m *model) layout() {
	if m.ticket == nil {
		return
	}
	m.doc = render.Ticket(*m.ticket, render.Options{Width: m.width(), Now: m.now()})
	m.scrollTo(m.top)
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
	}
	m.scrollTo(position)
}

func (m *model) setTicket(t ticket.Ticket) {
	m.ticket = &t
	m.layout()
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
	chord := m.chord
	m.chord = false
	m.message = ""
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
	case term.Ctrl:
		switch event.Rune {
		case 'c':
			return actionQuit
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
		case 'r':
			return actionReload
		}
	}
	return actionNone
}

func (m *model) position() string {
	switch {
	case m.ticket == nil:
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

const hints = "j/k scroll · ]/[ comment · r reload · q quit"

func (m *model) status() []render.Span {
	muted := render.Style{Fg: render.ANSI(8)}
	left := " " + m.label
	style := muted
	if m.message != "" {
		left += " · " + m.message
		style = render.Style{}
	}
	right := m.position() + " "
	room := m.cols - render.StringWidth(right) - 1
	left = render.Truncate(left, room)
	gap := room - render.StringWidth(left)
	middle := ""
	if m.message == "" && gap >= render.StringWidth(hints)+4 {
		middle = hints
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

func move(buf []byte, row int) []byte {
	buf = append(buf, "\x1b["...)
	buf = strconv.AppendInt(buf, int64(row+1), 10)
	return append(buf, ";1H\x1b[2K"...)
}

func (m *model) frame() []byte {
	buf := []byte("\x1b[?2026h")
	height := m.height()
	for row := range height {
		buf = move(buf, row)
		if m.ticket == nil {
			if row == 1 {
				text := render.Truncate("  Loading "+m.label+"…", m.cols)
				buf = render.AppendANSI(buf, []render.Span{{Text: text, Style: render.Style{Fg: render.ANSI(8)}}})
			}
			continue
		}
		if index := m.top + row; index < len(m.doc.Lines) {
			buf = append(buf, pad(m.margin())...)
			buf = render.AppendANSI(buf, m.doc.Lines[index].Spans)
		}
	}
	if m.rows > 1 {
		buf = move(buf, m.rows-1)
		buf = render.AppendANSI(buf, m.status())
	}
	return append(buf, "\x1b[?2026l"...)
}
