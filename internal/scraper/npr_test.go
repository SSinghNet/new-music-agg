package scraper

import (
	"slices"
	"strconv"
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
		{
			"bold artist and italic title without a bullet",
			`Dove Ellis. Tom Smith.<br/><br/>The Starting 5:<br/><br/><strong>Dove Ellis</strong>, <em>Blizzard</em><br/><br/>` +
				`<strong>Tom Smith</strong>, <em>There Isn’t, There Is</em><br/><br/><strong>HTRK</strong>, <em>String of Hearts (Songs of HTRK)</em><br/><br/>` +
				`<em>See our long list, and more on </em><a href="x"><em>npr.org</em></a><em>.</em><br/>Credits:<br/><strong>Host</strong>, <em>Nope</em>`,
			[]string{"Dove Ellis: Blizzard", "Tom Smith: There Isn’t, There Is", "HTRK: String of Hearts (Songs of HTRK)"},
		},
		{
			"bold artist and italic title with a bullet",
			`- <strong>Snocaps (Katie and Allison)</strong>, <em>s/t </em>(<a href="x">Stream</a>)<br/><br/>- <strong>The Charlatans</strong>, <em>We Are Love</em><br/><br/>` +
				`• <strong>keiyaA</strong>, <em>hooke's law</em> (<a href="x">Stream</a>)<ul><li><strong>Hilary Woods</strong>, <em>Night</em></li></ul>`,
			[]string{"Snocaps (Katie and Allison): s/t", "The Charlatans: We Are Love", "keiyaA: hooke's law", "Hilary Woods: Night"},
		},
		{
			"album number before the entry",
			`(00:00) Album No.1<br>Death Cab for Cutie, 'I Built You a Tower' (ANTI-Records)<br/><br/>(08:18) Album No. 2<br>Vince Staples, 'Cry Baby'<br>Staples, 'who is great', talks.<br/><br/>` +
				`(15:43) Album No. 3<br>- Tyla, 'A*Pop'<br/><br/>(20:41) Album No. 4<br>A record, which we like<br/><br/>(27:19) Lightning Round<br>Guests, 'and hosts', talk.`,
			[]string{"Death Cab for Cutie: I Built You a Tower", "Vince Staples: Cry Baby", "Tyla: A*Pop"},
		},
		{
			"colon or space before the title",
			`- Portraits Of Tracy: 'Q: From Where? A: MTV!'<br>• Channel Tres 'Enigma POV'<br>• Guns N' Roses 'Live' EP<br>- obli<br>- Rock 'n' roll, 'Twist'`,
			[]string{"Portraits Of Tracy: Q: From Where? A: MTV!", "Channel Tres: Enigma POV", "Guns N' Roses: Live", "Rock 'n' roll: Twist"},
		},
		{
			"comma inside or after a title without a separator",
			`• Channel Tres 'Hello, World'<br>- Tracy: 'One, Two' EP<br>- Hovvdy 'Big World' (Arts, Crafts)<br>- Twin Shadow 'n' Friends, Georgie`,
			[]string{"Channel Tres: Hello, World", "Tracy: One, Two", "Hovvdy: Big World", "Twin Shadow 'n' Friends: Georgie"},
		},
		{
			"odd whitespace",
			"- Two  Shell,  'Two	 Lines'",
			[]string{"Two Shell: Two Lines"},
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

func TestParseNPRLogsNearMisses(t *testing.T) {
	tests := []struct {
		description, want string
	}{
		{"(00:00) Album No. 1<br>One 'Two'", "One 'Two'"},
		{"(00:00) Album No. 1<br>One: 'Two'", "One: 'Two'"},
		{"(00:00) Album No. 1:<br>One, 'Two'", "One, 'Two'"},
		{"(00:00) Album #1<br>One, 'Two'", "One, 'Two'"},
		{"<strong>One</strong>, <em>Two</em> (Label)", "One, Two (Label)"},
	}
	for _, tt := range tests {
		logs := captureLogs(t)
		if got := parseNPRDescription(tt.description); len(got) != 0 {
			t.Errorf("%q gave %d albums", tt.description, len(got))
		}
		if want := "npr: unexpected album format " + strconv.Quote(tt.want); strings.Count(logs.String(), want) != 1 {
			t.Errorf("%q logged %q, want %q", tt.description, logs, want)
		}
	}
}

func TestParseNPRDoesNotLogOtherLines(t *testing.T) {
	logs := captureLogs(t)
	parseNPRDescription(`Talk about albums.<br>(00:00) Album No. 1<br>- One, 'Two'<br>(01:00) Album No. 2<br>Three, 'Four'<br>` +
		`(02:00) The Lightning Round<br>Guests share picks.<br><strong>Five</strong>, <em>Six</em><br>- <strong>Seven</strong>, <em>Eight</em> (Stream)`)
	if logs.Len() != 0 {
		t.Errorf("logged %q", logs)
	}
}
