package scraper

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVisitLogsFetchErrors(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/blocked" {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer server.Close()

	NewSite("site").visit(newHTMLCollector(), server.URL+"/ok")
	if logs.Len() != 0 {
		t.Errorf("successful fetch logged %q", logs.String())
	}
	NewSite("site").visit(newHTMLCollector(), server.URL+"/blocked")
	if want := "site: fetch " + server.URL + "/blocked: unexpected status 403 Forbidden"; !strings.Contains(logs.String(), want) {
		t.Errorf("got log %q, want %q", logs.String(), want)
	}
}
