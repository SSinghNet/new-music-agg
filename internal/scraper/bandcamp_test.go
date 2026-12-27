package scraper

import (
	"slices"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func TestGetAlbumOfTheDays(t *testing.T) {
	all := GetAlbumOfTheDays(NewSite(models.SourceBandcamp), 1)
	for page := 2; page <= 5; page++ {
		all = append(all, GetAlbumOfTheDays(NewSite(models.SourceBandcamp), page)...)
	}
	checkReleases(t, all)
}

func TestParseBandcampTitle(t *testing.T) {
	tests := []struct {
		title   string
		artists []string
		name    string
	}{
		{"Water From Your Eyes, “It’s A Beautiful Place”", []string{"Water From Your Eyes"}, "It's A Beautiful Place"},
		{"Various Artists, “Music in Exile Presents ‘Jutna’”", []string{"Various Artists"}, "Music in Exile Presents 'Jutna'"},
		{"Sister Irene O’Connor, “Fire of God’s Love”", []string{"Sister Irene O'Connor"}, "Fire of God's Love"},
		{"Various Artists, “Can’t Stop It! II: Australian Post Punk 1979–84” (2026 Deluxe Edition)", []string{"Various Artists"}, "Can't Stop It! II: Australian Post Punk 1979–84"},
		{"Aphex Twin, “Title”", []string{"Aphex Twin"}, "Title"},
		{"x.y.r., “Title”", []string{"x.y.r."}, "Title"},
		{"Donwill & The Expert, “Title”", []string{"Donwill", "The Expert"}, "Title"},
		{"Fat Ray x Raphy, “Santa Rosa”", []string{"Fat Ray", "Raphy"}, "Santa Rosa"},
		{"Michael Christmas, Chris Crack & Girl Talk, “Don’t Come To My House Sharing Your Location”", []string{"Michael Christmas", "Chris Crack", "Girl Talk"}, "Don't Come To My House Sharing Your Location"},
	}
	for _, tt := range tests {
		artists, name, ok := parseBandcampTitle(tt.title)
		if !ok || name != tt.name || !slices.Equal(artists, tt.artists) {
			t.Errorf("parseBandcampTitle(%q) = %q, %q, %v", tt.title, artists, name, ok)
		}
	}
}
