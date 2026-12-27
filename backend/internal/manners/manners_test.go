package manners

import "testing"

func TestFind(t *testing.T) {
	own := map[string]bool{plain("Durian"): true}
	for text, want := range map[string]string{
		"A teak table, no scratches":  "",
		"Call Dick in Scunthorpe":     "",
		"You FUCKER!":                 "FUCKER",
		"what the fuuuuck":            "fuuuuck",
		"b1tch":                       "b1tch",
		"तुम चूतिया हो":               "चूतिया",
		"भड़वा":                       "भड़वा",
		"Flat 101, 3rd floor, ₹5,000": "",
		"I sell a durian":             "durian",
	} {
		if got := find(text, own); got != want {
			t.Errorf("%q: found %q", text, got)
		}
	}
	if One("two words") || !One("ಸೂಳೆ") {
		t.Error("a word is not told from several")
	}
}
