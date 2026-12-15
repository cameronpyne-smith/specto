package lighthouse

import (
	"errors"
	"time"
)

type Lamp struct {
	Lit        bool
	Brightness int
	Colour     string
	LastLit    time.Time
}

const maxBrightness = 100

var ErrNoOil = errors.New("the lamp has run out of oil")

func (l *Lamp) Light(oil int, colour string, now time.Time) error {
	if oil <= 0 {
		return ErrNoOil
	}
	l.Lit = true
	l.Brightness = maxBrightness
	l.Colour = colour
	l.LastLit = now
	return nil
}

func (l *Lamp) Dim(amount int) {
	l.Brightness -= amount
	if l.Brightness < 0 {
		l.Brightness = 0
	}
}

func (l *Lamp) Extinguish() {
	l.Lit = false
	l.Brightness = 0
}

func (l *Lamp) Flicker(times int) []int {
	levels := make([]int, 0, times)
	for i := range times {
		level := l.Brightness
		if i%2 == 1 {
			level = l.Brightness / 3
		}
		levels = append(levels, level)
	}
	return levels
}

func (l *Lamp) Status() string {
	if !l.Lit {
		return "dark"
	}
	if l.Brightness < 50 {
		return "dim " + l.Colour
	}
	return "bright " + l.Colour
}
