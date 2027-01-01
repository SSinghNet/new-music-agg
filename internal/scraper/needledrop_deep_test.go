package scraper

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/events"
	"github.com/SSinghNet/new-music-agg/internal/models"
)

const needleDropNoon = "2026-08-26T16:00:00.000Z"

func needleDropSite(pages map[string]roundTripFunc) func(bool) roundTripFunc {
	return func(bool) roundTripFunc {
		return func(req *http.Request) (*http.Response, error) {
			if page, ok := pages[req.URL.Path]; ok {
				return page(req)
			}
			name, isReview := strings.CutPrefix(req.URL.Path, "/album-reviews/review-")
			if !isReview {
				return respond(http.StatusNotFound, "text/html", "")(req)
			}
			return needleDropReviewPage("Artist - "+strings.TrimSuffix(name, "/"), needleDropNoon, "Album Reviews")(req)
		}
	}
}

func scrapeNeedleDropOffline(t *testing.T, pages int, site map[string]roundTripFunc) (names, requests []string, result events.SourceResult) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		requested := recordRequests(t, needleDropSite(site))
		s := NewSite(models.SourceNeedleDrop)
		ScrapeNeedleDrop(t.Context(), s, pages, func(releases []*models.Release) {
			for _, r := range releases {
				names = append(names, r.Name)
			}
		})
		for _, address := range requested() {
			requests = append(requests, strings.TrimPrefix(address, "https://theneedledrop.com/album-reviews/"))
		}
		result = s.result()
	})
	return names, requests, result
}

func needleDropPages() map[string]roundTripFunc {
	return map[string]roundTripFunc{
		"/album-reviews/rss/": needleDropFeed(
			needleDropItem("Artist - 1", "Wed, 26 Aug 2026 16:00:00 GMT", "https://theneedledrop.com/album-reviews/review-1/", "Album Reviews"),
			needleDropItem("Artist's 2 is NOT GOOD", "Wed, 26 Aug 2026 16:00:00 GMT", "https://theneedledrop.com/album-reviews/review-2/", "Album Reviews")),
		"/album-reviews/":        needleDropListing(true, "/album-reviews/review-1/", "/album-reviews/review-2/", "/album-reviews/review-3/"),
		"/album-reviews/page/2/": needleDropListing(true, "/album-reviews/review-3/", "/album-reviews/review-4/"),
		"/album-reviews/page/3/": needleDropListing(false, "/album-reviews/review-5/"),
	}
}

func TestNeedleDropPages(t *testing.T) {
	tests := []struct {
		name         string
		pages        int
		wantNames    []string
		wantRequests []string
	}{
		{"one page reads only the feed", 1, []string{"1"}, []string{"rss/"}},
		{"two pages read the reviews the feed does not have, once", 2, []string{"1", "3", "4"}, []string{"rss/", "", "review-3/", "page/2/", "review-4/"}},
		{"stops after the last page", 50, []string{"1", "3", "4", "5"}, []string{"rss/", "", "review-3/", "page/2/", "review-4/", "page/3/", "review-5/"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			names, requests, result := scrapeNeedleDropOffline(t, tt.pages, needleDropPages())
			if !slices.Equal(names, tt.wantNames) || !slices.Equal(requests, tt.wantRequests) || result.FailedFetches != 0 {
				t.Errorf("got %q after the requests %q, %+v", names, requests, result)
			}
		})
	}
}

