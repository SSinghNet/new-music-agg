package scraper

import (
	"encoding/xml"
	"fmt"
	"html"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

const nprFeedURL = "https://feeds.npr.org/510019/podcast.xml"

var (
	nprBreakRe = regexp.MustCompile(`(?i)<br\s*/?>|</?(?:p|ul|div)\b[^>]*>|</li>`)
	nprItemRe  = regexp.MustCompile(`(?i)<li\b[^>]*>`)
	nprTagRe   = regexp.MustCompile(`</?[A-Za-z][^>]*>`)

	nprBoldEntryRe = regexp.MustCompile(`(?mi)^\s*<strong>([^<]+)</strong>,\s*<em>([^<]+)</em>\s*$`)

	nprBoldNearMissRe = regexp.MustCompile(`(?mi)^\s*<strong>[^<]+</strong>,\s*<em>[^<]+</em>.*$`)

	nprCreditsRe      = regexp.MustCompile(`^(?:Credits|Hosts?:|Audio Producers?:)`)
	nprBulletRe       = regexp.MustCompile(`^[-–•]\s*`)
	nprTimestampRe    = regexp.MustCompile(`^\(\d+:\d+(?::\d+)?\)\s*`)
	nprIntroRe        = regexp.MustCompile(`^Intro(?:duction)?(?:\s*&|:)\s+`)
	nprQuotedRe       = regexp.MustCompile(`^(.+?),\s*['‘’"“](.+)['’"”](?:\s.*)?$`)
	nprUnseparatedRe  = regexp.MustCompile(`^(.+?)(?::\s*|\s+)['‘“](.+)['’”](\s.*)?$`)
	nprAlbumNumberRe  = regexp.MustCompile(`^Album No\.\s*\d+$`)
	nprAlbumHeadingRe = regexp.MustCompile(`(?i)^Album\s*(?:No\.?|#)?\s*\d+:?$`)
	nprTitleRe        = regexp.MustCompile(`^['‘"“](.+)['’"”](?:\s.*)?$`)
	nprBandSuffixRe   = regexp.MustCompile(`(?i)^(?:the\s+.+|sons|co\.?)$`)
	nprNoteRe         = regexp.MustCompile(`,?\s*\([^)]+\)\s*$`)
)

type nprEpisode struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	PubDate     string `xml:"pubDate"`
	Description string `xml:"description"`
}

func GetNewMusicFriday(site *Site, maxEpisodes int) []*models.Release {
	episodes, err := fetchNPREpisodes(site)
	if err != nil {
		site.fetchFailed(nprFeedURL, err)
		return nil
	}

	var albums []*models.Release
	seen := 0
	for _, e := range episodes {
		if !strings.Contains(e.Title, "New Music Friday") {
			continue
		}
		if seen == maxEpisodes {
			break
		}
		seen++

		date, err := time.Parse(time.RFC1123Z, strings.TrimSpace(e.PubDate))
		if err != nil {
			log.Printf("npr: parse date %q: %v", e.PubDate, err)
			continue
		}
		date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)

		found := parseNPRDescription(e.Description)
		if len(found) == 0 {
			log.Printf("npr: no albums listed in %q (%s)", e.Title, e.PubDate)
		}
		for i, a := range found {
			if site.overEntryLimit(i) {
				break
			}
			a.PublishDate = date
			a.Link = strings.TrimSpace(e.Link)
			albums = append(albums, a)
		}
	}
	return albums
}

func fetchNPREpisodes(site *Site) ([]nprEpisode, error) {
	resp, err := site.get(nprFeedURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}

	var feed struct {
		Episodes []nprEpisode `xml:"channel>item"`
	}
	if err := xml.NewDecoder(resp.Body).Decode(&feed); err != nil {
		return nil, fmt.Errorf("decode feed: %w", err)
	}
	return feed.Episodes, nil
}

