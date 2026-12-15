package demo

import (
	_ "embed"
	"encoding/json"
	"time"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

const pullAddress = "https://github.com/cameronpyne-smith/specto/pull/2"

const suggestion = `<p dir="auto">Should the colour be passed in rather than fixed?</p>
<div class="js-suggested-changes-blob"><table><tbody>
<tr><td class="blob-num"></td><td class="blob-code-inner blob-code-deletion">	l.Colour = "white"</td></tr>
<tr><td class="blob-num"></td><td class="blob-code-inner blob-code-addition">	l.Colour = colour</td></tr>
</tbody></table></div>`

const lampHunk = "@@ -18,8 +21,10 @@ func (l *Lamp) Light(oil int, now time.Time) error {\n \t\treturn ErrNoOil\n \t}\n \tl.Lit = true\n-\tl.Brightness = 100\n+\tl.Brightness = maxBrightness\n+\tl.Colour = \"white\""

const flickerHunk = "@@ -38,11 +43,11 @@ func (l *Lamp) Flicker(times int) []int {\n \tlevels := make([]int, 0, times)\n-\tfor i := 0; i < times; i++ {\n-\t\tif i%2 == 0 {\n-\t\t\tlevels = append(levels, l.Brightness)\n-\t\t} else {\n-\t\t\tlevels = append(levels, l.Brightness/2)\n+\tfor i := range times {\n+\t\tlevel := l.Brightness\n+\t\tif i%2 == 1 {\n+\t\t\tlevel = l.Brightness / 3\n \t\t}"

const messageHunk = "@@ -11,7 +12,9 @@ type Lamp struct {\n \tLastLit    time.Time\n }\n \n-var ErrNoOil = errors.New(\"the lamp has no oil\")"

func PullRequest(now time.Time) ticket.Ticket {
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	said := func(author string, d time.Duration, html string) ticket.Comment {
		return ticket.Comment{Author: author, CreatedAt: ago(d), URL: pullAddress + "#discussion", BodyHTML: html}
	}
	repo := ticket.Repo{Owner: "cameronpyne-smith", Name: "specto"}
	lamp := "internal/demo/testdata/sample/lamp.go"

	outdated := ticket.Thread{Path: lamp, Line: 25, Outdated: true, Hunk: lampHunk, Comments: []ticket.Comment{
		said("warden", 26*time.Hour, suggestion),
	}}
	open := ticket.Thread{Path: lamp, Line: 48, StartLine: 45, Hunk: flickerHunk, Comments: []ticket.Comment{
		said("warden", 26*time.Hour, `<p dir="auto">Why a third here when it used to be a half? A flicker this deep might read as the lamp going out.</p>`),
		said("keeper", 25*time.Hour, `<p dir="auto">A half was hard to tell apart from a dimmed lamp in fog. I can make the depth a parameter.</p>`),
		said("warden", 24*time.Hour, `<p dir="auto">A parameter sounds right. Leaving this open until that lands.</p>`),
	}}
	resolved := ticket.Thread{Path: lamp, Line: 14, Side: ticket.Left, Resolved: true, Hunk: messageHunk, Comments: []ticket.Comment{
		said("warden", 26*time.Hour, `<p dir="auto">The old message was shorter. Does anything match on the exact text?</p>`),
		said("keeper", 25*time.Hour, `<p dir="auto">Nothing matches on the text; callers compare against <code>ErrNoOil</code>.</p>`),
	}}
	threads := []ticket.Thread{outdated, open, resolved}

	ticketLink := ticket.Link{
		Ref:   ticket.Ref{Repo: repo, Number: 1},
		Kind:  ticket.Issue,
		Title: "Rendering test ticket (kitchen sink)",
		URL:   address,
		State: ticket.Open,
	}
	audit := ticket.Link{
		Ref:   ticket.Ref{Repo: ticket.Repo{Owner: "cameronpyne-smith", Name: "tickets"}, Number: 31},
		Kind:  ticket.Issue,
		Title: "Wiring audit",
		URL:   "https://github.com/cameronpyne-smith/tickets/issues/31",
		State: ticket.Completed,
	}
	commit := func(hash, subject string) ticket.Commit {
		return ticket.Commit{Hash: hash, Subject: subject, Author: "keeper", URL: "https://github.com/cameronpyne-smith/specto/commit/" + hash}
	}
	check := func(name string, state ticket.CheckState, took time.Duration) ticket.Check {
		c := ticket.Check{Name: name, Workflow: "CI", State: state, URL: pullAddress + "/checks"}
		if took > 0 {
			c.Started, c.Completed = ago(3*time.Hour), ago(3*time.Hour-took)
		}
		return c
	}

	return ticket.Ticket{
		Ref:       ticket.Ref{Repo: repo, Number: 2},
		Kind:      ticket.PullRequest,
		Title:     "Rendering test pull request (kitchen sink)",
		URL:       pullAddress,
		State:     ticket.Open,
		Author:    "keeper",
		CreatedAt: ago(2 * 24 * time.Hour),
		Labels:    []ticket.Label{{Name: "enhancement", Color: "a2eeef"}},
		Assignees: []string{"keeper"},
		BodyHTML: `<p dir="auto">This pull request exists so specto's pull request views can be checked by eye. <strong>It is never merged.</strong></p>
<h2 dir="auto">What changes</h2>
<ul dir="auto">
<li><code>lamp.go</code>: the lamp gains a colour, and brightness uses a named constant</li>
<li><code>keeper.go</code> is renamed to <code>watch.go</code> with one line changed</li>
<li><code>signal.go</code> is new</li>
</ul>`,
		Links: []ticket.Link{ticketLink},
		PullRequest: &ticket.PullRequestDetails{
			HeadRef:      "rendering-test-pr",
			BaseRef:      "main",
			Additions:    2407,
			Deletions:    17,
			ChangedFiles: 6,
			Merge:        ticket.MergeBlocked,
			Decision:     ticket.DecisionChangesRequested,
			Reviewers: []ticket.Reviewer{
				{Name: "mate", State: ticket.Approved},
				{Name: "warden", State: ticket.ChangesRequested},
				{Name: "pilot", State: ticket.Requested},
			},
			Checks: []ticket.Check{
				check("build", ticket.CheckPassed, 150*time.Second),
				check("test", ticket.CheckPassed, 32*time.Second),
				check("lint", ticket.CheckFailed, 4*time.Second),
				check("end to end", ticket.CheckRunning, 0),
				check("deploy preview", ticket.CheckQueued, 0),
				check("docs", ticket.CheckSkipped, 0),
			},
			Threads: threads,
		},
		Timeline: []ticket.Entry{
			{At: ago(2 * 24 * time.Hour), Commits: []ticket.Commit{commit("8ea39be", "Give the lamp a colour and add signalling")}},
			{At: ago(47 * time.Hour), Event: &ticket.Event{Kind: ticket.EventReviewRequested, Actor: "keeper", Subject: "warden"}},
			{At: ago(46 * time.Hour), Comment: &ticket.Comment{Author: "coverage-bot", Bot: true, CreatedAt: ago(46 * time.Hour), URL: pullAddress + "#issuecomment-1", BodyHTML: `<p dir="auto">Coverage is <strong>82%</strong>, up 1.4 points.</p>`}},
			{At: ago(30 * time.Hour), Review: &ticket.Review{Author: "mate", State: ticket.Approved, URL: pullAddress + "#pullrequestreview-1"}},
			{At: ago(26 * time.Hour), Review: &ticket.Review{
				Author:   "warden",
				State:    ticket.ChangesRequested,
				URL:      pullAddress + "#pullrequestreview-2",
				BodyHTML: `<p dir="auto">A first pass. The colour idea is good; a few questions on the details, and <strong>one suggestion</strong>.</p>`,
				Threads:  threads,
			}},
			{At: ago(20 * time.Hour), Comment: &ticket.Comment{Author: "keeper", CreatedAt: ago(20 * time.Hour), URL: pullAddress + "#issuecomment-2", BodyHTML: `<p dir="auto">A general comment on the conversation, outside any review. The lighthouse from the test ticket:</p>
<p dir="auto"><a href="https://github.com/cameronpyne-smith/specto/raw/main/internal/demo/lighthouse.png"><img src="https://github.com/cameronpyne-smith/specto/raw/main/internal/demo/lighthouse.png" alt="A lighthouse" style="max-width: 100%;"></a></p>`}},
			{At: ago(5 * time.Hour), Commits: []ticket.Commit{commit("d2411cb", "Pass the lamp colour in"), commit("d7bc82e", "Say shift, not watch, in the greeting")}},
			{At: ago(5 * time.Hour), Event: &ticket.Event{Kind: ticket.EventForcePushed, Actor: "keeper", Before: "5a676b4", After: "d7bc82e"}},
			{At: ago(4 * time.Hour), Event: &ticket.Event{Kind: ticket.EventReferenced, Actor: "mate", Link: &audit}},
			{At: ago(3 * time.Hour), Event: &ticket.Event{Kind: ticket.EventReviewRequested, Actor: "keeper", Subject: "pilot"}},
		},
	}
}

//go:embed files.json
var filesJSON []byte

func Files() ([]ticket.File, error) {
	var raw []struct {
		Filename  string `json:"filename"`
		Previous  string `json:"previous_filename"`
		Status    string `json:"status"`
		Additions int    `json:"additions"`
		Deletions int    `json:"deletions"`
		Patch     string `json:"patch"`
	}
	if err := json.Unmarshal(filesJSON, &raw); err != nil {
		return nil, err
	}
	statuses := map[string]ticket.FileStatus{"added": ticket.FileAdded, "removed": ticket.FileRemoved, "renamed": ticket.FileRenamed}
	files := make([]ticket.File, len(raw))
	for i, f := range raw {
		files[i] = ticket.File{Path: f.Filename, Previous: f.Previous, Status: statuses[f.Status], Additions: f.Additions, Deletions: f.Deletions, Patch: f.Patch}
	}
	if len(files) > 3 {
		files[3].Viewed = true
	}
	return files, nil
}
