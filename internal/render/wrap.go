package render

import "strings"

type cell struct {
	text  string
	width int
	style Style
	link  string
	space bool
	brk   bool
	image int
}

func textCells(text string, style Style, link string) []cell {
	var cells []cell
	for _, c := range clusters(text) {
		cells = append(cells, cell{text: c.text, width: c.width, style: style, link: link, space: c.text == " "})
	}
	return cells
}

func solidCells(text string, style Style, link string) []cell {
	cells := textCells(text, style, link)
	for i := range cells {
		cells[i].space = false
	}
	return cells
}

func cellsWidth(cells []cell) int {
	total := 0
	for _, c := range cells {
		total += c.width
	}
	return total
}

func trimCells(line []cell) []cell {
	for len(line) > 0 && line[len(line)-1].space {
		line = line[:len(line)-1]
	}
	return line
}

func wrap(cells []cell, width int) [][]cell {
	if width < 1 {
		width = 1
	}
	var lines [][]cell
	var line []cell
	used, breakAt := 0, 0
	emit := func(upTo int) {
		rest := append([]cell(nil), line[upTo:]...)
		lines = append(lines, trimCells(line[:upTo]))
		line, used, breakAt = rest, cellsWidth(rest), 0
	}
	for _, c := range cells {
		if c.brk {
			emit(len(line))
			continue
		}
		if c.space {
			if len(line) == 0 {
				continue
			}
			line = append(line, c)
			used += c.width
			breakAt = len(line)
			continue
		}
		if c.width == 2 && len(line) > 0 {
			breakAt = len(line)
		}
		if used+c.width > width && len(line) > 0 {
			if breakAt > 0 {
				emit(breakAt)
			}
			if used+c.width > width && len(line) > 0 {
				emit(len(line))
			}
		}
		line = append(line, c)
		used += c.width
		if c.width == 2 {
			breakAt = len(line)
		}
	}
	if len(line) > 0 || len(lines) == 0 {
		lines = append(lines, trimCells(line))
	}
	return lines
}

func chunk(cells []cell, first, rest int) [][]cell {
	var lines [][]cell
	var line []cell
	used, limit := 0, first
	for _, c := range cells {
		if used+c.width > limit && len(line) > 0 {
			cut := len(line)
			for i := len(line) - 1; i > len(line)/2; i-- {
				if strings.TrimSpace(line[i].text) == "" {
					cut = i + 1
					break
				}
			}
			carried := append([]cell(nil), line[cut:]...)
			kept := line[:cut]
			for len(kept) > 1 && strings.TrimSpace(kept[len(kept)-1].text) == "" {
				kept = kept[:len(kept)-1]
			}
			lines = append(lines, kept)
			line, used, limit = carried, cellsWidth(carried), rest
		}
		line = append(line, c)
		used += c.width
	}
	return append(lines, line)
}

func toLine(cells []cell) Line {
	var line Line
	for _, c := range cells {
		if c.image > 0 {
			line.placeholders = append(line.placeholders, c.image-1)
		}
		last := len(line.Spans) - 1
		if last >= 0 && line.Spans[last].Style == c.style && line.Spans[last].Link == c.link {
			line.Spans[last].Text += c.text
			continue
		}
		line.Spans = append(line.Spans, Span{Text: c.text, Style: c.style, Link: c.link})
	}
	return line
}

func spaces(n int) string {
	if n < 0 {
		n = 0
	}
	return strings.Repeat(" ", n)
}

func prefixed(lines []Line, first, rest []Span) []Line {
	result := make([]Line, len(lines))
	for i, line := range lines {
		prefix := rest
		if i == 0 {
			prefix = first
		}
		if len(line.Spans) == 0 && line.Image == nil {
			prefix = trimSpans(prefix)
		}
		line.Spans = append(append([]Span(nil), prefix...), line.Spans...)
		result[i] = line
	}
	return result
}

func trimSpans(spans []Span) []Span {
	spans = append([]Span(nil), spans...)
	for len(spans) > 0 {
		last := &spans[len(spans)-1]
		last.Text = strings.TrimRight(last.Text, " ")
		if last.Text != "" {
			break
		}
		spans = spans[:len(spans)-1]
	}
	return spans
}
