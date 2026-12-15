package render

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

type Reference struct {
	Group string
	Link  ticket.Link
	Known bool
}

func mentioned(source string, add func(Reference)) {
	if !strings.Contains(source, "<a") {
		return
	}
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(source), body)
	if err != nil {
		return
	}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			href := value(n, "href")
			parsed, err := url.Parse(href)
			ref, refErr := ticket.Parse(href)
			if err == nil && refErr == nil && parsed.Scheme == "https" {
				kind := ticket.Issue
				if segments := strings.Split(strings.Trim(parsed.Path, "/"), "/"); len(segments) > 2 && segments[2] == "pull" {
					kind = ticket.PullRequest
				}
				parsed.Fragment, parsed.RawQuery = "", ""
				title := sanitiseLine(textContent(n))
				if strings.HasSuffix(title, ref.String()) || strings.HasPrefix(title, "#") || strings.Contains(title, "://") {
					title = ""
				}
				add(Reference{Group: "Mentioned", Link: ticket.Link{Ref: ref, Kind: kind, Title: title, URL: parsed.String()}})
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	for _, n := range nodes {
		visit(n)
	}
}

func References(t ticket.Ticket) []Reference {
	var result []Reference
	seen := map[string]bool{strings.ToLower(t.Ref.String()): true}
	add := func(r Reference) {
		key := strings.ToLower(r.Link.Ref.String())
		if seen[key] {
			return
		}
		seen[key] = true
		result = append(result, r)
	}
	group := "Pull requests"
	if t.Kind == ticket.PullRequest {
		group = "Closes"
	}
	for _, l := range t.Links {
		add(Reference{Group: group, Link: l, Known: true})
	}
	for _, entry := range t.Timeline {
		if entry.Event != nil && entry.Event.Link != nil {
			add(Reference{Group: "Mentioned", Link: *entry.Event.Link, Known: true})
		}
	}
	mentioned(t.BodyHTML, add)
	for _, entry := range t.Timeline {
		switch {
		case entry.Comment != nil:
			mentioned(entry.Comment.BodyHTML, add)
		case entry.Review != nil:
			mentioned(entry.Review.BodyHTML, add)
			for _, thread := range entry.Review.Threads {
				for _, comment := range thread.Comments {
					mentioned(comment.BodyHTML, add)
				}
			}
		}
	}
	return result
}

func ReferenceLine(r Reference, from ticket.Ref, selected bool, width int) Line {
	muted := Style{Fg: colourMuted}
	marker := "  "
	refStyle := Style{Fg: colourLink}
	if selected {
		marker = "› "
		refStyle = Style{Reverse: true}
	}
	cells := textCells(marker, Style{}, "")
	kind := "issue"
	if r.Link.Kind == ticket.PullRequest {
		kind = "pull request"
	}
	cells = append(cells, textCells(refText(r.Link.Ref, from), refStyle, r.Link.URL)...)
	if title := sanitiseLine(r.Link.Title); title != "" {
		cells = append(cells, textCells(" "+title, Style{}, "")...)
	}
	note := " · " + kind
	if r.Known {
		state, _ := linkState(r.Link)
		note += ", " + state
	}
	cells = append(cells, textCells(note, muted, "")...)
	return toLine(chunk(cells, width, width)[0])
}