func TestNeedleDropFailedPagesAreReportedAndDoNotLoseOthers(t *testing.T) {
	broken := respond(http.StatusServiceUnavailable, "text/html", "")
	tests := []struct {
		name, path string
		page       roundTripFunc
		wantNames  []string
		wantError  string
	}{
		{"review", "/album-reviews/review-3/", broken, []string{"1", "4", "5"}, "fetch https://theneedledrop.com/album-reviews/review-3/: unexpected status"},
		{"review without data", "/album-reviews/review-3/", htmlPage("<p>new layout</p>"), []string{"1", "4", "5"}, "no title, date or tags"},
		{"review without a date", "/album-reviews/review-3/", needleDropReviewPage("Artist - 3", "", "Album Reviews"), []string{"1", "4", "5"}, "no title, date or tags"},
		{"listing", "/album-reviews/page/2/", broken, []string{"1", "3", "5"}, "fetch https://theneedledrop.com/album-reviews/page/2/: unexpected status"},
		{"listing without reviews", "/album-reviews/page/2/", htmlPage("<p>new layout</p>"), []string{"1", "3", "5"}, "no reviews listed"},
		{"feed", "/album-reviews/rss/", broken, []string{"1", "2", "3", "4", "5"}, "fetch https://theneedledrop.com/album-reviews/rss/: unexpected status"},
		{"review on another host", "/album-reviews/page/2/", needleDropListing(true, "https://internal.test/x", "/album-reviews/review-4/"), []string{"1", "3", "4", "5"}, "https://internal.test is outside"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			site := needleDropPages()
			site[tt.path] = tt.page
			names, requests, result := scrapeNeedleDropOffline(t, 50, site)
			if !slices.Equal(names, tt.wantNames) || result.FailedFetches != 1 || !strings.Contains(result.Error, tt.wantError) {
				t.Errorf("got %q, %+v", names, result)
			}
			if slices.ContainsFunc(requests, func(r string) bool { return strings.Contains(r, "internal.test") }) {
				t.Errorf("left the site: %q", requests)
			}
		})
	}
}

func TestNeedleDropRetriesAFailedReviewOnce(t *testing.T) {
	site := needleDropPages()
	attempts := 0
	site["/album-reviews/review-3/"] = func(req *http.Request) (*http.Response, error) {
		if attempts++; attempts == 1 {
			return nil, errors.New("timeout")
		}
		return needleDropReviewPage("Artist - 3", needleDropNoon, "Album Reviews")(req)
	}
	names, _, result := scrapeNeedleDropOffline(t, 2, site)
	if !slices.Equal(names, []string{"1", "3", "4"}) || result.FailedFetches != 0 || attempts != 2 {
		t.Errorf("got %q after %d attempts, %+v", names, attempts, result)
	}
}

func TestNeedleDropStopsWhenTheSiteKeepsFailing(t *testing.T) {
	site := needleDropPages()
	var listed []string
	for i := range 20 {
		path := "/album-reviews/other-" + strconv.Itoa(i) + "/"
		listed = append(listed, path)
		if i == 2 {
			site[path] = needleDropReviewPage("Artist - 3", needleDropNoon, "Album Reviews")
		}
	}
	site["/album-reviews/"] = needleDropListing(true, listed...)
	names, requests, result := scrapeNeedleDropOffline(t, 50, site)
	const beforeTheWorkingOne, inARow = 2, 5
	if wantRequests := 2 + 2*beforeTheWorkingOne + 1 + 2*inARow; len(requests) != wantRequests || result.FailedFetches != beforeTheWorkingOne+inARow {
		t.Errorf("got %d requests, want %d, %+v", len(requests), wantRequests, result)
	}
	if !slices.Equal(names, []string{"1", "3"}) {
		t.Errorf("got %q", names)
	}
	if !strings.HasPrefix(result.Error, "stopped on page 1 after 5 failures in a row, 50 of 50 pages not fully read; first failure: fetch https://") {
		t.Errorf("got the error %q", result.Error)
	}
}

