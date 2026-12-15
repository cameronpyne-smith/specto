package view

import (
	"context"
	"errors"
	"image"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/cameronpyne-smith/specto/internal/picture"
	"github.com/cameronpyne-smith/specto/internal/term"
	"github.com/cameronpyne-smith/specto/internal/ticket"
)

const (
	enterScreen  = "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h"
	leaveScreen  = "\x1b[?1006l\x1b[?1000l\x1b[?25h\x1b[?1049l"
	askCellSize  = "\x1b[16t"
	askFeatures  = "\x1b[c"
	escapeWindow = 40 * time.Millisecond
	settleWindow = 400 * time.Millisecond
	downloads    = 4
)

type Options struct {
	Label     string
	Fetch     func(context.Context) (ticket.Ticket, error)
	Open      func(context.Context, ticket.Ref) (ticket.Ticket, error)
	Files     func(context.Context, ticket.Ref) ([]ticket.File, error)
	LoadImage func(context.Context, string) ([]byte, error)
	Images    string
	Now       func() time.Time
}

type loaded struct {
	ticket   ticket.Ticket
	err      error
	navigate bool
}

type filesResult struct {
	ref   ticket.Ref
	files []ticket.File
	err   error
}

type imageResult struct {
	url      string
	image    *image.NRGBA
	err      error
	key      pictureKey
	drawable *drawable
}

func Run(parent context.Context, tty *term.Terminal, opts Options) error {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.LoadImage == nil {
		opts.LoadImage = func(context.Context, string) ([]byte, error) { return nil, errors.New("images are not available") }
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	if err := tty.Raw(); err != nil {
		return err
	}
	defer tty.Restore()
	tty.Write([]byte(enterScreen))
	defer tty.Write([]byte(leaveScreen))

	m := newModel(opts.Label, opts.Now, parseMode(opts.Images))
	m.changes.available = opts.Files != nil
	measure := func() {
		if size, err := tty.Size(); err == nil && size.Cols > 0 && size.Rows > 0 {
			m.resize(size.Cols, size.Rows)
		}
	}

	input := make(chan []byte)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := tty.Read(buf)
			if n > 0 {
				select {
				case input <- append([]byte(nil), buf[:n]...):
				case <-ctx.Done():
					return
				}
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
	load := func(fetch func(context.Context) (ticket.Ticket, error), navigate bool) bool {
		if loading {
			return false
		}
		loading = true
		go func() {
			t, err := fetch(ctx)
			results <- loaded{t, err, navigate}
		}()
		return true
	}
	open := func(ref ticket.Ref) func(context.Context) (ticket.Ticket, error) {
		return func(ctx context.Context) (ticket.Ticket, error) { return opts.Open(ctx, ref) }
	}

	images := make(chan imageResult)
	deliver := func(result imageResult) {
		select {
		case images <- result:
		case <-ctx.Done():
		}
	}
	downloadSlots := make(chan struct{}, downloads)
	prepareSlots := make(chan struct{}, max(runtime.NumCPU()-1, 1))
	changed := make(chan filesResult)
	dispatch := func() {
		for _, j := range m.takeJobs() {
			if j.files {
				go func() {
					files, err := opts.Files(ctx, j.ref)
					select {
					case changed <- filesResult{j.ref, files, err}:
					case <-ctx.Done():
					}
				}()
				continue
			}
			if j.download != "" {
				go func() {
					downloadSlots <- struct{}{}
					defer func() { <-downloadSlots }()
					data, err := opts.LoadImage(ctx, j.download)
					var decoded *image.NRGBA
					if err == nil {
						decoded, err = picture.Decode(data)
					}
					deliver(imageResult{url: j.download, image: decoded, err: err})
				}()
				continue
			}
			go func() {
				prepareSlots <- struct{}{}
				defer func() { <-prepareSlots }()
				scaled := picture.Region(j.source, j.prepare.crop, j.prepare.width, j.prepare.height)
				d := &drawable{pixels: scaled}
				if j.prepare.sixel {
					d = &drawable{indexed: picture.Quantise(scaled)}
				}
				deliver(imageResult{key: j.prepare, drawable: d})
			}()
		}
	}
	draw := func() {
		dispatch()
		tty.Write(m.frame())
	}

	measure()
	load(opts.Fetch, false)
	query := askCellSize
	if m.mode == modeUnknown {
		query += askFeatures
	}
	if m.mode != modeOff {
		tty.Write([]byte(query))
	}
	settle := time.After(settleWindow)
	draw()

	var decoder term.Decoder
	var flush <-chan time.Time
	handle := func(events []term.Event) bool {
		for _, event := range events {
			switch m.handle(event) {
			case actionQuit:
				return true
			case actionReload:
				if m.ticket == nil {
					break
				}
				fetch := opts.Fetch
				if opts.Open != nil {
					fetch = open(m.ticket.Ref)
				}
				if load(fetch, false) {
					m.message = "Reloading…"
				}
			case actionOpen:
				switch {
				case opts.Open == nil:
					m.message = "Opening links is not available here"
				case load(open(m.target), true):
					m.message = "Opening " + m.target.String() + "…"
				default:
					m.message = "Still loading; try again in a moment"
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
			if handle(decoder.Feed(data)) {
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
			if m.mode != modeOff {
				tty.Write([]byte(askCellSize))
			}
			draw()
		case <-settle:
			settle = nil
			size, _ := tty.Size()
			m.settle(size)
			draw()
		case result := <-images:
			if result.drawable != nil {
				m.picturePrepared(result.key, result.drawable)
			} else {
				m.imageLoaded(result.url, result.image, result.err)
			}
			draw()
		case result := <-changed:
			m.filesLoaded(result.ref, result.files, result.err)
			draw()
		case result := <-results:
			loading = false
			switch {
			case result.err != nil && m.ticket == nil:
				return result.err
			case result.err != nil && result.navigate:
				m.message = "Could not open it: " + result.err.Error()
			case result.err != nil:
				m.message = "Reload failed: " + result.err.Error()
			case result.navigate:
				m.message = ""
				m.opened(result.ticket)
			default:
				m.message = ""
				m.setTicket(result.ticket)
			}
			draw()
		}
	}
}
