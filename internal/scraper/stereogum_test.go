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

func TestParseStereogumArtist(t *testing.T) {
	tests := []struct {
		title, label, name, want string
	}{
		{"Album Of The Week: Two Shell Two Shell", "Album Of The Week:", "Two Shell", "Two Shell"},
		{"Premature Evaluation: Zach Bryan Zach Bryan", "Premature Evaluation:", "Zach Bryan", "Zach Bryan"},
		{"Album Of The Week: Chat Pile & Hayden Pedigo In The Earth Again", "Album Of The Week:", "In The Earth Again", "Chat Pile & Hayden Pedigo"},
		{"Drake & 21 Savage Her Loss", "Premature Evaluation:", "Her Loss", "Drake & 21 Savage"},
	}
	for _, tt := range tests {
		if got := parseStereogumArtist(tt.title, tt.label, tt.name); got != tt.want {
			t.Errorf("parseStereogumArtist(%q) = %q, want %q", tt.title, got, tt.want)
		}
	}
}

func TestParseStereogumArtistsWithTags(t *testing.T) {
	tests := []struct {
		artist string
		tags   []string
		want   []string
	}{
		{"Chat Pile & Hayden Pedigo", []string{"Chat Pile", "Hayden Pedigo"}, []string{"Chat Pile", "Hayden Pedigo"}},
		{"Drake & 21 Savage", []string{"21 Savage", "Drake"}, []string{"Drake", "21 Savage"}},
		{"Tyler, The Creator", []string{"Tyler The Creator"}, []string{"Tyler, The Creator"}},
		{"Mandy, Indiana", []string{"billy woods", "Daniel Fox", "Mandy Indiana"}, []string{"Mandy, Indiana"}},
		{"Johnny Blue Skies & The Dark Clouds", []string{"Johnny Blue Skies", "Sturgill Simpson"}, []string{"Johnny Blue Skies & The Dark Clouds"}},
		{"Motherfuckers JMB & Co.", []string{"Geologist", "Motherfuckers JMB & Co"}, []string{"Motherfuckers JMB & Co."}},
		{"Drake & 21 Savage", nil, []string{"Drake & 21 Savage"}},
	}
	for _, tt := range tests {
		got := splitStereogumArtists(tt.artist, func() []string { return tt.tags })
		if !slices.Equal(got, tt.want) {
			t.Errorf("splitStereogumArtists(%q, %q) = %q, want %q", tt.artist, tt.tags, got, tt.want)
		}
	}
}

func TestParseStereogumSkipsTagsForSingleArtist(t *testing.T) {
	got := splitStereogumArtists("Two Shell", func() []string {
		t.Error("fetched tags for a single artist")
		return nil
	})
	if !slices.Equal(got, []string{"Two Shell"}) {
		t.Errorf("got %q", got)
	}
}

func TestParseStereogumTags(t *testing.T) {
	got, err := parseStereogumTags(`{"props":{"pageProps":{"post":{"tags":{"__typename":"PostToTagConnection","nodes":[{"__typename":"Tag","name":"Chat Pile","slug":"chat-pile"},{"__typename":"Tag","name":"Hayden Pedigo","slug":"hayden-pedigo"}]}}}}}`)
	if err != nil || !slices.Equal(got, []string{"Chat Pile", "Hayden Pedigo"}) {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := parseStereogumTags("<html>"); err == nil {
		t.Error("want error for invalid JSON")
	}
}
