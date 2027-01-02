package flood

import (
	"net/netip"
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	l := New(60)
	l.now = func() time.Time { return now }
	for i := range 60 {
		if _, ok := l.Allow("a"); !ok {
			t.Fatalf("request %d was refused", i+1)
		}
	}
	if wait, ok := l.Allow("a"); ok || wait != time.Second {
		t.Errorf("request 61: %v, %v", wait, ok)
	}
	if _, ok := l.Allow("b"); !ok {
		t.Error("somebody else was refused")
	}
	now = now.Add(time.Second)
	if _, ok := l.Allow("a"); !ok {
		t.Error("still refused after the wait")
	}
	if _, ok := l.Allow("a"); ok {
		t.Error("a second gave more than one request")
	}
	now = now.Add(3 * time.Minute)
	l.Allow("c")
	if len(l.buckets) != 1 {
		t.Errorf("%d keys are kept", len(l.buckets))
	}
	off := New(0)
	for range 1000 {
		if _, ok := off.Allow("a"); !ok {
			t.Fatal("a limit of 0 limits")
		}
	}
}

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.7": "203.0.113.7", "10.1.2.3": "", "127.0.0.1": "", "192.168.0.9": "", "fd00::1": "",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
	} {
		if got := Address(netip.MustParseAddr(in)); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	if Address(netip.Addr{}) != "" {
		t.Error("no address has a key")
	}
}
