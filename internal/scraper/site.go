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
	maxEntries         = 200
	maxHTMLBytes       = 4 << 20
	maxErrorRunes      = 200
	noReleasesError    = "no releases found"
	noRoundupsError    = "no roundups found"
)

var siteHosts = map[models.SourceName]string{
	models.SourceBandcamp:   "daily.bandcamp.com",
	models.SourceNeedleDrop: "theneedledrop.com",
	models.SourceNPR:        "feeds.npr.org",
	models.SourcePitchfork:  "pitchfork.com",
	models.SourceStereogum:  "stereogum.com",
	models.SourceXXL:        "xxlmag.com",
}

type Site struct {
	source models.SourceName
	slots  chan struct{}

	mu               sync.Mutex
	releases         int
	failedFetches    int64
	firstError       string
	stopMessage      string
	listedEntries    int
	listedRoundups   int
	finishedScraping bool
}

func NewSite(source models.SourceName) *Site {
	return &Site{source: source, slots: make(chan struct{}, maxConcurrentPages)}
}

func withoutAddress(err error) error {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err
	}
	return err
}

func (s *Site) fetchFailed(target string, err error) {
	err = withoutAddress(err)
	if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); ok {
		err = fmt.Errorf("response is larger than %d MB", tooLarge.Limit>>20)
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

func (s *Site) stoppedEarly(message string) {
	log.Printf("%s: %s", s.source, message)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopMessage = message
}

func (s *Site) overEntryLimit(index int) bool {
	if index == maxEntries {
		s.fail(fmt.Sprintf("page has more than %d entries", maxEntries))
	}
	return index >= maxEntries
}

func (s *Site) contains(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && strings.TrimPrefix(u.Host, "www.") == siteHosts[s.source]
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
	if s.stopMessage != "" {
		result.Error = shortPrintable(s.stopMessage + "; first failure: " + s.firstError)
	}
	if s.finishedScraping && s.failedFetches == 0 && s.releases == 0 {
		result.Error = noReleasesError
		if s.listedEntries > 0 && s.listedRoundups == 0 {
			result.Error = noRoundupsError
		}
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

func linkOn(address, href string) string {
	if href != "" && !strings.HasPrefix(href, "/") {
		return address + "/" + href
	}
	return address + href
}

type siteTransport struct {
	site     *Site
	maxBytes int64
}

func (t siteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !t.site.contains(req.URL) {
		return nil, fmt.Errorf("%s://%s is outside https://%s", req.URL.Scheme, req.URL.Host, siteHosts[t.site.source])
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	resp.Body = http.MaxBytesReader(nil, resp.Body, t.maxBytes)
	return resp, nil
}

type htmlTransport struct{ siteTransport }

func (t htmlTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.siteTransport.RoundTrip(req)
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

func newHTMLCollector(site *Site, options ...func(*colly.Collector)) *colly.Collector {
	c := colly.NewCollector(options...)
	c.WithTransport(htmlTransport{siteTransport{site, maxHTMLBytes}})
	return c
}
