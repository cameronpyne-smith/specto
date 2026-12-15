package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

type request struct {
	Method        string
	Authorization string
	ContentType   string
	UserAgent     string
	Query         string
	Variables     map[string]any
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func serve(t *testing.T, respond func(n int, r request) (int, string)) (*Client, *[]request) {
	t.Helper()
	var requests []request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Errorf("request body is not JSON: %v", err)
		}
		req := request{
			Method:        r.Method,
			Authorization: r.Header.Get("Authorization"),
			ContentType:   r.Header.Get("Content-Type"),
			UserAgent:     r.Header.Get("User-Agent"),
			Query:         payload.Query,
			Variables:     payload.Variables,
		}
		requests = append(requests, req)
		status, response := respond(len(requests), req)
		w.WriteHeader(status)
		io.WriteString(w, response)
	}))
	t.Cleanup(server.Close)
	client := New("secret-token")
	client.Endpoint = server.URL
	return client, &requests
}

func always(status int, response string) func(int, request) (int, string) {
	return func(int, request) (int, string) { return status, response }
}

func ref(number int) ticket.Ref {
	return ticket.Ref{Repo: ticket.Repo{Owner: "example", Name: "lighthouse"}, Number: number}
}

func at(s string) time.Time {
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return parsed
}

func TestFetchIssue(t *testing.T) {
	client, _ := serve(t, always(200, fixture(t, "issue.json")))
	got, err := client.Fetch(context.Background(), ref(12))
	if err != nil {
		t.Fatal(err)
	}
	want := ticket.Ticket{
		Ref:       ref(12),
		Kind:      ticket.Issue,
		Title:     "Lighthouse lamp flickers at dusk",
		URL:       "https://github.com/example/lighthouse/issues/12",
		State:     ticket.Open,
		Author:    "keeper",
		CreatedAt: at("2026-03-04T09:15:00Z"),
		Labels: []ticket.Label{
			{Name: "bug", Color: "d73a4a"},
			{Name: "needs triage", Color: "ededed"},
		},
		Assignees: []string{"keeper", "mate"},
		Milestone: "Spring refit",
		BodyHTML:  `<p dir="auto">The lamp <strong>flickers</strong> for a minute at dusk.</p>`,
		Timeline: ticket.CommentEntries([]ticket.Comment{
			{
				Author:    "mate",
				CreatedAt: at("2026-03-04T10:00:00Z"),
				URL:       "https://github.com/example/lighthouse/issues/12#issuecomment-1",
				BodyHTML:  `<p dir="auto">Seen it too.</p>`,
			},
			{
				Author:       "ghost",
				CreatedAt:    at("2026-03-05T08:30:00Z"),
				URL:          "https://github.com/example/lighthouse/issues/12#issuecomment-2",
				BodyHTML:     `<p dir="auto">Buy cheap lamps here</p>`,
				Hidden:       true,
				HiddenReason: "spam",
			},
		}...),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
}

func TestFetchPullRequest(t *testing.T) {
	client, _ := serve(t, always(200, fixture(t, "pull_request.json")))
	got, err := client.Fetch(context.Background(), ref(13))
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != ticket.PullRequest || got.State != ticket.Draft || got.Title != "Replace the lamp relay" {
		t.Errorf("got %+v", got)
	}
	if got.Milestone != "" || len(got.Labels) != 0 || len(got.Assignees) != 0 || len(got.Comments()) != 0 {
		t.Errorf("expected no milestone, labels, assignees or comments: %+v", got)
	}
}

func TestFetchStates(t *testing.T) {
	cases := []struct {
		fields string
		want   ticket.State
	}{
		{`"__typename":"Issue","state":"OPEN","stateReason":null`, ticket.Open},
		{`"__typename":"Issue","state":"OPEN","stateReason":"REOPENED"`, ticket.Open},
		{`"__typename":"Issue","state":"CLOSED","stateReason":"COMPLETED"`, ticket.Completed},
		{`"__typename":"Issue","state":"CLOSED","stateReason":null`, ticket.Completed},
		{`"__typename":"Issue","state":"CLOSED","stateReason":"NOT_PLANNED"`, ticket.NotPlanned},
		{`"__typename":"Issue","state":"CLOSED","stateReason":"DUPLICATE"`, ticket.NotPlanned},
		{`"__typename":"PullRequest","state":"OPEN","isDraft":false`, ticket.Open},
		{`"__typename":"PullRequest","state":"OPEN","isDraft":true`, ticket.Draft},
		{`"__typename":"PullRequest","state":"CLOSED","isDraft":false`, ticket.Closed},
		{`"__typename":"PullRequest","state":"CLOSED","isDraft":true`, ticket.Closed},
		{`"__typename":"PullRequest","state":"MERGED","isDraft":false`, ticket.Merged},
	}
	for _, c := range cases {
		response := fmt.Sprintf(`{"data":{"repository":{"issueOrPullRequest":{%s,
			"number":1,"title":"t","url":"u","createdAt":"2026-01-01T00:00:00Z","bodyHTML":"",
			"author":{"login":"a"},"labels":{"nodes":[]},"assignees":{"nodes":[]},"milestone":null,
			"comments":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[]}}}}}`, c.fields)
		client, _ := serve(t, always(200, response))
		got, err := client.Fetch(context.Background(), ref(1))
		if err != nil {
			t.Errorf("%s: %v", c.fields, err)
			continue
		}
		if got.State != c.want {
			t.Errorf("%s: state %v, want %v", c.fields, got.State, c.want)
		}
	}
}

func TestFetchRejectsUnknownShapes(t *testing.T) {
	for _, fields := range []string{
		`"__typename":"Issue","state":"ARCHIVED"`,
		`"__typename":"PullRequest","state":"ARCHIVED"`,
		`"__typename":"Discussion","state":"OPEN"`,
	} {
		response := fmt.Sprintf(`{"data":{"repository":{"issueOrPullRequest":{%s,
			"number":1,"title":"t","url":"u","createdAt":"2026-01-01T00:00:00Z","bodyHTML":"",
			"comments":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[]}}}}}`, fields)
		client, _ := serve(t, always(200, response))
		if got, err := client.Fetch(context.Background(), ref(1)); err == nil {
			t.Errorf("%s: got %+v, expected an error", fields, got)
		}
	}
}

func TestFetchRequest(t *testing.T) {
	client, requests := serve(t, always(200, fixture(t, "issue.json")))
	if _, err := client.Fetch(context.Background(), ref(12)); err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 1 {
		t.Fatalf("made %d requests, want 1", len(*requests))
	}
	got := (*requests)[0]
	if got.Method != "POST" {
		t.Errorf("method %q", got.Method)
	}
	if got.Authorization != "bearer secret-token" {
		t.Errorf("Authorization %q", got.Authorization)
	}
	if got.ContentType != "application/json" {
		t.Errorf("Content-Type %q", got.ContentType)
	}
	if got.UserAgent != "specto" {
		t.Errorf("User-Agent %q", got.UserAgent)
	}
	if !strings.Contains(got.Query, "issueOrPullRequest") || !strings.Contains(got.Query, "bodyHTML") {
		t.Errorf("query %q", got.Query)
	}
	want := map[string]any{
		"owner": "example", "name": "lighthouse", "number": float64(12),
		"after": nil, "details": true,
	}
	if !reflect.DeepEqual(got.Variables, want) {
		t.Errorf("variables %v, want %v", got.Variables, want)
	}
}

func TestFetchFollowsCommentPages(t *testing.T) {
	client, requests := serve(t, func(n int, r request) (int, string) {
		if r.Variables["after"] == nil {
			return 200, fixture(t, "paged_1.json")
		}
		return 200, fixture(t, "paged_2.json")
	})
	got, err := client.Fetch(context.Background(), ref(14))
	if err != nil {
		t.Fatal(err)
	}
	var bodies []string
	for _, comment := range got.Comments() {
		bodies = append(bodies, comment.BodyHTML)
	}
	if want := []string{"<p>one</p>", "<p>two</p>", "<p>three</p>"}; !reflect.DeepEqual(bodies, want) {
		t.Errorf("comments %v, want %v", bodies, want)
	}
	if got.Title != "Long discussion" || got.State != ticket.Completed {
		t.Errorf("details lost: %+v", got)
	}
	if len(*requests) != 2 {
		t.Fatalf("made %d requests, want 2", len(*requests))
	}
	second := (*requests)[1].Variables
	if second["after"] != "CURSOR-1" || second["details"] != false {
		t.Errorf("second request variables %v", second)
	}
}

func TestFetchStopsWhenNextPageHasNoCursor(t *testing.T) {
	response := strings.Replace(fixture(t, "paged_1.json"), `"CURSOR-1"`, `null`, 1)
	client, requests := serve(t, always(200, response))
	if _, err := client.Fetch(context.Background(), ref(14)); err == nil {
		t.Error("expected an error")
	}
	if len(*requests) != 1 {
		t.Errorf("made %d requests, want 1", len(*requests))
	}
}

func TestFetchStopsWhenCursorRepeats(t *testing.T) {
	client, requests := serve(t, always(200, fixture(t, "paged_1.json")))
	if _, err := client.Fetch(context.Background(), ref(14)); err == nil {
		t.Error("expected an error")
	}
	if len(*requests) != 2 {
		t.Errorf("made %d requests, want 2", len(*requests))
	}
}

func TestFetchNotFound(t *testing.T) {
	client, _ := serve(t, always(200, fixture(t, "not_found.json")))
	_, err := client.Fetch(context.Background(), ref(99))
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error %v, want ErrNotFound", err)
	}
	if !strings.Contains(err.Error(), "example/lighthouse#99") {
		t.Errorf("error %q does not name the ticket", err)
	}
}

