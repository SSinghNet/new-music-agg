package scraper

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/SSinghNet/new-music-agg/internal/models"

	"github.com/gocolly/colly"
)

const (
	needleDropListingURL        = "https://theneedledrop.com/album-reviews/"
	needleDropFeedURL           = needleDropListingURL + "rss/"
	needleDropReviewCategory    = "Album Reviews"
	needleDropMaxAttempts       = 2
	needleDropMaxFailuresInARow = 5
	needleDropPause             = time.Second
)

var needleDropTitleRe = regexp.MustCompile(`^(.+?)\s*[-–—]\s+(.+)$`)
var needleDropStaffTitleRe = regexp.MustCompile(`(?i)^TND Staff Album Review:\s*['‘](.+)['’]\s+by\s+(.+)$`)
var needleDropReviewSuffixRe = regexp.MustCompile(`(?i)\s*[(\[]?\b(?:album|guest|classic|redux) review[)\]]?$`)
var needleDropArtistSplitRe = regexp.MustCompile(`\s*,\s+|\s+(?:&|x|and|with)\s+`)
var needleDropTimeZone = mustLoadLocation("America/New_York")

type needleDropReview struct {
	Title      string
	Link       string
	PubDate    string
	Categories []string
}

func (r *needleDropReview) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var item struct {
		Elements []struct {
			XMLName xml.Name
			Text    string `xml:",chardata"`
		} `xml:",any"`
	}
	if err := d.DecodeElement(&item, &start); err != nil {
		return err
	}
	for _, element := range item.Elements {
		switch element.XMLName {
		case xml.Name{Local: "title"}:
			r.Title = element.Text
		case xml.Name{Local: "link"}:
			r.Link = element.Text
		case xml.Name{Local: "pubDate"}:
			r.PubDate = element.Text
		case xml.Name{Local: "category"}:
			r.Categories = append(r.Categories, element.Text)
		}
	}
	return nil
}

func mustLoadLocation(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return location
}

func parseNeedleDropTitle(title string) (artist string, name string, ok bool) {
	title = strings.Join(strings.Fields(title), " ")
	if match := needleDropStaffTitleRe.FindStringSubmatch(title); match != nil {
		return match[2], match[1], true
	}
	if strings.Contains(title, " | ") {
		return "", "", false
	}
	match := needleDropTitleRe.FindStringSubmatch(title)
	if match == nil {
		return "", "", false
	}
	name = needleDropReviewSuffixRe.ReplaceAllString(match[2], "")
	return match[1], name, name != ""
}

func splitNeedleDropArtists(artist string, categories []string) []string {
	var tags []string
	for _, category := range categories {
		tags = append(tags, tagSlug(category))
	}

	parts := needleDropArtistSplitRe.Split(artist, -1)
	for _, part := range parts {
		if !slices.Contains(tags, tagSlug(part)) {
			return []string{artist}
		}
	}
	return parts
}

func makeNeedleDropRelease(review needleDropReview) *models.Release {
	if !slices.Contains(review.Categories, needleDropReviewCategory) {
		log.Printf("needledrop: skipped %q without the category %q", review.Title, needleDropReviewCategory)
		return nil
	}

	link := strings.TrimSpace(review.Link)
	if !strings.HasPrefix(link, "https://theneedledrop.com/") {
		log.Printf("needledrop: skipped %q with the link %q", review.Title, link)
		return nil
	}

	artist, name, ok := parseNeedleDropTitle(review.Title)
	if !ok {
		log.Printf("needledrop: unexpected title format %q", review.Title)
		return nil
	}

	published, err := parseNeedleDropDate(review.PubDate)
	if err != nil {
		log.Printf("needledrop: parse date %q: %v", review.PubDate, err)
		return nil
	}
	year, month, day := published.In(needleDropTimeZone).Date()

	return &models.Release{
		Name:        name,
		Artists:     splitNeedleDropArtists(artist, review.Categories),
		PublishDate: time.Date(year, month, day, 0, 0, 0, 0, time.UTC),
		Link:        link,
		Source:      models.SourceNeedleDrop,
		ReleaseType: models.TypeAlbum,
	}
}

func makeNeedleDropReleases(site *Site, reviews []needleDropReview) []*models.Release {
	var albums []*models.Release
	for i, review := range reviews {
		if site.overEntryLimit(i) {
			break
		}
		if r := makeNeedleDropRelease(review); r != nil {
			albums = append(albums, r)
		}
	}
	return albums
}

func tryNeedleDrop[T any](address string, fetch func() (T, error)) (T, error) {
	result, err := fetch()
	for attempt := 1; err != nil && attempt < needleDropMaxAttempts; attempt++ {
		log.Printf("needledrop: fetch %s attempt %d: %v", address, attempt, withoutAddress(err))
		result, err = fetch()
	}
	return result, err
}

