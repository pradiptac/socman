package push

import (
	"strings"
	"testing"
)

func TestDeviceCheck(t *testing.T) {
	t.Parallel()
	good := Device{
		Endpoint: "https://fcm.googleapis.com/fcm/send/abc", Auth: "AAAAAAAAAAAAAAAAAAAAAA",
		P256dh: "BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU",
	}
	at := func(endpoint string) Device { d := good; d.Endpoint = endpoint; return d }
	for _, d := range []Device{
		good, at("https://updates.push.services.mozilla.com/wpush/v2/x"), at("https://web.push.apple.com/x"), at("https://db5p.notify.windows.com/w/?token=x"),
		{Endpoint: good.Endpoint, Auth: good.Auth + "==", P256dh: good.P256dh + "="},
	} {
		if err := d.Check(); err != nil {
			t.Errorf("%s: %v", d.Endpoint, err)
		}
	}
	for _, d := range []Device{
		at(""), at("http://fcm.googleapis.com/x"), at("https://push.services.mozilla.com.evil.test/x"), at("https://evilpush.apple.com/x"),
		at("https://fcm.googleapis.com:80/x"), at("https://a@fcm.googleapis.com/x"), at("https://127.0.0.1/x"), at("https://fcm.googleapis.com/" + strings.Repeat("x", 2000)),
		{Endpoint: good.Endpoint, Auth: "AAAA", P256dh: good.P256dh},
		{Endpoint: good.Endpoint, Auth: good.Auth, P256dh: "AAAA"},
		// A point that is not on the curve.
		{Endpoint: good.Endpoint, Auth: good.Auth, P256dh: "BAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAE"},
	} {
		if d.Check() == nil {
			t.Errorf("%+v was accepted", d)
		}
	}
}
