package render

import "strings"

const minColumn = 6

func naturalWidth(cells []cell) int {
	widest, current := 0, 0
	for _, c := range cells {
		if c.brk {
			current = 0
			continue
		}
		current += c.width
		widest = max(widest, current)
	}
	return widest
}

func (l *layouter) table(t table, width int) []Line {
	columns := 0
	for _, row := range t.rows {
		columns = max(columns, len(row))
	}
	available := width - (columns + 1) - 2*columns
	if available < columns {
		return l.stacked(t, width)
	}
	registered := len(l.images)

	content := make([][][]cell, len(t.rows))
	natural := make([]int, columns)
	for r, row := range t.rows {
		content[r] = make([][]cell, columns)
		for c, tc := range row {
			base := Style{}
			if tc.header || r < t.headRows {
				base.Bold = true
			}
			content[r][c] = l.cells(tc.inlines, base)
			natural[c] = max(natural[c], naturalWidth(content[r][c]))
		}
	}

	widths := make([]int, columns)
	total := 0
	for c := range widths {
		widths[c] = max(natural[c], 1)
		total += widths[c]
	}
	if total > available {
		total = 0
		for c := range widths {
			widths[c] = max(min(natural[c], minColumn), 1)
			total += widths[c]
		}
		if total > available {
			l.images = l.images[:registered]
			return l.stacked(t, width)
		}
		for grew := true; total < available && grew; {
			grew = false
			for c := range widths {
				if total < available && widths[c] < natural[c] {
					widths[c]++
					total++
					grew = true
				}
			}
		}
	}

	border := Style{Fg: colourMuted}
	edge := func(left, middle, right string) Line {
		var b strings.Builder
		b.WriteString(left)
		for c, w := range widths {
			if c > 0 {
				b.WriteString(middle)
			}
			b.WriteString(strings.Repeat("─", w+2))
		}
		b.WriteString(right)
		return Line{Spans: []Span{{Text: b.String(), Style: border}}}
	}

	wrapped := make([][][][]cell, len(t.rows))
	tall := false
	for r := range t.rows {
		wrapped[r] = make([][][]cell, columns)
		for c := range columns {
			wrapped[r][c] = wrap(content[r][c], widths[c])
			tall = tall || len(wrapped[r][c]) > 1
		}
	}

	lines := []Line{edge("┌", "┬", "┐")}
	for r, row := range t.rows {
		if r > 0 && (r == t.headRows || (tall && r > t.headRows)) {
			lines = append(lines, edge("├", "┼", "┤"))
		}
		height := 1
		for c := range columns {
			height = max(height, len(wrapped[r][c]))
		}
		for i := range height {
			var line Line
			add := func(span Span) {
				last := len(line.Spans) - 1
				if last >= 0 && line.Spans[last].Style == span.Style && line.Spans[last].Link == span.Link {
					line.Spans[last].Text += span.Text
					return
				}
				line.Spans = append(line.Spans, span)
			}
			for c := range columns {
				add(Span{Text: "│", Style: border})
				var cells []cell
				if i < len(wrapped[r][c]) {
					cells = wrapped[r][c][i]
				}
				align := alignLeft
				if c < len(row) {
					align = row[c].align
				}
				gap := widths[c] - cellsWidth(cells)
				left := 0
				switch align {
				case alignRight:
					left = gap
				case alignCentre:
					left = gap / 2
				}
				add(Span{Text: spaces(1 + left)})
				piece := toLine(cells)
				for _, span := range piece.Spans {
					add(span)
				}
				line.placeholders = append(line.placeholders, piece.placeholders...)
				add(Span{Text: spaces(gap - left + 1)})
			}
			add(Span{Text: "│", Style: border})
			lines = append(lines, line)
		}
	}
	return append(lines, edge("└", "┴", "┘"))
}

func (l *layouter) stacked(t table, width int) []Line {
	var header []tableCell
	if t.headRows > 0 {
		header = t.rows[t.headRows-1]
	}
	var lines []Line
	for _, row := range t.rows[t.headRows:] {
		if len(lines) > 0 {
			lines = append(lines, Line{})
		}
		for c, tc := range row {
			var inlines []inline
			if c < len(header) && len(header[c].inlines) > 0 {
				for _, label := range header[c].inlines {
					if label.brk {
						label = inline{text: " "}
					}
					label.attr |= attrBold
					inlines = append(inlines, label)
				}
				inlines = append(inlines, inline{text: ": ", attr: attrBold})
			}
			inlines = append(inlines, tc.inlines...)
			if tc.header {
				for i := range inlines {
					inlines[i].attr |= attrBold
				}
			}
			lines = append(lines, l.paragraph(inlines, width, Style{}, alignLeft, false)...)
		}
	}
	if len(lines) == 0 && len(header) > 0 {
		for _, tc := range header {
			lines = append(lines, l.paragraph(tc.inlines, width, Style{Bold: true}, alignLeft, false)...)
		}
	}
	return lines
}
