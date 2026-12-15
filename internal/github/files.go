package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

const (
	filesPerPage = 100
	maxFilePages = 30
)

const viewedQuery = `query($owner: String!, $name: String!, $number: Int!, $after: String) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      files(first: 100, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes { path viewerViewedState }
      }
    }
  }
}`

func (c *Client) restBase() string {
	if c.REST != "" {
		return strings.TrimSuffix(c.REST, "/")
	}
	return strings.TrimSuffix(c.Endpoint, "/graphql")
}

func (c *Client) Files(ctx context.Context, ref ticket.Ref) ([]ticket.File, error) {
	var files []ticket.File
	for page := 1; page <= maxFilePages; page++ {
		found, err := c.filePage(ctx, ref, page)
		if err != nil {
			return nil, err
		}
		files = append(files, found...)
		if len(found) < filesPerPage {
			break
		}
	}
	viewed, err := c.viewed(ctx, ref)
	if err != nil {
		return nil, err
	}
	for i := range files {
		files[i].Viewed = viewed[files[i].Path]
	}
	return files, nil
}

func (c *Client) filePage(ctx context.Context, ref ticket.Ref, page int) ([]ticket.File, error) {
	subject := "the files of " + ref.String()
	address := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/files?per_page=%d&page=%d",
		c.restBase(), url.PathEscape(ref.Repo.Owner), url.PathEscape(ref.Repo.Name), ref.Number, filesPerPage, page)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "specto")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach GitHub: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("cannot read GitHub's answer: %w", err)
	}
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, fmt.Errorf("%w: check GITHUB_TOKEN or sign in again with gh auth login", ErrUnauthorized)
	case http.StatusNotFound:
		return nil, fmt.Errorf("%s: %w, or your token cannot see them", subject, ErrNotFound)
	default:
		var failure struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &failure) == nil && failure.Message != "" {
			return nil, fmt.Errorf("GitHub answered %s for %s: %s", res.Status, subject, failure.Message)
		}
		return nil, fmt.Errorf("GitHub answered %s for %s", res.Status, subject)
	}
	var raw []struct {
		Filename         string `json:"filename"`
		PreviousFilename string `json:"previous_filename"`
		Status           string `json:"status"`
		Additions        int    `json:"additions"`
		Deletions        int    `json:"deletions"`
		Patch            string `json:"patch"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("GitHub sent an unexpected answer for %s: %w", subject, err)
	}
	files := make([]ticket.File, len(raw))
	for i, f := range raw {
		files[i] = ticket.File{Path: f.Filename, Previous: f.PreviousFilename, Additions: f.Additions, Deletions: f.Deletions, Patch: f.Patch}
		switch f.Status {
		case "added":
			files[i].Status = ticket.FileAdded
		case "removed":
			files[i].Status = ticket.FileRemoved
		case "renamed":
			files[i].Status = ticket.FileRenamed
		case "copied":
			files[i].Status = ticket.FileCopied
		}
	}
	return files, nil
}

func (c *Client) viewed(ctx context.Context, ref ticket.Ref) (map[string]bool, error) {
	subject := "the files of " + ref.String()
	viewed := map[string]bool{}
	after := ""
	for page := 0; page < maxFilePages; page++ {
		variables := map[string]any{"owner": ref.Repo.Owner, "name": ref.Repo.Name, "number": ref.Number, "after": nil}
		if after != "" {
			variables["after"] = after
		}
		var data struct {
			Repository *struct {
				PullRequest *struct {
					Files struct {
						PageInfo pageInfo `json:"pageInfo"`
						Nodes    []struct {
							Path   string `json:"path"`
							Viewed string `json:"viewerViewedState"`
						} `json:"nodes"`
					} `json:"files"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := c.graphql(ctx, subject, viewedQuery, variables, &data); err != nil {
			return nil, err
		}
		if data.Repository == nil || data.Repository.PullRequest == nil {
			return nil, fmt.Errorf("GitHub sent an empty answer for %s", subject)
		}
		files := data.Repository.PullRequest.Files
		for _, f := range files.Nodes {
			if f.Viewed == "VIEWED" {
				viewed[f.Path] = true
			}
		}
		if !files.PageInfo.HasNextPage {
			return viewed, nil
		}
		if files.PageInfo.EndCursor == "" || files.PageInfo.EndCursor == after {
			return nil, errors.New("GitHub sent an unexpected answer for " + subject + ": file pages do not end")
		}
		after = files.PageInfo.EndCursor
	}
	return viewed, nil
}
