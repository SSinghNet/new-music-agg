package scraper

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/events"
	"github.com/SSinghNet/new-music-agg/internal/models"
)

const (
	bandcampHost   = "daily.bandcamp.com"
	needleDropHost = "theneedledrop.com"
	nprHost        = "feeds.npr.org"
	pitchforkHost  = "pitchfork.com"
	stereogumHost  = "stereogum.com"
	xxlHost        = "www.xxlmag.com"
)

var allSources = []models.SourceName{
	models.SourceBandcamp, models.SourceNeedleDrop, models.SourceNPR,
	models.SourcePitchfork, models.SourceStereogum, models.SourceXXL,
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func respond(status int, contentType, body string) roundTripFunc {
	return func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			Status:     http.StatusText(status),
			StatusCode: status,
			Header:     http.Header{"Content-Type": {contentType}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	}
}

func htmlPage(body string) roundTripFunc {
	return respond(http.StatusOK, "text/html; charset=utf-8", body)
}

func xxlListing(title string) roundTripFunc {
	return respond(http.StatusOK, "application/json", `{"widgets":{"carbonwidget/taxonomy-1":{"dataDetails":{"1":{"data":{"mainData":{
		"postDateGmt":"2026-12-04 15:00:00 +0000","title":"`+title+`","url":"//www.xxlmag.com/article/"}}}}}}}`)
}

func stereogumCard(artist string) string {
	return `<div class="PostCard_stackedWrapper__x"><a class="PostCard_titleLink__x" href="/article"></a><h3 class="PostCard_title__x">` +
		artist + ` <em>Title</em></h3><div class="PostCard_dateWrapper__x"><span>May 19, 2026</span></div></div>`
}

func needleDropItem(title, pubDate, link string, categories ...string) string {
	item := `<item><title><![CDATA[` + title + `]]></title><link>` + link + `</link><pubDate>` + pubDate + `</pubDate>`
	for _, category := range categories {
		item += `<category><![CDATA[` + category + `]]></category>`
	}
	return item + `</item>`
}

func needleDropFeed(items ...string) roundTripFunc {
	return respond(http.StatusOK, "application/rss+xml", `<rss version="2.0"><channel>`+strings.Join(items, "")+`</channel></rss>`)
}

func needleDropListing(more bool, hrefs ...string) roundTripFunc {
	page := `<html><head>`
	if more {
		page += `<link rel="next" href="https://theneedledrop.com/album-reviews/page/2/">`
	}
	page += `</head><body><div class="tnd_card tnd_list" hidden></div><div class="tnd_card tnd_list">`
	for _, href := range hrefs {
		page += `<a class="tnd_row" href="` + href + `"><span class="tnd_row__title">Artist - Title</span></a>`
	}
	return htmlPage(page + `</div><section class="tnd_featured"><a class="tnd_row" href="/album-reviews/featured/"></a></section></body></html>`)
}

func needleDropReviewPage(title, published string, tags ...string) roundTripFunc {
	page := `<html><head><title>Other</title><meta property="og:title" content="` + title + `"><meta property="article:published_time" content="` + published + `">`
	for _, tag := range tags {
		page += `<meta property="article:tag" content="` + tag + `">`
	}
	return htmlPage(page + `</head><body></body></html>`)
}

func workingSites() map[string]roundTripFunc {
	return map[string]roundTripFunc{
		bandcampHost: htmlPage(`<div class="list-article aotd"><a href="/a"></a><div class="title-wrapper">Artist, "Title"</div>
			<div class="article-info-text">Reviewer · December 4, 2026</div></div>`),
		needleDropHost: func(req *http.Request) (*http.Response, error) {
			if req.URL.String() == needleDropFeedURL {
				return needleDropFeed(needleDropItem("Artist - Title", "Fri, 20 Nov 2026 15:05:27 GMT", "https://theneedledrop.com/a/", "Album Reviews"))(req)
			}
			return needleDropListing(false, "/a/")(req)
		},
		nprHost: respond(http.StatusOK, "text/xml", `<rss><channel><item><title>New Music Friday</title><link>https://npr.org/a</link>
			<pubDate>Fri, 04 Dec 2026 10:00:00 -0500</pubDate><description>- Artist, 'Title'</description></item></channel></rss>`),
		pitchforkHost: htmlPage(`<div class="summary-item"><a class="summary-item__hed-link" href="/a"><h3 class="summary-item__hed">Title</h3></a>
			<div class="summary-item__sub-hed">Artist</div><time class="summary-item__publish-date">December 4, 2026</time></div>`),
		stereogumHost: htmlPage(stereogumCard("Artist")),
		xxlHost: func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Path, "/article") {
				return htmlPage(`<h3>Artist's "Title"</h3>`)(req)
			}
			return xxlListing("Best New Hip-Hop Songs")(req)
		},
	}
}

