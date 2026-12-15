package render

import "testing"

func TestAppendANSI(t *testing.T) {
	cases := []struct {
		name  string
		spans []Span
		want  string
	}{
		{"plain", []Span{{Text: "hello"}}, "hello"},
		{"nothing", nil, ""},
		{
			"attributes",
			[]Span{{Text: "x", Style: Style{Bold: true, Dim: true, Italic: true, Underline: true, Reverse: true, Strike: true}}},
			"\x1b[0;1;2;3;4;7;9mx\x1b[0m",
		},
		{
			"palette colours",
			[]Span{{Text: "a", Style: Style{Fg: ANSI(1), Bg: ANSI(4)}}, {Text: "b", Style: Style{Fg: ANSI(8), Bg: ANSI(15)}}},
			"\x1b[0;31;44ma\x1b[0;90;107mb\x1b[0m",
		},
		{
			"true colour",
			[]Span{{Text: "a", Style: Style{Fg: RGB(1, 2, 3), Bg: RGB(250, 0, 9)}}},
			"\x1b[0;38;2;1;2;3;48;2;250;0;9ma\x1b[0m",
		},
		{
			"style ends when plain text follows",
			[]Span{{Text: "a", Style: Style{Bold: true}}, {Text: "b"}},
			"\x1b[0;1ma\x1b[0mb",
		},
		{
			"adjacent spans share one style change",
			[]Span{{Text: "a", Style: Style{Bold: true}}, {Text: "b", Style: Style{Bold: true}}},
			"\x1b[0;1mab\x1b[0m",
		},
		{
			"links open and close",
			[]Span{{Text: "a", Link: "https://x.example"}, {Text: "b", Link: "https://x.example"}, {Text: "c"}, {Text: "d", Link: "https://y.example"}},
			"\x1b]8;;https://x.example\x1b\\ab\x1b]8;;\x1b\\c\x1b]8;;https://y.example\x1b\\d\x1b]8;;\x1b\\",
		},
		{
			"link addresses cannot carry escapes",
			[]Span{{Text: "a", Link: "https://x.example/\x1b]0;hi\x07"}},
			"\x1b]8;;https://x.example/]0;hi\x1b\\a\x1b]8;;\x1b\\",
		},
	}
	for _, c := range cases {
		if got := string(AppendANSI(nil, c.spans)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}
