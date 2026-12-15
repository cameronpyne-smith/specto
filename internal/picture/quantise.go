package picture

import (
	"image"
	"math"
	"sort"
)

const (
	maxColours = 255
	opaqueFrom = 128
)

type Indexed struct {
	Width   int
	Height  int
	Pix     []uint8
	Palette [][3]uint8
	Clear   int
}

type shade struct {
	key     uint16
	count   uint64
	sum     [3]uint64
	channel [3]uint8
}

type box struct {
	shades []shade
	axis   int
	score  float64
}

func bucket(r, g, b uint8) uint16 {
	return uint16(r>>3)<<10 | uint16(g>>3)<<5 | uint16(b>>3)
}

func measure(shades []shade) box {
	b := box{shades: shades}
	var count uint64
	low, high := [3]uint8{255, 255, 255}, [3]uint8{}
	for _, s := range shades {
		count += s.count
		for axis := range 3 {
			low[axis] = min(low[axis], s.channel[axis])
			high[axis] = max(high[axis], s.channel[axis])
		}
	}
	spread := 0
	for axis := range 3 {
		if d := int(high[axis]) - int(low[axis]); d > spread {
			spread, b.axis = d, axis
		}
	}
	if len(shades) > 1 {
		b.score = float64(spread+1) * math.Sqrt(float64(count))
	}
	return b
}

func (b box) split() (box, box) {
	axis := b.axis
	sort.Slice(b.shades, func(i, j int) bool { return b.shades[i].channel[axis] < b.shades[j].channel[axis] })
	var total uint64
	for _, s := range b.shades {
		total += s.count
	}
	cut, running := 1, uint64(0)
	for i, s := range b.shades[:len(b.shades)-1] {
		running += s.count
		cut = i + 1
		if running*2 >= total {
			break
		}
	}
	return measure(b.shades[:cut]), measure(b.shades[cut:])
}

func Quantise(source *image.NRGBA) *Indexed {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	histogram := make([]shade, 1<<15)
	for y := range height {
		row := source.Pix[y*source.Stride : y*source.Stride+width*4]
		for x := 0; x < len(row); x += 4 {
			if row[x+3] < opaqueFrom {
				continue
			}
			s := &histogram[bucket(row[x], row[x+1], row[x+2])]
			s.count++
			s.sum[0] += uint64(row[x])
			s.sum[1] += uint64(row[x+1])
			s.sum[2] += uint64(row[x+2])
		}
	}
	var shades []shade
	for key := range histogram {
		s := histogram[key]
		if s.count == 0 {
			continue
		}
		s.key = uint16(key)
		for axis := range 3 {
			s.channel[axis] = uint8(s.sum[axis] / s.count)
		}
		shades = append(shades, s)
	}

	var boxes []box
	if len(shades) > 0 {
		boxes = append(boxes, measure(shades))
	}
	for len(boxes) < maxColours {
		widest := -1
		for i, b := range boxes {
			if b.score > 0 && (widest < 0 || b.score > boxes[widest].score) {
				widest = i
			}
		}
		if widest < 0 {
			break
		}
		first, second := boxes[widest].split()
		boxes[widest] = first
		boxes = append(boxes, second)
	}

	result := &Indexed{Width: width, Height: height, Pix: make([]uint8, width*height), Clear: len(boxes)}
	lookup := make([]uint8, 1<<15)
	for index, b := range boxes {
		var count uint64
		var sum [3]uint64
		for _, s := range b.shades {
			lookup[s.key] = uint8(index)
			count += s.count
			for axis := range 3 {
				sum[axis] += s.sum[axis]
			}
		}
		result.Palette = append(result.Palette, [3]uint8{uint8(sum[0] / count), uint8(sum[1] / count), uint8(sum[2] / count)})
	}
	for y := range height {
		row := source.Pix[y*source.Stride : y*source.Stride+width*4]
		out := result.Pix[y*width : (y+1)*width]
		for x := range width {
			if row[x*4+3] < opaqueFrom {
				out[x] = uint8(result.Clear)
				continue
			}
			out[x] = lookup[bucket(row[x*4], row[x*4+1], row[x*4+2])]
		}
	}
	return result
}
