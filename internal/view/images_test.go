package view

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/cameronpyne-smith/specto/internal/picture"
	"github.com/cameronpyne-smith/specto/internal/term"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

const (
	firstURL  = "https://example.com/first.png"
	secondURL = "https://example.com/second.png"
)

func solid(width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: uint8(y), B: 40, A: 255})
		}
	}
	return img
}

func illustrated(mode imageMode, firstTag string) *model {
	m := newModel("cam/specto#7", func() time.Time { return time.Time{} }, mode)
	m.cellWidth, m.cellHeight = 10, 20
	m.resize(60, 20)
	filler := strings.Repeat("<p>Text</p>", 30)
	m.setTicket(ticket.Ticket{
		Title:    "Pictures",
		BodyHTML: "<p>Intro</p><p>" + firstTag + "</p>" + filler + `<blockquote><p><img src="` + secondURL + `"></p></blockquote>` + filler,
	})
	return m
}

func firstImage() string {
	return `<img src="` + firstURL + `" alt="First">`
}

func finish(m *model) {
	for _, j := range m.takeJobs() {
		if j.download != "" {
			continue
		}
		scaled := picture.Region(j.source, j.prepare.crop, j.prepare.width, j.prepare.height)
		if j.prepare.sixel {
			m.picturePrepared(j.prepare, &drawable{indexed: picture.Quantise(scaled)})
		} else {
			m.picturePrepared(j.prepare, &drawable{pixels: scaled})
		}
	}
}

func sixelAt(row, col, width, height int) string {
	return fmt.Sprintf("\x1b[%d;%dH\x1bP0;1;0q\"1;1;%d;%d", row, col, width, height)
}

func TestImagesDownloadThenAppear(t *testing.T) {
	m := illustrated(modeSixel, firstImage())
	jobs := m.takeJobs()
	if len(jobs) != 2 || jobs[0].download != firstURL || jobs[1].download != secondURL {
		t.Fatalf("jobs after loading the ticket: %+v", jobs)
	}
	if rows := screen(m); !strings.Contains(strings.Join(rows, "\n"), "[image: First]") {
		t.Fatalf("no placeholder before the download:\n%s", strings.Join(rows, "\n"))
	}
	if again := m.takeJobs(); len(again) != 0 {
		t.Errorf("jobs were issued twice: %+v", again)
	}

	m.imageLoaded(firstURL, solid(200, 100), nil)
	im := m.doc.Images[0]
	if im.Cols != 20 || im.Rows != 5 {
		t.Fatalf("image laid out as %dx%d cells, want 20x5", im.Cols, im.Rows)
	}
	jobs = m.takeJobs()
	want := pictureKey{url: firstURL, width: 200, height: 100, sixel: true}
	if len(jobs) != 1 || jobs[0].prepare != want {
		t.Fatalf("jobs after the download: %+v", jobs)
	}
	if got := screen(m)[im.Line]; got != " loading image…" {
		t.Errorf("row while preparing is %q", got)
	}

	m.picturePrepared(want, &drawable{indexed: picture.Quantise(solid(200, 100))})
	frame := string(m.frame())
	if !strings.Contains(frame, sixelAt(im.Line+1, 2, 200, 100)) {
		t.Errorf("frame does not draw the image at row %d", im.Line+1)
	}
	if strings.Count(frame, "\x1bP0;1;0q") != 1 {
		t.Errorf("frame draws %d images, want 1", strings.Count(frame, "\x1bP0;1;0q"))
	}
	if strings.Contains(frame, "loading image") {
		t.Error("loading text is still shown")
	}
}

func TestImagesAreCroppedToTheVisibleRows(t *testing.T) {
	m := illustrated(modeSixel, firstImage())
	m.imageLoaded(firstURL, solid(200, 100), nil)
	finish(m)
	line := m.doc.Images[0].Line

	m.scrollTo(line + 2)
	if frame := string(m.frame()); !strings.Contains(frame, sixelAt(1, 2, 200, 60)) {
		t.Error("scrolling past the top two rows did not crop the image to its last three")
	}
	m.scrollTo(line + 5)
	if frame := string(m.frame()); strings.Contains(frame, "\x1bP") {
		t.Error("an image scrolled off the top was still drawn")
	}

	m.resize(60, line+3)
	m.scrollTo(0)
	if frame := string(m.frame()); !strings.Contains(frame, sixelAt(line+1, 2, 200, 40)) {
		t.Error("an image cut by the bottom of the pane was not cropped to two rows")
	}
}

