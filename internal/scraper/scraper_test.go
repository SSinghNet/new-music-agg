package scraper

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gocolly/colly"
)

func TestVisitLogsFetchErrors(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/blocked" {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer server.Close()

	visit(colly.NewCollector(), "site", server.URL+"/ok")
	if logs.Len() != 0 {
		t.Errorf("successful fetch logged %q", logs.String())
	}
	visit(colly.NewCollector(), "site", server.URL+"/blocked")
	if want := "site: fetch " + server.URL + "/blocked: Forbidden"; !strings.Contains(logs.String(), want) {
		t.Errorf("got log %q, want %q", logs.String(), want)
	}
}
