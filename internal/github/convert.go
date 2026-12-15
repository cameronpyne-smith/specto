package github

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

func login(a *actor) string {
	if a == nil {
		return "ghost"
	}
	if a.Login == "" && a.Name != "" {
		return a.Name
	}
	return a.Login
}

func isBot(a *actor) bool {
	return a != nil && a.Typename == "Bot"
}

func state(typename, state, reason string, draft bool) (ticket.Kind, ticket.State, error) {
	switch typename {
	case "Issue":
		switch {
		case state == "OPEN":
			return ticket.Issue, ticket.Open, nil
		case state == "CLOSED" && (reason == "NOT_PLANNED" || reason == "DUPLICATE"):
			return ticket.Issue, ticket.NotPlanned, nil
		case state == "CLOSED":
			return ticket.Issue, ticket.Completed, nil
		}
		return 0, 0, fmt.Errorf("issue state %q", state)
	case "PullRequest":
		switch {
		case state == "MERGED":
			return ticket.PullRequest, ticket.Merged, nil
		case state == "CLOSED":
			return ticket.PullRequest, ticket.Closed, nil
		case state == "OPEN" && draft:
			return ticket.PullRequest, ticket.Draft, nil
		case state == "OPEN":
			return ticket.PullRequest, ticket.Open, nil
		}
		return 0, 0, fmt.Errorf("pull request state %q", state)
	}
	return 0, 0, fmt.Errorf("type %q", typename)
}

func link(typename string, l linked) (ticket.Link, bool) {
	kind, linkState, err := state(typename, l.State, l.StateReason, l.IsDraft)
	repo, repoErr := ticket.ParseRepo(l.Repository.NameWithOwner)
	if err != nil || repoErr != nil || l.Number < 1 {
		return ticket.Link{}, false
	}
	return ticket.Link{
		Ref:   ticket.Ref{Repo: repo, Number: l.Number},
		Kind:  kind,
		Title: l.Title,
		URL:   l.URL,
		State: linkState,
	}, true
}

func convert(ref ticket.Ref, n *node, items []timelineNode, threads []threadNode) (ticket.Ticket, error) {
	if repo, err := ticket.ParseRepo(n.Repository); err == nil {
		ref.Repo = repo
	}
	kind, ticketState, err := state(n.Typename, n.State, n.StateReason, n.IsDraft)
	if err != nil {
		return ticket.Ticket{}, err
	}
	result := ticket.Ticket{
		Ref:       ref,
		Kind:      kind,
		State:     ticketState,
		Title:     n.Title,
		URL:       n.URL,
		Author:    login(n.Author),
		CreatedAt: n.CreatedAt,
		BodyHTML:  n.BodyHTML,
	}
	for _, label := range n.Labels.Nodes {
		result.Labels = append(result.Labels, ticket.Label{Name: label.Name, Color: label.Color})
	}
	for _, assignee := range n.Assignees.Nodes {
		result.Assignees = append(result.Assignees, assignee.Login)
	}
	if n.Milestone != nil {
		result.Milestone = n.Milestone.Title
	}
	for _, pr := range n.ClosedBy.Nodes {
		if l, ok := link("PullRequest", pr); ok {
			result.Links = append(result.Links, l)
		}
	}
	for _, issue := range n.Closing.Nodes {
		if l, ok := link("Issue", issue); ok {
			result.Links = append(result.Links, l)
		}
	}

	entries, reviews := timeline(items)
	if kind == ticket.PullRequest {
		details := pullRequest(n)
		for _, source := range threads {
			thread, reviewID, ok := reviewThread(source)
			if !ok {
				continue
			}
			details.Threads = append(details.Threads, thread)
			review := reviews[reviewID]
			if review == nil {
				first := thread.Comments[0]
				review = &ticket.Review{Author: first.Author, URL: first.URL}
				at := slices.IndexFunc(entries, func(e ticket.Entry) bool { return e.At.After(first.CreatedAt) })
				if at < 0 {
					at = len(entries)
				}
				entries = slices.Insert(entries, at, ticket.Entry{At: first.CreatedAt, Review: review})
				reviews[reviewID] = review
			}
			review.Threads = append(review.Threads, thread)
		}
		result.PullRequest = &details
	}
	result.Timeline = slices.DeleteFunc(entries, func(e ticket.Entry) bool {
		r := e.Review
		return r != nil && r.State == ticket.Commented && r.BodyHTML == "" && len(r.Threads) == 0
	})
	return result, nil
}

