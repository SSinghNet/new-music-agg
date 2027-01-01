package scraper

import (
	"encoding/xml"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

const (
	needleDropFeedURL        = "https://theneedledrop.com/album-reviews/rss/"
	needleDropReviewCategory = "Album Reviews"
	needleDropMaxAttempts    = 2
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

	published, err := time.Parse(time.RFC1123, strings.TrimSpace(review.PubDate))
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

func GetNeedleDropReviews(site *Site) []*models.Release {
	reviews, err := fetchNeedleDropReviews(site)
	for attempt := 1; err != nil && attempt < needleDropMaxAttempts; attempt++ {
		log.Printf("needledrop: fetch %s attempt %d: %v", needleDropFeedURL, attempt, withoutAddress(err))
		reviews, err = fetchNeedleDropReviews(site)
	}
	if err != nil {
		site.fetchFailed(needleDropFeedURL, err)
		return nil
	}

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
