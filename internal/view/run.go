package view

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cameronpyne-smith/specto/internal/term"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

const (
	enterScreen  = "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h"
	leaveScreen  = "\x1b[?1006l\x1b[?1000l\x1b[?25h\x1b[?1049l"
	escapeWindow = 40 * time.Millisecond
)

type Options struct {
	Label string
	Fetch func(context.Context) (ticket.Ticket, error)
	Now   func() time.Time
}

type loaded struct {
	ticket ticket.Ticket
	err    error
}

func Run(ctx context.Context, tty *term.Terminal, opts Options) error {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if err := tty.Raw(); err != nil {
		return err
	}
	defer tty.Restore()
	tty.Write([]byte(enterScreen))
	defer tty.Write([]byte(leaveScreen))

	m := &model{label: opts.Label, now: opts.Now}
	measure := func() {
		if size, err := tty.Size(); err == nil && size.Cols > 0 && size.Rows > 0 {
			m.resize(size.Cols, size.Rows)
		}
	}
	draw := func() { tty.Write(m.frame()) }

	input := make(chan []byte)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := tty.Read(buf)
			if n > 0 {
				input <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				close(input)
				return
			}
		}
	}()

	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)
	defer signal.Stop(resized)

	results := make(chan loaded, 1)
	loading := false
	load := func() {
		if loading {
			return
		}
		loading = true
		go func() {
			t, err := opts.Fetch(ctx)
			results <- loaded{t, err}
		}()
	}

	measure()
	load()
	draw()

	var decoder term.Decoder
	var flush <-chan time.Time
	handle := func(events []term.Event) bool {
		for _, event := range events {
			switch m.handle(event) {
			case actionQuit:
				return true
			case actionReload:
				if m.ticket != nil {
					m.message = "Reloading…"
					load()
				}
			}
		}
		draw()
		return false
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case data, open := <-input:
			if !open {
				return nil
			}
			quit := handle(decoder.Feed(data))
			if quit {
				return nil
			}
			flush = nil
			if decoder.Pending() {
				flush = time.After(escapeWindow)
			}
		case <-flush:
			flush = nil
			if handle(decoder.Flush()) {
				return nil
			}
		case <-resized:
			measure()
			draw()
		case result := <-results:
			loading = false
			switch {
			case result.err != nil && m.ticket == nil:
				return result.err
			case result.err != nil:
				m.message = "Reload failed: " + result.err.Error()
			default:
				m.message = ""
				m.setTicket(result.ticket)
			}
			draw()
		}
	}
}
