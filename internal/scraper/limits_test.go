package scraper

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func bandcampCard(title string) string {
	return `<div class="list-article aotd"><a href="/a"></a><div class="title-wrapper">Artist, "` + title + `"</div>
		<div class="article-info-text">Reviewer · December 4, 2026</div></div>`
}

func redirectTo(location string) roundTripFunc {
	return func(req *http.Request) (*http.Response, error) {
		resp, err := respond(http.StatusFound, "text/html", "")(req)
		resp.Header.Set("Location", location)
		return resp, err
	}
}

func recordRequests(t *testing.T, site func(first bool) roundTripFunc) func() []string {
	t.Helper()
	var mu sync.Mutex
	var requested []string
	previous := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		requested = append(requested, req.URL.String())
		first := len(requested) == 1
		mu.Unlock()
		return site(first)(req)
	})
	t.Cleanup(func() { http.DefaultTransport = previous })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(requested)
	}
}

func TestPageOverTheSizeLimitIsAFailedFetch(t *testing.T) {
	tests := []struct {
		name         string
		filler       int
		wantReleases int
		wantError    string
	}{
		{"largest allowed", 4<<20 - 2*len(bandcampCard("One")), 2, ""},
		{"too large", 4 << 20, 0, "larger than 4 MB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			replaceTransport(t, map[string]roundTripFunc{
				bandcampHost: htmlPage(bandcampCard("One") + strings.Repeat(" ", tt.filler) + bandcampCard("Two")),
			})
			site := NewSite(models.SourceBandcamp)
			releases := GetAlbumOfTheDays(site, 1)
			result := site.result()
			if len(releases) != tt.wantReleases || (result.FailedFetches == 1) != (tt.wantError != "") || !strings.Contains(result.Error, tt.wantError) {
				t.Errorf("got %d releases, %+v", len(releases), result)
			}
		})
	}
}