func TestNeedleDropSaysHowManyPagesWereNotRead(t *testing.T) {
	broken := respond(http.StatusServiceUnavailable, "text/html", "")
	failing := func(reviews int) (site map[string]roundTripFunc, listed []string) {
		site = needleDropPages()
		for i := range reviews {
			path := "/album-reviews/broken-" + strconv.Itoa(i) + "/"
			site[path] = broken
			listed = append(listed, path)
		}
		return site, listed
	}
	laterPage, listed := failing(6)
	laterPage["/album-reviews/page/2/"] = needleDropListing(true, listed...)
	lastPage, listed := failing(6)
	lastPage["/album-reviews/page/3/"] = needleDropListing(false, listed...)
	nothingLeft, listed := failing(5)
	nothingLeft["/album-reviews/page/3/"] = needleDropListing(false, listed...)
	nextPageLeft, listed := failing(5)
	nextPageLeft["/album-reviews/page/2/"] = needleDropListing(true, listed...)
	noListings := needleDropPages()
	for _, path := range []string{"", "page/2/", "page/3/", "page/4/", "page/5/"} {
		noListings["/album-reviews/"+path] = broken
	}
	tests := []struct {
		name string
		site map[string]roundTripFunc
		want string
	}{
		{"reviews of a later page", laterPage, "stopped on page 2 after 5 failures in a row, 9 of 10 pages not fully read; first failure: fetch "},
		{"reviews of the last page", lastPage, "stopped on page 3 after 5 failures in a row, 1 of 3 pages not fully read; first failure: fetch "},
		{"last review of a page", nextPageLeft, "stopped on page 2 after 5 failures in a row, 8 of 10 pages not fully read; first failure: fetch "},
		{"last review of the last page", nothingLeft, "fetch "},
		{"listing pages", noListings, "stopped on page 5 after 5 failures in a row, 10 of 10 pages not fully read; first failure: fetch "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, result := scrapeNeedleDropOffline(t, 10, tt.site)
			if !strings.HasPrefix(result.Error, tt.want) || result.FailedFetches != 5 {
				t.Errorf("got %+v, want %q", result, tt.want)
			}
		})
	}
}

func TestNeedleDropEndsAPauseOnShutdown(t *testing.T) {
	tests := []struct {
		name         string
		cancelAfter  time.Duration
		wantRequests int
	}{
		{"before a page", 500 * time.Millisecond, 1},
		{"before a review", 1500 * time.Millisecond, 2},
		{"between two tries", 2500 * time.Millisecond, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				site := needleDropPages()
				site["/album-reviews/review-3/"] = respond(http.StatusServiceUnavailable, "text/html", "")
				requested := recordRequests(t, needleDropSite(site))
				logs := captureLogs(t)
				ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
				defer cancel()
				time.AfterFunc(tt.cancelAfter, cancel)
				started := time.Now()
				s := NewSite(models.SourceNeedleDrop)
				ScrapeNeedleDrop(ctx, s, 50, func([]*models.Release) {})
				if took := time.Since(started); took != tt.cancelAfter || len(requested()) != tt.wantRequests {
					t.Errorf("ended after %s with the requests %q", took, requested())
				}
				if r := s.result(); r.FailedFetches != 0 || r.Error != "" {
					t.Errorf("shutdown reported as trouble: %+v", r)
				}
				if strings.Contains(logs.String(), "page/2/") {
					t.Errorf("went on to the next page: %s", logs)
				}
			})
		})
	}
}

func TestNeedleDropCutsAListingWithTooManyReviews(t *testing.T) {
	site := needleDropPages()
	var listed []string
	for i := range 300 {
		listed = append(listed, "/album-reviews/review-"+strconv.Itoa(1000+i)+"/")
	}
	site["/album-reviews/"] = needleDropListing(false, listed...)
	names, _, result := scrapeNeedleDropOffline(t, 2, site)
	if len(names) != 1+200 || result.FailedFetches != 1 || !strings.Contains(result.Error, "more than 200 entries") {
		t.Errorf("got %d releases, %+v", len(names), result)
	}
}

