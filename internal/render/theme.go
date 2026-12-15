package render

var (
	colourMuted   = ANSI(8)
	colourLink    = ANSI(4)
	colourCode    = ANSI(3)
	colourDone    = ANSI(2)
	colourOpen    = ANSI(2)
	colourMerged  = ANSI(5)
	colourClosed  = ANSI(1)
	colourNeutral = ANSI(8)
	colourAdded   = ANSI(2)
	colourRemoved = ANSI(1)
	colourWarning = ANSI(3)
)

var tokenColours = map[token]Color{
	tokenComment:  ANSI(8),
	tokenKeyword:  ANSI(5),
	tokenString:   ANSI(2),
	tokenConstant: ANSI(6),
	tokenEntity:   ANSI(4),
	tokenTag:      ANSI(4),
	tokenVariable: ANSI(3),
	tokenInserted: ANSI(2),
	tokenDeleted:  ANSI(1),
	tokenChanged:  ANSI(3),
	tokenHunk:     ANSI(6),
}

var alertColours = map[string]Color{
	"note":      ANSI(4),
	"tip":       ANSI(2),
	"important": ANSI(5),
	"warning":   ANSI(3),
	"caution":   ANSI(1),
}

var bullets = []string{"•", "◦", "▪"}

func headingStyle(level int) Style {
	switch level {
	case 1, 2, 3:
		return Style{Bold: true}
	case 4:
		return Style{Bold: true, Italic: true}
	}
	return Style{Italic: true, Fg: colourMuted}
}

func inlineStyle(in inline, base Style) Style {
	style := base
	if in.attr&attrBold != 0 {
		style.Bold = true
	}
	if in.attr&attrItalic != 0 {
		style.Italic = true
	}
	if in.attr&attrStrike != 0 {
		style.Strike = true
	}
	if in.attr&attrUnderline != 0 {
		style.Underline = true
	}
	if in.attr&attrCode != 0 {
		style.Fg = colourCode
	}
	if in.attr&(attrKbd|attrMark) != 0 {
		style.Reverse = true
	}
	if colour, ok := tokenColours[in.token]; ok {
		style.Fg = colour
	}
	if in.link != "" {
		style.Fg = colourLink
		style.Underline = true
	}
	return style
}

func placeholderStyle(base Style) Style {
	base.Fg = colourMuted
	base.Italic = true
	return base
}

func chipStyle(hex string) Style {
	r, g, b, ok := parseHex(hex)
	if !ok {
		return Style{Reverse: true}
	}
	style := Style{Bg: RGB(r, g, b), Fg: RGB(255, 255, 255)}
	if (299*int(r)+587*int(g)+114*int(b))/1000 > 140 {
		style.Fg = RGB(0, 0, 0)
	}
	return style
}

func parseHex(hex string) (r, g, b uint8, ok bool) {
	if len(hex) != 6 {
		return 0, 0, 0, false
	}
	var parts [3]uint8
	for i := range parts {
		for _, c := range []byte(hex[i*2 : i*2+2]) {
			var digit byte
			switch {
			case c >= '0' && c <= '9':
				digit = c - '0'
			case c >= 'a' && c <= 'f':
				digit = c - 'a' + 10
			case c >= 'A' && c <= 'F':
				digit = c - 'A' + 10
			default:
				return 0, 0, 0, false
			}
			parts[i] = parts[i]<<4 | digit
		}
	}
	return parts[0], parts[1], parts[2], true
}