func splitNPRArtists(text string) []string {
	var artists []string
	for part := range strings.SplitSeq(text, "&") {
		part = strings.TrimSpace(part)
		if len(artists) > 0 && nprBandSuffixRe.MatchString(part) && !strings.EqualFold(part, "The Alchemist") {
			artists[len(artists)-1] += " & " + part
			continue
		}
		for artist := range strings.SplitSeq(part, ",") {
			artists = appendArtist(artists, artist)
		}
	}
	return artists
}

func parseUnseparatedNPREntry(entry string) (artist, name string, ok bool) {
	m := nprUnseparatedRe.FindStringSubmatch(entry)
	if m == nil {
		return "", "", false
	}
	afterTitle, _, _ := strings.Cut(m[3], "(")
	return m[1], m[2], !strings.Contains(m[1], ",") && !strings.Contains(afterTitle, ",")
}

func logUnexpectedNPREntry(entry string) {
	log.Printf("npr: unexpected album format %q", shortPrintable(entry))
}

func parseNPRDescription(description string) []*models.Release {
	text := nprBreakRe.ReplaceAllString(description, "\n")
	text = nprBoldEntryRe.ReplaceAllString(text, "\n• ${1}, “${2}”\n")
	for _, line := range nprBoldNearMissRe.FindAllString(text, -1) {
		logUnexpectedNPREntry(html.UnescapeString(nprTagRe.ReplaceAllString(line, "")))
	}
	text = nprItemRe.ReplaceAllString(text, "\n• ")
	text = html.UnescapeString(nprTagRe.ReplaceAllString(text, ""))

	var albums []*models.Release
	add := func(artists, name string) {
		if r := makeNPRRelease(name, splitNPRArtists(artists)); r != nil {
			albums = append(albums, r)
		} else {
			log.Printf("npr: skipped entry with artist %q and title %q", artists, name)
		}
	}

	pendingArtist := ""
	for line := range strings.SplitSeq(text, "\n") {
		line = collapseSpace(line)
		if line == "" {
			continue
		}
		if nprCreditsRe.MatchString(line) {
			break
		}

		if m := nprTitleRe.FindStringSubmatch(line); m != nil && pendingArtist != "" {
			add(pendingArtist, m[1])
			pendingArtist = ""
			continue
		}
		numbered := nprAlbumNumberRe.MatchString(pendingArtist)
		underHeading := nprAlbumHeadingRe.MatchString(pendingArtist)
		pendingArtist = ""

		entry := nprTimestampRe.ReplaceAllString(line, "")
		timestamped := entry != line
		entry = nprBulletRe.ReplaceAllString(entry, "")
		if entry == line && !(numbered && nprQuotedRe.MatchString(line)) {
			if underHeading {
				logUnexpectedNPREntry(line)
			}
			continue
		}
		entry = nprIntroRe.ReplaceAllString(entry, "")

		if m := nprQuotedRe.FindStringSubmatch(entry); m != nil {
			add(m[1], m[2])
		} else if timestamped {
			pendingArtist = entry
		} else if artist, name, ok := parseUnseparatedNPREntry(entry); ok {
			add(artist, name)
		} else if artist, name, ok := strings.Cut(entry, ","); ok {
			name = nprNoteRe.ReplaceAllString(name, "")
			add(artist, strings.Trim(name, ` '‘’"“”`))
		} else {
			logUnexpectedNPREntry(entry)
		}
	}
	return albums
}

func makeNPRRelease(name string, artistNames []string) *models.Release {
	release := &models.Release{
		Name:        strings.TrimSpace(name),
		ReleaseType: models.TypeAlbum,
		Source:      models.SourceNPR,
	}
	for _, n := range artistNames {
		if n = strings.TrimSpace(n); n != "" {
			release.Artists = append(release.Artists, n)
		}
	}
	if release.Name == "" || len(release.Artists) == 0 {
		return nil
	}
	return release
}
