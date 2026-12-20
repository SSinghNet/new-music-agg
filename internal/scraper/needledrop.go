package scraper

import (
	"log"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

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

func needleDropTagSlug(s string) string {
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

func splitNeedleDropArtists(artist string, classes string) []string {
	var tags []string
	for _, class := range strings.Fields(classes) {
		if tag, found := strings.CutPrefix(class, "tag-"); found {
			tags = append(tags, tag, needleDropTagCopyRe.ReplaceAllString(tag, ""))
		}
	}

	parts := needleDropArtistSplitRe.Split(artist, -1)
	for _, part := range parts {
		if !slices.Contains(tags, needleDropTagSlug(part)) {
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

func GetNeedleDropReviews(page int) []*models.Release {
	return scrapeNeedleDropPage("https://theneedledrop.com/album-reviews/page/" + strconv.Itoa(page) + "/")
}

func scrapeNeedleDropPage(url string) []*models.Release {
	var albums []*models.Release

	c := colly.NewCollector()
	c.AllowURLRevisit = true
	c.SetRequestTimeout(30 * time.Second)
	c.OnHTML(".post_item .blog__item.tag-album-reviews", func(e *colly.HTMLElement) {
		r := makeNeedleDropRelease(
			e.ChildText(".title h3 a"),
			e.Attr("class"),
			e.ChildAttr("time.gh-card-date", "datetime"),
			e.Request.AbsoluteURL(e.ChildAttr(".title h3 a", "href")),
		)
		if r != nil {
			albums = append(albums, r)
		}
	})
	for attempt := 1; attempt <= needleDropMaxAttempts; attempt++ {
		err := c.Visit(url)
		if err == nil {
			break
		}
		log.Printf("needledrop: fetch %s attempt %d: %v", url, attempt, err)
	}

	return albums
}
