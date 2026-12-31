package scraper

import (
	"slices"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func TestPitchforkCompilationIsByVariousArtists(t *testing.T) {
	entry := func(title, artist string) string {
		return `<div class="summary-item"><h3 class="summary-item__hed">` + title + `</h3><div class="summary-item__sub-hed">` + artist +
			`</div><time class="summary-item__publish-date">December 5, 2026</time></div>`
	}
	replaceTransport(t, map[string]roundTripFunc{pitchforkHost: htmlPage(entry("Beirut City Pop", " ") + entry("Album", "One / Two"))})
	albums := GetAlbums(NewSite(models.SourcePitchfork), 1)
	if len(albums) != 2 {
		t.Fatalf("got %d albums, want 2", len(albums))
	}
	if got := albums[0].Artists; !slices.Equal(got, []string{"Various Artists"}) {
		t.Errorf("compilation is by %q", got)
	}
	if got := albums[1].Artists; !slices.Equal(got, []string{"One", "Two"}) {
		t.Errorf("album is by %q", got)
	}
}
