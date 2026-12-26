package identity

import "testing"

func TestObviousPasswords(t *testing.T) {
	for password, fine := range map[string]bool{
		"short":                        false,
		"aaaaaaaaaaaa":                 false,
		"abababababab":                 false,
		"123456789012":                 false,
		"abcdefghijkl":                 false,
		"qwertyuiop12":                 false,
		"asdfghjklasdf":                false,
		"987654321098":                 false,
		"correct horse battery staple": true,
		"another good password":        true,
		"communityos-dev":              true,
		"tara-kitchen-violin":          true,
		"घर के पास नीम का पेड़": true,
	} {
		if err := checkPassword(password); (err == nil) != fine {
			t.Errorf("%q: %v", password, err)
		}
	}
	for password, want := range map[string]bool{
		"TaraMenon2026!":        true,
		"tara.menon@acme":       true,
		"CommunityOS-2026":      true,
		"password12345":         true,
		"communityos-tara1":     true,
		"tara-kitchen-violin":   false,
		"another good password": false,
		"3981 7734 1120 9962":   false,
	} {
		if got := guessable(password, "Tara Menon", "tara@acme.example"); got != want {
			t.Errorf("%q: guessable is %v", password, got)
		}
	}
}
