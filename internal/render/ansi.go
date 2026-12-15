package render

import "strconv"

const (
	ansiReset     = "\x1b[0m"
	ansiLinkClose = "\x1b]8;;\x1b\\"
)

func appendColour(buf []byte, c Color, base int) []byte {
	if index, ok := c.Index(); ok {
		if index >= 8 {
			return strconv.AppendInt(append(buf, ';'), int64(base+60+index-8), 10)
		}
		return strconv.AppendInt(append(buf, ';'), int64(base+index), 10)
	}
	if r, g, b, ok := c.RGB(); ok {
		buf = strconv.AppendInt(append(buf, ';'), int64(base+8), 10)
		buf = append(buf, ";2"...)
		for _, part := range []uint8{r, g, b} {
			buf = strconv.AppendInt(append(buf, ';'), int64(part), 10)
		}
	}
	return buf
}

func appendStyle(buf []byte, s Style) []byte {
	buf = append(buf, "\x1b[0"...)
	flags := []struct {
		on   bool
		code string
	}{
		{s.Bold, ";1"}, {s.Dim, ";2"}, {s.Italic, ";3"}, {s.Underline, ";4"}, {s.Reverse, ";7"}, {s.Strike, ";9"},
	}
	for _, flag := range flags {
		if flag.on {
			buf = append(buf, flag.code...)
		}
	}
	buf = appendColour(buf, s.Fg, 30)
	buf = appendColour(buf, s.Bg, 40)
	return append(buf, 'm')
}

func AppendANSI(buf []byte, spans []Span) []byte {
	style, link := Style{}, ""
	for _, span := range spans {
		if span.Link != link {
			if link != "" {
				buf = append(buf, ansiLinkClose...)
			}
			if span.Link != "" {
				buf = append(buf, "\x1b]8;;"...)
				buf = append(buf, sanitise(span.Link)...)
				buf = append(buf, "\x1b\\"...)
			}
			link = span.Link
		}
		if span.Style != style {
			buf = appendStyle(buf, span.Style)
			style = span.Style
		}
		buf = append(buf, span.Text...)
	}
	if link != "" {
		buf = append(buf, ansiLinkClose...)
	}
	if style != (Style{}) {
		buf = append(buf, ansiReset...)
	}
	return buf
}
