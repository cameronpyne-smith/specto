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
	maxCommentPages  = 1000
)

const details = `
        ... @include(if: $details) {
          number title url state %s createdAt bodyHTML
          author { login }
          labels(first: 100) { nodes { name color } }
          assignees(first: 100) { nodes { login } }
          milestone { title }
        }
        comments(first: 100, after: $after) {
          pageInfo { hasNextPage endCursor }
          nodes { url createdAt bodyHTML isMinimized minimizedReason author { login } }
        }`

var query = fmt.Sprintf(`query($owner: String!, $name: String!, $number: Int!, $after: String, $details: Boolean!) {
  repository(owner: $owner, name: $name) {
    nameWithOwner
    issueOrPullRequest(number: $number) {
      __typename
      ... on Issue {%s
      }
      ... on PullRequest {%s
      }
    }
  }
}`, fmt.Sprintf(details, "stateReason"), fmt.Sprintf(details, "isDraft"))

type Client struct {
	HTTP     *http.Client
	Endpoint string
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
	Login string `json:"login"`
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
	Comments struct {
		PageInfo struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes []struct {
			URL             string    `json:"url"`
			CreatedAt       time.Time `json:"createdAt"`
			BodyHTML        string    `json:"bodyHTML"`
			IsMinimized     bool      `json:"isMinimized"`
			MinimizedReason string    `json:"minimizedReason"`
			Author          *actor    `json:"author"`
		} `json:"nodes"`
	} `json:"comments"`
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
	first, err := c.page(ctx, ref, "")
	if err != nil {
		return ticket.Ticket{}, err
	}
	result, err := convert(ref, first)
	if err != nil {
		return ticket.Ticket{}, fmt.Errorf("GitHub sent an unexpected answer for %s: %w", ref, err)
	}
	current := first
	for pages := 1; current.Comments.PageInfo.HasNextPage; pages++ {
		cursor := current.Comments.PageInfo.EndCursor
		if cursor == "" || pages >= maxCommentPages {
			return ticket.Ticket{}, fmt.Errorf("GitHub sent an unexpected answer for %s: comment pages do not end", ref)
		}
		next, err := c.page(ctx, ref, cursor)
		if err != nil {
			return ticket.Ticket{}, err
		}
		if next.Comments.PageInfo.HasNextPage && next.Comments.PageInfo.EndCursor == cursor {
			return ticket.Ticket{}, fmt.Errorf("GitHub sent an unexpected answer for %s: comment pages do not end", ref)
		}
		result.Comments = append(result.Comments, comments(next)...)
		current = next
	}
	return result, nil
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

func convert(ref ticket.Ref, n *node) (ticket.Ticket, error) {
	if repo, err := ticket.ParseRepo(n.Repository); err == nil {
		ref.Repo = repo
	}
	result := ticket.Ticket{
		Ref:       ref,
		Title:     n.Title,
		URL:       n.URL,
		Author:    login(n.Author),
		CreatedAt: n.CreatedAt,
		BodyHTML:  n.BodyHTML,
		Comments:  comments(n),
	}
	switch n.Typename {
	case "Issue":
		result.Kind = ticket.Issue
		switch {
		case n.State == "OPEN":
			result.State = ticket.Open
		case n.State == "CLOSED" && (n.StateReason == "NOT_PLANNED" || n.StateReason == "DUPLICATE"):
			result.State = ticket.NotPlanned
		case n.State == "CLOSED":
			result.State = ticket.Completed
		default:
			return ticket.Ticket{}, fmt.Errorf("issue state %q", n.State)
		}
	case "PullRequest":
		result.Kind = ticket.PullRequest
		switch {
		case n.State == "MERGED":
			result.State = ticket.Merged
		case n.State == "CLOSED":
			result.State = ticket.Closed
		case n.State == "OPEN" && n.IsDraft:
			result.State = ticket.Draft
		case n.State == "OPEN":
			result.State = ticket.Open
		default:
			return ticket.Ticket{}, fmt.Errorf("pull request state %q", n.State)
		}
	default:
		return ticket.Ticket{}, fmt.Errorf("type %q", n.Typename)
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
	return result, nil
}

func comments(n *node) []ticket.Comment {
	var result []ticket.Comment
	for _, c := range n.Comments.Nodes {
		result = append(result, ticket.Comment{
			Author:       login(c.Author),
			CreatedAt:    c.CreatedAt,
			URL:          c.URL,
			BodyHTML:     c.BodyHTML,
			Hidden:       c.IsMinimized,
			HiddenReason: c.MinimizedReason,
		})
	}
	return result
}

func login(a *actor) string {
	if a == nil {
		return "ghost"
	}
	return a.Login
}
