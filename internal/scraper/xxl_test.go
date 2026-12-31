package scraper

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func TestGetBangers(t *testing.T) {
	all := GetBangers(NewSite(models.SourceXXL), 1, 12)
	for page := 2; page <= 5; page++ {
		all = append(all, GetBangers(NewSite(models.SourceXXL), page, 12)...)
	}
	checkReleases(t, all)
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
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	if _, err := fetchXXLPage(server.URL); err == nil {
		t.Error("want error for 403 response")
	}
}
