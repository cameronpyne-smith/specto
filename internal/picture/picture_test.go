package picture

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

func gradient(width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 255 / width), G: uint8(y * 255 / height), B: uint8((x + y) % 256), A: 255})
		}
	}
	return img
}

func flat(width, height int, colours ...color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	random := rand.New(rand.NewSource(1))
	for y := range height {
		for x := range width {
			img.SetNRGBA(x, y, colours[random.Intn(len(colours))])
		}
	}
	return img
}

func decodeSixel(t *testing.T, data []byte) (width, height int, pixels map[[2]int][3]int) {
	t.Helper()
	text := string(data)
	if !strings.HasPrefix(text, "\x1bP0;1;0q") || !strings.HasSuffix(text, "\x1b\\") {
		t.Fatalf("sixel framing is wrong: %q ... %q", text[:min(len(text), 12)], text[max(len(text)-4, 0):])
	}
	text = strings.TrimSuffix(strings.TrimPrefix(text, "\x1bP0;1;0q"), "\x1b\\")
	palette := map[int][3]int{}
	pixels = map[[2]int][3]int{}
	number := func() int {
		end := 0
		for end < len(text) && text[end] >= '0' && text[end] <= '9' {
			end++
		}
		n, err := strconv.Atoi(text[:end])
		if err != nil {
			t.Fatalf("expected a number at %q", text[:min(len(text), 10)])
		}
		text = text[end:]
		return n
	}
	x, y, current, repeat := 0, 0, 0, 1
	for len(text) > 0 {
		c := text[0]
		text = text[1:]
		switch {
		case c == '"':
			number()
			text = text[1:]
			number()
			text = text[1:]
			width = number()
			text = text[1:]
			height = number()
		case c == '#':
			current = number()
			if strings.HasPrefix(text, ";2;") {
				text = text[3:]
				var rgb [3]int
				for i := range rgb {
					rgb[i] = number()
					if i < 2 {
						text = text[1:]
					}
				}
				palette[current] = rgb
			}
		case c == '!':
			repeat = number()
		case c == '$':
			x = 0
		case c == '-':
			x, y = 0, y+bandHeight
		case c >= '?' && c <= '~':
			bits := c - '?'
			for range repeat {
				for dy := range bandHeight {
					if bits&(1<<dy) != 0 {
						pixels[[2]int{x, y + dy}] = palette[current]
					}
				}
				x++
			}
			repeat = 1
		default:
			t.Fatalf("unexpected sixel byte %q", c)
		}
	}
	return width, height, pixels
}

func percent(v uint8) int {
	return (int(v)*100 + 127) / 255
}

func TestSixelRoundTrip(t *testing.T) {
	red, green, blue := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 200, 0, 255}, color.NRGBA{10, 20, 250, 255}
	clear := color.NRGBA{0, 0, 0, 0}
	sources := map[string]*image.NRGBA{
		"random flat colours": flat(37, 23, red, green, blue),
		"with transparency":   flat(16, 13, red, clear, blue),
		"one pixel":           flat(1, 1, green),
		"one colour":          flat(40, 7, red),
	}
	for name, source := range sources {
		indexed := Quantise(source)
		width, height, pixels := decodeSixel(t, indexed.Sixel(0, indexed.Height))
		bounds := source.Bounds()
		if width != bounds.Dx() || height != bounds.Dy() {
			t.Errorf("%s: declared size %dx%d, want %dx%d", name, width, height, bounds.Dx(), bounds.Dy())
		}
		for y := range bounds.Dy() {
			for x := range bounds.Dx() {
				want := source.NRGBAAt(x, y)
				got, drawn := pixels[[2]int{x, y}]
				if want.A == 0 {
					if drawn {
						t.Fatalf("%s: transparent pixel %d,%d was drawn", name, x, y)
					}
					continue
				}
				if !drawn || got != [3]int{percent(want.R), percent(want.G), percent(want.B)} {
					t.Fatalf("%s: pixel %d,%d is %v (drawn %v), want %v", name, x, y, got, drawn, want)
				}
			}
		}
		if len(pixels) > bounds.Dx()*bounds.Dy() {
			t.Errorf("%s: drew outside the image", name)
		}
	}
}

