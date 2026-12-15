package render

type Color uint32

const (
	Default Color = 0
	rgbFlag Color = 1 << 24
)

func ANSI(index int) Color {
	return Color(index&15) + 1
}

func RGB(r, g, b uint8) Color {
	return rgbFlag | Color(r)<<16 | Color(g)<<8 | Color(b)
}

func (c Color) Index() (int, bool) {
	if c == Default || c&rgbFlag != 0 {
		return 0, false
	}
	return int(c) - 1, true
}

func (c Color) RGB() (r, g, b uint8, ok bool) {
	if c&rgbFlag == 0 {
		return 0, 0, 0, false
	}
	return uint8(c >> 16), uint8(c >> 8), uint8(c), true
}

type Style struct {
	Fg        Color
	Bg        Color
	Bold      bool
	Dim       bool
	Italic    bool
	Underline bool
	Strike    bool
	Reverse   bool
}

type Span struct {
	Text  string
	Style Style
	Link  string
}

type ImageRow struct {
	Image int
	Row   int
}

type Line struct {
	Spans []Span
	Image *ImageRow

	placeholders []int
	fold         int
	stop         bool
	event        bool
}

type Image struct {
	URL    string
	Alt    string
	Link   string
	Width  int
	Height int
	Line   int
	Col    int
	Cols   int
	Rows   int
}

type ImageRequest struct {
	URL     string
	Width   int
	Height  int
	MaxCols int
}

type Fold struct {
	ID   int
	Line int
}

type Document struct {
	Lines    []Line
	Images   []Image
	Comments []int
	Folds    []Fold
	Events   int
	Files    []FileSection
	Hunks    []int
}

type FileSection struct {
	Path     string
	Line     int
	Open     bool
	Foldable bool
}

func (l Line) Width() int {
	total := 0
	for _, span := range l.Spans {
		total += StringWidth(span.Text)
	}
	return total
}

func (l Line) Text() string {
	text := ""
	for _, span := range l.Spans {
		text += span.Text
	}
	return text
}
