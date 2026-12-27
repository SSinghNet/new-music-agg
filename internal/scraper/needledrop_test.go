package scraper

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func TestGetNeedleDropReviews(t *testing.T) {
	var all []*models.Release
	for page := 1; page <= 5; page++ {
		releases := GetNeedleDropReviews(NewSite(models.SourceNeedleDrop), page)
		if len(releases) == 0 {
			t.Errorf("page %d returned no releases", page)
		}
		all = append(all, releases...)
	}
	checkReleases(t, all)
}

func TestNeedleDropRetriesFailedPageOnce(t *testing.T) {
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
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if int(requests.Add(1)) <= tt.failures {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				w.Header().Set("Content-Type", "text/html")
				io.WriteString(w, `<li class="post_item"><div class="blog__item post tag-album-reviews tag-ecco2k">
					<time class="gh-card-date" datetime="2026-11-20">Nov 20</time>
					<div class="title"><h3><a href="/album-reviews/ecco2k-echo-album-review-q5muse2oyso/">Ecco2k - Echo</a></h3></div>
				</div></li>`)
			}))
			defer server.Close()

			releases := scrapeNeedleDropPage(NewSite(models.SourceNeedleDrop), server.URL)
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
		artist  string
		classes string
		want    []string
	}{
		{"Aesop Rock x Blockhead", "post tag-aesop-rock tag-blockhead tag-810", []string{"Aesop Rock", "Blockhead"}},
		{"Larry June, 2 Chainz & The Alchemist", "tag-510 tag-2-chainz tag-larry-june tag-the-alchemist", []string{"Larry June", "2 Chainz", "The Alchemist"}},
		{"Louis Cole with Metropole Orkest & Jules Buckley", "tag-louis-cole tag-metropole-orkest tag-jules-buckley", []string{"Louis Cole", "Metropole Orkest", "Jules Buckley"}},
		{"King Gizzard & The Lizard Wizard", "tag-king-gizzard-and-the-lizard-wizard tag-king-gizzard tag-710", []string{"King Gizzard & The Lizard Wizard"}},
		{"Nick Cave & The Bad Seeds", "tag-nick-cave tag-nick-cave-and-the-bad-seeds", []string{"Nick Cave & The Bad Seeds"}},
		{"Tyler, the Creator", "tag-tyler-the-creator tag-dance-rap", []string{"Tyler, the Creator"}},
		{"Mandy, Indiana", "tag-mandy-indiana-2 tag-810", []string{"Mandy, Indiana"}},
		{"Amyl and the Sniffers", "tag-610 tag-garage-punk", []string{"Amyl and the Sniffers"}},
	}
	for _, tt := range tests {
		if got := splitNeedleDropArtists(tt.artist, tt.classes); !slices.Equal(got, tt.want) {
			t.Errorf("splitNeedleDropArtists(%q) = %q, want %q", tt.artist, got, tt.want)
		}
	}
}
