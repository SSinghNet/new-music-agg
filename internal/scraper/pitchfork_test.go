package scraper

import (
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