func readNeedleDropFeed(site *Site) []needleDropReview {
	reviews, err := tryNeedleDrop(needleDropFeedURL, func() ([]needleDropReview, error) { return fetchNeedleDropReviews(site) })
	if err != nil {
		site.fetchFailed(needleDropFeedURL, err)
	}
	return reviews
}

func ScrapeNeedleDrop(ctx context.Context, site *Site, pages int, publish func([]*models.Release)) {
	reviews := readNeedleDropFeed(site)
	publish(makeNeedleDropReleases(site, reviews))
	if pages <= 1 {
		return
	}

	seen := map[string]bool{}
	for _, review := range reviews {
		seen[strings.TrimSpace(review.Link)] = true
	}
	pace := needleDropPace{ctx: ctx, site: site}
	pagesRead := 0
	for page := 1; page <= pages; page++ {
		address := needleDropListingURL
		if page > 1 {
			address += fmt.Sprintf("page/%d/", page)
		}
		listing, ok := visitNeedleDrop(&pace, address, func() (needleDropListingPage, error) { return fetchNeedleDropListing(site, address) })
		for _, link := range listing.links {
			if seen[link] {
				continue
			}
			seen[link] = true
			if review, ok := visitNeedleDrop(&pace, link, func() (needleDropReview, error) { return fetchNeedleDropReview(site, link) }); ok {
				publish(makeNeedleDropReleases(site, []needleDropReview{review}))
			}
		}
		isLast := ok && !listing.more
		if ok && !pace.skipped {
			pagesRead++
		}
		if pace.failures >= needleDropMaxFailuresInARow {
			wanted := pages
			if isLast {
				wanted = page
			}
			if pagesRead < wanted {
				site.stoppedEarly(fmt.Sprintf("stopped on page %d after %d failures in a row, %d of %d pages not fully read", page, pace.failures, wanted-pagesRead, wanted))
			}
		}
		if pace.stopped() {
			return
		}
		if isLast {
			log.Printf("needledrop: page %d is the last one", page)
			return
		}
	}
}

type needleDropPace struct {
	ctx      context.Context
	site     *Site
	failures int
	skipped  bool
}

func (p *needleDropPace) stopped() bool {
	return p.ctx.Err() != nil || p.failures >= needleDropMaxFailuresInARow
}

func visitNeedleDrop[T any](p *needleDropPace, address string, fetch func() (T, error)) (T, bool) {
	var none T
	if p.stopped() {
		p.skipped = true
		return none, false
	}
	result, err := tryNeedleDrop(address, func() (T, error) {
		select {
		case <-p.ctx.Done():
			return none, p.ctx.Err()
		case <-time.After(needleDropPause):
			return fetch()
		}
	})
	if errors.Is(err, context.Canceled) {
		return none, false
	}
	if err != nil {
		p.site.fetchFailed(address, err)
		p.failures++
		return none, false
	}
	p.failures = 0
	return result, true
}

type needleDropListingPage struct {
	links []string
	more  bool
}

func fetchNeedleDropListing(site *Site, address string) (needleDropListingPage, error) {
	var listing needleDropListingPage
	c := newHTMLCollector(site)
	c.OnHTML(`link[rel="next"]`, func(*colly.HTMLElement) { listing.more = true })
	c.OnHTML(".tnd_list a[href]", func(h *colly.HTMLElement) {
		if !site.overEntryLimit(h.Index) {
			listing.links = append(listing.links, h.Request.AbsoluteURL(h.Attr("href")))
		}
	})
	if err := c.Visit(address); err != nil {
		return listing, err
	}
	if len(listing.links) == 0 {
		return listing, errors.New("no reviews listed")
	}
	return listing, nil
}

func fetchNeedleDropReview(site *Site, link string) (needleDropReview, error) {
	review := needleDropReview{Link: link}
	c := newHTMLCollector(site)
	c.OnHTML("html", func(h *colly.HTMLElement) {
		review.Title = h.ChildAttr(`meta[property="og:title"]`, "content")
		review.PubDate = h.ChildAttr(`meta[property="article:published_time"]`, "content")
		review.Categories = h.ChildAttrs(`meta[property="article:tag"]`, "content")
	})
	if err := c.Visit(link); err != nil {
		return review, err
	}
	if review.Title == "" || review.PubDate == "" || len(review.Categories) == 0 {
		return review, errors.New("no title, date or tags")
	}
	return review, nil
}

func parseNeedleDropDate(date string) (time.Time, error) {
	date = strings.TrimSpace(date)
	if published, err := time.Parse(time.RFC3339, date); err == nil {
		return published, nil
	}
	return time.Parse(time.RFC1123, date)
}

func fetchNeedleDropReviews(site *Site) ([]needleDropReview, error) {
	resp, err := site.get(needleDropFeedURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}

	var feed struct {
		Reviews []needleDropReview `xml:"channel>item"`
	}
	if err := xml.NewDecoder(resp.Body).Decode(&feed); err != nil {
		return nil, fmt.Errorf("decode feed: %w", err)
	}
	return feed.Reviews, nil
}