func TestNeedleDropReadsPagesOneAtATimeWithAPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const answer = 500 * time.Millisecond
		var ended time.Time
		serve := needleDropSite(needleDropPages())(false)
		requested := recordRequests(t, func(first bool) roundTripFunc {
			return func(req *http.Request) (*http.Response, error) {
				if !first && time.Since(ended) < time.Second {
					t.Errorf("%s came %s after the last answer", req.URL, time.Since(ended))
				}
				time.Sleep(answer)
				ended = time.Now()
				return serve(req)
			}
		})
		ScrapeNeedleDrop(t.Context(), NewSite(models.SourceNeedleDrop), 50, func([]*models.Release) {})
		if len(requested()) != 7 {
			t.Errorf("got the requests %q", requested())
		}
	})
}

func TestRunDeliversNeedleDropReviewsReadBeforeShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		sites := map[string]roundTripFunc{}
		for host := range workingSites() {
			sites[host] = respond(http.StatusServiceUnavailable, "text/html", "")
		}
		requests := 0
		serve := needleDropSite(needleDropPages())(false)
		sites[needleDropHost] = func(req *http.Request) (*http.Response, error) {
			requests++
			if req.URL.Path == "/album-reviews/page/2/" {
				cancel()
				time.Sleep(9 * time.Second)
			}
			return serve(req)
		}
		replaceTransport(t, sites)

		releases, results := Run(ctx, 50)
		var names []string
		for len(names) < 2 {
			names = append(names, (<-releases).Name)
		}
		<-ctx.Done()
		shutdown := time.Now()
		for r := range releases {
			names = append(names, r.Name)
		}
		if !slices.Equal(names, []string{"1", "3"}) || requests != 4 || time.Since(shutdown) > 9*time.Second {
			t.Errorf("got %q after %d requests and %s", names, requests, time.Since(shutdown))
		}
		if r := resultsBySource(t, results())[models.SourceNeedleDrop]; r.FailedFetches != 0 || r.Error != "" {
			t.Errorf("shutdown reported as trouble: %+v", r)
		}
	})
}

func TestNeedleDropPageAndFeedGiveTheSameRelease(t *testing.T) {
	const path = "/album-reviews/erykah-badu-the-alchemist-before-the-world-blows/"
	tags := []string{"Album Reviews", "erykah badu", "The Alchemist", "6/10"}
	tests := []struct{ name, title, pageTitle, pubDate, published string }{
		{"collaboration", "Erykah Badu & The Alchemist - Before the World Blows", "Erykah Badu &amp; The Alchemist - Before the World Blows", "Wed, 02 Sep 2026 23:02:24 GMT", "2026-09-02T23:02:24.000Z"},
		{"night in New York", "TND Staff Album Review: 'It's' by A", "TND Staff Album Review: &#x27;It&#x27;s&#x27; by A", "Tue, 15 Dec 2026 04:59:00 GMT", "2026-12-15T04:59:00.000Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var fromFeed, fromPage []*models.Release
				recordRequests(t, func(bool) roundTripFunc {
					return needleDropFeed(needleDropItem(tt.title, tt.pubDate, "https://theneedledrop.com"+path, tags...))
				})
				ScrapeNeedleDrop(t.Context(), NewSite(models.SourceNeedleDrop), 1, func(r []*models.Release) { fromFeed = append(fromFeed, r...) })
				recordRequests(t, needleDropSite(map[string]roundTripFunc{
					"/album-reviews/rss/": needleDropFeed(),
					"/album-reviews/":     needleDropListing(false, path),
					path:                  needleDropReviewPage(tt.pageTitle, tt.published, tags...),
				}))
				ScrapeNeedleDrop(t.Context(), NewSite(models.SourceNeedleDrop), 2, func(r []*models.Release) { fromPage = append(fromPage, r...) })
				if len(fromFeed) != 1 || len(fromPage) != 1 {
					t.Fatalf("got %d from the feed and %d from the page", len(fromFeed), len(fromPage))
				}
				feed, page := fromFeed[0], fromPage[0]
				if feed.Key() != page.Key() || !feed.PublishDate.Equal(page.PublishDate) || feed.Link != page.Link {
					t.Errorf("feed gives %+v, page gives %+v", *feed, *page)
				}
			})
		})
	}
}
