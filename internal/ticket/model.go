package ticket

import "time"

type Kind int

const (
	Issue Kind = iota
	PullRequest
)

type State int

const (
	Open State = iota
	Draft
	Merged
	Closed
	Completed
	NotPlanned
)

type Ticket struct {
	Ref         Ref
	Kind        Kind
	Title       string
	URL         string
	State       State
	Author      string
	CreatedAt   time.Time
	Labels      []Label
	Assignees   []string
	Milestone   string
	BodyHTML    string
	Links       []Link
	Timeline    []Entry
	PullRequest *PullRequestDetails
}

type Label struct {
	Name  string
	Color string
}

type Link struct {
	Ref   Ref
	Kind  Kind
	Title string
	URL   string
	State State
}

type Entry struct {
	At      time.Time
	Comment *Comment
	Review  *Review
	Commits []Commit
	Event   *Event
}

type Comment struct {
	Author       string
	Bot          bool
	CreatedAt    time.Time
	URL          string
	BodyHTML     string
	Hidden       bool
	HiddenReason string
}

type ReviewState int

const (
	Commented ReviewState = iota
	Approved
	ChangesRequested
	Dismissed
	Pending
	Requested
)

type Review struct {
	Author   string
	State    ReviewState
	URL      string
	BodyHTML string
	Threads  []Thread
}

type Side int

const (
	Right Side = iota
	Left
)

type Thread struct {
	Path      string
	Line      int
	StartLine int
	Side      Side
	Resolved  bool
	Outdated  bool
	Hunk      string
	Comments  []Comment
}

type Commit struct {
	Hash    string
	Subject string
	Author  string
	URL     string
}

type EventKind int

const (
	EventClosed EventKind = iota
	EventReopened
	EventMerged
	EventForcePushed
	EventReadyForReview
	EventConvertedToDraft
	EventReviewRequested
	EventReviewDismissed
	EventReferenced
)

type Event struct {
	Kind       EventKind
	Actor      string
	Subject    string
	Before     string
	After      string
	NotPlanned bool
	Closes     bool
	Link       *Link
}

type Merge int

const (
	MergeUnknown Merge = iota
	MergeClean
	MergeConflicts
	MergeBehind
	MergeBlocked
	MergeUnstable
)

type Decision int

const (
	NoDecision Decision = iota
	DecisionApproved
	DecisionChangesRequested
	DecisionReviewRequired
)

type PullRequestDetails struct {
	HeadRef      string
	HeadOwner    string
	BaseRef      string
	Additions    int
	Deletions    int
	ChangedFiles int
	Merge        Merge
	Decision     Decision
	Reviewers    []Reviewer
	Checks       []Check
	Threads      []Thread
}

type Reviewer struct {
	Name  string
	Team  bool
	State ReviewState
}

type CheckState int

const (
	CheckPassed CheckState = iota
	CheckFailed
	CheckRunning
	CheckQueued
	CheckSkipped
	CheckNeutral
	CheckCancelled
)

type Check struct {
	Name        string
	Workflow    string
	State       CheckState
	URL         string
	Description string
	Started     time.Time
	Completed   time.Time
}

func (t Ticket) Comments() []Comment {
	var result []Comment
	for _, entry := range t.Timeline {
		if entry.Comment != nil {
			result = append(result, *entry.Comment)
		}
	}
	return result
}

func CommentEntries(comments ...Comment) []Entry {
	entries := make([]Entry, len(comments))
	for i := range comments {
		entries[i] = Entry{At: comments[i].CreatedAt, Comment: &comments[i]}
	}
	return entries
}

type FileStatus int

const (
	FileModified FileStatus = iota
	FileAdded
	FileRemoved
	FileRenamed
	FileCopied
)

type File struct {
	Path      string
	Previous  string
	Status    FileStatus
	Additions int
	Deletions int
	Patch     string
	Viewed    bool
}
