package github

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

func fetchFull(t *testing.T) (ticket.Ticket, []request) {
	t.Helper()
	client, requests := serve(t, func(n int, r request) (int, string) {
		if strings.Contains(r.Query, "pullRequest(number: $number)") {
			return 200, fixture(t, "pull_request_threads.json")
		}
		return 200, fixture(t, "pull_request_full.json")
	})
	got, err := client.Fetch(context.Background(), ref(20))
	if err != nil {
		t.Fatal(err)
	}
	return got, *requests
}

func TestPullRequestDetails(t *testing.T) {
	got, _ := fetchFull(t)
	pr := got.PullRequest
	if pr == nil {
		t.Fatal("no pull request details")
	}
	if pr.HeadRef != "rewire" || pr.HeadOwner != "mate" || pr.BaseRef != "main" || pr.Additions != 120 || pr.Deletions != 45 || pr.ChangedFiles != 7 {
		t.Errorf("branches and sizes: %+v", pr)
	}
	if pr.Merge != ticket.MergeConflicts || pr.Decision != ticket.DecisionChangesRequested {
		t.Errorf("merge %v, decision %v", pr.Merge, pr.Decision)
	}
	wantReviewers := []ticket.Reviewer{
		{Name: "mate", State: ticket.Approved},
		{Name: "warden", State: ticket.ChangesRequested},
		{Name: "pilot", State: ticket.Requested},
		{Name: "harbour", Team: true, State: ticket.Requested},
	}
	if !reflect.DeepEqual(pr.Reviewers, wantReviewers) {
		t.Errorf("reviewers %+v", pr.Reviewers)
	}
	wantLinks := []ticket.Link{{
		Ref:   ticket.Ref{Repo: ticket.Repo{Owner: "example", Name: "tickets"}, Number: 12},
		Kind:  ticket.Issue,
		Title: "Lamp flickers",
		URL:   "https://github.com/example/tickets/issues/12",
		State: ticket.NotPlanned,
	}}
	if !reflect.DeepEqual(got.Links, wantLinks) {
		t.Errorf("links %+v", got.Links)
	}
}

func TestPullRequestChecks(t *testing.T) {
	got, _ := fetchFull(t)
	states := map[string]ticket.CheckState{}
	for _, check := range got.PullRequest.Checks {
		states[check.Name] = check.State
	}
	want := map[string]ticket.CheckState{
		"build": ticket.CheckPassed, "lint": ticket.CheckFailed, "e2e": ticket.CheckRunning, "deploy": ticket.CheckQueued,
		"docs": ticket.CheckSkipped, "old": ticket.CheckCancelled, "advice": ticket.CheckNeutral,
		"coverage": ticket.CheckPassed, "licence": ticket.CheckFailed, "preview": ticket.CheckRunning,
	}
	if !reflect.DeepEqual(states, want) {
		t.Errorf("check states %v", states)
	}
	build := got.PullRequest.Checks[0]
	if build.Workflow != "CI" || build.URL != "https://ci.example/1" || build.Completed.Sub(build.Started).Seconds() != 150 {
		t.Errorf("build check %+v", build)
	}
	if coverage := got.PullRequest.Checks[7]; coverage.Description != "82% covered" || coverage.URL != "https://cov.example/1" {
		t.Errorf("coverage status %+v", coverage)
	}
}

