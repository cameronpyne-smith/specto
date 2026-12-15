package render

import "strings"

func folded(text string) string {
	lower := strings.ToLower(text)
	if len(lower) != len(text) {
		return text
	}
	return lower
}

func (l Line) Find(query string) []int {
	if query == "" {
		return nil
	}
	text, needle := folded(l.Text()), folded(query)
	var found []int
	for from := 0; ; {
		at := strings.Index(text[from:], needle)
		if at < 0 {
			return found
		}
		found = append(found, from+at)
		from += at + len(needle)
	}
}

func Highlight(spans []Span, starts []int, length int) []Span {
	if len(starts) == 0 || length == 0 {
		return spans
	}
	var result []Span
	offset := 0
	for _, span := range spans {
		text := span.Text
		for len(text) > 0 {
			end, marked := len(text), false
			for _, start := range starts {
				switch {
				case offset >= start && offset < start+length:
					end, marked = min(len(text), start+length-offset), true
				case start > offset && start-offset < end && !marked:
					end = start - offset
				}
				if marked {
					break
				}
			}
			piece := span
			piece.Text = text[:end]
			if marked {
				piece.Style.Reverse = !piece.Style.Reverse
				piece.Style.Bold = true
			}
			result = append(result, piece)
			text = text[end:]
			offset += end
		}
	}
	return result
}