func replaceTransport(t *testing.T, sites map[string]roundTripFunc) {
	t.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		site, ok := sites[req.URL.Host]
		if !ok {
			return nil, errors.New("no fake for " + req.URL.Host)
		}
		return site(req)
	})
	t.Cleanup(func() { http.DefaultTransport = previous })
}

func runOffline(t *testing.T, pages int, replacements map[string]roundTripFunc) (map[models.SourceName]int, map[models.SourceName]events.SourceResult) {
	t.Helper()
	sites := workingSites()
	maps.Copy(sites, replacements)
	replaceTransport(t, sites)

	releases, results := Run(t.Context(), pages)
	scraped := map[models.SourceName]int{}
	for r := range releases {
		scraped[r.Source]++
	}
	return scraped, resultsBySource(t, results())
}

func resultsBySource(t *testing.T, results []events.SourceResult) map[models.SourceName]events.SourceResult {
	t.Helper()
	bySource := map[models.SourceName]events.SourceResult{}
	var sources []models.SourceName
	for _, r := range results {
		sources = append(sources, r.Source)
		bySource[r.Source] = r
	}
	if !slices.Equal(sources, allSources) {
		t.Fatalf("got sources %q, want %q", sources, allSources)
	}
	return bySource
}

func TestRunReportsNoTroubleWhenEverySiteWorks(t *testing.T) {
	scraped, results := runOffline(t, 1, nil)
	for _, source := range allSources {
		if scraped[source] == 0 {
			t.Errorf("%s: no releases", source)
		}
		if r := results[source]; r.FailedFetches != 0 || r.Error != "" {
			t.Errorf("unexpected trouble: %+v", r)
		}
	}
}