func timeline(items []timelineNode) ([]ticket.Entry, map[string]*ticket.Review) {
	var entries []ticket.Entry
	reviews := map[string]*ticket.Review{}
	event := func(item timelineNode, e ticket.Event) {
		e.Actor = login(item.Actor)
		entries = append(entries, ticket.Entry{At: item.CreatedAt, Event: &e})
	}
	hash := func(c *commitNode) string {
		if c == nil {
			return ""
		}
		return c.AbbreviatedOid
	}
	for _, item := range items {
		switch item.Typename {
		case "IssueComment":
			entries = append(entries, ticket.Entry{At: item.CreatedAt, Comment: &ticket.Comment{
				Author:       login(item.Author),
				Bot:          isBot(item.Author),
				CreatedAt:    item.CreatedAt,
				URL:          item.URL,
				BodyHTML:     item.BodyHTML,
				Hidden:       item.IsMinimized,
				HiddenReason: item.MinimizedReason,
			}})
		case "PullRequestReview":
			review := &ticket.Review{Author: login(item.Author), URL: item.URL, BodyHTML: item.BodyHTML}
			switch item.State {
			case "APPROVED":
				review.State = ticket.Approved
			case "CHANGES_REQUESTED":
				review.State = ticket.ChangesRequested
			case "DISMISSED":
				review.State = ticket.Dismissed
			case "PENDING":
				review.State = ticket.Pending
			}
			reviews[item.ID] = review
			entries = append(entries, ticket.Entry{At: item.CreatedAt, Review: review})
		case "PullRequestCommit":
			if item.Commit == nil {
				continue
			}
			commit := ticket.Commit{Hash: item.Commit.AbbreviatedOid, Subject: item.Commit.MessageHeadline, URL: item.Commit.URL}
			if authors := item.Commit.Authors.Nodes; len(authors) > 0 {
				commit.Author = authors[0].Name
				if authors[0].User != nil {
					commit.Author = authors[0].User.Login
				}
			}
			if last := len(entries) - 1; last >= 0 && entries[last].Commits != nil {
				entries[last].Commits = append(entries[last].Commits, commit)
				entries[last].At = item.Commit.CommittedDate
				continue
			}
			entries = append(entries, ticket.Entry{At: item.Commit.CommittedDate, Commits: []ticket.Commit{commit}})
		case "ClosedEvent":
			event(item, ticket.Event{Kind: ticket.EventClosed, NotPlanned: item.StateReason == "NOT_PLANNED" || item.StateReason == "DUPLICATE"})
		case "ReopenedEvent":
			event(item, ticket.Event{Kind: ticket.EventReopened})
		case "MergedEvent":
			event(item, ticket.Event{Kind: ticket.EventMerged, Subject: item.MergeRefName, After: hash(item.Commit)})
		case "HeadRefForcePushedEvent":
			event(item, ticket.Event{Kind: ticket.EventForcePushed, Before: hash(item.BeforeCommit), After: hash(item.AfterCommit)})
		case "ReadyForReviewEvent":
			event(item, ticket.Event{Kind: ticket.EventReadyForReview})
		case "ConvertToDraftEvent":
			event(item, ticket.Event{Kind: ticket.EventConvertedToDraft})
		case "ReviewRequestedEvent":
			if item.RequestedReviewer != nil {
				event(item, ticket.Event{Kind: ticket.EventReviewRequested, Subject: login(item.RequestedReviewer)})
			}
		case "ReviewDismissedEvent":
			e := ticket.Event{Kind: ticket.EventReviewDismissed, After: strings.TrimSpace(item.DismissalMessage)}
			if item.Review != nil {
				e.Subject = login(item.Review.Author)
			}
			event(item, e)
		case "CrossReferencedEvent":
			if item.Source == nil {
				continue
			}
			if l, ok := link(item.Source.Typename, *item.Source); ok {
				event(item, ticket.Event{Kind: ticket.EventReferenced, Closes: item.WillCloseTarget, Link: &l})
			}
		}
	}
	return entries, reviews
}

func reviewThread(source threadNode) (thread ticket.Thread, reviewID string, ok bool) {
	if len(source.Comments.Nodes) == 0 {
		return ticket.Thread{}, "", false
	}
	thread = ticket.Thread{
		Path:      source.Path,
		Line:      source.Line,
		StartLine: source.StartLine,
		Resolved:  source.IsResolved,
		Outdated:  source.IsOutdated,
		Hunk:      source.Comments.Nodes[0].DiffHunk,
	}
	if thread.Line == 0 {
		thread.Line, thread.StartLine = source.OriginalLine, source.OriginalStartLine
	}
	if thread.StartLine >= thread.Line {
		thread.StartLine = 0
	}
	if source.DiffSide == "LEFT" {
		thread.Side = ticket.Left
	}
	for _, c := range source.Comments.Nodes {
		thread.Comments = append(thread.Comments, ticket.Comment{
			Author:       login(c.Author),
			Bot:          isBot(c.Author),
			CreatedAt:    c.CreatedAt,
			URL:          c.URL,
			BodyHTML:     c.BodyHTML,
			Hidden:       c.IsMinimized,
			HiddenReason: c.MinimizedReason,
		})
	}
	if review := source.Comments.Nodes[0].PullRequestReview; review != nil {
		reviewID = review.ID
	}
	return thread, reviewID, true
}

