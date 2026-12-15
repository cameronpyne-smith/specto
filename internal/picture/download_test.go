package picture

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDownload(t *testing.T) {
	var agent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent = r.Header.Get("User-Agent")
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte("picture bytes"))
		case "/moved":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/huge":
			w.Write(bytes.Repeat([]byte{1}, MaxDownload+10))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	for _, path := range []string{"/ok", "/moved"} {
		data, err := Download(context.Background(), server.Client(), server.URL+path)
		if err != nil || string(data) != "picture bytes" {
			t.Errorf("%s: %q, %v", path, data, err)
		}
	}
	if agent != "specto" {
		t.Errorf("User-Agent %q", agent)
	}
	if _, err := Download(context.Background(), server.Client(), server.URL+"/missing"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("missing image: %v", err)
	}
	if _, err := Download(context.Background(), server.Client(), server.URL+"/huge"); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("huge image: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Download(cancelled, server.Client(), server.URL+"/ok"); err == nil {
		t.Error("cancelled download succeeded")
	}
}
