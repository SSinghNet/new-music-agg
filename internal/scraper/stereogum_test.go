package scraper

import (
	"slices"
	"testing"
)

func TestGetAlbumsOfTheWeek(t *testing.T) {
	checkReleases(t, GetAlbumsOfTheWeek(5))
}

func TestGetAlbumsPremature(t *testing.T) {
	checkReleases(t, GetAlbumsPremature(5))
}

func TestParseStereogumArtists(t *testing.T) {
	tests := []struct {
		title, label, name string
		want               []string
	}{
		{"Album Of The Week: Two Shell Two Shell", "Album Of The Week:", "Two Shell", []string{"Two Shell"}},
		{"Premature Evaluation: Zach Bryan Zach Bryan", "Premature Evaluation:", "Zach Bryan", []string{"Zach Bryan"}},
		{"Album Of The Week: Chat Pile & Hayden Pedigo In The Earth Again", "Album Of The Week:", "In The Earth Again", []string{"Chat Pile", "Hayden Pedigo"}},
		{"Drake & 21 Savage Her Loss", "Premature Evaluation:", "Her Loss", []string{"Drake", "21 Savage"}},
	}
	for _, tt := range tests {
		if got := parseStereogumArtists(tt.title, tt.label, tt.name); !slices.Equal(got, tt.want) {
			t.Errorf("parseStereogumArtists(%q) = %q, want %q", tt.title, got, tt.want)
		}
	}
}