func TestImagesInsideQuotesAreOffset(t *testing.T) {
	m := illustrated(modeSixel, firstImage())
	m.imageLoaded(secondURL, solid(50, 20), nil)
	finish(m)
	im := m.doc.Images[1]
	if im.Col != 2 || im.Rows != 1 {
		t.Fatalf("quoted image: %+v", im)
	}
	m.scrollTo(im.Line)
	if frame := string(m.frame()); !strings.Contains(frame, sixelAt(1, 4, 50, 20)) {
		t.Error("quoted image is not drawn after the quote bar")
	}
}

func TestLargeImagesAreScaledToThePane(t *testing.T) {
	m := illustrated(modeSixel, firstImage())
	m.takeJobs()
	m.imageLoaded(firstURL, solid(2000, 1000), nil)
	im := m.doc.Images[0]
	if im.Cols != 58 || im.Rows != 15 {
		t.Fatalf("large image laid out as %dx%d cells, want 58x15", im.Cols, im.Rows)
	}
	jobs := m.takeJobs()
	if len(jobs) != 1 || jobs[0].prepare.width != 580 || jobs[0].prepare.height != 290 {
		t.Errorf("prepare jobs: %+v", jobs)
	}

	tall := illustrated(modeSixel, firstImage())
	tall.imageLoaded(firstURL, solid(100, 5000), nil)
	if im := tall.doc.Images[0]; im.Rows != 15 || im.Cols != 1 {
		t.Errorf("tall image laid out as %dx%d cells, want 1x15", im.Cols, im.Rows)
	}
}

func TestWidthAttributeSetsTheSize(t *testing.T) {
	m := illustrated(modeSixel, `<img src="`+firstURL+`" width="100">`)
	m.imageLoaded(firstURL, solid(400, 200), nil)
	if im := m.doc.Images[0]; im.Cols != 10 || im.Rows != 3 {
		t.Errorf("laid out as %dx%d cells, want 10x3", im.Cols, im.Rows)
	}
}

func TestBlockCharacterImages(t *testing.T) {
	m := illustrated(modeBlocks, firstImage())
	m.takeJobs()
	m.imageLoaded(firstURL, solid(200, 100), nil)
	jobs := m.takeJobs()
	want := pictureKey{url: firstURL, width: 20, height: 10}
	if len(jobs) != 1 || jobs[0].prepare != want {
		t.Fatalf("prepare jobs: %+v", jobs)
	}
	m.picturePrepared(want, &drawable{pixels: picture.Scale(solid(200, 100), 20, 10)})
	rows := screen(m)
	line := m.doc.Images[0].Line
	for row := line; row < line+5; row++ {
		if rows[row] != " "+strings.Repeat("▀", 20) {
			t.Errorf("row %d is %q", row, rows[row])
		}
	}
	frame := string(m.frame())
	if strings.Contains(frame, "\x1bP") || !strings.Contains(frame, "38;2;200;") {
		t.Error("block images should use coloured characters and no sixel data")
	}
}

func TestImagesOff(t *testing.T) {
	m := illustrated(modeOff, firstImage())
	if jobs := m.takeJobs(); len(jobs) != 0 {
		t.Errorf("downloads started with images off: %+v", jobs)
	}
	keys(m, "\r")
	if !strings.Contains(m.message, "No image on screen") && !strings.Contains(m.message, "not available") {
		t.Errorf("message %q", m.message)
	}
}

func TestFailedImagesKeepTheirPlaceholder(t *testing.T) {
	m := illustrated(modeSixel, firstImage())
	m.imageLoaded(firstURL, nil, errors.New("server said 404"))
	if rows := strings.Join(screen(m), "\n"); !strings.Contains(rows, "[image: First]") {
		t.Errorf("placeholder missing:\n%s", rows)
	}
	keys(m, "\r")
	if m.full != nil || !strings.Contains(m.message, "server said 404") {
		t.Errorf("message %q, full view %v", m.message, m.full)
	}
}

