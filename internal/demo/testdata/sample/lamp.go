package lighthouse

import (
	"errors"
	"time"
)

type Lamp struct {
	Lit        bool
	Brightness int
	LastLit    time.Time
}

var ErrNoOil = errors.New("the lamp has no oil")

func (l *Lamp) Light(oil int, now time.Time) error {
	if oil <= 0 {
		return ErrNoOil
	}
	l.Lit = true
	l.Brightness = 100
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
	for i := 0; i < times; i++ {
		if i%2 == 0 {
			levels = append(levels, l.Brightness)
		} else {
			levels = append(levels, l.Brightness/2)
		}
	}
	return levels
}

func (l *Lamp) Status() string {
	if !l.Lit {
		return "dark"
	}
	if l.Brightness < 50 {
		return "dim"
	}
	return "bright"
}
