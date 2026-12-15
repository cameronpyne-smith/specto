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
	Ref       Ref
	Kind      Kind
	Title     string
	URL       string
	State     State
	Author    string
	CreatedAt time.Time
	Labels    []Label
	Assignees []string
	Milestone string
	BodyHTML  string
	Comments  []Comment
}

type Label struct {
	Name  string
	Color string
}

type Comment struct {
	Author       string
	CreatedAt    time.Time
	URL          string
	BodyHTML     string
	Hidden       bool
	HiddenReason string
}