func TestFetchMissingRepository(t *testing.T) {
	client, _ := serve(t, always(200, `{"data":{"repository":null},"errors":[{"type":"NOT_FOUND","path":["repository"],"message":"Could not resolve to a Repository with the name 'example/lighthouse'."}]}`))
	if _, err := client.Fetch(context.Background(), ref(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error %v, want ErrNotFound", err)
	}
}

func TestFetchUnauthorized(t *testing.T) {
	client, _ := serve(t, always(401, `{"message":"Bad credentials","status":"401"}`))
	_, err := client.Fetch(context.Background(), ref(1))
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("error %v, want ErrUnauthorized", err)
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Errorf("error leaks the token: %q", err)
	}
}

func TestFetchReportsGitHubErrors(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		response string
		want     string
	}{
		{"graphql error", 200, `{"data":null,"errors":[{"type":"FORBIDDEN","message":"Resource protected by organization SAML enforcement."}]}`, "SAML enforcement"},
		{"rate limit", 403, `{"message":"API rate limit exceeded"}`, "API rate limit exceeded"},
		{"gateway error", 502, `<html>Bad Gateway</html>`, "502"},
		{"not JSON", 200, `<html>hello</html>`, "GitHub"},
		{"empty data", 200, `{"data":{"repository":{"issueOrPullRequest":null}}}`, "GitHub"},
	}
	for _, c := range cases {
		client, _ := serve(t, always(c.status, c.response))
		_, err := client.Fetch(context.Background(), ref(1))
		if err == nil {
			t.Errorf("%s: expected an error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q does not mention %q", c.name, err, c.want)
		}
		if strings.Contains(err.Error(), "<html>") {
			t.Errorf("%s: error %q includes the raw page", c.name, err)
		}
	}
}

