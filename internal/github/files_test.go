package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

func serveFiles(t *testing.T, pages map[string]string, viewed string) (*Client, *[]string) {
	t.Helper()
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.RequestURI())
		if r.Header.Get("Authorization") != "bearer secret-token" || r.Header.Get("User-Agent") != "specto" {
			t.Errorf("headers %v", r.Header)
		}
		if r.Method == http.MethodPost {
			io.WriteString(w, viewed)
			return
		}
		body, ok := pages[r.URL.Query().Get("page")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"message":"Not Found"}`)
			return
		}
		io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	client := New("secret-token")
	client.Endpoint = server.URL + "/graphql"
	return client, &paths
}

const noneViewed = `{"data":{"repository":{"pullRequest":{"files":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[]}}}}}`

func TestFilesRecorded(t *testing.T) {
	viewed := `{"data":{"repository":{"pullRequest":{"files":{"pageInfo":{"hasNextPage":false,"endCursor":"x"},"nodes":[
		{"path":"internal/demo/testdata/sample/signal.go","viewerViewedState":"VIEWED"},
		{"path":"internal/demo/testdata/sample/lamp.go","viewerViewedState":"DISMISSED"}]}}}}}`
	client, paths := serveFiles(t, map[string]string{"1": fixture(t, "recorded_files.json")}, viewed)
	files, err := client.Files(context.Background(), ticket.Ref{Repo: ticket.Repo{Owner: "cameronpyne-smith", Name: "specto"}, Number: 2})
	if err != nil {
		t.Fatal(err)
	}
	if want := "GET /repos/cameronpyne-smith/specto/pulls/2/files?per_page=100&page=1"; (*paths)[0] != want {
		t.Errorf("first request %q, want %q", (*paths)[0], want)
	}
	if len(files) != 6 {
		t.Fatalf("%d files", len(files))
	}
	byName := map[string]ticket.File{}
	for _, f := range files {
		byName[f.Path[strings.LastIndex(f.Path, "/")+1:]] = f
	}
	lamp := byName["lamp.go"]
	if lamp.Status != ticket.FileModified || lamp.Additions != 14 || lamp.Deletions != 10 || !strings.HasPrefix(lamp.Patch, "@@ -8,17 +8,21 @@ import (") || lamp.Viewed {
		t.Errorf("lamp.go %+v", lamp)
	}
	if f := byName["watch.go"]; f.Status != ticket.FileRenamed || !strings.HasSuffix(f.Previous, "/keeper.go") {
		t.Errorf("watch.go %+v", f)
	}
	if f := byName["old_log.md"]; f.Status != ticket.FileRemoved || f.Deletions != 6 {
		t.Errorf("old_log.md %+v", f)
	}
	if f := byName["signal.go"]; f.Status != ticket.FileAdded || !f.Viewed {
		t.Errorf("signal.go %+v", f)
	}
}

func TestFilesFollowsPages(t *testing.T) {
	page := func(from, count int) string {
		var items []string
		for i := range count {
			items = append(items, fmt.Sprintf(`{"filename":"f%d.go","status":"modified","additions":1,"deletions":0}`, from+i))
		}
		return "[" + strings.Join(items, ",") + "]"
	}
	client, paths := serveFiles(t, map[string]string{"1": page(0, 100), "2": page(100, 100), "3": page(200, 7)}, noneViewed)
	files, err := client.Files(context.Background(), ref(5))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 207 || files[206].Path != "f206.go" || files[0].Patch != "" {
		t.Errorf("%d files, last %+v", len(files), files[len(files)-1])
	}
	if len(*paths) != 4 {
		t.Errorf("requests %v", *paths)
	}
}

func TestFilesFailures(t *testing.T) {
	client, _ := serveFiles(t, nil, noneViewed)
	_, err := client.Files(context.Background(), ref(5))
	if !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "the files of example/lighthouse#5") {
		t.Errorf("missing pull request: %v", err)
	}
	client, _ = serveFiles(t, map[string]string{"1": `{"not":"a list"}`}, noneViewed)
	if _, err := client.Files(context.Background(), ref(5)); err == nil || !strings.Contains(err.Error(), "unexpected answer") {
		t.Errorf("wrong shape: %v", err)
	}
}
