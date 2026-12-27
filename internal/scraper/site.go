package scraper

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"sync"
	"unicode"

	"github.com/SSinghNet/new-music-agg/internal/events"
	"github.com/SSinghNet/new-music-agg/internal/models"

	"github.com/gocolly/colly"
)

const (
	maxConcurrentPages = 4
	maxErrorRunes      = 200
	noReleasesError    = "no releases found"
)

type Site struct {
	source models.SourceName
	slots  chan struct{}

	mu               sync.Mutex
	releases         int
	failedFetches    int64
	firstError       string
	listedEntries    int
	listedRoundups   int
	finishedScraping bool
}

func NewSite(source models.SourceName) *Site {
	return &Site{source: source, slots: make(chan struct{}, maxConcurrentPages)}
}

func (s *Site) fetchFailed(target string, err error) {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		err = urlErr.Err
	}
	s.fail(fmt.Sprintf("fetch %s: %v", target, err))
}

func (s *Site) fail(message string) {
	log.Printf("%s: %s", s.source, message)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failedFetches++
	if s.firstError == "" {
		s.firstError = shortPrintable(message)
	}
}

func (s *Site) recoverPanic() {
	if v := recover(); v != nil {
		s.fail(fmt.Sprintf("panic: %v", v))
		log.Printf("%s: %s", s.source, debug.Stack())
	}
}

func (s *Site) addReleases(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.releases += n
}

func (s *Site) addListing(entries, roundups int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listedEntries += entries
	s.listedRoundups += roundups
}

func (s *Site) finish() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finishedScraping = true
}

func (s *Site) result() events.SourceResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := events.SourceResult{Source: s.source, FailedFetches: s.failedFetches, Error: s.firstError}
	onlyOtherEntries := s.listedEntries > 0 && s.listedRoundups == 0
	if s.finishedScraping && s.failedFetches == 0 && s.releases == 0 && !onlyOtherEntries {
		result.Error = noReleasesError
	}
	return result
}

func (s *Site) visit(c *colly.Collector, target string) {
	if err := c.Visit(target); err != nil {
		s.fetchFailed(target, err)
	}
}

func shortPrintable(message string) string {
	printable := strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, message)
	runes := []rune(strings.Join(strings.Fields(printable), " "))
	if len(runes) > maxErrorRunes {
		return string(runes[:maxErrorRunes-3]) + "..."
	}
	return string(runes)
}

type htmlTransport struct{}

func (htmlTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return resp, nil
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}
	contentType := resp.Header.Get("Content-Type")
	if !strings.Contains(strings.ToLower(contentType), "html") {
		resp.Body.Close()
		return nil, fmt.Errorf("response is not HTML: content type %q", contentType)
	}
	return resp, nil
}

func newHTMLCollector(options ...func(*colly.Collector)) *colly.Collector {
	c := colly.NewCollector(options...)
	c.WithTransport(htmlTransport{})
	return c
}
