package render

import (
	"unicode"

	"golang.org/x/text/width"
)

const zeroWidthJoiner = '‍'

func isSkinTone(r rune) bool {
	return r >= 0x1f3fb && r <= 0x1f3ff
}

func RuneWidth(r rune) int {
	switch {
	case r < 0x20 || (r >= 0x7f && r < 0xa0):
		return 0
	case r < 0x300:
		return 1
	case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		return 0
	}
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	}
	return 1
}

type cluster struct {
	text  string
	width int
}

func clusters(s string) []cluster {
	var result []cluster
	joined := false
	for _, r := range s {
		w := RuneWidth(r)
		attach := len(result) > 0 && r != '\t' && r != '\n' && (w == 0 || joined || isSkinTone(r))
		joined = r == zeroWidthJoiner
		if attach {
			result[len(result)-1].text += string(r)
			continue
		}
		result = append(result, cluster{text: string(r), width: w})
	}
	return result
}

func StringWidth(s string) int {
	total := 0
	for _, c := range clusters(s) {
		total += c.width
	}
	return total
}

func Truncate(s string, limit int) string {
	if StringWidth(s) <= limit {
		return s
	}
	if limit < 1 {
		return ""
	}
	result, used := "", 0
	for _, c := range clusters(s) {
		if used+c.width > limit-1 {
			break
		}
		result += c.text
		used += c.width
	}
	return result + "…"
}
