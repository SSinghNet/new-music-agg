package scraper

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func scrapeNeedleDropFeed(site *Site) []*models.Release {
	var releases []*models.Release
	ScrapeNeedleDrop(context.Background(), site, 1, func(r []*models.Release) { releases = append(releases, r...) })
	return releases
}

func TestGetNeedleDropReviews(t *testing.T) {
	checkReleases(t, scrapeNeedleDropFeed(NewSite(models.SourceNeedleDrop)))
}

func TestNeedleDropRetriesFailedFeedOnce(t *testing.T) {
	tests := []struct {
		name         string
		failures     int
		wantRequests int
		wantReleases int
	}{
		{"first attempt succeeds", 0, 1, 1},
		{"second attempt succeeds", 1, 2, 1},
		{"both attempts fail", 2, 2, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			feed := workingSites()[needleDropHost]
			replaceTransport(t, map[string]roundTripFunc{needleDropHost: func(req *http.Request) (*http.Response, error) {
				if int(requests.Add(1)) <= tt.failures {
					return respond(http.StatusServiceUnavailable, "text/html", "")(req)
				}
				return feed(req)
			}})

			releases := scrapeNeedleDropFeed(NewSite(models.SourceNeedleDrop))
			if len(releases) != tt.wantReleases {
				t.Errorf("got %d releases, want %d", len(releases), tt.wantReleases)
			}
			if got := int(requests.Load()); got != tt.wantRequests {
				t.Errorf("got %d requests, want %d", got, tt.wantRequests)
			}
		})
	}
}

func TestParseNeedleDropTitle(t *testing.T) {
	tests := []struct {
		title  string
		artist string
		name   string
	}{
		{"Slayyyter - wor$t man in america", "Slayyyter", "wor$t man in america"},
		{"Foo Fighters – Your Favorite Toy", "Foo Fighters", "Your Favorite Toy"},
		{"Imperial Triumphant- Goldstar", "Imperial Triumphant", "Goldstar"},
		{"Nas & DJ Premier - Light-Years", "Nas & DJ Premier", "Light-Years"},
		{"beabadoobee - Pylon (GUEST REVIEW)", "beabadoobee", "Pylon"},
		{"Idle Heirs - Life Is Violence [GUEST REVIEW]", "Idle Heirs", "Life Is Violence"},
		{"Black Marble - Life in Small Spaces GUEST REVIEW", "Black Marble", "Life in Small Spaces"},
		{"Don Toliver - OCTANE ALBUM REVIEW", "Don Toliver", "OCTANE"},
		{"Primus - Frizzle Fry (CLASSIC REVIEW)", "Primus", "Frizzle Fry"},
		{"Sufjan Stevens - Carrie & Lowell REDUX REVIEW", "Sufjan Stevens", "Carrie & Lowell"},
		{"Matmos - Metallic Life Review", "Matmos", "Metallic Life Review"},
		{"Weezer - Self-Titled (Gold)", "Weezer", "Self-Titled (Gold)"},
		{"TND Staff Album Review: ‘Hauntings’ by Richard Barbieri", "Richard Barbieri", "Hauntings"},
		{"TND STAFF ALBUM REVIEW: 'Normal Isn't' by Puscifer", "Puscifer", "Normal Isn't"},
	}
	for _, tt := range tests {
		artist, name, ok := parseNeedleDropTitle(tt.title)
		if !ok || artist != tt.artist || name != tt.name {
			t.Errorf("parseNeedleDropTitle(%q) = %q, %q, %v", tt.title, artist, name, ok)
		}
	}
}

func TestParseNeedleDropTitleRejectsOtherFormats(t *testing.T) {
	for _, title := range []string{
		"",
		"Nettspend's early life crisis is NOT GOOD",
		"REVIEWING A WHOLE LOTTA HAYLEY WILLIAMS SONGS",
		"NO TITLE AS OF 10 OCTOBER 2024 42,010 DEAD",
		"Street Sects | Street Sex - Dry Drunk | Full Color Eclipse (SPLIT GUEST REVIEW)",
	} {
		if artist, name, ok := parseNeedleDropTitle(title); ok {
			t.Errorf("parseNeedleDropTitle(%q) = %q, %q, want rejection", title, artist, name)
		}
	}
}

