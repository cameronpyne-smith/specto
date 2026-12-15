package view

import (
	"encoding/base64"
	"strconv"
	"unicode/utf8"

	"github.com/cameronpyne-smith/specto/internal/term"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

type search struct {
	typing  bool
	draft   string
	query   string
	matches []int
}

func (m *model) findMatches() {
	m.search.matches = nil
	if m.search.query == "" {
		return
	}
	for i, line := range m.doc.Lines {
		if len(line.Find(m.search.query)) > 0 {
			m.search.matches = append(m.search.matches, i)
		}
	}
}

func (m *model) handleSearchInput(event term.Event) {
	switch event.Kind {
	case term.Escape:
		m.search.typing, m.search.draft = false, ""
	case term.Backspace:
		if m.search.draft == "" {
			m.search.typing = false
			return
		}
		_, size := utf8.DecodeLastRuneInString(m.search.draft)
		m.search.draft = m.search.draft[:len(m.search.draft)-size]
	case term.Rune:
		m.search.draft += string(event.Rune)
	case term.Enter:
		m.search.typing = false
		m.search.query, m.search.draft = m.search.draft, ""
		m.findMatches()
		switch {
		case m.search.query == "":
		case len(m.search.matches) == 0:
			m.message = "No match for " + m.search.query
			m.search.query = ""
		default:
			for _, line := range m.search.matches {
				if line >= m.top {
					m.scrollTo(line)
					return
				}
			}
			m.scrollTo(m.search.matches[0])
		}
	}
}

func (m *model) match(direction int) {
	matches := m.search.matches
	if len(matches) == 0 {
		return
	}
	if direction > 0 {
		for _, line := range matches {
			if line > m.top {
				m.scrollTo(line)
				return
			}
		}
		if m.top < matches[0] || m.top == m.maxTop() {
			m.scrollTo(matches[0])
		}
		return
	}
	for i := len(matches) - 1; i >= 0; i-- {
		if matches[i] < m.top {
			m.scrollTo(matches[i])
			return
		}
	}
	m.scrollTo(matches[len(matches)-1])
}

func (m *model) searchLabel() string {
	if m.search.typing {
		return "/" + m.search.draft + "▏"
	}
	if m.search.query == "" {
		return ""
	}
	current := 0
	for i, line := range m.search.matches {
		if line <= m.top+m.height()-1 {
			current = i + 1
		}
	}
	return "/" + m.search.query + " " + strconv.Itoa(current) + "/" + strconv.Itoa(len(m.search.matches))
}

func (m *model) copy(wholeAddress bool) {
	if m.ticket == nil {
		return
	}
	text := m.ticket.URL
	if !wholeAddress && m.ticket.Kind == ticket.PullRequest && m.ticket.PullRequest != nil && m.ticket.PullRequest.HeadRef != "" {
		text = m.ticket.PullRequest.HeadRef
	}
	if text == "" {
		m.message = "Nothing to copy"
		return
	}
	m.clipboard = "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
	m.message = "Copied " + text
}
