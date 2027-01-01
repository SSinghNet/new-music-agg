package scraper

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func TestGetBangers(t *testing.T) {
	site := NewSite(models.SourceXXL)
	for page := 1; page <= 2; page++ {
		releases := GetBangers(site, page)
		site.addReleases(len(releases))
		if len(releases) > 0 {
			checkReleases(t, releases)
		}
	}
	site.finish()
	if r := site.result(); r.Error != "" && r.Error != noRoundupsError {
		t.Errorf("got %+v", r)
	}
}

func TestGetOldBangersRoundups(t *testing.T) {
	const published = "2025-09-05 15:00:00 +0000"
	site := NewSite(models.SourceXXL)
	checkReleases(t, getBangersTracks(site, "//www.xxlmag.com/drake-ebk-jaaybo-partyof2-new-hip-hop-songs/", published))
	checkReleases(t, getBangersAlbums(site, "//www.xxlmag.com/310babii-el-snappo-quin-nfn-hip-hop-projects/", published))
}

func TestParseXXLArtists(t *testing.T) {
	tests := []struct {
		artist string
		want   []string
	}{
		{"Homeboy Sandman and Sonnyjim", []string{"Homeboy Sandman", "Sonnyjim"}},
		{"Homeboy Sandman and Brand The Builder", []string{"Homeboy Sandman", "Brand The Builder"}},
		{"Tyler, The Creator", []string{"Tyler, The Creator"}},
		{"Freddie Gibbs and Tyler, The Creator", []string{"Freddie Gibbs", "Tyler, The Creator"}},
		{"Bas and The Hics", []string{"Bas", "The Hics"}},
		{"Star Bandz", []string{"Star Bandz"}},
		{"Larry June, 2 Chainz and The Alchemist", []string{"Larry June", "2 Chainz", "The Alchemist"}},
		{"Larry June, 2 Chainz & The Alchemist", []string{"Larry June", "2 Chainz", "The Alchemist"}},
	}
	for _, tt := range tests {
		if got := parseXXLArtists(tt.artist); !slices.Equal(got, tt.want) {
			t.Errorf("parseXXLArtists(%q) = %q, want %q", tt.artist, got, tt.want)
		}
	}
}

func TestParseXXLCollapsesWhitespace(t *testing.T) {
	r := makeXXLRelease("Two\n  Lines", "B  Jack$\u00a0and Star\u00a0Bandz", "2026-12-04 15:00:00 +0000", "//www.xxlmag.com/a/", models.TypeTrack)
	if r == nil || r.Name != "Two Lines" || !slices.Equal(r.Artists, []string{"B Jack$", "Star Bandz"}) {
		t.Errorf("got %+v", r)
	}
}

func TestFetchXXLPageRejectsErrorStatus(t *testing.T) {
	replaceTransport(t, map[string]roundTripFunc{xxlHost: respond(http.StatusForbidden, "application/json", "{}")})
	if _, err := fetchXXLPage(NewSite(models.SourceXXL), "https://"+xxlHost); err == nil {
		t.Error("want error for 403 response")
	}
}

func TestXXLPagesDoNotSkipOrRepeatEntries(t *testing.T) {
	requested := recordRequests(t, func(bool) roundTripFunc { return xxlListing("New Video") })
	site := NewSite(models.SourceXXL)
	for _, page := range []int{1, 2, 3, 50} {
		GetBangers(site, page)
	}
	var want []string
	for _, address := range []string{"1/offset/0", "2/offset/10", "3/offset/22", "50/offset/586"} {
		want = append(want, "https://www.xxlmag.com/rest/carbon/filter/main/tags/bangers/page/"+address+"/")
	}
	if got := requested(); !slices.Equal(got, want) {
		t.Errorf("requested %q, want %q", got, want)
	}
}

func TestRunPublishesOldXXLRoundups(t *testing.T) {
	scraped, results := runOffline(t, 5, map[string]roundTripFunc{xxlHost: func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(req.URL.Path, "/article"):
			return htmlPage(`<h3>Artist's "Title"</h3>`)(req)
		case strings.Contains(req.URL.Path, "/page/5/"):
			return xxlListing("The 13 Best New Hip-Hop Songs This Week")(req)
		}
		return xxlListing("New Video")(req)
	}})
	if r := results[models.SourceXXL]; scraped[models.SourceXXL] != 1 || r.Error != "" || r.FailedFetches != 0 {
		t.Errorf("got %d releases, %+v", scraped[models.SourceXXL], r)
	}
}

func TestUnexpectedXXLEntriesAreLogged(t *testing.T) {
	const good = `<h3>Artist's "Title"</h3>`
	tests := []struct {
		name, roundup, body, want string
		wantReleases              int
	}{
		{"curly quotes", "Songs", `<h3>A’s “T”</h3>` + good, `unexpected track format "A’s “T”"`, 1},
		{"text after the title", "Songs", `<h3>A's "T" (Remix)</h3>` + good, `unexpected track format "A's \"T\" (Remix)"`, 1},
		{"line break after the title", "Songs", "<h3>A's \"T\"\n</h3>" + good, `unexpected track format "A's \"T\""`, 1},
		{"track without an artist", "Songs", `<h3>, "T"</h3>` + good, `skipped "T" without an artist`, 1},
		{"album without an artist", "Projects", `<div class="list-post-right"><header><h2>T</h2></header></div>`, `skipped "T" without an artist`, 0},
		{"other headings", "Songs", `<h3>See More New Music</h3><h3>Jay-Z's 'Title'</h3>` + good, "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recordRequests(t, func(first bool) roundTripFunc {
				if first {
					return xxlListing(tt.roundup)
				}
				return htmlPage(tt.body)
			})
			logs := captureLogs(t)
			releases := GetBangers(NewSite(models.SourceXXL), 1)
			if len(releases) != tt.wantReleases || (tt.want == "") != (logs.Len() == 0) || !strings.Contains(logs.String(), tt.want) {
				t.Errorf("got %d releases and logged %q, want %q", len(releases), logs, tt.want)
			}
		})
	}
}
