package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrUnauthorized = errors.New("GitHub rejected the token")
)

const (
	DefaultEndpoint  = "https://api.github.com/graphql"
	maxResponseBytes = 64 << 20
	maxPages         = 1000
)

const query = `query($owner: String!, $name: String!, $number: Int!, $after: String, $details: Boolean!) {
  repository(owner: $owner, name: $name) {
    nameWithOwner
    issueOrPullRequest(number: $number) {
      __typename
      ... on Issue {
        ... @include(if: $details) {
          number title url state stateReason createdAt bodyHTML
          author { login }
          labels(first: 100) { nodes { name color } }
          assignees(first: 100) { nodes { login } }
          milestone { title }
          closedByPullRequestsReferences(first: 50, includeClosedPrs: true) { nodes { ...linkedPullRequest } }
        }
        timelineItems(first: 100, after: $after, itemTypes: [ISSUE_COMMENT, CLOSED_EVENT, REOPENED_EVENT, CROSS_REFERENCED_EVENT]) {
          pageInfo { hasNextPage endCursor }
          nodes { __typename ...comment ...closed ...reopened ...crossReference }
        }
      }
      ... on PullRequest {
        ... @include(if: $details) {
          number title url state isDraft createdAt bodyHTML
          author { login }
          labels(first: 100) { nodes { name color } }
          assignees(first: 100) { nodes { login } }
          milestone { title }
          headRefName baseRefName isCrossRepository headRepositoryOwner { login }
          additions deletions changedFiles mergeable mergeStateStatus reviewDecision
          closingIssuesReferences(first: 50) { nodes { ...linkedIssue } }
          latestOpinionatedReviews(first: 100) { nodes { state author { login } } }
          reviewRequests(first: 100) { nodes { requestedReviewer { ...reviewer } } }
          reviewThreads(first: 100) {
            pageInfo { hasNextPage endCursor }
            nodes {
              ...thread
            }
          }
          commits(last: 1) {
            nodes { commit { statusCheckRollup { state contexts(first: 100) { nodes {
              __typename
              ... on CheckRun { name status conclusion detailsUrl startedAt completedAt checkSuite { workflowRun { workflow { name } } } }
              ... on StatusContext { context state targetUrl description createdAt }
            } } } } }
          }
        }
        timelineItems(first: 100, after: $after, itemTypes: [ISSUE_COMMENT, PULL_REQUEST_REVIEW, PULL_REQUEST_COMMIT, HEAD_REF_FORCE_PUSHED_EVENT, MERGED_EVENT, CLOSED_EVENT, REOPENED_EVENT, READY_FOR_REVIEW_EVENT, CONVERT_TO_DRAFT_EVENT, REVIEW_REQUESTED_EVENT, REVIEW_DISMISSED_EVENT, CROSS_REFERENCED_EVENT]) {
          pageInfo { hasNextPage endCursor }
          nodes {
            __typename ...comment ...closed ...reopened ...crossReference
            ... on PullRequestReview { id url state bodyHTML createdAt author { __typename login } }
            ... on PullRequestCommit { commit { abbreviatedOid messageHeadline committedDate url authors(first: 1) { nodes { name user { login } } } } }
            ... on HeadRefForcePushedEvent { createdAt actor { login } beforeCommit { abbreviatedOid } afterCommit { abbreviatedOid } }
            ... on MergedEvent { createdAt actor { login } mergeRefName commit { abbreviatedOid } }
            ... on ReadyForReviewEvent { createdAt actor { login } }
            ... on ConvertToDraftEvent { createdAt actor { login } }
            ... on ReviewRequestedEvent { createdAt actor { login } requestedReviewer { ...reviewer } }
            ... on ReviewDismissedEvent { createdAt actor { login } dismissalMessage review { author { login } } }
          }
        }
      }
    }
  }
}
fragment comment on IssueComment { url createdAt bodyHTML isMinimized minimizedReason author { __typename login } }
fragment closed on ClosedEvent { createdAt actor { login } stateReason }
fragment reopened on ReopenedEvent { createdAt actor { login } }
fragment crossReference on CrossReferencedEvent { createdAt actor { login } willCloseTarget source { __typename ...linkedIssue ...linkedPullRequest } }
fragment linkedIssue on Issue { number title url state stateReason repository { nameWithOwner } }
fragment linkedPullRequest on PullRequest { number title url state isDraft repository { nameWithOwner } }
fragment reviewer on RequestedReviewer { __typename ... on User { login } ... on Bot { login } ... on Mannequin { login } ... on Team { name } }
fragment thread on PullRequestReviewThread {
  isResolved isOutdated path line startLine originalLine originalStartLine diffSide
  comments(first: 100) {
    nodes { url createdAt bodyHTML diffHunk isMinimized minimizedReason author { __typename login } pullRequestReview { id } }
  }
}`