func TestImageKeys(t *testing.T) {
	m := illustrated(modeSixel, firstImage())
	m.imageLoaded(firstURL, solid(200, 100), nil)
	m.imageLoaded(secondURL, solid(50, 20), nil)
	finish(m)
	first, second := m.doc.Images[0].Line, m.doc.Images[1].Line

	steps := []struct {
		input    string
		selected int
		top      int
		message  string
	}{
		{"n", 0, first, "Image 1 of 2 · First"},
		{"n", 1, second, "Image 2 of 2"},
		{"n", 1, second, "Image 2 of 2"},
		{"N", 0, first, "Image 1 of 2 · First"},
		{"N", 0, first, "Image 1 of 2 · First"},
		{"Gn", 1, second, "Image 2 of 2"},
		{"GN", 1, second, "Image 2 of 2"},
		{"ggN", 0, first, "Image 1 of 2 · First"},
	}
	for _, step := range steps {
		keys(m, step.input)
		if m.selected != step.selected || m.top != step.top || m.message != step.message {
			t.Fatalf("after %q: selected %d, top %d, message %q; want %d, %d, %q",
				step.input, m.selected, m.top, m.message, step.selected, step.top, step.message)
		}
	}
	if status := screen(m)[19]; !strings.Contains(status, "Image 1 of 2 · First") {
		t.Errorf("status %q", status)
	}
}

func TestOpeningAnImageFillsThePane(t *testing.T) {
	m := illustrated(modeSixel, firstImage())
	m.imageLoaded(firstURL, solid(2000, 1000), nil)
	finish(m)

	keys(m, "\r")
	if m.full == nil {
		t.Fatalf("Enter did not open the image; message %q", m.message)
	}
	want := pictureKey{url: firstURL, width: 600, height: 300, sixel: true}
	if m.full.key != want {
		t.Fatalf("full view wants %+v, want %+v", m.full.key, want)
	}
	if rows := strings.Join(screen(m), "\n"); !strings.Contains(rows, "loading image…") {
		t.Errorf("no loading text while the full picture is prepared:\n%s", rows)
	}
	finish(m)
	frame := string(m.frame())
	if !strings.Contains(frame, sixelAt(3, 1, 600, 300)) {
		t.Error("full view does not draw the picture centred")
	}
	rows := screen(m)
	if strings.Contains(strings.Join(rows[:19], ""), "Text") {
		t.Error("ticket text is visible behind the full view")
	}
	if status := rows[19]; !strings.Contains(status, "Image 1 of 2 · First") || !strings.Contains(status, "Esc back") {
		t.Errorf("status %q", status)
	}

	top := m.top
	keys(m, "jjG")
	if m.full == nil || m.top != top {
		t.Error("scrolling keys acted while an image was open")
	}
	m.resize(40, 12)
	if m.full == nil || m.full.key.width != 400 || m.full.key.height != 200 {
		t.Errorf("full view after resize: %+v", m.full)
	}
	for _, back := range []string{"q", "\r", "\x7f"} {
		keys(m, back)
		if m.full != nil {
			t.Fatalf("%q did not close the image", back)
		}
		keys(m, "gg\r")
	}
	var d term.Decoder
	d.Feed([]byte{0x1b})
	for _, event := range d.Flush() {
		m.handle(event)
	}
	if m.full != nil {
		t.Error("Esc did not close the image")
	}
	if strings.Contains(string(m.frame()), "\"1;1;400;200") {
		t.Error("the full picture is still drawn after closing")
	}
}

