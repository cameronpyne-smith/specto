package render

import (
	"strconv"
	"strings"
)

const (
	minWidth = 10
	tabStop  = 4
)

type layouter struct {
	imageCells func(ImageRequest) (cols, rows int, ok bool)
	images     []Image
	depth      int
	expand     bool
	folds      int
}

func (l *layouter) register(ref *imageRef, cols, rows int) int {
	link := ref.link
	if link == "" {
		link = ref.url
	}
	l.images = append(l.images, Image{URL: ref.url, Alt: ref.alt, Link: link, Width: ref.width, Height: ref.height, Cols: cols, Rows: rows})
	return len(l.images) - 1
}

func (l *layouter) blocks(blocks []block, width int, spaced bool) []Line {
	var lines []Line
	for _, b := range blocks {
		rendered := l.block(b, width)
		if len(rendered) == 0 {
			continue
		}
		if spaced && len(lines) > 0 {
			lines = append(lines, Line{})
		}
		lines = append(lines, rendered...)
	}
	return lines
}

func (l *layouter) block(b block, width int) []Line {
	if width < minWidth {
		width = minWidth
	}
	muted := Style{Fg: colourMuted}
	switch b := b.(type) {
	case paragraph:
		return l.paragraph(b.inlines, width, Style{}, b.align, true)
	case heading:
		lines := l.paragraph(b.inlines, width, headingStyle(b.level), alignLeft, false)
		switch b.level {
		case 1:
			lines = append(lines, Line{Spans: []Span{{Text: strings.Repeat("═", width), Style: muted}}})
		case 2:
			lines = append(lines, Line{Spans: []Span{{Text: strings.Repeat("─", width), Style: muted}}})
		}
		return lines
	case list:
		return l.list(b, width)
	case quote:
		return l.quote(b, width)
	case codeBlock:
		return l.code(b, width)
	case table:
		return l.table(b, width)
	case rule:
		return []Line{{Spans: []Span{{Text: strings.Repeat("─", width), Style: muted}}}}
	case details:
		l.folds++
		marker := "▸ "
		if l.expand || b.open {
			marker = "▾ "
		}
		summary := l.paragraph(b.summary, width-2, Style{Bold: true}, alignLeft, false)
		lines := prefixed(summary, []Span{{Text: marker, Style: muted}}, []Span{{Text: "  "}})
		lines[0].fold = l.folds
		if !l.expand && !b.open {
			l.folds += countDetails(b.blocks)
			return lines
		}
		inner := l.blocks(b.blocks, width-2, true)
		return append(lines, prefixed(inner, []Span{{Text: "  "}}, []Span{{Text: "  "}})...)
	case indented:
		inner := l.blocks(b.blocks, width-4, true)
		return prefixed(inner, []Span{{Text: "    "}}, []Span{{Text: "    "}})
	}
	return nil
}

func (l *layouter) folded(summary []cell, open bool, width int, body func() []Line) []Line {
	l.folds++
	id := l.folds
	open = open || l.expand
	marker := "▸ "
	if open {
		marker = "▾ "
	}
	var lines []Line
	for _, wrapped := range wrap(summary, max(width-2, minWidth)) {
		lines = append(lines, toLine(wrapped))
	}
	lines = prefixed(lines, []Span{{Text: marker, Style: Style{Fg: colourMuted}}}, []Span{{Text: "  "}})
	lines[0].fold = id
	images := len(l.images)
	inner := body()
	if !open {
		l.images = l.images[:images]
		return lines
	}
	return append(lines, inner...)
}

func countDetails(blocks []block) int {
	total := 0
	for _, b := range blocks {
		switch b := b.(type) {
		case details:
			total += 1 + countDetails(b.blocks)
		case quote:
			total += countDetails(b.blocks)
		case indented:
			total += countDetails(b.blocks)
		case list:
			for _, item := range b.items {
				total += countDetails(item.blocks)
			}
		}
	}
	return total
}

func (l *layouter) cells(inlines []inline, base Style) []cell {
	var cells []cell
	for _, in := range inlines {
		switch {
		case in.brk:
			cells = append(cells, cell{brk: true})
		case in.image != nil:
			label := "[image]"
			if in.image.alt != "" {
				label = "[image: " + in.image.alt + "]"
			}
			link := in.image.link
			if link == "" {
				link = in.image.url
			}
			placeholder := textCells(label, placeholderStyle(base), link)
			placeholder[0].image = l.register(in.image, 0, 0) + 1
			cells = append(cells, placeholder...)
		default:
			cells = append(cells, textCells(in.text, inlineStyle(in, base), in.link)...)
		}
	}
	return cells
}