const threadsQuery = `query($owner: String!, $name: String!, $number: Int!, $after: String) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      reviewThreads(first: 100, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes { ...thread }
      }
    }
  }
}
fragment thread on PullRequestReviewThread {
  isResolved isOutdated path line startLine originalLine originalStartLine diffSide
  comments(first: 100) {
    nodes { url createdAt bodyHTML diffHunk isMinimized minimizedReason author { __typename login } pullRequestReview { id } }
  }
}`

type Client struct {
	HTTP     *http.Client
	Endpoint string
	REST     string
	Token    string
}

func New(token string) *Client {
	return &Client{
		HTTP:     &http.Client{Timeout: 30 * time.Second},
		Endpoint: DefaultEndpoint,
		Token:    token,
	}
}

type actor struct {
	Typename string `json:"__typename"`
	Login    string `json:"login"`
	Name     string `json:"name"`
}

type pageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

type linked struct {
	Typename    string `json:"__typename"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	State       string `json:"state"`
	StateReason string `json:"stateReason"`
	IsDraft     bool   `json:"isDraft"`
	Repository  struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
}

type commitNode struct {
	AbbreviatedOid  string    `json:"abbreviatedOid"`
	CommittedDate   time.Time `json:"committedDate"`
	MessageHeadline string    `json:"messageHeadline"`
	URL             string    `json:"url"`
	Authors         struct {
		Nodes []struct {
			Name string `json:"name"`
			User *actor `json:"user"`
		} `json:"nodes"`
	} `json:"authors"`
}

type timelineNode struct {
	Typename          string      `json:"__typename"`
	ID                string      `json:"id"`
	URL               string      `json:"url"`
	State             string      `json:"state"`
	StateReason       string      `json:"stateReason"`
	CreatedAt         time.Time   `json:"createdAt"`
	BodyHTML          string      `json:"bodyHTML"`
	IsMinimized       bool        `json:"isMinimized"`
	MinimizedReason   string      `json:"minimizedReason"`
	Author            *actor      `json:"author"`
	Actor             *actor      `json:"actor"`
	WillCloseTarget   bool        `json:"willCloseTarget"`
	Source            *linked     `json:"source"`
	Commit            *commitNode `json:"commit"`
	BeforeCommit      *commitNode `json:"beforeCommit"`
	AfterCommit       *commitNode `json:"afterCommit"`
	MergeRefName      string      `json:"mergeRefName"`
	RequestedReviewer *actor      `json:"requestedReviewer"`
	DismissalMessage  string      `json:"dismissalMessage"`
	Review            *struct {
		Author *actor `json:"author"`
	} `json:"review"`
}

type threadNode struct {
	IsResolved        bool   `json:"isResolved"`
	IsOutdated        bool   `json:"isOutdated"`
	Path              string `json:"path"`
	Line              int    `json:"line"`
	StartLine         int    `json:"startLine"`
	OriginalLine      int    `json:"originalLine"`
	OriginalStartLine int    `json:"originalStartLine"`
	DiffSide          string `json:"diffSide"`
	Comments          struct {
		Nodes []struct {
			URL               string    `json:"url"`
			CreatedAt         time.Time `json:"createdAt"`
			BodyHTML          string    `json:"bodyHTML"`
			DiffHunk          string    `json:"diffHunk"`
			IsMinimized       bool      `json:"isMinimized"`
			MinimizedReason   string    `json:"minimizedReason"`
			Author            *actor    `json:"author"`
			PullRequestReview *struct {
				ID string `json:"id"`
			} `json:"pullRequestReview"`
		} `json:"nodes"`
	} `json:"comments"`
}

type threadPage struct {
	PageInfo pageInfo     `json:"pageInfo"`
	Nodes    []threadNode `json:"nodes"`
}

type checkNode struct {
	Typename    string    `json:"__typename"`
	Name        string    `json:"name"`
	Status      string    `json:"status"`
	Conclusion  string    `json:"conclusion"`
	DetailsURL  string    `json:"detailsUrl"`
	StartedAt   time.Time `json:"startedAt"`
	CompletedAt time.Time `json:"completedAt"`
	CheckSuite  *struct {
		WorkflowRun *struct {
			Workflow struct {
				Name string `json:"name"`
			} `json:"workflow"`
		} `json:"workflowRun"`
	} `json:"checkSuite"`
	Context     string    `json:"context"`
	State       string    `json:"state"`
	TargetURL   string    `json:"targetUrl"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
}