func TestZoomingAndMovingAroundAnOpenImage(t *testing.T) {
	m := illustrated(modeSixel, firstImage())
	m.imageLoaded(firstURL, solid(2000, 1000), nil)
	finish(m)
	keys(m, "\r")
	finish(m)
	fit := pictureKey{url: firstURL, width: 600, height: 300, sixel: true}
	if status := screen(m)[19]; !strings.Contains(status, "· 30%") || !strings.Contains(status, "+/- zoom") {
		t.Errorf("status at fit %q", status)
	}

	keys(m, "+")
	want := pictureKey{url: firstURL, width: 600, height: 380, sixel: true, crop: image.Rect(334, 78, 1667, 922)}
	if m.full.key != want {
		t.Fatalf("after one zoom %+v, want %+v", m.full.key, want)
	}
	if frame := string(m.frame()); !strings.Contains(frame, sixelAt(3, 1, 600, 300)) || strings.Contains(frame, "loading image") {
		t.Error("the previous picture is not kept on screen while the zoomed one is prepared")
	}
	finish(m)
	if !strings.Contains(string(m.frame()), sixelAt(1, 1, 600, 380)) {
		t.Error("the zoomed picture does not fill the pane")
	}

	keys(m, "++")
	finish(m)
	if m.full.scale != 1 || m.full.key.crop != image.Rect(700, 310, 1300, 690) {
		t.Fatalf("zoom did not stop at real size: scale %v, crop %v", m.full.scale, m.full.key.crop)
	}
	if status := screen(m)[19]; !strings.Contains(status, "· 100%") {
		t.Errorf("status at real size %q", status)
	}

	steps := []struct {
		input string
		crop  image.Rectangle
	}{
		{"l", image.Rect(850, 310, 1450, 690)},
		{"llllllll", image.Rect(1400, 310, 2000, 690)},
		{"j", image.Rect(1400, 405, 2000, 785)},
		{"jjjjjj", image.Rect(1400, 620, 2000, 1000)},
		{"h", image.Rect(1250, 620, 1850, 1000)},
		{"k", image.Rect(1250, 525, 1850, 905)},
		{"\x1b[D", image.Rect(1100, 525, 1700, 905)},
		{"\x1b[A", image.Rect(1100, 430, 1700, 810)},
	}
	for _, step := range steps {
		keys(m, step.input)
		if m.full.key.crop != step.crop {
			t.Fatalf("after %q the view shows %v, want %v", step.input, m.full.key.crop, step.crop)
		}
	}

	keys(m, "+++++")
	if m.full.scale != 2 || m.full.key.crop.Dx() != 300 || m.full.key.crop.Dy() != 190 {
		t.Errorf("zoom limit: scale %v, crop %v", m.full.scale, m.full.key.crop)
	}
	m.resize(40, 12)
	if m.full.scale != 2 || m.full.key.width != 400 || m.full.key.height != 220 {
		t.Errorf("zoomed view after resize: %+v", m.full.key)
	}
	m.resize(60, 20)
	keys(m, "0")
	if m.full.key != fit {
		t.Errorf("0 did not go back to the whole image: %+v", m.full.key)
	}
	keys(m, "+-")
	if m.full.key != fit {
		t.Errorf("zooming in and out did not return to the whole image: %+v", m.full.key)
	}
	keys(m, "-l")
	if m.full.key != fit {
		t.Errorf("the whole image zoomed out or moved: %+v", m.full.key)
	}
	finish(m)
	keys(m, "q")
	finish(m)
	if len(m.pictures) != 1 {
		t.Errorf("%d pictures kept after closing, want the inline one only", len(m.pictures))
	}
}

func TestZoomingWithBlockCharacters(t *testing.T) {
	m := illustrated(modeBlocks, firstImage())
	m.imageLoaded(firstURL, solid(2000, 1000), nil)
	finish(m)
	keys(m, "\r+")
	want := pictureKey{url: firstURL, width: 60, height: 38, crop: image.Rect(334, 78, 1667, 922)}
	if m.full.key != want {
		t.Fatalf("zoomed blocks %+v, want %+v", m.full.key, want)
	}
	finish(m)
	if rows := screen(m); !strings.Contains(rows[0], "▀") || !strings.Contains(rows[18], "▀") {
		t.Error("the zoomed picture does not fill the pane")
	}
	keys(m, "++++++++++++")
	if m.full.scale != 1 {
		t.Errorf("block zoom limit %v, want one block per pixel", m.full.scale)
	}
}

func TestTerminalReportsChooseTheImageMode(t *testing.T) {
	cases := []struct {
		reports []string
		mode    imageMode
		cell    [2]int
	}{
		{[]string{"?61;4;6;7;14c", "6;20;10t"}, modeSixel, [2]int{10, 20}},
		{[]string{"?1;2;4c", "6;32;16t"}, modeSixel, [2]int{16, 32}},
		{[]string{"?1;2c", "6;18;9t"}, modeBlocks, [2]int{9, 18}},
		{[]string{"4;600;800t", "6;0;0t", "8;24;80t"}, modeUnknown, [2]int{0, 0}},
	}
	for _, c := range cases {
		m := newModel("x", time.Now, modeUnknown)
		m.resize(80, 24)
		for _, report := range c.reports {
			m.handle(term.Event{Kind: term.Report, Report: report})
		}
		if m.mode != c.mode || m.cellWidth != c.cell[0] || m.cellHeight != c.cell[1] {
			t.Errorf("%v: mode %v cell %dx%d", c.reports, m.mode, m.cellWidth, m.cellHeight)
		}
	}

	forced := newModel("x", time.Now, modeBlocks)
	forced.handle(term.Event{Kind: term.Report, Report: "?61;4c"})
	if forced.mode != modeBlocks {
		t.Error("a forced mode was overridden by the terminal's report")
	}
}