func (l *layouter) paragraph(inlines []inline, width int, base Style, align alignment, blockImages bool) []Line {
	var lines []Line
	var run []inline
	flush := func() {
		run = collapse(run)
		if len(run) > 0 {
			lines = append(lines, aligned(wrap(l.cells(run, base), width), width, align)...)
		}
		run = nil
	}
	for _, in := range inlines {
		if in.image != nil && blockImages && l.imageCells != nil {
			if cols, rows, ok := l.imageCells(ImageRequest{URL: in.image.url, Width: in.image.width, Height: in.image.height, MaxCols: width}); ok && cols > 0 && rows > 0 {
				flush()
				index := l.register(in.image, min(cols, width), rows)
				for row := range rows {
					lines = append(lines, Line{Image: &ImageRow{Image: index, Row: row}})
				}
				continue
			}
		}
		run = append(run, in)
	}
	flush()
	return lines
}

func aligned(wrapped [][]cell, width int, align alignment) []Line {
	lines := make([]Line, len(wrapped))
	for i, cells := range wrapped {
		lines[i] = toLine(cells)
		gap := width - cellsWidth(cells)
		if align == alignCentre {
			gap /= 2
		}
		if align != alignLeft && gap > 0 && len(cells) > 0 {
			lines[i].Spans = append([]Span{{Text: spaces(gap)}}, lines[i].Spans...)
		}
	}
	return lines
}

func (l *layouter) list(b list, width int) []Line {
	var lines []Line
	numberWidth := len(strconv.Itoa(b.start + len(b.items) - 1))
	for i, item := range b.items {
		marker := Span{Text: bullets[l.depth%len(bullets)], Style: Style{Fg: colourMuted}}
		switch {
		case item.task == taskDone:
			marker = Span{Text: "[x]", Style: Style{Fg: colourDone}}
		case item.task == taskOpen:
			marker.Text = "[ ]"
		case b.ordered:
			number := strconv.Itoa(b.start + i)
			marker.Text = spaces(numberWidth-len(number)) + number + "."
		}
		markerWidth := StringWidth(marker.Text) + 1
		l.depth++
		inner := l.blocks(item.blocks, width-markerWidth, b.loose)
		l.depth--
		if len(inner) == 0 {
			inner = []Line{{}}
		}
		if b.loose && i > 0 {
			lines = append(lines, Line{})
		}
		lines = append(lines, prefixed(inner, []Span{marker, {Text: " "}}, []Span{{Text: spaces(markerWidth)}})...)
	}
	return lines
}

func (l *layouter) quote(b quote, width int) []Line {
	bar := Span{Text: "│ ", Style: Style{Fg: colourMuted}}
	var lines []Line
	if b.alert != "" {
		colour, ok := alertColours[b.alert]
		if !ok {
			colour = colourMuted
		}
		bar = Span{Text: "┃ ", Style: Style{Fg: colour}}
		lines = append(lines, toLine(textCells(b.title, Style{Fg: colour, Bold: true}, "")))
	}
	lines = append(lines, l.blocks(b.blocks, width-2, true)...)
	return prefixed(lines, []Span{bar}, []Span{bar})
}

func codeCells(line []inline) []cell {
	var cells []cell
	column := 0
	for _, piece := range line {
		style := inlineStyle(piece, Style{})
		for _, c := range clusters(piece.text) {
			if c.text == "\t" {
				pad := tabStop - column%tabStop
				cells = append(cells, cell{text: spaces(pad), width: pad, style: style})
				column += pad
				continue
			}
			cells = append(cells, cell{text: c.text, width: c.width, style: style})
			column += c.width
		}
	}
	return cells
}

func (l *layouter) code(b codeBlock, width int) []Line {
	border := Style{Fg: colourMuted}
	top := "╭"
	if b.lang != "" && StringWidth(b.lang)+6 <= width {
		top = "╭─ " + b.lang + " "
	}
	lines := []Line{{Spans: []Span{{Text: top + strings.Repeat("─", width-StringWidth(top)-1) + "╮", Style: border}}}}
	for _, source := range b.lines {
		cells := codeCells(source)
		if len(cells) == 0 {
			lines = append(lines, Line{Spans: []Span{{Text: "│" + spaces(width-2) + "│", Style: border}}})
			continue
		}
		for i, part := range chunk(cells, width-4, width-6) {
			line := toLine(part)
			gutter, room := "│ ", width-4
			if i > 0 {
				gutter, room = "│ ↪ ", width-6
			}
			line.Spans = append([]Span{{Text: gutter, Style: border}}, line.Spans...)
			line.Spans = append(line.Spans, Span{Text: spaces(room-cellsWidth(part)) + " │", Style: border})
			lines = append(lines, line)
		}
	}
	return append(lines, Line{Spans: []Span{{Text: "╰" + strings.Repeat("─", width-2) + "╯", Style: border}}})
}
