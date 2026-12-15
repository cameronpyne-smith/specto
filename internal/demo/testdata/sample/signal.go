package lighthouse

import "strings"

var morse = map[rune]string{
	'S': "...",
	'O': "---",
	'A': ".-",
	'B': "-...",
}

func Signal(message string) string {
	var parts []string
	for _, letter := range strings.ToUpper(message) {
		if code, ok := morse[letter]; ok {
			parts = append(parts, code)
		}
	}
	return strings.Join(parts, " ")
}