func TestSilentTerminalsFallBack(t *testing.T) {
	m := newModel("x", time.Now, modeUnknown)
	m.settle(term.Size{Cols: 100, Rows: 50, PixelWidth: 900, PixelHeight: 900})
	if m.mode != modeBlocks || m.cellWidth != 9 || m.cellHeight != 18 {
		t.Errorf("with a pixel size: mode %v cell %dx%d", m.mode, m.cellWidth, m.cellHeight)
	}
	implausible := newModel("x", time.Now, modeUnknown)
	implausible.settle(term.Size{Cols: 168, Rows: 61, PixelWidth: 640, PixelHeight: 480})
	if implausible.cellWidth != 10 || implausible.cellHeight != 20 {
		t.Errorf("with a fake pixel size: cell %dx%d", implausible.cellWidth, implausible.cellHeight)
	}
	known := newModel("x", time.Now, modeUnknown)
	known.handle(term.Event{Kind: term.Report, Report: "6;20;10t"})
	known.handle(term.Event{Kind: term.Report, Report: "?1;2;4c"})
	known.settle(term.Size{Cols: 100, Rows: 50, PixelWidth: 900, PixelHeight: 900})
	if known.mode != modeSixel || known.cellWidth != 10 {
		t.Errorf("settling overrode what the terminal reported: mode %v cell %d", known.mode, known.cellWidth)
	}
}

func TestImagesWaitForTheTerminalReports(t *testing.T) {
	m := newModel("x", time.Now, modeUnknown)
	m.resize(60, 20)
	m.setTicket(ticket.Ticket{BodyHTML: "<p>" + firstImage() + "</p>"})
	m.imageLoaded(firstURL, solid(200, 100), nil)
	if m.doc.Images[0].Rows != 0 {
		t.Fatal("image was laid out before the terminal described itself")
	}
	m.handle(term.Event{Kind: term.Report, Report: "?1;2;4c"})
	m.handle(term.Event{Kind: term.Report, Report: "6;20;10t"})
	if im := m.doc.Images[0]; im.Rows != 5 || im.Cols != 20 {
		t.Errorf("after the reports the image is %dx%d cells", im.Cols, im.Rows)
	}
	m.handle(term.Event{Kind: term.Report, Report: "6;40;20t"})
	if im := m.doc.Images[0]; im.Rows != 3 || im.Cols != 10 {
		t.Errorf("after the cell size doubled the image is %dx%d cells", im.Cols, im.Rows)
	}
}

func TestReloadDropsImagesThatAreGone(t *testing.T) {
	m := illustrated(modeSixel, firstImage())
	m.imageLoaded(firstURL, solid(200, 100), nil)
	finish(m)
	m.setTicket(ticket.Ticket{BodyHTML: `<p><img src="https://example.com/new.png"></p>`})
	if len(m.sources) != 1 || m.sources["https://example.com/new.png"] == nil || len(m.pictures) != 0 {
		t.Errorf("after reload: %d sources, %d pictures", len(m.sources), len(m.pictures))
	}
	if jobs := m.takeJobs(); len(jobs) != 1 || jobs[0].download != "https://example.com/new.png" {
		t.Errorf("jobs after reload: %+v", jobs)
	}
	m.imageLoaded(firstURL, solid(10, 10), nil)
	m.picturePrepared(pictureKey{url: firstURL, width: 200, height: 100, sixel: true}, &drawable{})
	if len(m.sources) != 1 || len(m.pictures) != 0 {
		t.Error("results for a dropped image were kept")
	}
}

func TestLoadingAnImageAboveTheViewKeepsThePlace(t *testing.T) {
	m := illustrated(modeSixel, firstImage())
	m.scrollTo(m.doc.Images[0].Line + 10)
	before := screen(m)[0]
	top := m.top
	m.imageLoaded(firstURL, solid(200, 100), nil)
	if m.top != top+4 || screen(m)[0] != before {
		t.Errorf("top went from %d to %d; first row %q, was %q", top, m.top, screen(m)[0], before)
	}
}
