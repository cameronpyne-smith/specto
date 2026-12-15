package render

import (
	"strconv"
	"strings"
	"unicode"
)

const maxWordDiffTokens = 400

type diffKind uint8

const (
	diffContext diffKind = iota
	diffAdded
	diffRemoved
	diffNote
)

type diffLine struct {
	kind    diffKind
	old     int
	new     int
	text    string
	changed []bool
}

type hunk struct {
	header string
	lines  []diffLine
}

func parseHunkHeader(line string) (old, new int, ok bool) {
	rest, found := strings.CutPrefix(line, "@@ -")
	if !found {
		return 0, 0, false
	}
	oldPart, rest, found := strings.Cut(rest, " +")
	if !found {
		return 0, 0, false
	}
	newPart, _, found := strings.Cut(rest, " @@")
	if !found {
		return 0, 0, false
	}
	start := func(part string) (int, bool) {
		number, _, _ := strings.Cut(part, ",")
		n, err := strconv.Atoi(number)
		return n, err == nil && n >= 0
	}
	old, okOld := start(oldPart)
	new, okNew := start(newPart)
	return old, new, okOld && okNew
}

func parseHunks(patch string) []hunk {
	var hunks []hunk
	old, new := 0, 0
	for _, line := range strings.Split(strings.TrimSuffix(patch, "\n"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if o, n, ok := parseHunkHeader(line); ok {
			old, new = o, n
			hunks = append(hunks, hunk{header: sanitiseLine(line)})
			continue
		}
		if len(hunks) == 0 {
			continue
		}
		current := &hunks[len(hunks)-1]
		text := ""
		if len(line) > 0 {
			text = sanitise(line[1:])
		}
		switch {
		case strings.HasPrefix(line, "+"):
			current.lines = append(current.lines, diffLine{kind: diffAdded, new: new, text: text})
			new++
		case strings.HasPrefix(line, "-"):
			current.lines = append(current.lines, diffLine{kind: diffRemoved, old: old, text: text})
			old++
		case strings.HasPrefix(line, "\\"):
			current.lines = append(current.lines, diffLine{kind: diffNote, text: strings.TrimSpace(text)})
		default:
			current.lines = append(current.lines, diffLine{kind: diffContext, old: old, new: new, text: text})
			old++
			new++
		}
	}
	for i := range hunks {
		markChangedWords(hunks[i].lines)
	}
	return hunks
}

func words(text string) []string {
	var result []string
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
	start := -1
	for i, r := range text {
		if word(r) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			result = append(result, text[start:i])
			start = -1
		}
		result = append(result, string(r))
	}
	if start >= 0 {
		result = append(result, text[start:])
	}
	return result
}

func commonTokens(a, b []string) (inA, inB []bool) {
	inA, inB = make([]bool, len(a)), make([]bool, len(b))
	table := make([][]int, len(a)+1)
	for i := range table {
		table[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				table[i][j] = table[i+1][j+1] + 1
			} else {
				table[i][j] = max(table[i+1][j], table[i][j+1])
			}
		}
	}
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i] == b[j]:
			inA[i], inB[j] = true, true
			i++
			j++
		case table[i+1][j] >= table[i][j+1]:
			i++
		default:
			j++
		}
	}
	return inA, inB
}

func changedRunes(parts []string, common []bool) []bool {
	var changed []bool
	solid := 0
	for i, part := range parts {
		for range part {
			changed = append(changed, !common[i])
		}
		if common[i] && strings.TrimSpace(part) != "" {
			solid++
		}
	}
	if solid == 0 {
		return nil
	}
	return changed
}

func markChangedWords(lines []diffLine) {
	for start := 0; start < len(lines); {
		if lines[start].kind != diffRemoved {
			start++
			continue
		}
		removedEnd := start
		for removedEnd < len(lines) && lines[removedEnd].kind == diffRemoved {
			removedEnd++
		}
		addedEnd := removedEnd
		for addedEnd < len(lines) && lines[addedEnd].kind == diffAdded {
			addedEnd++
		}
		if removed := removedEnd - start; removed == addedEnd-removedEnd {
			for i := range removed {
				before, after := &lines[start+i], &lines[removedEnd+i]
				a, b := words(before.text), words(after.text)
				if len(a) > maxWordDiffTokens || len(b) > maxWordDiffTokens {
					continue
				}
				inA, inB := commonTokens(a, b)
				before.changed, after.changed = changedRunes(a, inA), changedRunes(b, inB)
				if before.changed == nil || after.changed == nil {
					before.changed, after.changed = nil, nil
				}
			}
		}
		start = max(addedEnd, start+1)
	}
}

func diffStyle(kind diffKind) (Style, string) {
	switch kind {
	case diffAdded:
		return Style{Fg: colourAdded}, "+"
	case diffRemoved:
		return Style{Fg: colourRemoved}, "-"
	case diffNote:
		return Style{Fg: colourMuted, Italic: true}, " "
	}
	return Style{}, " "
}

func diffCells(line diffLine) []cell {
	style, _ := diffStyle(line.kind)
	var cells []cell
	column, index := 0, 0
	for _, c := range clusters(line.text) {
		cellStyle := style
		if index < len(line.changed) && line.changed[index] {
			cellStyle.Reverse = true
		}
		index += len([]rune(c.text))
		if c.text == "\t" {
			pad := tabStop - column%tabStop
			cells = append(cells, cell{text: spaces(pad), width: pad, style: cellStyle})
			column += pad
			continue
		}
		cells = append(cells, cell{text: c.text, width: c.width, style: cellStyle})
		column += c.width
	}
	return cells
}

func numberWidth(lines []diffLine) int {
	largest := 0
	for _, line := range lines {
		largest = max(largest, line.old, line.new)
	}
	return len(strconv.Itoa(largest))
}

func diffLines(lines []diffLine, width, digits int) []Line {
	muted := Style{Fg: colourMuted}
	number := func(n int, shown bool) string {
		if !shown {
			return spaces(digits)
		}
		text := strconv.Itoa(n)
		return spaces(digits-len(text)) + text
	}
	gutterWidth := 2*digits + 4
	room := max(width-gutterWidth, minWidth)
	var result []Line
	for _, line := range lines {
		style, marker := diffStyle(line.kind)
		gutter := number(line.old, line.kind == diffContext || line.kind == diffRemoved) + " " +
			number(line.new, line.kind == diffContext || line.kind == diffAdded) + " "
		cells := diffCells(line)
		if len(cells) == 0 {
			result = append(result, Line{Spans: []Span{{Text: gutter, Style: muted}, {Text: marker, Style: style}}})
			continue
		}
		for i, part := range chunk(cells, room, room) {
			rendered := toLine(part)
			prefix := []Span{{Text: gutter, Style: muted}, {Text: marker + " ", Style: style}}
			if i > 0 {
				prefix = []Span{{Text: spaces(len(gutter)), Style: muted}, {Text: "↪ ", Style: muted}}
			}
			rendered.Spans = append(prefix, rendered.Spans...)
			result = append(result, rendered)
		}
	}
	return result
}
