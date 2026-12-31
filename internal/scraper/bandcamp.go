package scraper

import (
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/models"

	"github.com/gocolly/colly"
)

var bandcampTitleRe = regexp.MustCompile(`^(.+?)\s*[,，]\s*"([^"]+)"`)
var bandcampArtistSplitRe = regexp.MustCompile(`\s*[,&]\s*|\s+(?:and|x)\s+`)

func normalizeTitle(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range collapseSpace(s) {
		switch {
		case r == '“' || r == '”':
			b.WriteByte('"')
		case r == '‘' || r == '’':
			b.WriteByte('\'')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func splitBandcampArtists(text string) []string {
	var artists []string
	start := 0
	for _, separator := range bandcampArtistSplitRe.FindAllStringIndex(text, -1) {
		part := text[start:separator[0]]
		if strings.Count(part, "(") > strings.Count(part, ")") && strings.Contains(text[separator[1]:], ")") {
			continue
		}
		artists = appendArtist(artists, part)
		start = separator[1]
	}
	return appendArtist(artists, text[start:])
}

func parseBandcampTitle(title string) (artists []string, name string, ok bool) {
	match := bandcampTitleRe.FindStringSubmatch(normalizeTitle(title))
	if match == nil {
		return nil, "", false
	}
	artists = splitBandcampArtists(match[1])
	return artists, match[2], len(artists) > 0
}

func makeBandcampRelease(name string, artistNames []string, publishDate string, link string, releaseType models.ReleaseType) *models.Release {
	release := &models.Release{}
	release.Name = strings.TrimSpace(name)
	if release.Name == "" {
		return nil
	}

	for _, n := range artistNames {
		release.Artists = append(release.Artists, strings.TrimSpace(n))
	}

	date, err := time.Parse("January 2, 2006", publishDate)
	if err != nil {
		log.Printf("bandcamp: parse date %q: %v", publishDate, err)
		return nil
	}
	release.PublishDate = date
	release.Link = link
	release.ReleaseType = releaseType
	release.Source = models.SourceBandcamp

	return release
}

func GetAlbumOfTheDays(site *Site, page int) []*models.Release {
	var albums []*models.Release

	c := newHTMLCollector(site)
	c.OnHTML(".list-article.aotd:not(.ft-latest-article)", func(e *colly.HTMLElement) {
		if site.overEntryLimit(e.Index) {
			return
		}
		link := linkOn("https://daily.bandcamp.com", e.ChildAttr("a", "href"))
		info := strings.Split(e.ChildText(".article-info-text"), "·")
		if len(info) < 2 {
			log.Printf("bandcamp: unexpected article info %q", e.ChildText(".article-info-text"))
			return
		}
		date := strings.TrimSpace(info[1])

		artists, name, ok := parseBandcampTitle(onlyText(e, "bandcamp", ".title-wrapper"))
		if !ok {
			log.Printf("bandcamp: unexpected title format %q", e.ChildText(".title-wrapper"))
			return
		}

		r := makeBandcampRelease(name, artists, date, link, models.TypeAlbum)
		if r != nil {
			albums = append(albums, r)
		}
	})
	site.visit(c, "https://daily.bandcamp.com/album-of-the-day?page="+strconv.Itoa(page))

	return albums
}
