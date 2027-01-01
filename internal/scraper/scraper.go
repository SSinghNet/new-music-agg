package scraper

import (
	"context"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/SSinghNet/new-music-agg/internal/events"
	"github.com/SSinghNet/new-music-agg/internal/models"

	"github.com/gocolly/colly"
)

var commaArtists = []string{"Tyler, The Creator", "Mandy, Indiana"}

const maxResponseBytes = 32 << 20

func (s *Site) get(target string) (*http.Response, error) {
	client := &http.Client{Timeout: 30 * time.Second, Transport: siteTransport{s, maxResponseBytes}}
	return client.Get(target)
}

func collapseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

func tagSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case unicode.IsSpace(r) || r == '-' || r == '/':
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), "-")
}

func appendArtist(artists []string, artist string) []string {
	artist = strings.TrimSpace(artist)
	if artist == "" {
		return artists
	}
	if last := len(artists) - 1; last >= 0 {
		joined := artists[last] + ", " + artist
		if slices.ContainsFunc(commaArtists, func(name string) bool { return strings.EqualFold(name, joined) }) {
			artists[last] = joined
			return artists
		}
	}
	return append(artists, artist)
}

func onlyText(e *colly.HTMLElement, site string, selector string) string {
	var texts []string
	e.ForEach(selector, func(_ int, match *colly.HTMLElement) {
		text := collapseSpace(match.Text)
		if text != "" && !slices.Contains(texts, text) {
			texts = append(texts, text)
		}
	})
	if len(texts) > 1 {
		log.Printf("%s: skipped entry with several titles %q", site, texts)
		return ""
	}
	if len(texts) == 0 {
		log.Printf("%s: skipped entry without a title %q", site, shortPrintable(e.Text))
	}
	return strings.Join(texts, "")
}

func Run(ctx context.Context, pages int) (<-chan *models.Release, func() []events.SourceResult) {
	out := make(chan *models.Release, 512)
	var wg sync.WaitGroup

	bandcamp := NewSite(models.SourceBandcamp)
	needleDrop := NewSite(models.SourceNeedleDrop)
	npr := NewSite(models.SourceNPR)
	pitchfork := NewSite(models.SourcePitchfork)
	stereogum := NewSite(models.SourceStereogum)
	xxl := NewSite(models.SourceXXL)
	sites := []*Site{bandcamp, needleDrop, npr, pitchfork, stereogum, xxl}

	send := func(site *Site, releases []*models.Release) {
		site.addReleases(len(releases))
		for _, r := range releases {
			select {
			case out <- r:
				continue
			default:
			}
			select {
			case out <- r:
			case <-ctx.Done():
				return
			}
		}
	}

	launch := func(site *Site, fn func() []*models.Release) {
		wg.Go(func() {
			select {
			case site.slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			releases := func() []*models.Release {
				defer func() { <-site.slots }()
				defer site.recoverPanic()
				if ctx.Err() != nil {
					return nil
				}
				return fn()
			}()
			send(site, releases)
		})
	}

	launch(stereogum, func() []*models.Release { return GetAlbumsOfTheWeek(stereogum, pages) })
	launch(stereogum, func() []*models.Release { return GetAlbumsPremature(stereogum, pages) })
	launch(needleDrop, func() []*models.Release {
		ScrapeNeedleDrop(ctx, needleDrop, pages, func(releases []*models.Release) { send(needleDrop, releases) })
		return nil
	})
	launch(npr, func() []*models.Release { return GetNewMusicFriday(npr, pages*10) })

	for i := range pages {
		page := i + 1
		launch(bandcamp, func() []*models.Release { return GetAlbumOfTheDays(bandcamp, page) })
		launch(pitchfork, func() []*models.Release { return GetAlbums(pitchfork, page) })
		launch(pitchfork, func() []*models.Release { return GetTracks(pitchfork, page) })
		launch(xxl, func() []*models.Release { return GetBangers(xxl, page, 12) })
	}

	go func() {
		wg.Wait()
		if ctx.Err() == nil {
			for _, site := range sites {
				site.finish()
			}
		}
		close(out)
	}()

	results := func() []events.SourceResult {
		all := make([]events.SourceResult, len(sites))
		for i, site := range sites {
			all[i] = site.result()
		}
		return all
	}
	return out, results
}