func TestPullRequestTimeline(t *testing.T) {
	got, requests := fetchFull(t)
	var summary []string
	for _, entry := range got.Timeline {
		switch {
		case entry.Comment != nil:
			summary = append(summary, "comment "+entry.Comment.Author)
		case entry.Review != nil:
			summary = append(summary, "review "+entry.Review.Author)
		case entry.Commits != nil:
			summary = append(summary, "commits")
		case entry.Event != nil:
			summary = append(summary, "event")
		}
	}
	want := "commits, event, comment coverage-bot, review mate, review warden, review pilot, event, event, event, event, event, event, event, event"
	if strings.Join(summary, ", ") != want {
		t.Fatalf("timeline\n got %s\nwant %s", strings.Join(summary, ", "), want)
	}

	commits := got.Timeline[0].Commits
	if len(commits) != 2 || commits[0] != (ticket.Commit{Hash: "aaa1111", Subject: "Rewire", Author: "keeper", URL: "https://github.com/example/lighthouse/commit/aaa1111"}) || commits[1].Author != "Outside Hand" {
		t.Errorf("commits %+v", commits)
	}
	if !got.Timeline[0].At.Equal(at("2026-04-01T07:30:00Z")) {
		t.Errorf("commit group dated %v", got.Timeline[0].At)
	}
	if !got.Timeline[2].Comment.Bot {
		t.Error("bot comment not marked as a bot")
	}

	approved, changes, orphan := got.Timeline[3].Review, got.Timeline[4].Review, got.Timeline[5].Review
	if approved.State != ticket.Approved || len(approved.Threads) != 0 {
		t.Errorf("approval %+v", approved)
	}
	if changes.State != ticket.ChangesRequested || changes.BodyHTML != "<p>Two things.</p>" || len(changes.Threads) != 2 {
		t.Fatalf("changes requested %+v", changes)
	}
	open, stale := changes.Threads[0], changes.Threads[1]
	if open.Path != "lamp.go" || open.Line != 14 || open.StartLine != 12 || open.Side != ticket.Right || open.Resolved || open.Outdated || len(open.Comments) != 2 || open.Comments[1].Author != "keeper" || !strings.HasPrefix(open.Hunk, "@@ -1,2") {
		t.Errorf("open thread %+v", open)
	}
	if stale.Line != 30 || stale.Side != ticket.Left || !stale.Resolved || !stale.Outdated {
		t.Errorf("outdated thread %+v", stale)
	}
	if orphan.Author != "pilot" || len(orphan.Threads) != 1 || orphan.Threads[0].Path != "keeper.go" {
		t.Errorf("thread from the second page %+v", orphan)
	}
	if len(got.PullRequest.Threads) != 3 {
		t.Errorf("%d threads on the pull request, want 3", len(got.PullRequest.Threads))
	}
	if len(requests) != 2 || requests[1].Variables["after"] != "T1" {
		t.Errorf("thread page requests %+v", requests)
	}

	events := map[ticket.EventKind]ticket.Event{}
	for _, entry := range got.Timeline {
		if entry.Event != nil {
			events[entry.Event.Kind] = *entry.Event
		}
	}
	if e := events[ticket.EventReviewRequested]; e.Actor != "keeper" || e.Subject != "harbour" {
		t.Errorf("review requested %+v", e)
	}
	if e := events[ticket.EventForcePushed]; e.Before != "bbb2222" || e.After != "ccc3333" {
		t.Errorf("force push %+v", e)
	}
	if e := events[ticket.EventReviewDismissed]; e.Subject != "pilot" || e.After != "stale" {
		t.Errorf("dismissal %+v", e)
	}
	if e := events[ticket.EventReferenced]; e.Link == nil || e.Link.Ref.String() != "example/tickets#31" || e.Link.Kind != ticket.Issue || e.Closes {
		t.Errorf("reference %+v", e)
	}
	if e := events[ticket.EventClosed]; e.Actor != "ghost" {
		t.Errorf("closed %+v", e)
	}
	if e := events[ticket.EventMerged]; e.Actor != "warden" || e.Subject != "main" || e.After != "ddd4444" {
		t.Errorf("merged %+v", e)
	}
	for _, kind := range []ticket.EventKind{ticket.EventReopened, ticket.EventConvertedToDraft, ticket.EventReadyForReview} {
		if _, ok := events[kind]; !ok {
			t.Errorf("event kind %d missing", kind)
		}
	}
}

func TestRecordedPullRequest(t *testing.T) {
	client, _ := serve(t, always(200, fixture(t, "recorded_pull_request.json")))
	got, err := client.Fetch(context.Background(), ticket.Ref{Repo: ticket.Repo{Owner: "cameronpyne-smith", Name: "specto"}, Number: 2})
	if err != nil {
		t.Fatal(err)
	}
	pr := got.PullRequest
	if got.Kind != ticket.PullRequest || got.State != ticket.Open || pr.HeadRef != "rendering-test-pr" || pr.BaseRef != "main" || pr.HeadOwner != "" {
		t.Errorf("got %+v", got)
	}
	if pr.Merge != ticket.MergeUnstable || len(pr.Checks) != 2 || pr.Checks[0].State != ticket.CheckPassed || pr.Checks[1].State != ticket.CheckFailed {
		t.Errorf("merge %v, checks %+v", pr.Merge, pr.Checks)
	}
	if len(got.Links) != 1 || got.Links[0].Ref.Number != 1 || got.Links[0].Kind != ticket.Issue {
		t.Errorf("links %+v", got.Links)
	}
	var resolved, outdated, replies int
	for _, thread := range pr.Threads {
		if thread.Resolved {
			resolved++
		}
		if thread.Outdated {
			outdated++
		}
		replies += len(thread.Comments) - 1
	}
	if len(pr.Threads) != 5 || resolved != 1 || outdated != 1 || replies != 3 {
		t.Errorf("%d threads, %d resolved, %d outdated, %d replies", len(pr.Threads), resolved, outdated, replies)
	}
	var reviews int
	for _, entry := range got.Timeline {
		if entry.Review != nil {
			reviews++
			if len(entry.Review.Threads) != 5 {
				t.Errorf("review carries %d threads, want 5", len(entry.Review.Threads))
			}
		}
	}
	if reviews != 1 {
		t.Errorf("%d reviews in the timeline, want 1", reviews)
	}
}

func TestRecordedIssueLinksItsPullRequest(t *testing.T) {
	client, _ := serve(t, always(200, fixture(t, "recorded_issue.json")))
	got, err := client.Fetch(context.Background(), ticket.Ref{Repo: ticket.Repo{Owner: "cameronpyne-smith", Name: "specto"}, Number: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Links) != 1 || got.Links[0].Kind != ticket.PullRequest || got.Links[0].Ref.Number != 2 {
		t.Errorf("links %+v", got.Links)
	}
	last := got.Timeline[len(got.Timeline)-1]
	if last.Event == nil || last.Event.Kind != ticket.EventReferenced || !last.Event.Closes || last.Event.Link.Ref.Number != 2 {
		t.Errorf("last timeline entry %+v", last)
	}
	if got.PullRequest != nil {
		t.Error("an issue has pull request details")
	}
}
