package view

import (
	"fmt"

	"github.com/cameronpyne-smith/specto/internal/picture"
	"github.com/cameronpyne-smith/specto/internal/render"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

type filesState int

const (
	filesNone filesState = iota
	filesLoading
	filesLoaded
	filesFailed
)

type changes struct {
	available bool
	showing   bool
	state     filesState
	failure   string
	files     []ticket.File
	open      map[string]bool
	tops      [2]int
	restore   int
}

func (m *model) layoutFiles() {
	m.placed = map[placeKey]picture.Placement{}
	muted := render.Style{Fg: render.ANSI(8)}
	note := func(text string) render.Document {
		return render.Document{Lines: []render.Line{{Spans: []render.Span{{Text: render.Truncate(text, m.width()), Style: muted}}}}}
	}
	switch m.changes.state {
	case filesLoaded:
		m.doc = render.Files(*m.ticket, m.changes.files, render.Options{Width: m.width(), Now: m.now(), ImageCells: m.imageCells, Open: m.changes.open})
	case filesFailed:
		m.doc = note("Could not load the files: " + m.changes.failure)
	default:
		m.doc = note("Loading files…")
	}
	m.selected = -1
	m.scrollTo(m.top)
	m.fitFull()
	m.plan()
	m.findMatches()
}

func (m *model) requestFiles() {
	m.changes.state = filesLoading
	m.changes.restore = m.top
	m.jobs = append(m.jobs, job{files: true, ref: m.ticket.Ref})
}

func (m *model) switchView() {
	if m.ticket == nil {
		return
	}
	if m.ticket.Kind != ticket.PullRequest || !m.changes.available {
		m.message = "Only pull requests have a files view"
		return
	}
	index := func() int {
		if m.changes.showing {
			return 1
		}
		return 0
	}
	m.changes.tops[index()] = m.top
	m.changes.showing = !m.changes.showing
	m.top = m.changes.tops[index()]
	m.doc.Images = nil
	m.selected = -1
	if m.changes.showing && m.changes.state == filesNone {
		m.requestFiles()
	}
	m.layout()
}

func (m *model) filesLoaded(ref ticket.Ref, files []ticket.File, err error) {
	if m.ticket == nil || ref != m.ticket.Ref || m.changes.state != filesLoading {
		return
	}
	if err != nil {
		m.changes.state, m.changes.failure = filesFailed, err.Error()
	} else {
		m.changes.state, m.changes.files = filesLoaded, files
	}
	if m.changes.showing {
		m.layout()
		m.scrollTo(m.changes.restore)
	}
}

func (m *model) currentFile() int {
	current := -1
	for i, section := range m.doc.Files {
		if section.Line <= m.top || current < 0 {
			current = i
		}
	}
	return current
}

func (m *model) refold(current int, change func()) {
	offset := max(m.doc.Files[current].Line-m.top, 0)
	change()
	m.doc.Images = nil
	m.layout()
	if current < len(m.doc.Files) {
		m.scrollTo(m.doc.Files[current].Line - offset)
	}
}

func (m *model) toggleFile() {
	current := m.currentFile()
	if current < 0 {
		return
	}
	section := m.doc.Files[current]
	if !section.Foldable {
		m.message = "GitHub sent no diff for this file"
		return
	}
	m.refold(current, func() { m.changes.open[section.Path] = !section.Open })
}

func (m *model) toggleAllFiles() {
	current := m.currentFile()
	if current < 0 {
		return
	}
	anyOpen := false
	for _, section := range m.doc.Files {
		anyOpen = anyOpen || section.Open
	}
	sections := m.doc.Files
	m.refold(current, func() {
		for _, section := range sections {
			m.changes.open[section.Path] = !anyOpen
		}
	})
}

func (m *model) hunk(direction int) {
	hunks := m.doc.Hunks
	if direction > 0 {
		for _, line := range hunks {
			if line > m.top {
				m.scrollTo(line)
				return
			}
		}
		return
	}
	for i := len(hunks) - 1; i >= 0; i-- {
		if hunks[i] < m.top {
			m.scrollTo(hunks[i])
			return
		}
	}
}

func (m *model) fileLabel() string {
	current := m.currentFile()
	if current < 0 {
		return "files"
	}
	return fmt.Sprintf("file %d/%d", current+1, len(m.doc.Files))
}
