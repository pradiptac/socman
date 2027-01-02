package language

import (
	"slices"
	"strings"
	"testing"
)

func TestSay(t *testing.T) {
	for _, code := range All[1:] {
		for _, sentence := range []string{
			"This is required.", "Your visitor has come in", "New notice: Water off",
			"Your maintenance request 12 was cancelled", "Your leave from 2 March was approved",
			"This parking place does not exist or you cannot see it.", "Approved: Order 3: Pump", "The warranty with Cool Air ends on 2 March 2027",
		} {
			got := Say(code, sentence)
			if got == sentence || strings.Contains(got, "{") {
				t.Errorf("%s: %q reads %q", code, sentence, got)
			}
			for _, left := range []string{"maintenance", "March", "warranty", "parking"} {
				if strings.Contains(got, left) {
					t.Errorf("%s: %q still holds %q", code, got, left)
				}
			}
		}
		for _, title := range []string{"Water {b} off", "Meeting", "March", "Floor 3"} {
			if got := Say(code, "New notice: "+title); !strings.HasSuffix(got, title) {
				t.Errorf("%s: what somebody wrote was changed: %q", code, got)
			}
		}
		if got := Say(code, "Whatever nobody translated."); got != "Whatever nobody translated." {
			t.Errorf("%s: got %q", code, got)
		}
	}
	if got := Say(English, "This is required."); got != "This is required." {
		t.Errorf("got %q", got)
	}
}

// Every language says the same things, and no translation loses what is filled in.
func TestDictionaries(t *testing.T) {
	keys := func(code string) (list []string) {
		d := load()[code]
		for key := range d.whole {
			list = append(list, key)
		}
		for _, p := range d.patterns {
			list = append(list, p.like.String())
			got := place.FindAllString(p.text, -1)
			slices.Sort(got)
			want := slices.Sorted(slices.Values(p.names))
			// What does not exist has no name: its gender would decide the sentence.
			if !slices.Equal(got, want) && !strings.Contains(p.like.String(), "does not exist or you cannot see it") {
				t.Errorf("%s: %s fills in %v", code, p.like, got)
			}
		}
		slices.Sort(list)
		return list
	}
	first := keys("hi")
	for _, code := range All[2:] {
		if !slices.Equal(keys(code), first) {
			t.Errorf("%s and hi do not translate the same sentences", code)
		}
	}
}

func TestAsked(t *testing.T) {
	for header, want := range map[string]string{
		"": "en", "hi": "hi", "kn-IN,kn;q=0.9,en;q=0.8": "kn", "ta-IN, mr;q=0.5": "mr", "xx,;;,-": "en",
	} {
		if got := Asked(header); got != want {
			t.Errorf("%q: got %s, want %s", header, got, want)
		}
	}
}