type node struct {
	Repository  string    `json:"-"`
	Typename    string    `json:"__typename"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	State       string    `json:"state"`
	StateReason string    `json:"stateReason"`
	IsDraft     bool      `json:"isDraft"`
	CreatedAt   time.Time `json:"createdAt"`
	BodyHTML    string    `json:"bodyHTML"`
	Author      *actor    `json:"author"`
	Labels      struct {
		Nodes []struct {
			Name  string `json:"name"`
			Color string `json:"color"`
		} `json:"nodes"`
	} `json:"labels"`
	Assignees struct {
		Nodes []actor `json:"nodes"`
	} `json:"assignees"`
	Milestone *struct {
		Title string `json:"title"`
	} `json:"milestone"`
	ClosedBy struct {
		Nodes []linked `json:"nodes"`
	} `json:"closedByPullRequestsReferences"`
	Closing struct {
		Nodes []linked `json:"nodes"`
	} `json:"closingIssuesReferences"`
	Timeline struct {
		PageInfo pageInfo       `json:"pageInfo"`
		Nodes    []timelineNode `json:"nodes"`
	} `json:"timelineItems"`

	HeadRefName         string `json:"headRefName"`
	BaseRefName         string `json:"baseRefName"`
	IsCrossRepository   bool   `json:"isCrossRepository"`
	HeadRepositoryOwner *actor `json:"headRepositoryOwner"`
	Additions           int    `json:"additions"`
	Deletions           int    `json:"deletions"`
	ChangedFiles        int    `json:"changedFiles"`
	Mergeable           string `json:"mergeable"`
	MergeStateStatus    string `json:"mergeStateStatus"`
	ReviewDecision      string `json:"reviewDecision"`
	Opinions            struct {
		Nodes []struct {
			State  string `json:"state"`
			Author *actor `json:"author"`
		} `json:"nodes"`
	} `json:"latestOpinionatedReviews"`
	ReviewRequests struct {
		Nodes []struct {
			RequestedReviewer *actor `json:"requestedReviewer"`
		} `json:"nodes"`
	} `json:"reviewRequests"`
	ReviewThreads threadPage `json:"reviewThreads"`
	Commits       struct {
		Nodes []struct {
			Commit struct {
				StatusCheckRollup *struct {
					Contexts struct {
						Nodes []checkNode `json:"nodes"`
					} `json:"contexts"`
				} `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
}

const branchQuery = `query($owner: String!, $name: String!, $branch: String!) {
  repository(owner: $owner, name: $name) {
    pullRequests(headRefName: $branch, first: 20, orderBy: {field: UPDATED_AT, direction: DESC}) {
      nodes { number state }
    }
  }
}`

type response struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"errors"`
	Message string `json:"message"`
}

func (c *Client) Fetch(ctx context.Context, ref ticket.Ref) (ticket.Ticket, error) {
	unexpected := func(err error) (ticket.Ticket, error) {
		return ticket.Ticket{}, fmt.Errorf("GitHub sent an unexpected answer for %s: %w", ref, err)
	}
	first, err := c.page(ctx, ref, "")
	if err != nil {
		return ticket.Ticket{}, err
	}
	items := first.Timeline.Nodes
	info := first.Timeline.PageInfo
	for pages := 1; info.HasNextPage; pages++ {
		cursor := info.EndCursor
		if cursor == "" || pages >= maxPages {
			return unexpected(errors.New("timeline pages do not end"))
		}
		next, err := c.page(ctx, ref, cursor)
		if err != nil {
			return ticket.Ticket{}, err
		}
		info = next.Timeline.PageInfo
		if info.HasNextPage && info.EndCursor == cursor {
			return unexpected(errors.New("timeline pages do not end"))
		}
		items = append(items, next.Timeline.Nodes...)
	}
	threads := first.ReviewThreads.Nodes
	info = first.ReviewThreads.PageInfo
	for pages := 1; info.HasNextPage; pages++ {
		cursor := info.EndCursor
		if cursor == "" || pages >= maxPages {
			return unexpected(errors.New("review thread pages do not end"))
		}
		next, err := c.threads(ctx, ref, cursor)
		if err != nil {
			return ticket.Ticket{}, err
		}
		info = next.PageInfo
		if info.HasNextPage && info.EndCursor == cursor {
			return unexpected(errors.New("review thread pages do not end"))
		}
		threads = append(threads, next.Nodes...)
	}
	result, err := convert(ref, first, items, threads)
	if err != nil {
		return unexpected(err)
	}
	return result, nil
}

func (c *Client) threads(ctx context.Context, ref ticket.Ref, after string) (*threadPage, error) {
	variables := map[string]any{"owner": ref.Repo.Owner, "name": ref.Repo.Name, "number": ref.Number, "after": after}
	var data struct {
		Repository *struct {
			PullRequest *struct {
				ReviewThreads threadPage `json:"reviewThreads"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}
	if err := c.graphql(ctx, ref.String(), threadsQuery, variables, &data); err != nil {
		return nil, err
	}
	if data.Repository == nil || data.Repository.PullRequest == nil {
		return nil, fmt.Errorf("GitHub sent an empty answer for %s", ref)
	}
	return &data.Repository.PullRequest.ReviewThreads, nil
}

