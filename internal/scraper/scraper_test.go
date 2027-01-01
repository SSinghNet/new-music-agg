package scraper

import (
	"bytes"
	"log"
	"net/http"
	"strings"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func TestVisitLogsFetchErrors(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)

	replaceTransport(t, map[string]roundTripFunc{bandcampHost: func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/blocked" {
			return respond(http.StatusForbidden, "text/html", "")(req)
		}
		return htmlPage("")(req)
	}})
	site := NewSite(models.SourceBandcamp)

	site.visit(newHTMLCollector(site), "https://"+bandcampHost+"/ok")
	if logs.Len() != 0 {
		t.Errorf("successful fetch logged %q", logs.String())
	}
	site.visit(newHTMLCollector(site), "https://"+bandcampHost+"/blocked")
	if want := "Bandcamp: fetch https://" + bandcampHost + "/blocked: unexpected status Forbidden"; !strings.Contains(logs.String(), want) {
		t.Errorf("got log %q, want %q", logs.String(), want)
	}
}
