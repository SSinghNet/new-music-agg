package scraper

import (
	"context"
	"log"
	"runtime/debug"
	"sync"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

// recoverPanic keeps one malformed page from taking down the server.
func recoverPanic() {
	if v := recover(); v != nil {
		log.Printf("scraper: panic: %v\n%s", v, debug.Stack())
	}
}

// Run executes all scrapers concurrently across the given number of pages
// and streams results to the returned channel, which is closed when done.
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

	for i := range pages {
		page := i + 1 // every site but NPR numbers pages from 1
		launch(func() []*models.Release { return GetAlbumOfTheDays(page) })
		launch(func() []*models.Release { return GetNewMusicFriday(i, 10) })
		launch(func() []*models.Release { return GetAlbums(page) })
		launch(func() []*models.Release { return GetTracks(page) })
		launch(func() []*models.Release { return GetBangers(page, 12) })
	}

	go func() {
		wg.Wait()
		close(out)
	}()

	return out
}