func (c *Client) page(ctx context.Context, ref ticket.Ref, after string) (*node, error) {
	variables := map[string]any{
		"owner":   ref.Repo.Owner,
		"name":    ref.Repo.Name,
		"number":  ref.Number,
		"after":   nil,
		"details": after == "",
	}
	if after != "" {
		variables["after"] = after
	}
	var data struct {
		Repository *struct {
			NameWithOwner string `json:"nameWithOwner"`
			Item          *node  `json:"issueOrPullRequest"`
		} `json:"repository"`
	}
	if err := c.graphql(ctx, ref.String(), query, variables, &data); err != nil {
		return nil, err
	}
	if data.Repository == nil || data.Repository.Item == nil {
		return nil, fmt.Errorf("GitHub sent an empty answer for %s", ref)
	}
	data.Repository.Item.Repository = data.Repository.NameWithOwner
	return data.Repository.Item, nil
}

func (c *Client) FindPullRequest(ctx context.Context, repo ticket.Repo, branch string) (int, error) {
	subject := fmt.Sprintf("branch %s of %s", branch, repo)
	variables := map[string]any{"owner": repo.Owner, "name": repo.Name, "branch": branch}
	var data struct {
		Repository *struct {
			PullRequests struct {
				Nodes []struct {
					Number int    `json:"number"`
					State  string `json:"state"`
				} `json:"nodes"`
			} `json:"pullRequests"`
		} `json:"repository"`
	}
	if err := c.graphql(ctx, subject, branchQuery, variables, &data); err != nil {
		return 0, err
	}
	if data.Repository == nil {
		return 0, fmt.Errorf("GitHub sent an empty answer for %s", subject)
	}
	found := data.Repository.PullRequests.Nodes
	if len(found) == 0 {
		return 0, fmt.Errorf("no pull request for %s: %w", subject, ErrNotFound)
	}
	for _, pr := range found {
		if pr.State == "OPEN" {
			return pr.Number, nil
		}
	}
	return found[0].Number, nil
}

func (c *Client) graphql(ctx context.Context, subject, query string, variables map[string]any, into any) error {
	payload, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "specto")

	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach GitHub: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("cannot read GitHub's answer: %w", err)
	}

	var parsed response
	parseErr := json.Unmarshal(body, &parsed)

	if res.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("%w: check GITHUB_TOKEN or sign in again with gh auth login", ErrUnauthorized)
	}
	if res.StatusCode != http.StatusOK {
		if parseErr == nil && parsed.Message != "" {
			return fmt.Errorf("GitHub answered %s: %s", res.Status, parsed.Message)
		}
		return fmt.Errorf("GitHub answered %s", res.Status)
	}
	if parseErr != nil {
		return fmt.Errorf("GitHub sent an answer that is not JSON: %w", parseErr)
	}
	if len(parsed.Errors) > 0 {
		var messages []string
		for _, e := range parsed.Errors {
			if e.Type == "NOT_FOUND" {
				return fmt.Errorf("%s: %w, or your token cannot see it", subject, ErrNotFound)
			}
			messages = append(messages, e.Message)
		}
		return fmt.Errorf("GitHub refused the request for %s: %s", subject, strings.Join(messages, "; "))
	}
	if len(parsed.Data) == 0 || string(parsed.Data) == "null" {
		return fmt.Errorf("GitHub sent an empty answer for %s", subject)
	}
	if err := json.Unmarshal(parsed.Data, into); err != nil {
		return fmt.Errorf("GitHub sent an unexpected answer for %s: %w", subject, err)
	}
	return nil
}
