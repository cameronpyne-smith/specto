package render

import (
	"path"
	"strconv"
	"strings"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

const largeDiffLines = 400

var generatedNames = map[string]bool{
	"package-lock.json": true, "npm-shrinkwrap.json": true, "yarn.lock": true, "pnpm-lock.yaml": true,
	"go.sum": true, "Cargo.lock": true, "composer.lock": true, "Gemfile.lock": true, "poetry.lock": true,
	"uv.lock": true, "packages.lock.json": true, "flake.lock": true, "bun.lock": true,
}

var generatedSuffixes = []string{".min.js", ".min.css", ".snap", ".pb.go", ".g.cs", ".designer.cs", ".map"}

func generated(file ticket.File) bool {
	name := path.Base(file.Path)
	if generatedNames[name] {
		return true
	}
	lower := strings.ToLower(name)
	for _, suffix := range generatedSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

func fileNote(file ticket.File) string {
	switch {
	case file.Patch == "":
		return "no diff to show"
	case generated(file):
		return "generated"
	case file.Additions+file.Deletions > largeDiffLines:
		return "large"
	}
	return ""
}

func FileOpenByDefault(file ticket.File) bool {
	return fileNote(file) == ""
}

func fileMark(status ticket.FileStatus) (string, Color) {
	switch status {
	case ticket.FileAdded:
		return "A", colourAdded
	case ticket.FileRemoved:
		return "D", colourRemoved
	case ticket.FileRenamed:
		return "R", ANSI(6)
	case ticket.FileCopied:
		return "C", ANSI(6)
	}
	return "M", colourWarning
}

func fileCells(file ticket.File) []cell {
	muted := Style{Fg: colourMuted}
	mark, colour := fileMark(file.Status)
	cells := textCells(mark+" ", Style{Fg: colour}, "")
	if file.Previous != "" && file.Previous != file.Path {
		cells = append(cells, textCells(sanitiseLine(file.Previous)+" → ", muted, "")...)
	}
	cells = append(cells, textCells(sanitiseLine(file.Path), Style{Bold: true}, "")...)
	if file.Additions > 0 {
		cells = append(cells, textCells(" +"+strconv.Itoa(file.Additions), Style{Fg: colourAdded}, "")...)
	}
	if file.Deletions > 0 {
		cells = append(cells, textCells(" −"+strconv.Itoa(file.Deletions), Style{Fg: colourRemoved}, "")...)
	}
	if file.Viewed {
		cells = append(cells, textCells(" · ✓ viewed", muted, "")...)
	}
	if note := fileNote(file); note != "" {
		cells = append(cells, textCells(" · "+note, muted, "")...)
	}
	return cells
}

func Files(t ticket.Ticket, files []ticket.File, opts Options) Document {
	width := min(max(opts.Width, minWidth), MaxWidth)
	l := &layouter{imageCells: opts.ImageCells}
	muted := Style{Fg: colourMuted}
	var doc Document
	add := func(cells []cell, indent string) {
		for i, wrapped := range wrap(cells, width-len(indent)) {
			line := toLine(wrapped)
			if i > 0 || indent != "" {
				line.Spans = append([]Span{{Text: indent}}, line.Spans...)
			}
			doc.Lines = append(doc.Lines, line)
		}
	}

	additions, deletions := 0, 0
	for _, file := range files {
		additions += file.Additions
		deletions += file.Deletions
	}
	title := textCells("Files changed", Style{Bold: true}, t.URL+"/files")
	title = append(title, textCells(" · "+plural(len(files), "file")+" · ", muted, "")...)
	title = append(title, textCells("+"+strconv.Itoa(additions), Style{Fg: colourAdded}, "")...)
	title = append(title, textCells(" −"+strconv.Itoa(deletions), Style{Fg: colourRemoved}, "")...)
	add(title, "")
	for _, file := range files {
		add(fileCells(file), "  ")
	}

	var threads []ticket.Thread
	if t.PullRequest != nil {
		threads = t.PullRequest.Threads
	}
	for _, file := range files {
		open, chosen := opts.Open[file.Path]
		if !chosen {
			open = FileOpenByDefault(file)
		}
		open = open && file.Patch != ""
		marker := "▸ "
		if open {
			marker = "▾ "
		}
		if file.Patch == "" {
			marker = "  "
		}
		doc.Lines = append(doc.Lines, Line{})
		head := ruled(append(textCells(marker, muted, ""), fileCells(file)...), width)
		doc.Files = append(doc.Files, FileSection{Path: file.Path, Line: len(doc.Lines), Open: open, Foldable: file.Patch != ""})
		doc.Lines = append(doc.Lines, head)
		if !open {
			continue
		}

		pending := map[int][]ticket.Thread{}
		var loose []ticket.Thread
		for _, thread := range threads {
			if thread.Path != file.Path || thread.Outdated {
				continue
			}
			if thread.Line == 0 {
				loose = append(loose, thread)
				continue
			}
			key := thread.Line
			if thread.Side == ticket.Left {
				key = -thread.Line
			}
			pending[key] = append(pending[key], thread)
		}
		place := func(found []ticket.Thread) {
			for _, thread := range found {
				inner := l.thread(thread, t.URL, width-4, opts.Now, false)
				doc.Lines = append(doc.Lines, prefixed(inner, []Span{{Text: "    "}}, []Span{{Text: "    "}})...)
			}
		}
		place(loose)

		hunks := parseHunks(file.Patch)
		digits := 1
		for _, h := range hunks {
			digits = max(digits, numberWidth(h.lines))
		}
		for _, h := range hunks {
			doc.Hunks = append(doc.Hunks, len(doc.Lines))
			doc.Lines = append(doc.Lines, Line{Spans: []Span{{Text: Truncate(h.header, width), Style: Style{Fg: ANSI(6)}}}})
			for _, line := range h.lines {
				doc.Lines = append(doc.Lines, diffLines([]diffLine{line}, width, digits)...)
				if line.kind == diffContext || line.kind == diffAdded {
					place(pending[line.new])
					delete(pending, line.new)
				}
				if line.kind == diffRemoved {
					place(pending[-line.old])
					delete(pending, -line.old)
				}
			}
		}
		for _, thread := range threads {
			key := thread.Line
			if thread.Side == ticket.Left {
				key = -thread.Line
			}
			if thread.Path == file.Path && len(pending[key]) > 0 {
				place(pending[key])
				delete(pending, key)
			}
		}
	}

	doc.Images = l.images
	for i, line := range doc.Lines {
		if line.Image != nil && line.Image.Row == 0 {
			doc.Images[line.Image.Image].Line = i
			doc.Images[line.Image.Image].Col = line.Width()
		}
		for _, index := range line.placeholders {
			doc.Images[index].Line = i
		}
	}
	for _, section := range doc.Files {
		doc.Comments = append(doc.Comments, section.Line)
	}
	return doc
}
