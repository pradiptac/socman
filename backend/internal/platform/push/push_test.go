package push

import (
	"strings"
	"testing"
)

func TestDeviceCheck(t *testing.T) {
	t.Parallel()
	good := Device{
		Service:  WebService,
		Endpoint: "https://fcm.googleapis.com/fcm/send/abc", Auth: "AAAAAAAAAAAAAAAAAAAAAA",
		P256dh: "BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU",
	}
	at := func(endpoint string) Device { d := good; d.Endpoint = endpoint; return d }
	for _, d := range []Device{
		good, at("https://updates.push.services.mozilla.com/wpush/v2/x"), at("https://web.push.apple.com/x"), at("https://db5p.notify.windows.com/w/?token=x"),
		{Service: WebService, Endpoint: good.Endpoint, Auth: good.Auth + "==", P256dh: good.P256dh + "="},
		{Service: FCMService, Endpoint: "dGVzdA:APA91b-_" + strings.Repeat("x", 120)},
		{Service: APNsService, Endpoint: strings.Repeat("0f", 32)},
	} {
		if err := d.Check(); err != nil {
			t.Errorf("%s: %v", d.Endpoint, err)
		}
	}
	for _, d := range []Device{
		at(""), at("http://fcm.googleapis.com/x"), at("https://push.services.mozilla.com.evil.test/x"), at("https://evilpush.apple.com/x"),
		at("https://fcm.googleapis.com:80/x"), at("https://a@fcm.googleapis.com/x"), at("https://127.0.0.1/x"), at("https://fcm.googleapis.com/" + strings.Repeat("x", 2000)),
		{Service: WebService, Endpoint: good.Endpoint, Auth: "AAAA", P256dh: good.P256dh},
		{Service: WebService, Endpoint: good.Endpoint, Auth: good.Auth, P256dh: "AAAA"},
		// A point that is not on the curve.
		{Service: WebService, Endpoint: good.Endpoint, Auth: good.Auth, P256dh: "BAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAE"},
		{Service: "other", Endpoint: good.Endpoint},
		{Endpoint: good.Endpoint, Auth: good.Auth, P256dh: good.P256dh},
		{Service: FCMService, Endpoint: good.Endpoint},
		{Service: FCMService, Endpoint: "short"},
		{Service: APNsService, Endpoint: "../3/device/" + strings.Repeat("0f", 32)},
		{Service: APNsService, Endpoint: strings.Repeat("0F", 32)},
	} {
		if d.Check() == nil {
			t.Errorf("%+v was accepted", d)
		}
	}
}
