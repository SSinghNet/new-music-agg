package scraper

import (
	"context"
	"log"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/SSinghNet/new-music-agg/internal/models"

	"github.com/gocolly/colly"
)

var commaArtists = []string{"Tyler, The Creator", "Mandy, Indiana"}

var httpClient = &http.Client{Timeout: 30 * time.Second}

func recoverPanic() {
	if v := recover(); v != nil {
		log.Printf("scraper: panic: %v\n%s", v, debug.Stack())
	}
}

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
		text := strings.TrimSpace(match.Text)
		if text != "" && !slices.Contains(texts, text) {
			texts = append(texts, text)
		}
	})
	if len(texts) > 1 {
		log.Printf("%s: skipped entry with several titles %q", site, texts)
		return ""
	}
	return strings.Join(texts, "")
}

func visit(c *colly.Collector, site string, url string) {
	if err := c.Visit(url); err != nil {
		log.Printf("%s: fetch %s: %v", site, url, err)
	}
}

func Run(ctx context.Context, pages int) <-chan *models.Release {
	out := make(chan *models.Release, 512)
	var wg sync.WaitGroup

	launch := func(fn func() []*models.Release) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer recoverPanic()
			for _, r := range fn() {
				select {
				case out <- r:
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	launch(func() []*models.Release { return GetAlbumsOfTheWeek(pages) })
	launch(func() []*models.Release { return GetAlbumsPremature(pages) })
	launch(func() []*models.Release { return GetNewMusicFriday(pages * 10) })

	for i := range pages {
		page := i + 1
		launch(func() []*models.Release { return GetAlbumOfTheDays(page) })
		launch(func() []*models.Release { return GetAlbums(page) })
		launch(func() []*models.Release { return GetTracks(page) })
		launch(func() []*models.Release { return GetBangers(page, 12) })
		launch(func() []*models.Release { return GetNeedleDropReviews(page) })
	}

	go func() {
		wg.Wait()
		close(out)
	}()

	return out
}