func TestSixelCrop(t *testing.T) {
	source := gradient(30, 40)
	indexed := Quantise(source)
	whole := func() map[[2]int][3]int {
		_, _, pixels := decodeSixel(t, indexed.Sixel(0, 40))
		return pixels
	}()
	for _, crop := range [][2]int{{0, 20}, {20, 40}, {7, 29}, {39, 40}, {5, 6}} {
		top, bottom := crop[0], crop[1]
		width, height, pixels := decodeSixel(t, indexed.Sixel(top, bottom))
		if width != 30 || height != bottom-top {
			t.Errorf("crop %v: declared size %dx%d", crop, width, height)
		}
		if len(pixels) != 30*(bottom-top) {
			t.Errorf("crop %v: drew %d pixels, want %d", crop, len(pixels), 30*(bottom-top))
		}
		for position, colour := range pixels {
			if position[1] >= bottom-top {
				t.Fatalf("crop %v: drew row %d below the crop", crop, position[1])
			}
			if want := whole[[2]int{position[0], position[1] + top}]; colour != want {
				t.Fatalf("crop %v: pixel %v is %v, want %v", crop, position, colour, want)
			}
		}
	}
	if got := indexed.Sixel(10, 10); got != nil {
		t.Errorf("empty crop produced %d bytes", len(got))
	}
}