func TestRunReportsTroubleOfOneSite(t *testing.T) {
	unreachable := func(*http.Request) (*http.Response, error) { return nil, errors.New("dial tcp:\nconnection refused") }
	xxlArticle := func(article roundTripFunc) roundTripFunc {
		return func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Path, "/article") {
				return article(req)
			}
			return xxlListing("Best New Hip-Hop Projects")(req)
		}
	}
	stereogumArticle := func(article roundTripFunc) roundTripFunc {
		return func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Path, "/article") {
				return article(req)
			}
			return htmlPage(stereogumCard("One & Two"))(req)
		}
	}
	const unavailable = "unexpected status Service Unavailable"
	badStatus := respond(http.StatusServiceUnavailable, "text/html", "")
	panics := func(*http.Request) (*http.Response, error) { panic("parser broke") }

	tests := []struct {
		name         string
		source       models.SourceName
		host         string
		transport    roundTripFunc
		wantFailed   int64
		wantError    string
		wantReleases int
	}{
		{"Pitchfork unreachable", models.SourcePitchfork, pitchforkHost, unreachable, 2, "dial tcp: connection refused", 0},
		{"Needle Drop unreachable after a retry", models.SourceNeedleDrop, needleDropHost, unreachable, 1, "dial tcp: connection refused", 0},
		{"NPR unreachable", models.SourceNPR, nprHost, unreachable, 1, "dial tcp: connection refused", 0},
		{"Needle Drop undecodable", models.SourceNeedleDrop, needleDropHost, respond(200, "application/rss+xml", "<rss><channel>"), 1, "decode feed", 0},
		{"Needle Drop feed replaced by a page", models.SourceNeedleDrop, needleDropHost, htmlPage("<!DOCTYPE html><html><body><p>gone</p></body></html>"), 0, noReleasesError, 0},
		{"Needle Drop without reviews", models.SourceNeedleDrop, needleDropHost, needleDropFeed(), 0, noReleasesError, 0},
		{"Needle Drop without categories", models.SourceNeedleDrop, needleDropHost, needleDropFeed(needleDropItem("Artist - Title", "Fri, 20 Nov 2026 15:05:27 GMT", "https://theneedledrop.com/a/")), 0, noReleasesError, 0},
		{"Bandcamp status", models.SourceBandcamp, bandcampHost, badStatus, 1, unavailable, 0},
		{"NPR status", models.SourceNPR, nprHost, badStatus, 1, unavailable, 0},
		{"Stereogum status", models.SourceStereogum, stereogumHost, badStatus, 2, unavailable, 0},
		{"XXL status", models.SourceXXL, xxlHost, badStatus, 1, unavailable, 0},
		{"unnamed status", models.SourceBandcamp, bandcampHost, respond(520, "text/html", ""), 1, "unexpected status", 0},
		{"Bandcamp not HTML", models.SourceBandcamp, bandcampHost, respond(200, "application/json", "{}"), 1, "not HTML", 0},
		{"NPR undecodable", models.SourceNPR, nprHost, respond(200, "text/xml", "<rss><channel>"), 1, "decode feed", 0},
		{"XXL undecodable", models.SourceXXL, xxlHost, htmlPage("<html>"), 1, "decode listing", 0},
		{"Bandcamp layout change", models.SourceBandcamp, bandcampHost, htmlPage("<p>new layout</p>"), 0, noReleasesError, 0},
		{"NPR without episodes", models.SourceNPR, nprHost, respond(200, "text/xml", "<rss></rss>"), 0, noReleasesError, 0},
		{"XXL layout change", models.SourceXXL, xxlHost, respond(200, "application/json", `{"widgets":{}}`), 0, noReleasesError, 0},
		{"XXL entries without titles", models.SourceXXL, xxlHost, xxlListing(""), 0, noReleasesError, 0},
		{"XXL entries without links", models.SourceXXL, xxlHost, respond(200, "application/json",
			`{"widgets":{"carbonwidget/taxonomy-1":{"dataDetails":{"1":{"data":{"mainData":{"postDateGmt":"2026-12-04 15:00:00 +0000","title":"New Video"}}}}}}}`), 0, noReleasesError, 0},
		{"XXL entries without dates", models.SourceXXL, xxlHost, respond(200, "application/json",
			`{"widgets":{"carbonwidget/taxonomy-1":{"dataDetails":{"1":{"data":{"mainData":{"title":"New Video","url":"//www.xxlmag.com/article/"}}}}}}}`), 0, noReleasesError, 0},
		{"XXL without roundups", models.SourceXXL, xxlHost, xxlListing("New Video"), 0, "no roundups found", 0},
		{"XXL roundup layout change", models.SourceXXL, xxlHost, xxlArticle(htmlPage("<p>new layout</p>")), 0, noReleasesError, 0},
		{"XXL article status", models.SourceXXL, xxlHost, xxlArticle(badStatus), 1, unavailable, 0},
		{"Stereogum article status", models.SourceStereogum, stereogumHost, stereogumArticle(badStatus), 2, unavailable, 2},
		{"Stereogum article undecodable", models.SourceStereogum, stereogumHost, stereogumArticle(htmlPage(`<script id="__NEXT_DATA__">{</script>`)), 2, "decode tags", 2},
		{"Stereogum article without tag data", models.SourceStereogum, stereogumHost, stereogumArticle(htmlPage("<p>new layout</p>")), 2, "no tag data", 2},
		{"panic", models.SourceBandcamp, bandcampHost, panics, 1, "panic: parser broke", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scraped, results := runOffline(t, 1, map[string]roundTripFunc{tt.host: tt.transport})
			for _, source := range allSources {
				r := results[source]
				if source != tt.source {
					if scraped[source] == 0 || r.FailedFetches != 0 || r.Error != "" {
						t.Errorf("other site affected: %d releases, %+v", scraped[source], r)
					}
					continue
				}
				if scraped[source] != tt.wantReleases || r.FailedFetches != tt.wantFailed ||
					!strings.Contains(r.Error, tt.wantError) || (tt.wantError == "") != (r.Error == "") {
					t.Errorf("got %d releases, %+v", scraped[source], r)
				}
			}
		})
	}
}

