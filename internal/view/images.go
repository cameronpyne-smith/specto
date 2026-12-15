package view

import (
	"image"
	"strconv"
	"strings"

	"github.com/cameronpyne-smith/specto/internal/picture"
	"github.com/cameronpyne-smith/specto/internal/render"
	"github.com/cameronpyne-smith/specto/internal/term"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

type imageMode int

const (
	modeUnknown imageMode = iota
	modeOff
	modeBlocks
	modeSixel
)

const (
	fallbackCellWidth  = 10
	fallbackCellHeight = 20
)

type source struct {
	image *image.NRGBA
	err   error
	done  bool
}

type pictureKey struct {
	url    string
	width  int
	height int
	sixel  bool
	crop   image.Rectangle
}

type drawable struct {
	indexed *picture.Indexed
	pixels  *image.NRGBA
}

type job struct {
	files    bool
	ref      ticket.Ref
	download string
	prepare  pictureKey
	source   *image.NRGBA
}

type placeKey struct {
	url        string
	cols, rows int
	hintWidth  int
	hintHeight int
}

type cropKey struct {
	picture     pictureKey
	top, bottom int
}

type fullView struct {
	image     int
	scale     float64
	x, y      float64
	key       pictureKey
	placement picture.Placement
	shown     pictureKey
	shownAt   picture.Placement
}

const (
	zoomStep      = 1.5
	maxSixelScale = 2
	maxBlockScale = 1
	panFraction   = 4
)

func parseMode(name string) imageMode {
	switch name {
	case "off":
		return modeOff
	case "blocks":
		return modeBlocks
	case "sixel":
		return modeSixel
	}
	return modeUnknown
}

func (m *model) imagesReady() bool {
	return (m.mode == modeBlocks || m.mode == modeSixel) && m.cellWidth > 0 && m.cellHeight > 0
}

func (m *model) report(report string) {
	switch {
	case strings.HasSuffix(report, "t"):
		parts := strings.Split(strings.TrimSuffix(report, "t"), ";")
		if len(parts) != 3 || parts[0] != "6" {
			return
		}
		height, _ := strconv.Atoi(parts[1])
		width, _ := strconv.Atoi(parts[2])
		if width < 1 || height < 1 || (width == m.cellWidth && height == m.cellHeight) {
			return
		}
		m.cellWidth, m.cellHeight = width, height
		m.layout()
	case strings.HasPrefix(report, "?") && strings.HasSuffix(report, "c"):
		if m.mode != modeUnknown {
			return
		}
		m.mode = modeBlocks
		for _, attribute := range strings.Split(strings.Trim(report, "?c"), ";") {
			if attribute == "4" {
				m.mode = modeSixel
			}
		}
		m.layout()
	}
}

func (m *model) settle(size term.Size) {
	changed := false
	if m.cellWidth == 0 || m.cellHeight == 0 {
		m.cellWidth, m.cellHeight = fallbackCellWidth, fallbackCellHeight
		if size.Cols > 0 && size.Rows > 0 {
			width, height := size.PixelWidth/size.Cols, size.PixelHeight/size.Rows
			if width >= 4 && width <= 40 && height >= 8 && height <= 80 {
				m.cellWidth, m.cellHeight = width, height
			}
		}
		changed = true
	}
	if m.mode == modeUnknown {
		m.mode = modeBlocks
		changed = true
	}
	if changed {
		m.layout()
	}
}

func (m *model) place(img *image.NRGBA, hintWidth, hintHeight, maxCols, maxRows int) picture.Placement {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	switch {
	case hintWidth > 0 && hintHeight > 0:
		width, height = hintWidth, hintHeight
	case hintWidth > 0:
		width, height = hintWidth, max(height*hintWidth/width, 1)
	case hintHeight > 0:
		width, height = max(width*hintHeight/height, 1), hintHeight
	}
	placement := picture.Fit(width, height, m.cellWidth, m.cellHeight, maxCols, maxRows)
	if m.mode == modeBlocks {
		placement.Width, placement.Height = placement.Cols, placement.Rows*2
	}
	return placement
}

func (m *model) imageCells(request render.ImageRequest) (int, int, bool) {
	if !m.imagesReady() {
		return 0, 0, false
	}
	src := m.sources[request.URL]
	if src == nil || src.image == nil {
		return 0, 0, false
	}
	placement := m.place(src.image, request.Width, request.Height, request.MaxCols, max(m.height()*4/5, 1))
	m.placed[placeKey{request.URL, placement.Cols, placement.Rows, request.Width, request.Height}] = placement
	return placement.Cols, placement.Rows, true
}

func (m *model) keyFor(im render.Image) (pictureKey, bool) {
	placement, ok := m.placed[placeKey{im.URL, im.Cols, im.Rows, im.Width, im.Height}]
	if !ok {
		return pictureKey{}, false
	}
	return pictureKey{url: im.URL, width: placement.Width, height: placement.Height, sixel: m.mode == modeSixel}, true
}

func (m *model) want(key pictureKey) {
	if _, known := m.pictures[key]; known {
		return
	}
	src := m.sources[key.url]
	if src == nil || src.image == nil {
		return
	}
	m.pictures[key] = nil
	m.jobs = append(m.jobs, job{prepare: key, source: src.image})
}

func (m *model) plan() {
	referenced := map[string]bool{}
	wanted := map[pictureKey]bool{}
	for _, im := range m.doc.Images {
		referenced[im.URL] = true
		if m.sources[im.URL] == nil && m.mode != modeOff {
			m.sources[im.URL] = &source{}
			m.jobs = append(m.jobs, job{download: im.URL})
		}
		if key, ok := m.keyFor(im); ok && im.Rows > 0 {
			wanted[key] = true
			m.want(key)
		}
	}
	if m.full != nil {
		wanted[m.full.key] = true
		m.want(m.full.key)
		m.settleFull()
		if m.full.shown.url != "" {
			wanted[m.full.shown] = true
		}
	}
	for url := range m.sources {
		if !referenced[url] {
			delete(m.sources, url)
		}
	}
	for key := range m.pictures {
		if !wanted[key] {
			delete(m.pictures, key)
		}
	}
}

func (m *model) takeJobs() []job {
	jobs := m.jobs
	m.jobs = nil
	return jobs
}

func (m *model) imageLoaded(url string, img *image.NRGBA, err error) {
	src := m.sources[url]
	if src == nil {
		return
	}
	src.done, src.image, src.err = true, img, err
	if img != nil {
		m.layout()
	}
}

func (m *model) picturePrepared(key pictureKey, d *drawable) {
	if _, wanted := m.pictures[key]; wanted {
		m.pictures[key] = d
	}
	m.settleFull()
}

func (m *model) visible(index int) bool {
	if index < 0 || index >= len(m.doc.Images) {
		return false
	}
	im := m.doc.Images[index]
	return im.Line+max(im.Rows, 1) > m.top && im.Line < m.top+m.height()
}

func (m *model) describe(index int) string {
	im := m.doc.Images[index]
	text := "Image " + strconv.Itoa(index+1) + " of " + strconv.Itoa(len(m.doc.Images))
	if im.Alt != "" {
		text += " · " + im.Alt
	}
	return text
}

func (m *model) selectImage(direction int) {
	if len(m.doc.Images) == 0 {
		m.message = "No images in this ticket"
		return
	}
	start := m.selected
	if !m.visible(start) {
		start = -1
		for i, im := range m.doc.Images {
			if im.Line < m.top {
				start = i
			}
		}
		if direction < 0 {
			start++
		}
	}
	next := min(max(start+direction, 0), len(m.doc.Images)-1)
	m.selected = next
	m.scrollTo(m.doc.Images[next].Line)
	m.message = m.describe(next)
}

func (m *model) openImage() {
	target := -1
	if m.visible(m.selected) {
		target = m.selected
	} else {
		for i := range m.doc.Images {
			if m.visible(i) {
				target = i
				break
			}
		}
	}
	if target < 0 {
		m.message = "No image on screen"
		return
	}
	m.selected = target
	src := m.sources[m.doc.Images[target].URL]
	switch {
	case !m.imagesReady():
		m.message = "Images are not available in this terminal"
	case src == nil || !src.done:
		m.message = "Image is still loading"
	case src.image == nil:
		m.message = "Image could not be loaded: " + src.err.Error()
	default:
		m.full = &fullView{image: target}
		m.fitFull()
		m.plan()
	}
}

func (m *model) fitFull() {
	if m.full == nil {
		return
	}
	if m.full.image >= len(m.doc.Images) {
		m.full = nil
		return
	}
	url := m.doc.Images[m.full.image].URL
	src := m.sources[url]
	if src == nil || src.image == nil || !m.imagesReady() {
		m.full = nil
		return
	}
	fit := m.place(src.image, 0, 0, m.cols, m.height())
	m.full.placement = fit
	m.full.key = pictureKey{url: url, width: fit.Width, height: fit.Height, sixel: m.mode == modeSixel}
	if m.full.scale == 0 {
		return
	}
	bounds := src.image.Bounds()
	unitWidth, unitHeight := m.pixelUnits()
	scale := m.full.scale
	width := min(int(float64(bounds.Dx())*scale+0.5), m.cols*unitWidth)
	height := min(int(float64(bounds.Dy())*scale+0.5), m.height()*unitHeight)
	placement := picture.Placement{
		Cols: (max(width, 1) + unitWidth - 1) / unitWidth,
		Rows: (max(height, 1) + unitHeight - 1) / unitHeight,
	}
	placement.Width, placement.Height = max(width, 1), max(height, 1)
	if m.mode == modeBlocks {
		placement.Width, placement.Height = placement.Cols, placement.Rows*2
	}
	cropWidth := min(max(int(float64(placement.Width)/scale+0.5), 1), bounds.Dx())
	cropHeight := min(max(int(float64(placement.Height)/scale+0.5), 1), bounds.Dy())
	left := min(max(int(m.full.x)-cropWidth/2, 0), bounds.Dx()-cropWidth)
	top := min(max(int(m.full.y)-cropHeight/2, 0), bounds.Dy()-cropHeight)
	m.full.x, m.full.y = float64(left+cropWidth/2), float64(top+cropHeight/2)
	m.full.placement = placement
	m.full.key.width, m.full.key.height = placement.Width, placement.Height
	m.full.key.crop = image.Rect(left, top, left+cropWidth, top+cropHeight).Add(bounds.Min)
}

func (m *model) pixelUnits() (int, int) {
	if m.mode == modeBlocks {
		return 1, 2
	}
	return m.cellWidth, m.cellHeight
}

func (m *model) settleFull() {
	if m.full != nil && m.pictures[m.full.key] != nil {
		m.full.shown, m.full.shownAt = m.full.key, m.full.placement
	}
}

func (m *model) fullSource() *image.NRGBA {
	if m.full == nil || m.full.image >= len(m.doc.Images) {
		return nil
	}
	src := m.sources[m.doc.Images[m.full.image].URL]
	if src == nil {
		return nil
	}
	return src.image
}

func (m *model) fitScale() float64 {
	img := m.fullSource()
	if img == nil {
		return 1
	}
	fit := m.place(img, 0, 0, m.cols, m.height())
	return float64(fit.Width) / float64(img.Bounds().Dx())
}

func (m *model) zoomPercent() int {
	scale := m.full.scale
	if scale == 0 {
		scale = m.fitScale()
	}
	return int(scale*100 + 0.5)
}

func (m *model) zoom(direction int) {
	img := m.fullSource()
	if img == nil {
		return
	}
	fit := m.fitScale()
	limit := max(float64(maxSixelScale), fit)
	if m.mode == modeBlocks {
		limit = max(float64(maxBlockScale), fit)
	}
	current := m.full.scale
	if current == 0 {
		current = fit
		m.full.x, m.full.y = float64(img.Bounds().Dx())/2, float64(img.Bounds().Dy())/2
	}
	next := current * zoomStep
	if direction < 0 {
		next = current / zoomStep
	}
	if (current < 1 && next > 1) || (current > 1 && next < 1) {
		next = 1
	}
	next = min(next, limit)
	if next <= fit*1.001 {
		next = 0
	}
	m.full.scale = next
	m.fitFull()
	m.plan()
}

func (m *model) resetZoom() {
	m.full.scale = 0
	m.fitFull()
	m.plan()
}

func (m *model) pan(horizontal, vertical int) {
	if m.full.scale == 0 {
		return
	}
	crop := m.full.key.crop
	m.full.x += float64(horizontal * max(crop.Dx()/panFraction, 1))
	m.full.y += float64(vertical * max(crop.Dy()/panFraction, 1))
	m.fitFull()
	m.plan()
}

func halfBlocks(pixels *image.NRGBA, row int) []render.Span {
	width := pixels.Bounds().Dx()
	var spans []render.Span
	add := func(text string, style render.Style) {
		if last := len(spans) - 1; last >= 0 && spans[last].Style == style {
			spans[last].Text += text
			return
		}
		spans = append(spans, render.Span{Text: text, Style: style})
	}
	colour := func(c [4]uint8) render.Color { return render.RGB(c[0], c[1], c[2]) }
	at := func(x, y int) (c [4]uint8, solid bool) {
		if y >= pixels.Bounds().Dy() {
			return c, false
		}
		offset := y*pixels.Stride + x*4
		copy(c[:], pixels.Pix[offset:offset+4])
		return c, c[3] >= 128
	}
	for x := range width {
		upper, upperSolid := at(x, row*2)
		lower, lowerSolid := at(x, row*2+1)
		switch {
		case upperSolid && lowerSolid:
			add("▀", render.Style{Fg: colour(upper), Bg: colour(lower)})
		case upperSolid:
			add("▀", render.Style{Fg: colour(upper)})
		case lowerSolid:
			add("▄", render.Style{Fg: colour(lower)})
		default:
			add(" ", render.Style{})
		}
	}
	return spans
}
