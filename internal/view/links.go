package view

import (
	"strconv"

	"github.com/cameronpyne-smith/specto/internal/render"
	"github.com/cameronpyne-smith/specto/internal/term"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

type picker struct {
	selected int
}

type visit struct {
	ticket  *ticket.Ticket
	label   string
	top     int
	showing bool
	tops    [2]int
}

func (m *model) openPicker() {
	if len(m.refs) == 0 {
		m.message = "Nothing is linked or mentioned here"
		return
	}
	m.picker = &picker{}
}

func (m *model) pickerLines() []render.Line {
	muted := render.Style{Fg: render.ANSI(8)}
	lines := []render.Line{
		{Spans: []render.Span{{Text: render.Truncate("Linked and mentioned in "+m.label, m.width()), Style: render.Style{Bold: true}}}},
	}
	group := ""
	for i, ref := range m.refs {
		if ref.Group != group {
			group = ref.Group
			lines = append(lines, render.Line{}, render.Line{Spans: []render.Span{{Text: group, Style: muted}}})
		}
		lines = append(lines, render.ReferenceLine(ref, m.ticket.Ref, i == m.picker.selected, m.width()))
	}
	return lines
}

func (m *model) pickerRow() int {
	row, group := 0, ""
	for i, ref := range m.refs {
		if ref.Group != group {
			group = ref.Group
			row += 2
		}
		row++
		if i == m.picker.selected {
			break
		}
	}
	return row
}

func (m *model) pickerTop() int {
	return max(m.pickerRow()-m.height()+1, 0)
}

func (m *model) handlePicker(event term.Event) action {
	move := func(by int) {
		m.picker.selected = min(max(m.picker.selected+by, 0), len(m.refs)-1)
	}
	switch {
	case event.Kind == term.Down, event.Kind == term.WheelDown, event.Kind == term.Rune && event.Rune == 'j':
		move(1)
	case event.Kind == term.Up, event.Kind == term.WheelUp, event.Kind == term.Rune && event.Rune == 'k':
		move(-1)
	case event.Kind == term.Enter:
		m.target = m.refs[m.picker.selected].Link.Ref
		m.picker = nil
		return actionOpen
	case event.Kind == term.Escape, event.Kind == term.Backspace,
		event.Kind == term.Rune && (event.Rune == 'q' || event.Rune == 'l'):
		m.picker = nil
	}
	return actionNone
}

func (m *model) opened(t ticket.Ticket) {
	if m.ticket != nil {
		m.history = append(m.history, visit{
			ticket:  m.ticket,
			label:   m.label,
			top:     m.top,
			showing: m.changes.showing,
			tops:    m.changes.tops,
		})
	}
	m.changes.showing, m.changes.tops = false, [2]int{}
	m.top = 0
	m.selected = -1
	m.full = nil
	m.doc = render.Document{}
	m.setTicket(t)
}

func (m *model) back() {
	last := len(m.history) - 1
	if last < 0 {
		m.message = "Nothing to go back to"
		return
	}
	previous := m.history[last]
	m.history = m.history[:last]
	m.changes.showing, m.changes.tops = previous.showing, previous.tops
	m.top = previous.top
	m.selected = -1
	m.doc = render.Document{}
	m.setTicket(*previous.ticket)
	m.label = previous.label
	m.scrollTo(previous.top)
}

func (m *model) trail() string {
	if len(m.history) == 0 {
		return ""
	}
	return "← " + strconv.Itoa(len(m.history)) + " · "
}