func TestFetchHonoursCancellation(t *testing.T) {
	client, _ := serve(t, always(200, fixture(t, "issue.json")))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Fetch(ctx, ref(12)); !errors.Is(err, context.Canceled) {
		t.Errorf("error %v, want context.Canceled", err)
	}
}

func TestFetchRecordedIssue(t *testing.T) {
	client, _ := serve(t, always(200, fixture(t, "recorded_issue.json")))
	got, err := client.Fetch(context.Background(), ticket.Ref{Repo: ticket.Repo{Owner: "cameronpyne-smith", Name: "specto"}, Number: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Rendering test ticket (kitchen sink)" || got.Kind != ticket.Issue || got.State != ticket.Open {
		t.Errorf("got %q kind %v state %v", got.Title, got.Kind, got.State)
	}
	if len(got.Comments()) != 2 || !strings.Contains(got.BodyHTML, "markdown-alert-note") {
		t.Errorf("got %d comments and a body of %d bytes", len(got.Comments()), len(got.BodyHTML))
	}
}

func TestFetchUsesGitHubsSpellingOfTheRepository(t *testing.T) {
	answer := strings.Replace(fixture(t, "issue.json"), `"repository": {`, `"repository": { "nameWithOwner": "Example/LightHouse",`, 1)
	client, _ := serve(t, always(200, answer))
	got, err := client.Fetch(context.Background(), ref(12))
	if err != nil {
		t.Fatal(err)
	}
	if want := (ticket.Repo{Owner: "Example", Name: "LightHouse"}); got.Ref.Repo != want || got.Ref.Number != 12 {
		t.Errorf("ref %v, want %v#12", got.Ref, want)
	}
}

func TestFindPullRequest(t *testing.T) {
	repo := ticket.Repo{Owner: "example", Name: "lighthouse"}
	found := func(nodes string) string {
		return `{"data":{"repository":{"pullRequests":{"nodes":[` + nodes + `]}}}}`
	}

	client, requests := serve(t, always(200, found(`{"number":9,"state":"MERGED"},{"number":7,"state":"OPEN"},{"number":3,"state":"CLOSED"}`)))
	number, err := client.FindPullRequest(context.Background(), repo, "feature/lamp")
	if err != nil || number != 7 {
		t.Fatalf("with an open one: %d, %v", number, err)
	}
	sent := (*requests)[0]
	if sent.Variables["owner"] != "example" || sent.Variables["name"] != "lighthouse" || sent.Variables["branch"] != "feature/lamp" {
		t.Errorf("variables %v", sent.Variables)
	}
	if !strings.Contains(sent.Query, "headRefName: $branch") {
		t.Errorf("query does not filter by branch:\n%s", sent.Query)
	}

	client, _ = serve(t, always(200, found(`{"number":9,"state":"MERGED"},{"number":3,"state":"CLOSED"}`)))
	if number, err := client.FindPullRequest(context.Background(), repo, "feature/lamp"); err != nil || number != 9 {
		t.Errorf("without an open one: %d, %v", number, err)
	}

	client, _ = serve(t, always(200, found("")))
	_, err = client.FindPullRequest(context.Background(), repo, "feature/lamp")
	if !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "no pull request for branch feature/lamp of example/lighthouse") {
		t.Errorf("with none: %v", err)
	}
}