func TestRunKeepsReleasesOfPagesThatWork(t *testing.T) {
	pitchfork := workingSites()[pitchforkHost]
	scraped, results := runOffline(t, 3, map[string]roundTripFunc{
		pitchforkHost: func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/reviews/tracks/" && req.URL.Query().Get("page") == "2" {
				return nil, errors.New("timeout")
			}
			return pitchfork(req)
		},
	})
	got := results[models.SourcePitchfork]
	want := events.SourceResult{
		Source: models.SourcePitchfork, FailedFetches: 1,
		Error: "fetch https://pitchfork.com/reviews/tracks/?page=2: timeout",
	}
	if scraped[models.SourcePitchfork] != 5 || got != want {
		t.Errorf("got %d releases, %+v, want 5 and %+v", scraped[models.SourcePitchfork], got, want)
	}
}

func TestRunFetchesAtMostFourPagesOfASiteAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		active, most, requests := map[string]int{}, map[string]int{}, map[string]int{}
		slow := map[string]roundTripFunc{}
		for host, site := range workingSites() {
			slow[host] = func(req *http.Request) (*http.Response, error) {
				mu.Lock()
				active[host]++
				requests[host]++
				most[host] = max(most[host], active[host])
				mu.Unlock()
				time.Sleep(time.Second)
				mu.Lock()
				active[host]--
				mu.Unlock()
				return site(req)
			}
		}
		runOffline(t, 10, slow)

		wantMost := map[string]int{bandcampHost: 4, needleDropHost: 1, nprHost: 1, pitchforkHost: 4, stereogumHost: 2, xxlHost: 4}
		wantRequests := map[string]int{bandcampHost: 10, needleDropHost: 2, nprHost: 1, pitchforkHost: 20, stereogumHost: 2, xxlHost: 20}
		if !maps.Equal(most, wantMost) || !maps.Equal(requests, wantRequests) {
			t.Errorf("got concurrency %v and requests %v, want %v and %v", most, requests, wantMost, wantRequests)
		}
	})
}

func TestRunStopsStartingPagesOnShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		requests := map[string]int{}
		blocked := map[string]roundTripFunc{}
		for host, site := range workingSites() {
			blocked[host] = func(req *http.Request) (*http.Response, error) {
				mu.Lock()
				requests[host]++
				mu.Unlock()
				time.Sleep(time.Second)
				return site(req)
			}
		}
		blocked[nprHost] = respond(http.StatusForbidden, "text/html", "")
		replaceTransport(t, blocked)

		ctx, cancel := context.WithCancel(t.Context())
		releases, results := Run(ctx, 10)
		synctest.Wait()
		cancel()

		for _, r := range resultsBySource(t, results()) {
			if failed := r.Source == models.SourceNPR; failed != (r.FailedFetches == 1) || failed != (r.Error != "") {
				t.Errorf("unexpected result during shutdown: %+v", r)
			}
		}
		for range releases {
		}
		for _, r := range results() {
			if r.Error == noReleasesError {
				t.Errorf("interrupted site reported as empty: %+v", r)
			}
		}
		if requests[bandcampHost] != 4 || requests[pitchforkHost] != 4 {
			t.Errorf("started more pages after shutdown: %v", requests)
		}
	})
}

func TestShortPrintable(t *testing.T) {
	if got := shortPrintable("a\r\n\tb\x00c\x1b[31m"); got != "a b c [31m" {
		t.Errorf("got %q", got)
	}
	if got := []rune(shortPrintable(strings.Repeat("é", 500))); len(got) != maxErrorRunes || !strings.HasSuffix(string(got), "...") {
		t.Errorf("got %d runes: %q", len(got), string(got))
	}
}
