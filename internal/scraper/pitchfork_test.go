package scraper

import (
	"slices"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func TestGetAlbums(t *testing.T) {
	all := GetAlbums(NewSite(models.SourcePitchfork), 1)
	for page := 2; page <= 5; page++ {
		all = append(all, GetAlbums(NewSite(models.SourcePitchfork), page)...)
	}
	checkReleases(t, all)
}

func TestGetTracks(t *testing.T) {
	all := GetTracks(NewSite(models.SourcePitchfork), 1)
	for page := 2; page <= 5; page++ {
		all = append(all, GetTracks(NewSite(models.SourcePitchfork), page)...)
	}
	checkReleases(t, all)
}

func TestParsePitchforkArtists(t *testing.T) {
	tests := []struct {
		subHed string
		want   []string
	}{
		{"claire rousay / Martyna Basta", []string{"claire rousay", "Martyna Basta"}},
		{"Anna Butterss / John Raymond / Ben Lumsdaine", []string{"Anna Butterss", "John Raymond", "Ben Lumsdaine"}},
		{"Man/Woman/Chainsaw", []string{"Man/Woman/Chainsaw"}},
		{"AC/DC / Model/Actriz", []string{"AC/DC", "Model/Actriz"}},
		{"Two\n  Shell\u00a0/\u00a0FKA twigs", []string{"Two Shell", "FKA twigs"}},
	}
	for _, tt := range tests {
		replaceTransport(t, map[string]roundTripFunc{pitchforkHost: htmlPage(`<div class="summary-item"><h3 class="summary-item__hed">Two
			Lines</h3><div class="summary-item__sub-hed">` + tt.subHed + `</div><time class="summary-item__publish-date">December 4, 2026</time></div>`)})
		for _, scrape := range []func(*Site, int) []*models.Release{GetAlbums, GetTracks} {
			got := scrape(NewSite(models.SourcePitchfork), 1)
			if len(got) != 1 {
				t.Fatalf("%q: got %d releases", tt.subHed, len(got))
			}
			if !slices.Equal(got[0].Artists, tt.want) || got[0].Name != "Two Lines" {
				t.Errorf("%q: got %q by %q, want artists %q", tt.subHed, got[0].Name, got[0].Artists, tt.want)
			}
		}
	}
}
