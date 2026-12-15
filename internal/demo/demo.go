package demo

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"time"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

//go:embed body.html
var body string

//go:embed comment.html
var comment string

//go:embed lighthouse.png
var lighthouse []byte

func LoadImage(_ context.Context, url string) ([]byte, error) {
	if strings.HasSuffix(url, "/internal/demo/lighthouse.png") {
		return lighthouse, nil
	}
	return nil, errors.New("the demo has no such image")
}

const address = "https://github.com/cameronpyne-smith/specto/issues/1"

func Ticket(now time.Time) ticket.Ticket {
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	return ticket.Ticket{
		Ref:       ticket.Ref{Repo: ticket.Repo{Owner: "cameronpyne-smith", Name: "specto"}, Number: 1},
		Kind:      ticket.Issue,
		Title:     "Rendering test ticket (kitchen sink)",
		URL:       address,
		State:     ticket.Open,
		Author:    "cameronpyne-smith",
		CreatedAt: ago(3 * 24 * time.Hour),
		Labels: []ticket.Label{
			{Name: "bug", Color: "d73a4a"},
			{Name: "enhancement", Color: "a2eeef"},
			{Name: "good first issue", Color: "7057ff"},
			{Name: "documentation", Color: "0075ca"},
		},
		Assignees: []string{"cameronpyne-smith", "octocat"},
		Milestone: "v1",
		BodyHTML:  body,
		Timeline: []ticket.Entry{
			{At: ago(2 * 24 * time.Hour), Comment: &ticket.Comment{Author: "octocat", CreatedAt: ago(2 * 24 * time.Hour), URL: address + "#issuecomment-1", BodyHTML: comment}},
			{At: ago(5 * time.Hour), Comment: &ticket.Comment{Author: "ghost", CreatedAt: ago(5 * time.Hour), URL: address + "#issuecomment-2", BodyHTML: `<p dir="auto">An old remark that no longer applies.</p>`, Hidden: true, HiddenReason: "outdated"}},
			{At: ago(10 * time.Minute), Comment: &ticket.Comment{Author: "cameronpyne-smith", CreatedAt: ago(10 * time.Minute), URL: address + "#issuecomment-3", BodyHTML: `<p dir="auto">The last comment. Short.</p>`}},
		},
	}
}