func TestParseNeedleDropArtists(t *testing.T) {
	tests := []struct {
		artist     string
		categories []string
		want       []string
	}{
		{"Aesop Rock x Blockhead", []string{"Album Reviews", "Aesop Rock", "Blockhead", "8/10"}, []string{"Aesop Rock", "Blockhead"}},
		{"Larry June, 2 Chainz & The Alchemist", []string{"5/10", "2 chainz", "larry june", "The Alchemist"}, []string{"Larry June", "2 Chainz", "The Alchemist"}},
		{"Louis Cole with Metropole Orkest & Jules Buckley", []string{"Louis Cole", "Metropole Orkest", "Jules Buckley"}, []string{"Louis Cole", "Metropole Orkest", "Jules Buckley"}},
		{"King Gizzard & The Lizard Wizard", []string{"King Gizzard & The Lizard Wizard", "King Gizzard", "7/10"}, []string{"King Gizzard & The Lizard Wizard"}},
		{"Nick Cave & The Bad Seeds", []string{"Nick Cave", "Nick Cave & The Bad Seeds"}, []string{"Nick Cave & The Bad Seeds"}},
		{"Tyler, the Creator", []string{"Tyler, The Creator", "dance rap"}, []string{"Tyler, the Creator"}},
		{"Mandy, Indiana", []string{"Mandy, Indiana", "8/10"}, []string{"Mandy, Indiana"}},
		{"Amyl and the Sniffers", []string{"6/10", "garage punk"}, []string{"Amyl and the Sniffers"}},
	}
	for _, tt := range tests {
		if got := splitNeedleDropArtists(tt.artist, tt.categories); !slices.Equal(got, tt.want) {
			t.Errorf("splitNeedleDropArtists(%q) = %q, want %q", tt.artist, got, tt.want)
		}
	}
}

func TestParseNeedleDropFeed(t *testing.T) {
	const link = "https://theneedledrop.com/album-reviews/a/"
	const noon = "Thu, 10 Dec 2026 12:52:37 GMT"
	tests := []struct {
		name, item  string
		wantArtists []string
		wantDate    string
	}{
		{"collaboration", needleDropItem("One x Two - Title", noon, link, "Album Reviews", "One", "two", "8/10"), []string{"One", "Two"}, "2026-12-10"},
		{"band name with a separator", needleDropItem("One & The Twos - Title", noon, link, "Album Reviews", "One & The Twos"), []string{"One & The Twos"}, "2026-12-10"},
		{"night in winter", needleDropItem("One - Title", "Tue, 15 Dec 2026 04:59:00 GMT", link, "Album Reviews"), []string{"One"}, "2026-12-14"},
		{"morning in winter", needleDropItem("One - Title", "Tue, 15 Dec 2026 05:00:00 GMT", link, "Album Reviews"), []string{"One"}, "2026-12-15"},
		{"night in summer", needleDropItem("One - Title", "Wed, 15 Jul 2026 03:59:00 GMT", link, "Album Reviews"), []string{"One"}, "2026-07-14"},
		{"morning in summer", needleDropItem("One - Title", "Wed, 15 Jul 2026 04:00:00 GMT", link, "Album Reviews"), []string{"One"}, "2026-07-15"},
		{"another category", needleDropItem("One - Title", noon, link, "News", "One"), nil, ""},
		{"another site", needleDropItem("One - Title", noon, "https://theneedledrop.com.other.test/a/", "Album Reviews"), nil, ""},
		{"no date", needleDropItem("One - Title", "", link, "Album Reviews"), nil, ""},
		{"another title format", needleDropItem("One's Title is NOT GOOD", noon, link, "Album Reviews"), nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			replaceTransport(t, map[string]roundTripFunc{needleDropHost: needleDropFeed(tt.item, needleDropItem("Last - Album", noon, link, "Album Reviews"))})
			got := scrapeNeedleDropFeed(NewSite(models.SourceNeedleDrop))
			if len(got) == 0 || got[len(got)-1].Name != "Album" {
				t.Fatalf("lost the entry after it: got %d releases", len(got))
			}
			got = got[:len(got)-1]
			if tt.wantArtists == nil {
				if len(got) != 0 {
					t.Errorf("got %+v, want nothing", got[0])
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("got %d releases, want 1", len(got))
			}
			r := got[0]
			if !slices.Equal(r.Artists, tt.wantArtists) || r.Name != "Title" || r.Link != link || r.PublishDate.Format(time.RFC3339) != tt.wantDate+"T00:00:00Z" {
				t.Errorf("got %+v, want artists %q and date %s", *r, tt.wantArtists, tt.wantDate)
			}
		})
	}
}

func TestParseNeedleDropIgnoresOtherNamespaces(t *testing.T) {
	const link = "https://theneedledrop.com/album-reviews/a/"
	item := needleDropItem("One x Two - Title", "Thu, 10 Dec 2026 12:52:37 GMT", link, "Album Reviews", "One")
	item = strings.Replace(item, "<item>", `<item xmlns:media="http://search.yahoo.com/mrss/" xmlns:atom="http://www.w3.org/2005/Atom">`, 1)
	item = strings.Replace(item, "</item>", `<media:title>Other - Name</media:title><atom:link href="https://other.test/"/><media:pubDate>x</media:pubDate>
		<media:category>Two</media:category></item>`, 1)
	replaceTransport(t, map[string]roundTripFunc{needleDropHost: needleDropFeed(item)})
	got := scrapeNeedleDropFeed(NewSite(models.SourceNeedleDrop))
	if len(got) != 1 {
		t.Fatalf("got %d releases, want 1", len(got))
	}
	if r := got[0]; r.Name != "Title" || r.Link != link || !slices.Equal(r.Artists, []string{"One x Two"}) {
		t.Errorf("got %+v", *r)
	}
}
