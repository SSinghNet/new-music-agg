package scraper

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"strings"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &logs
}

func TestSkippedEntriesAreLogged(t *testing.T) {
	pitchforkEntry := func(title, artist string) roundTripFunc {
		return htmlPage(`<div class="summary-item"><h3 class="summary-item__hed">` + title + `</h3><div class="summary-item__sub-hed">` + artist +
			`</div><time class="summary-item__publish-date">December 5, 2026</time></div>`)
	}
	stereogumEntry := func(title string) roundTripFunc {
		return htmlPage(`<div class="PostCard_stackedWrapper__x"><h3 class="PostCard_title__x">` + title + `</h3></div>`)
	}
	pitchfork := func() []*models.Release { return GetAlbums(NewSite(models.SourcePitchfork), 1) }
	stereogum := func() []*models.Release { return GetAlbumsPremature(NewSite(models.SourceStereogum), 1) }
	npr := func(description string) func() []*models.Release {
		return func() []*models.Release { return parseNPRDescription(description) }
	}

	tests := []struct {
		name, host string
		page       roundTripFunc
		scrape     func() []*models.Release
		want       string
	}{
		{"Pitchfork page without any artist", pitchforkHost, pitchforkEntry("Beirut City Pop", ""), pitchfork, "none of its 1 albums has an artist"},
		{"Pitchfork without a title", pitchforkHost, pitchforkEntry("", "Artist"), pitchfork, "skipped entry without a title"},
		{"Stereogum without a title", stereogumHost, stereogumEntry("Premature Evaluation: Artist"), stereogum, "skipped entry without a title"},
		{"Stereogum without an artist", stereogumHost, stereogumEntry("Premature Evaluation: <em>Title</em>"), stereogum, `skipped "Title" without an artist`},
		{"NPR without a separator", "", nil, npr("- Artist 'Title'"), "unexpected album format"},
		{"NPR without a title", "", nil, npr("- Artist, ''"), "skipped entry"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			replaceTransport(t, map[string]roundTripFunc{tt.host: tt.page})
			logs := captureLogs(t)
			if releases := tt.scrape(); len(releases) != 0 || !strings.Contains(logs.String(), tt.want) {
				t.Errorf("got %d releases and logged %q, want %q", len(releases), logs, tt.want)
			}
		})
	}
}

func TestResponsesAreLimitedInSize(t *testing.T) {
	replaceTransport(t, map[string]roundTripFunc{nprHost: func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(endless{}), Request: req}, nil
	}})
	resp, err := NewSite(models.SourceNPR).get(nprFeedURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if n, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 2*maxResponseBytes)); err == nil || n != maxResponseBytes {
		t.Errorf("read %d bytes, err = %v", n, err)
	}
}

type endless struct{}

func (endless) Read(p []byte) (int, error) { return len(p), nil }
