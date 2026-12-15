package picture

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxPixels = 64 << 20
	maxSide   = 4096
)

func Decode(data []byte) (*image.NRGBA, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("not a PNG, JPEG, GIF or WebP image")
	}
	if config.Width < 1 || config.Height < 1 || config.Width*config.Height > maxPixels {
		return nil, fmt.Errorf("%s image of %dx%d is too large", format, config.Width, config.Height)
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("damaged %s image: %w", format, err)
	}
	bounds := decoded.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if longest := max(width, height); longest > maxSide {
		width, height = max(width*maxSide/longest, 1), max(height*maxSide/longest, 1)
		result := image.NewNRGBA(image.Rect(0, 0, width, height))
		draw.ApproxBiLinear.Scale(result, result.Bounds(), decoded, bounds, draw.Src, nil)
		return result, nil
	}
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(result, result.Bounds(), decoded, bounds.Min, draw.Src)
	return result, nil
}

func Scale(source *image.NRGBA, width, height int) *image.NRGBA {
	width, height = max(width, 1), max(height, 1)
	if source.Bounds().Dx() == width && source.Bounds().Dy() == height {
		return source
	}
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(result, result.Bounds(), source, source.Bounds(), draw.Src, nil)
	return result
}

func Region(source *image.NRGBA, region image.Rectangle, width, height int) *image.NRGBA {
	region = region.Intersect(source.Bounds())
	if region.Empty() {
		return Scale(source, width, height)
	}
	width, height = max(width, 1), max(height, 1)
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	if region.Dx() == width && region.Dy() == height {
		draw.Draw(result, result.Bounds(), source, region.Min, draw.Src)
		return result
	}
	draw.CatmullRom.Scale(result, result.Bounds(), source, region, draw.Src, nil)
	return result
}

type Placement struct {
	Cols   int
	Rows   int
	Width  int
	Height int
}

func Fit(width, height, cellWidth, cellHeight, maxCols, maxRows int) Placement {
	cellWidth, cellHeight = max(cellWidth, 1), max(cellHeight, 1)
	maxWidth, maxHeight := max(maxCols, 1)*cellWidth, max(maxRows, 1)*cellHeight
	w, h := max(width, 1), max(height, 1)
	if w > maxWidth {
		h = max((h*maxWidth+w/2)/w, 1)
		w = maxWidth
	}
	if h > maxHeight {
		w = max((w*maxHeight+h/2)/h, 1)
		h = maxHeight
	}
	return Placement{
		Cols:   (w + cellWidth - 1) / cellWidth,
		Rows:   (h + cellHeight - 1) / cellHeight,
		Width:  w,
		Height: h,
	}
}