func TestRequestsStayOnTheSite(t *testing.T) {
	stereogum := func(site *Site) []*models.Release { return GetAlbumsOfTheWeek(site, 2) }
	bandcamp := func(site *Site) []*models.Release { return GetAlbumOfTheDays(site, 1) }
	npr := func(site *Site) []*models.Release { return GetNewMusicFriday(site, 1) }
	xxl := func(site *Site) []*models.Release { return GetBangers(site, 1, 12) }
	card := func(href string) roundTripFunc {
		return htmlPage(strings.Replace(stereogumCard("One & Two"), "/article", href, 1))
	}
	listing := func(address string) roundTripFunc {
		return respond(http.StatusOK, "application/json", `{"widgets":{"carbonwidget/taxonomy-1":{"dataDetails":{"1":{"data":{"mainData":{
			"postDateGmt":"2026-12-04 15:00:00 +0000","title":"Songs","url":"`+address+`"}}}}}}}`)
	}
	const (
		albumOfTheWeek = "https://stereogum.com/category/reviews/album-of-the-week/"
		albumOfTheDay  = "https://daily.bandcamp.com/album-of-the-day?page=1"
		bangers        = "https://www.xxlmag.com/rest/carbon/filter/main/tags/bangers/page/1/offset/0/"
	)
	tests := []struct {
		name   string
		source models.SourceName
		scrape func(*Site) []*models.Release
		first  roundTripFunc
		want   []string
	}{
		{"article", models.SourceStereogum, stereogum, card("/article"), []string{albumOfTheWeek, "https://stereogum.com/article"}},
		{"article address with a user", models.SourceStereogum, stereogum, card("@internal.test/x"), []string{albumOfTheWeek, "https://stereogum.com/@internal.test/x"}},
		{"article address with a port", models.SourceStereogum, stereogum, card(":80@internal.test/x"), []string{albumOfTheWeek, "https://stereogum.com/:80@internal.test/x"}},
		{"next page address with a user", models.SourceStereogum, stereogum, htmlPage(`<a class="Pagination_nextLink__x" href="@internal.test/x">`), []string{albumOfTheWeek, "https://stereogum.com/@internal.test/x"}},
		{"redirect to another host", models.SourceBandcamp, bandcamp, redirectTo("https://internal.test/x"), []string{albumOfTheDay}},
		{"redirect to plain HTTP", models.SourceBandcamp, bandcamp, redirectTo("http://daily.bandcamp.com/x"), []string{albumOfTheDay}},
		{"redirect on the site", models.SourceBandcamp, bandcamp, redirectTo("/x"), []string{albumOfTheDay, "https://daily.bandcamp.com/x"}},
		{"redirect to www", models.SourceStereogum, stereogum, redirectTo("https://www.stereogum.com/x"), []string{albumOfTheWeek, "https://www.stereogum.com/x"}},
		{"feed redirect to another host", models.SourceNPR, npr, redirectTo("https://internal.test/x"), []string{nprFeedURL}},
		{"XXL article", models.SourceXXL, xxl, listing("//www.xxlmag.com/a/"), []string{bangers, "https://www.xxlmag.com/a/"}},
		{"XXL article on another host", models.SourceXXL, xxl, listing("//internal.test/a/"), []string{bangers}},
		{"XXL article over plain HTTP", models.SourceXXL, xxl, listing("http://internal.test/a/"), []string{bangers}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requested := recordRequests(t, func(first bool) roundTripFunc {
				if first {
					return tt.first
				}
				return htmlPage("")
			})
			tt.scrape(NewSite(tt.source))
			if got := requested(); !slices.Equal(got, tt.want) {
				t.Errorf("requested %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPublishedLinksStayOnTheSite(t *testing.T) {
	needleDropPage := func(href string) roundTripFunc {
		return needleDropFeed(needleDropItem("Artist - Title", "Fri, 20 Nov 2026 15:05:27 GMT", href, "Album Reviews"))
	}
	pitchforkPage := func(href string) roundTripFunc {
		return htmlPage(`<div class="summary-item"><a class="summary-item__hed-link" href="` + href + `"><h3 class="summary-item__hed">Title</h3></a>
			<div class="summary-item__sub-hed">Artist</div><time class="summary-item__publish-date">December 4, 2026</time></div>`)
	}
	bandcampPage := func(href string) roundTripFunc {
		return htmlPage(strings.Replace(bandcampCard("Title"), "/a", href, 1))
	}
	bandcamp := func(site *Site) []*models.Release { return GetAlbumOfTheDays(site, 1) }
	pitchfork := func(site *Site) []*models.Release { return GetAlbums(site, 1) }
	needleDrop := func(site *Site) []*models.Release { return GetNeedleDropReviews(site) }

	tests := []struct {
		name   string
		source models.SourceName
		scrape func(*Site) []*models.Release
		page   roundTripFunc
		want   []string
	}{
		{"Bandcamp", models.SourceBandcamp, bandcamp, bandcampPage("/é?a=1"), []string{"https://daily.bandcamp.com/é?a=1"}},
		{"Bandcamp with a user", models.SourceBandcamp, bandcamp, bandcampPage("@other.test/x"), []string{"https://daily.bandcamp.com/@other.test/x"}},
		{"Pitchfork", models.SourcePitchfork, pitchfork, pitchforkPage("/reviews/a/"), []string{"https://pitchfork.com/reviews/a/"}},
		{"Pitchfork with a longer host", models.SourcePitchfork, pitchfork, pitchforkPage(".other.test/x"), []string{"https://pitchfork.com/.other.test/x"}},
		{"Needle Drop", models.SourceNeedleDrop, needleDrop, needleDropPage("https://theneedledrop.com/album-reviews/a/"), []string{"https://theneedledrop.com/album-reviews/a/"}},
		{"Needle Drop with another host", models.SourceNeedleDrop, needleDrop, needleDropPage("https://other.test/x"), nil},
		{"Needle Drop with a script", models.SourceNeedleDrop, needleDrop, needleDropPage("javascript:alert(1)"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recordRequests(t, func(bool) roundTripFunc { return tt.page })
			var got []string
			for _, r := range tt.scrape(NewSite(tt.source)) {
				got = append(got, r.Link)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got links %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPageWithTooManyEntriesIsCutAndReported(t *testing.T) {
	const listed, allowed = 500, 200
	sites := workingSites()
	page := func(host string) string {
		resp, err := sites[host](&http.Request{})
		if err != nil {
			t.Fatal(err)
		}
		var body strings.Builder
		resp.Write(&body)
		_, content, _ := strings.Cut(body.String(), "\r\n\r\n")
		return content
	}
	xxlArticle := func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "/article") {
			return htmlPage(strings.Repeat(`<h3>Artist's "Title"</h3>`, listed))(req)
		}
		return xxlListing("Songs")(req)
	}
	xxlLongListing := func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "/article") {
			return htmlPage(`<h3>Artist's "Title"</h3>`)(req)
		}
		entry := `"%":{"data":{"mainData":{"postDateGmt":"2026-12-04 15:00:00 +0000","title":"Songs","url":"//www.xxlmag.com/article/"}}}`
		entries := make([]string, listed)
		for i := range entries {
			entries[i] = strings.Replace(entry, "%", strings.Repeat("1", i+1), 1)
		}
		return respond(http.StatusOK, "application/json", `{"widgets":{"carbonwidget/taxonomy-1":{"dataDetails":{`+strings.Join(entries, ",")+`}}}}`)(req)
	}
	nprFeed := respond(http.StatusOK, "text/xml", `<rss><channel><item><title>New Music Friday</title><pubDate>Fri, 04 Dec 2026 10:00:00 -0500</pubDate>
		<description>`+strings.Repeat("- Artist, 'Title'\n", listed)+`</description></item></channel></rss>`)

	tests := []struct {
		name         string
		source       models.SourceName
		page         roundTripFunc
		scrape       func(*Site) []*models.Release
		wantRequests int
	}{
		{"Bandcamp", models.SourceBandcamp, htmlPage(strings.Repeat(bandcampCard("Title"), listed)),
			func(s *Site) []*models.Release { return GetAlbumOfTheDays(s, 1) }, 1},
		{"Needle Drop", models.SourceNeedleDrop, needleDropFeed(strings.Repeat(needleDropItem("Artist - Title", "Fri, 20 Nov 2026 15:05:27 GMT", "https://theneedledrop.com/a/", "Album Reviews"), listed)),
			func(s *Site) []*models.Release { return GetNeedleDropReviews(s) }, 1},
		{"Pitchfork albums", models.SourcePitchfork, htmlPage(strings.Repeat(page(pitchforkHost), listed)),
			func(s *Site) []*models.Release { return GetAlbums(s, 1) }, 1},
		{"Pitchfork tracks", models.SourcePitchfork, htmlPage(strings.Repeat(page(pitchforkHost), listed)),
			func(s *Site) []*models.Release { return GetTracks(s, 1) }, 1},
		{"Stereogum", models.SourceStereogum, htmlPage(strings.Repeat(stereogumCard("One & Two"), listed) + `<script id="__NEXT_DATA__">{}</script>`),
			func(s *Site) []*models.Release { return GetAlbumsOfTheWeek(s, 1) }, 1 + allowed},
		{"NPR", models.SourceNPR, nprFeed,
			func(s *Site) []*models.Release { return GetNewMusicFriday(s, 1) }, 1},
		{"XXL article", models.SourceXXL, xxlArticle,
			func(s *Site) []*models.Release { return GetBangers(s, 1, 12) }, 2},
		{"XXL listing", models.SourceXXL, xxlLongListing,
			func(s *Site) []*models.Release { return GetBangers(s, 1, 12) }, 1 + allowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requested := recordRequests(t, func(bool) roundTripFunc { return tt.page })
			site := NewSite(tt.source)
			releases := tt.scrape(site)
			result := site.result()
			if len(releases) != allowed || len(requested()) != tt.wantRequests || result.FailedFetches != 1 || !strings.Contains(result.Error, "more than 200 entries") {
				t.Errorf("got %d releases, %d requests, %+v", len(releases), len(requested()), result)
			}
		})
	}
}

func TestRunDeliversPagesScrapedDuringShutdown(t *testing.T) {
	const cards = 30
	for range 20 {
		ctx, cancel := context.WithCancel(t.Context())
		sites := map[string]roundTripFunc{}
		for host := range workingSites() {
			sites[host] = respond(http.StatusServiceUnavailable, "text/html", "")
		}
		sites[bandcampHost] = func(req *http.Request) (*http.Response, error) {
			cancel()
			return htmlPage(strings.Repeat(bandcampCard("Title"), cards))(req)
		}
		replaceTransport(t, sites)
		releases, _ := Run(ctx, 1)
		delivered := 0
		for range releases {
			delivered++
		}
		if delivered != cards {
			t.Fatalf("delivered %d of %d releases", delivered, cards)
		}
	}
}

func TestRefusedRedirectNamesOnlyTheNewHost(t *testing.T) {
	tests := []struct {
		name, location, want string
		source               models.SourceName
		scrape               func(*Site) []*models.Release
	}{
		{"HTML page", "https://user:secret@new.test:8443/secret?secret=1#secret", "https://new.test:8443 is outside https://daily.bandcamp.com", models.SourceBandcamp,
			func(s *Site) []*models.Release { return GetAlbumOfTheDays(s, 1) }},
		{"plain HTTP", "http://daily.bandcamp.com/secret", "http://daily.bandcamp.com is outside https://daily.bandcamp.com", models.SourceBandcamp,
			func(s *Site) []*models.Release { return GetAlbumOfTheDays(s, 1) }},
		{"feed", "https://new.test/secret?secret=1", "https://new.test is outside https://theneedledrop.com", models.SourceNeedleDrop,
			func(s *Site) []*models.Release { return GetNeedleDropReviews(s) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recordRequests(t, func(bool) roundTripFunc { return redirectTo(tt.location) })
			logs := captureLogs(t)
			site := NewSite(tt.source)
			tt.scrape(site)
			if got := site.result().Error; !strings.HasSuffix(got, ": "+tt.want) {
				t.Errorf("got error %q, want %q", got, tt.want)
			}
			if strings.Contains(logs.String()+site.result().Error, "secret") {
				t.Errorf("more than the host was shown: %s", logs)
			}
		})
	}
}