func TestQuantiseKeepsFewColoursExact(t *testing.T) {
	colours := []color.NRGBA{{255, 255, 255, 255}, {0, 0, 0, 255}, {36, 41, 47, 255}, {9, 105, 218, 255}, {207, 34, 46, 255}}
	source := flat(64, 64, colours...)
	indexed := Quantise(source)
	if len(indexed.Palette) != len(colours) {
		t.Fatalf("palette has %d colours, want %d", len(indexed.Palette), len(colours))
	}
	for y := range 64 {
		for x := range 64 {
			want := source.NRGBAAt(x, y)
			got := indexed.Palette[indexed.Pix[y*64+x]]
			if got != [3]uint8{want.R, want.G, want.B} {
				t.Fatalf("pixel %d,%d is %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestQuantiseManyColours(t *testing.T) {
	source := gradient(256, 256)
	indexed := Quantise(source)
	if len(indexed.Palette) > maxColours || len(indexed.Palette) < 200 {
		t.Fatalf("palette has %d colours", len(indexed.Palette))
	}
	var total, worst float64
	for y := range 256 {
		for x := range 256 {
			want := source.NRGBAAt(x, y)
			got := indexed.Palette[indexed.Pix[y*256+x]]
			for i, channel := range []uint8{want.R, want.G, want.B} {
				d := float64(int(channel) - int(got[i]))
				total += d * d
				worst = max(worst, d, -d)
			}
		}
	}
	if rms := total / (256 * 256 * 3); rms > 150 || worst > 60 {
		t.Errorf("mean squared error %.1f, worst channel error %.0f", rms, worst)
	}
}

func TestDecodeFormats(t *testing.T) {
	source := gradient(20, 10)
	var pngData, jpegData, gifData bytes.Buffer
	if err := png.Encode(&pngData, source); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegData, source, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&gifData, source, nil); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"png": pngData.Bytes(), "jpeg": jpegData.Bytes(), "gif": gifData.Bytes()} {
		got, err := Decode(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got.Bounds() != image.Rect(0, 0, 20, 10) {
			t.Errorf("%s: bounds %v", name, got.Bounds())
		}
	}
	exact, _ := Decode(pngData.Bytes())
	if exact.NRGBAAt(7, 3) != source.NRGBAAt(7, 3) {
		t.Errorf("png pixel %v, want %v", exact.NRGBAAt(7, 3), source.NRGBAAt(7, 3))
	}
}

func TestDecodeRejects(t *testing.T) {
	var huge bytes.Buffer
	png.Encode(&huge, image.NewGray(image.Rect(0, 0, 1, 1)))
	header := huge.Bytes()
	oversized := append([]byte(nil), header...)
	copy(oversized[16:24], []byte{0, 0, 0x40, 0, 0, 0, 0x40, 0})
	cases := map[string][]byte{
		"empty":     nil,
		"text":      []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"),
		"truncated": header[:20],
		"oversized": oversized,
	}
	for name, data := range cases {
		if _, err := Decode(data); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestDecodeShrinksVeryLargeImages(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 6000, 30))); err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != image.Rect(0, 0, 4096, 20) {
		t.Errorf("bounds %v", got.Bounds())
	}
}

func TestFit(t *testing.T) {
	cases := []struct {
		name                            string
		width, height, maxCols, maxRows int
		want                            Placement
	}{
		{"fits at natural size", 100, 50, 80, 20, Placement{Cols: 10, Rows: 3, Width: 100, Height: 50}},
		{"exact cells", 100, 40, 80, 20, Placement{Cols: 10, Rows: 2, Width: 100, Height: 40}},
		{"too wide", 1600, 400, 80, 40, Placement{Cols: 80, Rows: 10, Width: 800, Height: 200}},
		{"too tall", 400, 1600, 80, 20, Placement{Cols: 10, Rows: 20, Width: 100, Height: 400}},
		{"too wide and tall", 4000, 4000, 80, 20, Placement{Cols: 40, Rows: 20, Width: 400, Height: 400}},
		{"tiny", 1, 1, 80, 20, Placement{Cols: 1, Rows: 1, Width: 1, Height: 1}},
		{"extreme ratio", 10000, 1, 10, 10, Placement{Cols: 10, Rows: 1, Width: 100, Height: 1}},
	}
	for _, c := range cases {
		if got := Fit(c.width, c.height, 10, 20, c.maxCols, c.maxRows); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestScale(t *testing.T) {
	source := gradient(200, 100)
	if got := Scale(source, 200, 100); got != source {
		t.Error("scaling to the same size made a copy")
	}
	small := Scale(source, 50, 25)
	if small.Bounds() != image.Rect(0, 0, 50, 25) {
		t.Fatalf("bounds %v", small.Bounds())
	}
	left, right := small.NRGBAAt(2, 12), small.NRGBAAt(47, 12)
	if left.R > 40 || right.R < 215 || left.A != 255 {
		t.Errorf("scaled gradient ends are %v and %v", left, right)
	}
}

func TestRegion(t *testing.T) {
	source := gradient(200, 100)
	exact := Region(source, image.Rect(150, 20, 200, 60), 50, 40)
	if exact.Bounds() != image.Rect(0, 0, 50, 40) || exact.NRGBAAt(0, 0) != source.NRGBAAt(150, 20) || exact.NRGBAAt(49, 39) != source.NRGBAAt(199, 59) {
		t.Errorf("a region at its own size is not an exact copy: %v", exact.Bounds())
	}
	enlarged := Region(source, image.Rect(150, 20, 200, 60), 100, 80)
	if enlarged.Bounds() != image.Rect(0, 0, 100, 80) || enlarged.NRGBAAt(2, 40).R < 180 {
		t.Errorf("enlarged region: bounds %v, left edge %v", enlarged.Bounds(), enlarged.NRGBAAt(2, 40))
	}
	whole := Region(source, image.Rectangle{}, 50, 25)
	if whole.Bounds() != image.Rect(0, 0, 50, 25) || whole.NRGBAAt(2, 12).R > 40 {
		t.Errorf("an empty region is not the whole image: %v", whole.NRGBAAt(2, 12))
	}
}

func BenchmarkPrepareAndEncode(b *testing.B) {
	source := gradient(1600, 900)
	b.Run("scale", func(b *testing.B) {
		for range b.N {
			Scale(source, 1000, 562)
		}
	})
	scaled := Scale(source, 1000, 562)
	b.Run("quantise", func(b *testing.B) {
		for range b.N {
			Quantise(scaled)
		}
	})
	indexed := Quantise(scaled)
	b.Run("sixel", func(b *testing.B) {
		for range b.N {
			indexed.Sixel(0, indexed.Height)
		}
	})
}
