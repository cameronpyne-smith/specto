package picture

import "strconv"

const bandHeight = 6

func appendRun(buf []byte, count int, symbol byte) []byte {
	if count > 3 {
		buf = append(buf, '!')
		buf = strconv.AppendInt(buf, int64(count), 10)
		return append(buf, symbol)
	}
	for range count {
		buf = append(buf, symbol)
	}
	return buf
}

func (ix *Indexed) Sixel(top, bottom int) []byte {
	top, bottom = max(top, 0), min(bottom, ix.Height)
	if bottom <= top || ix.Width < 1 {
		return nil
	}
	buf := make([]byte, 0, ix.Width*(bottom-top)/4+1024)
	buf = append(buf, "\x1bP0;1;0q\"1;1;"...)
	buf = strconv.AppendInt(buf, int64(ix.Width), 10)
	buf = append(buf, ';')
	buf = strconv.AppendInt(buf, int64(bottom-top), 10)
	for index, colour := range ix.Palette {
		buf = append(buf, '#')
		buf = strconv.AppendInt(buf, int64(index), 10)
		buf = append(buf, ";2"...)
		for _, part := range colour {
			buf = append(buf, ';')
			buf = strconv.AppendInt(buf, (int64(part)*100+127)/255, 10)
		}
	}

	masks := make([][]byte, len(ix.Palette))
	inBand := make([]bool, len(ix.Palette))
	var used []int
	for band := top; band < bottom; band += bandHeight {
		used = used[:0]
		for dy := 0; dy < bandHeight && band+dy < bottom; dy++ {
			row := ix.Pix[(band+dy)*ix.Width : (band+dy+1)*ix.Width]
			for x, colour := range row {
				if int(colour) >= len(masks) {
					continue
				}
				if masks[colour] == nil {
					masks[colour] = make([]byte, ix.Width)
				}
				if !inBand[colour] {
					inBand[colour] = true
					used = append(used, int(colour))
				}
				masks[colour][x] |= 1 << dy
			}
		}
		for i, colour := range used {
			if i > 0 {
				buf = append(buf, '$')
			}
			buf = append(buf, '#')
			buf = strconv.AppendInt(buf, int64(colour), 10)
			mask := masks[colour]
			end := len(mask)
			for end > 0 && mask[end-1] == 0 {
				end--
			}
			run, symbol := 0, byte(0)
			for _, bits := range mask[:end] {
				current := '?' + bits
				if current != symbol && run > 0 {
					buf = appendRun(buf, run, symbol)
					run = 0
				}
				symbol = current
				run++
			}
			buf = appendRun(buf, run, symbol)
			clear(mask)
			inBand[colour] = false
		}
		buf = append(buf, '-')
	}
	return append(buf, "\x1b\\"...)
}
