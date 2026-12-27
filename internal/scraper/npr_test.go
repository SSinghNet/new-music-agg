package scraper

import (
	"slices"
	"strings"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/models"
)

func TestGetNewMusicFriday(t *testing.T) {
	checkReleases(t, GetNewMusicFriday(NewSite(models.SourceNPR), 25))
}

func TestParseNPRDescription(t *testing.T) {
	tests := []struct {
		name, description string
		want              []string
	}{
		{
			"bulleted, quoted",
			`Slayyyter. Yeule. Host <a href="x">Someone</a>, 'quoted' talks.<br/>(02:22) Album No. 1<br>- Slayyyter, 'wor$t man in america'<br/><br/>` +
				`- Damon Locks &amp; D-Composed, 'Dawning'<br>- Josh Johnson, 'It's a Style' (vinyl reissue)<br>- Samara Cyn, 'Detour' EP<br>Credits:<br>- Host, 'Nope'`,
			[]string{"Slayyyter: wor$t man in america", "Damon Locks+D-Composed: Dawning", "Josh Johnson: It's a Style", "Samara Cyn: Detour"},
		},
		{
			"timestamped",
			`(00:00) Introduction &amp; BTS, 'ARIRANG'<br>(08:41) American Football, 'American Football (LP4)'<br>(09:10) Intro: Cat Power, 'Redux'<br>(00:00) Intro &amp; A$AP Rocky, 'Don't Be Dumb'<br>(32:31) The Lightning Round`,
			[]string{"BTS: ARIRANG", "American Football: American Football (LP4)", "Cat Power: Redux", "A$AP Rocky: Don't Be Dumb"},
		},
		{
			"title on next line",
			`(00:00) Introduction<br/><br/>(01:55) Lambchop<br>'Demoed'<br/><br/>(14:26) Julianna Barwick<br>'Threshold' Original Soundtrack`,
			[]string{"Lambchop: Demoed", "Julianna Barwick: Threshold"},
		},
		{
			"unquoted",
			`Featured albums:<br/>• Twin Shadow, Georgie (<a href="x">Stream</a>)<br/><ul><li>Tom Smith, There Is Nothing</li></ul>• Yazmin Lacey, 'Teal Dreams`,
			[]string{"Twin Shadow: Georgie", "Tom Smith: There Is Nothing", "Yazmin Lacey: Teal Dreams"},
		},
		{
			"less-than sign in a title",
			`- MOLIY, 'BADDIES <3 MOLIY'<br/><br/>(34:52) The Lightning Round<br/><br/>- Wyatt Flores, 'Scared of Heights'<br>- Ed Askew, 'The Final Painting'<br/><br/>Sample the albums and see our <a href="x"target="_blank">Long List</a> of notable releases on NPR.org.`,
			[]string{"MOLIY: BADDIES <3 MOLIY", "Wyatt Flores: Scared of Heights", "Ed Askew: The Final Painting"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, r := range parseNPRDescription(tt.description) {
				got = append(got, strings.Join(r.Artists, "+")+": "+r.Name)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestParseNPRArtists(t *testing.T) {
	tests := []struct {
		text string
		want []string
	}{
		{"Mumford & Sons", []string{"Mumford & Sons"}},
		{"Florence & The Machine", []string{"Florence & The Machine"}},
		{"Sly & The Family Stone", []string{"Sly & The Family Stone"}},
		{"Freddie Gibbs & The Alchemist", []string{"Freddie Gibbs", "The Alchemist"}},
		{"The Avett Brothers & Mike Patton", []string{"The Avett Brothers", "Mike Patton"}},
		{"Craig Taborn, Tomeka Reid & Ches Smith", []string{"Craig Taborn", "Tomeka Reid", "Ches Smith"}},
		{"Suzanne Ciani, Metropole Orkest, Simon Dobson", []string{"Suzanne Ciani", "Metropole Orkest", "Simon Dobson"}},
		{"Earl Sweatshirt, MIKE, & Surf Gang", []string{"Earl Sweatshirt", "MIKE", "Surf Gang"}},
		{"Larry June, 2 Chainz & The Alchemist", []string{"Larry June", "2 Chainz", "The Alchemist"}},
		{"Tyler, The Creator", []string{"Tyler, The Creator"}},
		{"Freddie Gibbs, Tyler, The Creator & Mandy, Indiana", []string{"Freddie Gibbs", "Tyler, The Creator", "Mandy, Indiana"}},
		{"Aesop Rock & Blockhead", []string{"Aesop Rock", "Blockhead"}},
	}
	for _, tt := range tests {
		if got := splitNPRArtists(tt.text); !slices.Equal(got, tt.want) {
			t.Errorf("splitNPRArtists(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}
