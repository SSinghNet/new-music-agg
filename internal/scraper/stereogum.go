package scraper

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/models"

	"github.com/gocolly/colly"
)

const stereogumUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/115.0.0.0 Safari/537.36"

var stereogumArtistSplitRe = regexp.MustCompile(`\s*(?:,|&)\s*`)

func parseStereogumArtist(title string, labelPrefix string, name string) string {
	artist := strings.ReplaceAll(title, labelPrefix, "")
	if i := strings.LastIndex(artist, name); i >= 0 {
		artist = artist[:i] + artist[i+len(name):]
	}
	return strings.TrimRight(strings.TrimSpace(artist), " ,:")
}

func splitStereogumArtists(artist string, fetchTags func() []string) []string {
	parts := stereogumArtistSplitRe.Split(artist, -1)
	if len(parts) == 1 {
		return parts
	}
	var tags []string
	for _, tag := range fetchTags() {
		tags = append(tags, tagSlug(tag))
	}
	for _, part := range parts {
		if !slices.Contains(tags, tagSlug(part)) {
			return []string{artist}
		}
	}
	return parts
}

func parseStereogumTags(nextData string) ([]string, error) {
	var page struct {
		Props struct {
			PageProps struct {
				Post struct {
					Tags struct {
						Nodes []struct {
							Name string `json:"name"`
						} `json:"nodes"`
					} `json:"tags"`
				} `json:"post"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(nextData), &page); err != nil {
		return nil, fmt.Errorf("decode tags: %w", err)
	}
	var tags []string
	for _, node := range page.Props.PageProps.Post.Tags.Nodes {
		tags = append(tags, node.Name)
	}
	return tags, nil
}

func fetchStereogumTags(site *Site, url string) []string {
	var tags []string
	err := errors.New("article has no tag data")
	c := newHTMLCollector(site, colly.UserAgent(stereogumUserAgent))
	c.OnHTML("script#__NEXT_DATA__", func(e *colly.HTMLElement) {
		tags, err = parseStereogumTags(e.Text)
	})
	if visitErr := c.Visit(url); visitErr != nil {
		err = visitErr
	}
	if err != nil {
		site.fetchFailed(url, err)
	} else if len(tags) == 0 {
		log.Printf("stereogum: no tags found at %s", url)
	}
	return tags
}

func makeStereogumRelease(name string, artistNames []string, link string, publishDate string, releaseType models.ReleaseType) *models.Release {
	release := &models.Release{}
	release.Name = strings.TrimSpace(name)
	if len(release.Name) == 0 {
		return nil
	}

	for _, n := range artistNames {
		n = strings.TrimSpace(n)
		if n != "" {
			release.Artists = append(release.Artists, n)
		}
	}
	if len(release.Artists) == 0 {
		log.Printf("stereogum: skipped %q without an artist", release.Name)
		return nil
	}

	date, err := time.Parse("January 2, 2006", publishDate)
	if err != nil {
		log.Printf("stereogum: parse date %q: %v", publishDate, err)
		return nil
	}
	release.PublishDate = date
	release.Link = link
	release.ReleaseType = releaseType
	release.Source = models.SourceStereogum

	return release
}

func scrapeStereogumCategory(site *Site, baseURL string, labelPrefix string, releaseType models.ReleaseType, maxPages int) []*models.Release {
	var albums []*models.Release
	pagesFollowed := 0

	c := newHTMLCollector(
		site,
		colly.UserAgent(stereogumUserAgent),
	)

	c.OnHTML(`[class*="PostCard_stackedWrapper"]`, func(e *colly.HTMLElement) {
		if site.overEntryLimit(e.Index) {
			return
		}
		link := linkOn("https://stereogum.com", e.ChildAttr(`[class*="PostCard_titleLink"]`, "href"))
		name := onlyText(e, "stereogum", `h3[class*="PostCard_title"] em, h3[class*="PostCard_title"] i`)
		if name == "" {
			return
		}

		h3Text := collapseSpace(e.ChildText(`h3[class*="PostCard_title"]`))
		artist := parseStereogumArtist(h3Text, labelPrefix, name)
		artists := splitStereogumArtists(artist, func() []string { return fetchStereogumTags(site, link) })

		date := strings.TrimSpace(e.ChildText(`[class*="PostCard_dateWrapper"] span`))

		r := makeStereogumRelease(name, artists, link, date, releaseType)
		if r != nil {
			albums = append(albums, r)
		}
	})

	c.OnHTML(`[class*="Pagination_nextLink"]`, func(e *colly.HTMLElement) {
		if pagesFollowed < maxPages-1 {
			pagesFollowed++
			site.visit(c, linkOn("https://stereogum.com", e.Attr("href")))
		}
	})

	site.visit(c, baseURL)
	return albums
}

func GetAlbumsOfTheWeek(site *Site, maxPages int) []*models.Release {
	return scrapeStereogumCategory(
		site,
		"https://stereogum.com/category/reviews/album-of-the-week/",
		"Album Of The Week:",
		models.TypeAlbum,
		maxPages,
	)
}

func GetAlbumsPremature(site *Site, maxPages int) []*models.Release {
	return scrapeStereogumCategory(
		site,
		"https://stereogum.com/category/reviews/premature-evaluation/",
		"Premature Evaluation:",
		models.TypeAlbum,
		maxPages,
	)
}
