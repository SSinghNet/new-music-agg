package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

type ReleaseType string
type SpecialLabel string
type SourceName string

const (
	TypeAlbum ReleaseType = "album"
	TypeTrack ReleaseType = "track"
)

const (
	SpecialBestNewAlbum   SpecialLabel = "Best New Album"
	SpecialBestNewTrack   SpecialLabel = "Best New Track"
	SpecialBestNewReissue SpecialLabel = "Best New Reissue"
)

const (
	SourceBandcamp  SourceName = "Bandcamp"
	SourceNPR       SourceName = "NPR"
	SourcePitchfork SourceName = "Pitchfork"
	SourceStereogum SourceName = "Stereogum"
	SourceXXL       SourceName = "XXL"
)

type Release struct {
	Name        string        `json:"name"`
	Artists     []string      `json:"artists"`
	PublishDate time.Time     `json:"publish_date"`
	Link        string        `json:"link"`
	Source      SourceName    `json:"source"`
	ReleaseType ReleaseType   `json:"release_type"`
	Special     *SpecialLabel `json:"special,omitempty"`
}

// Key identifies the same release across scrapes, regardless of case,
// surrounding whitespace or artist order.
func (r *Release) Key() string {
	norm := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

	artists := make([]string, len(r.Artists))
	for i, a := range r.Artists {
		artists[i] = norm(a)
	}
	slices.Sort(artists)

	// JSON keeps field boundaries unambiguous; marshalling strings cannot fail.
	b, _ := json.Marshal([]any{norm(string(r.Source)), norm(string(r.ReleaseType)), artists, norm(r.Name)})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