func pullRequest(n *node) ticket.PullRequestDetails {
	details := ticket.PullRequestDetails{
		HeadRef:      n.HeadRefName,
		BaseRef:      n.BaseRefName,
		Additions:    n.Additions,
		Deletions:    n.Deletions,
		ChangedFiles: n.ChangedFiles,
	}
	if n.IsCrossRepository && n.HeadRepositoryOwner != nil {
		details.HeadOwner = n.HeadRepositoryOwner.Login
	}
	switch {
	case n.Mergeable == "CONFLICTING" || n.MergeStateStatus == "DIRTY":
		details.Merge = ticket.MergeConflicts
	case n.MergeStateStatus == "BEHIND":
		details.Merge = ticket.MergeBehind
	case n.MergeStateStatus == "BLOCKED":
		details.Merge = ticket.MergeBlocked
	case n.MergeStateStatus == "UNSTABLE":
		details.Merge = ticket.MergeUnstable
	case n.MergeStateStatus == "CLEAN" || n.MergeStateStatus == "HAS_HOOKS":
		details.Merge = ticket.MergeClean
	}
	switch n.ReviewDecision {
	case "APPROVED":
		details.Decision = ticket.DecisionApproved
	case "CHANGES_REQUESTED":
		details.Decision = ticket.DecisionChangesRequested
	case "REVIEW_REQUIRED":
		details.Decision = ticket.DecisionReviewRequired
	}

	requested := map[string]bool{}
	for _, request := range n.ReviewRequests.Nodes {
		if r := request.RequestedReviewer; r != nil {
			requested[login(r)] = true
		}
	}
	for _, opinion := range n.Opinions.Nodes {
		reviewer := ticket.Reviewer{Name: login(opinion.Author)}
		switch opinion.State {
		case "APPROVED":
			reviewer.State = ticket.Approved
		case "CHANGES_REQUESTED":
			reviewer.State = ticket.ChangesRequested
		case "DISMISSED":
			reviewer.State = ticket.Dismissed
		default:
			continue
		}
		if !requested[reviewer.Name] {
			details.Reviewers = append(details.Reviewers, reviewer)
		}
	}
	for _, request := range n.ReviewRequests.Nodes {
		if r := request.RequestedReviewer; r != nil {
			details.Reviewers = append(details.Reviewers, ticket.Reviewer{Name: login(r), Team: r.Typename == "Team", State: ticket.Requested})
		}
	}

	if len(n.Commits.Nodes) > 0 && n.Commits.Nodes[0].Commit.StatusCheckRollup != nil {
		for _, c := range n.Commits.Nodes[0].Commit.StatusCheckRollup.Contexts.Nodes {
			details.Checks = append(details.Checks, check(c))
		}
	}
	return details
}

func check(c checkNode) ticket.Check {
	if c.Typename == "StatusContext" {
		result := ticket.Check{Name: c.Context, URL: c.TargetURL, Description: c.Description, Started: c.CreatedAt}
		switch c.State {
		case "SUCCESS":
			result.State = ticket.CheckPassed
		case "FAILURE", "ERROR":
			result.State = ticket.CheckFailed
		default:
			result.State = ticket.CheckRunning
		}
		return result
	}
	result := ticket.Check{Name: c.Name, URL: c.DetailsURL, Started: c.StartedAt, Completed: c.CompletedAt}
	if c.CheckSuite != nil && c.CheckSuite.WorkflowRun != nil {
		result.Workflow = c.CheckSuite.WorkflowRun.Workflow.Name
	}
	switch {
	case c.Status == "IN_PROGRESS":
		result.State = ticket.CheckRunning
	case c.Status != "COMPLETED":
		result.State = ticket.CheckQueued
	case c.Conclusion == "SUCCESS":
		result.State = ticket.CheckPassed
	case c.Conclusion == "SKIPPED":
		result.State = ticket.CheckSkipped
	case c.Conclusion == "CANCELLED":
		result.State = ticket.CheckCancelled
	case c.Conclusion == "NEUTRAL" || c.Conclusion == "STALE":
		result.State = ticket.CheckNeutral
	default:
		result.State = ticket.CheckFailed
	}
	return result
}
