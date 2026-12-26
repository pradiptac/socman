package reqctx

import (
	"net/netip"
	"testing"
)

func TestNetwork(t *testing.T) {
	for given, want := range map[string]string{
		"203.0.113.9":          "203.0.113.9",
		"::ffff:203.0.113.9":   "203.0.113.9",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1": "2001:db8:1:2::/64",
		"2001:db8:1:3::1":      "2001:db8:1:3::/64",
		"fe80::1%eth0":         "fe80::/64",
	} {
		if got := (Info{IP: netip.MustParseAddr(given)}).Network(); got != want {
			t.Errorf("%s counts as %s, want %s", given, got, want)
		}
	}
}
