package models

import "testing"

func TestKey(t *testing.T) {
	base := Release{Name: "Title", Artists: []string{"A", "B"}, Source: SourceNPR, ReleaseType: TypeAlbum}

	same := base
	same.Name = " tITLE "
	same.Artists = []string{"b ", "a"}
	same.Link = "https://example.com"
	if base.Key() != same.Key() {
		t.Error("key should ignore case, whitespace, artist order and link")
	}
	if same.Artists[0] != "b " {
		t.Error("Key must not modify the release")
	}

	for name, change := range map[string]func(*Release){
		"name":    func(r *Release) { r.Name = "Other" },
		"artists": func(r *Release) { r.Artists = []string{"A B"} },
		"source":  func(r *Release) { r.Source = SourceXXL },
		"type":    func(r *Release) { r.ReleaseType = TypeTrack },
	} {
		other := base
		change(&other)
		if base.Key() == other.Key() {
			t.Errorf("key should depend on %s", name)
		}
	}
}
