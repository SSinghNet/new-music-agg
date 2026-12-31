package scraper

import (
	"log"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/models"

	"github.com/gocolly/colly"
)

const needleDropMaxAttempts = 2

var needleDropTitleRe = regexp.MustCompile(`^(.+?)\s*[-–—]\s+(.+)$`)
var needleDropStaffTitleRe = regexp.MustCompile(`(?i)^TND Staff Album Review:\s*['‘](.+)['’]\s+by\s+(.+)$`)
var needleDropReviewSuffixRe = regexp.MustCompile(`(?i)\s*[(\[]?\b(?:album|guest|classic|redux) review[)\]]?$`)
var needleDropArtistSplitRe = regexp.MustCompile(`\s*,\s+|\s+(?:&|x|and|with)\s+`)
var needleDropTagCopyRe = regexp.MustCompile(`-\d+$`)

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

func splitNeedleDropArtists(artist string, classes string) []string {
	var tags []string
	for _, class := range strings.Fields(classes) {
		if tag, found := strings.CutPrefix(class, "tag-"); found {
			tags = append(tags, tag, needleDropTagCopyRe.ReplaceAllString(tag, ""))
		}
	}

	parts := needleDropArtistSplitRe.Split(artist, -1)
	for _, part := range parts {
		if !slices.Contains(tags, tagSlug(part)) {
			return []string{artist}
		}
	}
	return parts
}

func makeNeedleDropRelease(title string, classes string, publishDate string, link string) *models.Release {
	artist, name, ok := parseNeedleDropTitle(title)
	if !ok {
		log.Printf("needledrop: unexpected title format %q", title)
		return nil
	}

	date, err := time.Parse(time.DateOnly, publishDate)
	if err != nil {
		log.Printf("needledrop: parse date %q: %v", publishDate, err)
		return nil
	}

	return &models.Release{
		Name:        name,
		Artists:     splitNeedleDropArtists(artist, classes),
		PublishDate: date,
		Link:        link,
		Source:      models.SourceNeedleDrop,
		ReleaseType: models.TypeAlbum,
	}
}

func GetNeedleDropReviews(site *Site, page int) []*models.Release {
	return scrapeNeedleDropPage(site, "https://theneedledrop.com/album-reviews/page/"+strconv.Itoa(page)+"/")
}

func scrapeNeedleDropPage(site *Site, address string) []*models.Release {
	var albums []*models.Release

	c := newHTMLCollector(site)
	c.AllowURLRevisit = true
	c.SetRequestTimeout(30 * time.Second)
	c.OnHTML(".post_item .blog__item.tag-album-reviews", func(e *colly.HTMLElement) {
		if site.overEntryLimit(e.Index) {
			return
		}
		link := e.Request.AbsoluteURL(e.ChildAttr(".title h3 a", "href"))
		if u, err := url.Parse(link); err != nil || !site.contains(u) {
			log.Printf("needledrop: skipped entry with link %q", link)
			return
		}
		r := makeNeedleDropRelease(
			onlyText(e, "needledrop", ".title h3 a"),
			e.Attr("class"),
			e.ChildAttr("time.gh-card-date", "datetime"),
			link,
		)
		if r != nil {
			albums = append(albums, r)
		}
	})
	for attempt := 1; attempt < needleDropMaxAttempts; attempt++ {
		err := c.Visit(address)
		if err == nil {
			return albums
		}
		log.Printf("needledrop: fetch %s attempt %d: %v", address, attempt, err)
	}
	site.visit(c, address)

	return albums
}
