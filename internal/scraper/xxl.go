package scraper

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/models"

	"github.com/gocolly/colly"
)

const (
	xxlFirstPageEntries = 10
	xxlPageEntries      = 12
)

var xxlTrackRe = regexp.MustCompile(`^(.+?)(?:'s|')?\s*"([^"]+?)"(?:\s*[Ff]eaturing.*)?$`)
var xxlArtistSplitRe = regexp.MustCompile(`\s*[,&]\s*|\s+and\s+`)

func parseXXLArtists(artist string) []string {
	var artists []string
	for _, a := range xxlArtistSplitRe.Split(artist, -1) {
		artists = appendArtist(artists, a)
	}
	return artists
}

func makeXXLRelease(name string, artist string, publishDate string, link string, releaseType models.ReleaseType) *models.Release {
	release := &models.Release{}
	release.Name = collapseSpace(name)
	if release.Name == "" {
		return nil
	}

	release.Artists = parseXXLArtists(collapseSpace(artist))
	if len(release.Artists) == 0 {
		log.Printf("xxl: skipped %q without an artist", shortPrintable(name))
		return nil
	}

	date, err := time.Parse("2006-01-02 15:04:05 -0700", publishDate)
	if err != nil {
		log.Printf("xxl: parse date %q: %v", publishDate, err)
		return nil
	}
	release.PublishDate = date
	release.Link = "https:" + link
	release.ReleaseType = releaseType
	release.Source = models.SourceXXL

	return release
}

func fetchXXLPage(site *Site, url string) ([]byte, error) {
	resp, err := site.get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func xxlOffset(page int) int {
	if page <= 1 {
		return 0
	}
	return xxlFirstPageEntries + xxlPageEntries*(page-2)
}

func GetBangers(site *Site, page int) []*models.Release {
	url := fmt.Sprintf("https://www.xxlmag.com/rest/carbon/filter/main/tags/bangers/page/%d/offset/%d/", page, xxlOffset(page))
	bodyBytes, err := fetchXXLPage(site, url)
	if err != nil {
		site.fetchFailed(url, err)
		return nil
	}

	type xxlEntry struct {
		L3 struct {
			L4 struct {
				PublishDate string `json:"postDateGmt"`
				Title       string `json:"title"`
				Url         string `json:"url"`
			} `json:"mainData"`
		} `json:"data"`
	}
	type xxlResponse struct {
		L1 struct {
			L2 struct {
				Data map[string]xxlEntry `json:"dataDetails"`
			} `json:"carbonwidget/taxonomy-1"`
		} `json:"widgets"`
	}

	var xxl xxlResponse
	if err := json.Unmarshal(bodyBytes, &xxl); err != nil {
		site.fetchFailed(url, fmt.Errorf("decode listing: %w", err))
		return nil
	}

	entries, roundups := 0, 0
	for _, v := range xxl.L1.L2.Data {
		title := v.L3.L4.Title
		if title != "" && v.L3.L4.Url != "" && v.L3.L4.PublishDate != "" {
			entries++
		}
		if strings.Contains(title, "Songs") || strings.Contains(title, "Projects") {
			roundups++
		}
	}
	site.addListing(entries, roundups)

	var releases []*models.Release
	index := 0
	for _, v := range xxl.L1.L2.Data {
		if site.overEntryLimit(index) {
			break
		}
		index++
		title := v.L3.L4.Title
		publishDate := v.L3.L4.PublishDate
		u := v.L3.L4.Url
		if strings.Contains(title, "Songs") {
			releases = append(releases, getBangersTracks(site, u, publishDate)...)
		} else if strings.Contains(title, "Projects") {
			releases = append(releases, getBangersAlbums(site, u, publishDate)...)
		}
	}

	return releases
}

func getBangersTracks(site *Site, url string, publishDate string) []*models.Release {
	var tracks []*models.Release

	c := newHTMLCollector(site)
	c.OnHTML("h3", func(h *colly.HTMLElement) {
		if site.overEntryLimit(h.Index) {
			return
		}
		match := xxlTrackRe.FindStringSubmatch(h.Text)
		if match == nil {
			if strings.ContainsAny(h.Text, `"“”`) {
				log.Printf("xxl: unexpected track format %q", shortPrintable(h.Text))
			}
			return
		}
		if r := makeXXLRelease(match[2], match[1], publishDate, url, models.TypeTrack); r != nil {
			tracks = append(tracks, r)
		}
	})
	site.visit(c, "https:"+url)

	return tracks
}

func getBangersAlbums(site *Site, url string, publishDate string) []*models.Release {
	var albums []*models.Release

	c := newHTMLCollector(site)
	c.OnHTML(".list-post-right header", func(h *colly.HTMLElement) {
		if site.overEntryLimit(h.Index) {
			return
		}
		r := makeXXLRelease(onlyText(h, "xxl", "h2"), h.ChildText("small"), publishDate, url, models.TypeAlbum)
		if r != nil {
			albums = append(albums, r)
		}
	})
	site.visit(c, "https:"+url)

	return albums
}
