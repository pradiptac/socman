package tests

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
)

type queries = *dbgen.Queries

// to returns the texts that went to one address of the simulators.
func (m *mailbox) to(address string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []string{}
	for _, x := range m.messages {
		if x.To == address {
			out = append(out, x.Text)
		}
	}
	return out
}

var codePattern = regexp.MustCompile(`^\d{6}`)

// agree gives a number and proves that it is theirs.
func (h home) agree(c *client, channel, number string) {
	h.t.Helper()
	c.do("PUT", "/message-phone", object{"channel": channel, "number": "+" + number}).want(204)
	h.work()
	sent := h.mail.to(number + "@" + channel + ".example.com")
	if len(sent) == 0 {
		h.t.Fatal("no code came")
	}
	c.do("POST", "/message-phone/confirm", object{"code": codePattern.FindString(sent[len(sent)-1])}).want(204)
}

func (h home) announce(title string, urgent bool) uuid.UUID {
	h.t.Helper()
	id := data[created](h.admin.do("POST", h.at+"/notices", object{"category": "safety", "title": title, "body": "Go down.", "needs_acknowledgement": false, "urgent": urgent}).want(201)).ID
	h.admin.do("POST", path("notices", id, "/publish"), nil).want(204)
	h.work()
	return id
}

type phoneView struct {
	Offered         []string
	Channel, Ending *string
	AgreedAt        *time.Time `json:"agreed_at"`
}

func TestUrgentMessagesByPhone(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	h.participant("ned")
	const number = "919876543210"
	at := h.at + "/message-channels"

	rita.do("PUT", "/message-phone", object{"channel": "sms", "number": "+" + number}).wantCode(409, "CHANNEL_OFF")
	h.staff("sam", "secretary").do("GET", at, nil).want(403)
	h.admin.do("PUT", at, object{"sms": true, "whatsapp": false}).want(204)
	rita.do("PUT", "/message-phone", object{"channel": "whatsapp", "number": "+" + number}).wantCode(409, "CHANNEL_OFF")
	rita.do("PUT", "/message-phone", object{"channel": "sms", "number": "98765 43210"}).want(422)
	rita.do("PUT", "/message-phone", object{"channel": "sms", "number": "+91 98765-43210"}).want(204)

	// Until the code is entered nothing else goes there.
	h.announce("Lift stuck", true)
	texts := h.mail.to(number + "@sms.example.com")
	if len(texts) != 1 {
		t.Fatalf("before the code: %v", texts)
	}
	code := codePattern.FindString(texts[0])
	if got := data[phoneView](rita.do("GET", "/message-phone", nil).want(200)); got.AgreedAt != nil || *got.Ending != "3210" || !slices.Equal(got.Offered, []string{"sms"}) {
		t.Errorf("she sees %+v", got)
	}
	for _, column := range []string{"payload::text", "last_error"} {
		if scalar[bool](h.env, `SELECT EXISTS (SELECT 1 FROM integrations.outbox_events WHERE `+column+` LIKE '%' || $1 || '%' OR `+column+` LIKE '%9876543210%')`, code) {
			t.Error("the queue holds the code or the number")
		}
	}
	if scalar[bool](h.env, `SELECT EXISTS (SELECT 1 FROM audit.audit_events WHERE metadata::text ~ '3210')`) || strings.Contains(h.log.String(), "3210") {
		t.Error("the number is in the activity log or in the log")
	}
	if scalar[bool](h.env, `SELECT position('9876543210'::bytea IN number_sealed) > 0 FROM communications.phones`) {
		t.Error("the number is stored in the clear")
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	rita.do("POST", "/message-phone/confirm", object{"code": wrong}).want(422)
	rita.do("POST", "/message-phone/confirm", object{"code": code}).want(204)
	rita.do("POST", "/message-phone/confirm", object{"code": code}).wantCode(409, "CODE_EXPIRED")

	// Only what is urgent, and only to who agreed.
	h.announce("Yoga", false)
	id := h.announce("Fire in block B", true)
	texts = h.mail.to(number + "@sms.example.com")
	if len(texts) != 2 || !strings.HasPrefix(texts[1], "lake: Urgent notice: Fire in block B http://app.test/notices/"+id.String()) {
		t.Errorf("she got %v", texts)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM communications.deliveries WHERE channel = 'sms'`); n != 1 {
		t.Errorf("%d messages by SMS, want 1", n)
	}
	// An emergency is emailed also to those who want no emails about notices.
	rita.do("PATCH", "/notification-preferences", object{"notice_emails": false}).want(204)
	h.announce("Gas leak", true)
	if sent := h.sentTo("rita"); !slices.Contains(sent, "lake: Urgent notice: Gas leak") {
		t.Errorf("her emails: %v", sent)
	}

	rita.do("DELETE", "/message-phone", nil).want(204)
	h.announce("Water leak", true)
	if got := data[phoneView](rita.do("GET", "/message-phone", nil).want(200)); got.Channel != nil || len(h.mail.to(number+"@sms.example.com")) != 3 {
		t.Errorf("after stopping: %+v", got)
	}
	if scalar[int](h.env, `SELECT count(*) FROM communications.phones WHERE number_sealed IS NOT NULL`) != 0 {
		t.Error("the number is still there")
	}
}

func TestCodesRunOut(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	h.admin.do("PUT", h.at+"/message-channels", object{"sms": false, "whatsapp": true}).want(204)
	ask := object{"channel": "whatsapp", "number": "+919876543210"}
	newest := func() string {
		h.work()
		texts := h.mail.to("919876543210@whatsapp.example.com")
		return codePattern.FindString(texts[len(texts)-1])
	}
	rita.do("PUT", "/message-phone", ask).want(204)
	code := newest()
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for range 5 {
		rita.do("POST", "/message-phone/confirm", object{"code": wrong}).want(422)
	}
	rita.do("POST", "/message-phone/confirm", object{"code": code}).wantCode(409, "CODE_EXPIRED")
	rita.do("PUT", "/message-phone", ask).want(204)
	code = newest()
	h.exec(`UPDATE communications.phones SET code_expires_at = now() - interval '1 second'`)
	rita.do("POST", "/message-phone/confirm", object{"code": code}).wantCode(409, "CODE_EXPIRED")
	// Removing the number does not give more codes.
	rita.do("DELETE", "/message-phone", nil).want(204)
	for range 3 {
		rita.do("PUT", "/message-phone", ask).want(204)
	}
	rita.do("PUT", "/message-phone", ask).wantCode(409, "TOO_MANY_CODES")
	h.exec(`UPDATE communications.phones SET codes_on = codes_on - 1`)
	rita.do("PUT", "/message-phone", object{"channel": "whatsapp", "number": "+919876500000"}).want(204)
	h.work()
	if list := inbox(rita); len(list) != 1 || !strings.Contains(list[0].Title, "ends in 0000") {
		t.Errorf("about a number that does not exist she was told %+v", list)
	}
}

func TestFailedMessagesAreVisibleAndRetried(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	h.admin.do("PUT", h.at+"/message-channels", object{"sms": true, "whatsapp": true}).want(204)
	h.agree(rita, "sms", "919876543210")
	h.exec(`UPDATE communications.deliveries SET created_at = created_at`)

	id := data[created](h.admin.do("POST", h.at+"/notices", object{"category": "safety", "title": "Private matter", "body": "x", "needs_acknowledgement": false, "urgent": true}).want(201)).ID
	h.admin.do("POST", path("notices", id, "/publish"), nil).want(204)
	announced := scalar[uuid.UUID](h.env, `SELECT id FROM integrations.outbox_events WHERE event_type = 'notification.announced' AND processed_at IS NULL`)
	must(t, h.runner.Handle(t.Context(), announced, false))
	event := func(channel string) uuid.UUID {
		return scalar[uuid.UUID](h.env, `SELECT event_id FROM communications.deliveries WHERE channel = $1`, channel)
	}
	h.mail.fail = errors.New("the provider is down")
	for _, channel := range []string{"email", "sms"} {
		for _, last := range []bool{false, true} {
			if h.runner.Handle(t.Context(), event(channel), last) == nil {
				t.Fatal("the failure was hidden from the queue")
			}
		}
	}
	h.mail.fail = nil

	type failure struct {
		ID                             uuid.UUID
		Channel, Topic, Person, Reason string
	}
	failed := func() []failure { return data[[]failure](h.admin.do("GET", h.at+"/deliveries/failed", nil).want(200)) }
	list := failed()
	if len(list) != 2 || list[0].Person != "rita" || list[0].Reason != "unavailable" || list[0].Topic != "notices" {
		t.Fatalf("the office sees %+v", list)
	}
	if body := string(h.admin.do("GET", h.at+"/deliveries/failed", nil).body); strings.Contains(body, "Private matter") {
		t.Error("the list says what the message is about")
	}
	rita.do("GET", h.at+"/deliveries/failed", nil).want(403)
	h.staff("anil", "accountant").do("POST", h.at+"/deliveries/retry", object{}).want(403)

	h.admin.do("POST", h.at+"/deliveries/retry", object{"delivery_id": uuid.New()}).wantCode(409, "NOTHING_FAILED")
	h.admin.do("POST", h.at+"/deliveries/retry", object{"delivery_id": list[0].ID}).want(204)
	if left := failed(); len(left) != 1 || left[0].ID != list[1].ID {
		t.Errorf("after trying one again: %+v", left)
	}
	h.admin.do("POST", h.at+"/deliveries/retry", object{}).want(204)
	h.work()
	if len(failed()) != 0 || len(h.sentTo("rita")) != 1 || len(h.mail.to("919876543210@sms.example.com")) != 2 {
		t.Errorf("after the retry: %+v, %v", failed(), h.mail.messages)
	}
	type channel struct {
		Channel               string
		Sent, Waiting, Failed int
	}
	if got := data[struct{ Channels []channel }](h.admin.do("GET", h.at+"/deliveries", nil).want(200)).Channels; !slices.Equal(got, []channel{{"email", 1, 0, 0}, {"sms", 1, 0, 0}}) {
		t.Errorf("in all: %+v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM communications.notifications WHERE topic = 'notices'`); n != 1 {
		t.Errorf("the retries told her %d times", n)
	}

	// A number that the provider refuses is not tried again by itself.
	h.exec(`UPDATE identity.users SET primary_email = NULL WHERE display_name = 'rita'`)
	rita.do("PUT", "/message-phone", object{"channel": "sms", "number": "+919876543211"}).want(204)
	h.work()
	h.exec(`UPDATE communications.phones SET agreed_at = now()`)
	h.exec(`UPDATE communications.phones SET number_sealed = $1`, h.sealed("+919876500000"))
	h.announce("Fire", true)
	if list := failed(); len(list) != 1 || list[0].Reason != "refused" || list[0].Channel != "sms" {
		t.Errorf("the refused one: %+v", list)
	}
}

func TestSocietiesWordTheirMessages(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.participant("rita")
	secretary := h.staff("sam", "secretary")
	at := h.at + "/message-templates"
	h.staff("anil", "accountant").do("PUT", at+"/notice", object{"title": "x"}).want(403)
	secretary.do("PUT", at+"/password_link", object{"title": "x"}).want(404)
	secretary.do("PUT", at+"/notice", object{"title": "News: {title} by {author}"}).want(422)
	secretary.do("PUT", at+"/notice", object{"title": "News\r\nBcc: x@example.com"}).want(422)
	secretary.do("PUT", at+"/notice", object{"title": ""}).want(422)
	secretary.do("PUT", at+"/notice", object{"title": "Notice board: {title}", "body": "Dear neighbour,\nplease read “{title}”."}).want(204)

	id := h.publish("Water {unit}", false)
	h.work()
	if got := h.sentTo("rita"); len(got) != 1 || got[0] != "lake: Notice board: Water {unit}" {
		t.Errorf("the subject is %v", got)
	}
	if text := h.mail.to("rita@example.com")[0]; !strings.Contains(text, "please read “Water {unit}”.") || !strings.Contains(text, path("notices", id)) {
		t.Errorf("the email reads %q", text)
	}
	type template struct {
		Kind, Title string
		UsualTitle  string  `json:"usual_title"`
		UpdatedBy   *string `json:"updated_by"`
	}
	list := data[struct{ Items []template }](secretary.do("GET", at, nil).want(200)).Items
	i := slices.IndexFunc(list, func(x template) bool { return x.Kind == "notice" })
	if len(list) != 6 || list[i].Title != "Notice board: {title}" || list[i].UsualTitle != "New notice: {title}" || *list[i].UpdatedBy != "sam" {
		t.Errorf("the list: %+v", list)
	}
	secretary.do("DELETE", at+"/notice", nil).want(204)
	secretary.do("DELETE", at+"/notice", nil).want(204)
	h.publish("Lift", false)
	h.work()
	if got := h.sentTo("rita"); got[1] != "lake: New notice: Lift" {
		t.Errorf("the usual words are %v", got)
	}
}

func TestMessagesInTheApps(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	app := func(service, token string) object { return object{"service": service, "token": token} }
	token := "abc:" + strings.Repeat("x", 140)
	rita.do("PUT", "/push-device/app", app("fcm", "https://localhost/")).want(422)
	rita.do("PUT", "/push-device/app", app("apns", "../x")).want(422)
	rita.do("PUT", "/push-device/app", app("web", token)).wantCode(409, "NOT_CONNECTED")
	// The app does it at each start. Only a new token is news.
	for range 3 {
		rita.do("PUT", "/push-device/app", app("fcm", token)).want(204)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'notification.device.add'`); n != 1 {
		t.Errorf("the audit trail has it %d times", n)
	}
	type view struct {
		Apps  []string
		On    bool
		Until time.Time
	}
	if got := data[view](rita.do("GET", "/push-device", nil).want(200)); !got.On || len(got.Apps) != 2 || time.Until(got.Until) < 29*24*time.Hour {
		t.Errorf("she sees %+v", got)
	}
	h.announce("Yoga", false)
	if texts := h.mail.to("device@push.example.com"); len(texts) != 1 {
		t.Errorf("the phone shows %v", texts)
	}
	// Another person signs in on the same phone.
	sam := h.signIn(h.societyPerson("sam", h.tenant, h.society, "secretary"))
	sam.do("PUT", "/push-device/app", app("fcm", token)).want(204)
	if got := data[view](rita.do("GET", "/push-device", nil).want(200)); got.On {
		t.Error("the phone still belongs to her")
	}
	rita.do("PUT", "/push-device/app", app("apns", strings.Repeat("0f", 32))).want(204)
	rita.do("DELETE", "/push-device", nil).want(204)
	if n := scalar[int](h.env, `SELECT count(*) FROM communications.push_devices`); n != 1 {
		t.Errorf("%d phones are left", n)
	}
}

func TestMessagesOnDevices(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	device := func(n string) object {
		return object{
			"endpoint": "https://fcm.googleapis.com/fcm/send/" + n, "auth": "AAAAAAAAAAAAAAAAAAAAAA",
			"p256dh": "BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU",
		}
	}
	// The server calls the address, so it takes only those of push services.
	for _, endpoint := range []string{"http://fcm.googleapis.com/x", "https://localhost/x", "https://169.254.169.254/x", "https://fcm.googleapis.com.evil.test/x", "https://fcm.googleapis.com:8443/x", "https://user@fcm.googleapis.com/x"} {
		rita.do("PUT", "/push-device", with(device("a"), object{"endpoint": endpoint})).want(422)
	}
	rita.do("PUT", "/push-device", with(device("a"), object{"p256dh": "AAAA"})).want(422)
	rita.do("PUT", "/push-device", device("a")).want(204)
	rita.do("PUT", "/push-device", device("b")).want(204)
	if n := scalar[int](h.env, `SELECT count(*) FROM communications.push_devices`); n != 1 {
		t.Errorf("one sign-in has %d devices", n)
	}
	shown := func() int { return len(h.mail.to("device@push.example.com")) }
	h.announce("Yoga", false)
	if texts := h.mail.to("device@push.example.com"); len(texts) != 1 || !strings.Contains(texts[0], "New notice: Yoga") || !strings.Contains(texts[0], "?society="+h.society.String()) {
		t.Errorf("the device shows %v", texts)
	}
	rita.do("PATCH", "/notification-preferences", object{"push_urgent_only": true}).want(204)
	h.announce("Dance", false)
	if shown() != 1 {
		t.Error("it shows what is not urgent")
	}
	h.announce("Fire", true)
	if shown() != 2 {
		t.Error("it does not show what is urgent")
	}

	// Another person of another account signs in with the same browser.
	other := h.addTenant("other")
	stranger := h.signIn(h.societyPerson("stella", other, h.addSociety(other, "palm"), "secretary"))
	stranger.do("PUT", "/push-device", device("b")).want(204)
	if name := scalar[string](h.env, `SELECT u.display_name FROM communications.push_devices d JOIN identity.users u ON u.id = d.user_id`); name != "stella" {
		t.Errorf("the device belongs to %s", name)
	}
	type view struct {
		PublicKey string `json:"public_key"`
		On        bool
	}
	if got := data[view](rita.do("GET", "/push-device", nil).want(200)); got.On || len(got.PublicKey) != 87 {
		t.Errorf("she sees %+v", got)
	}

	rita.do("PUT", "/push-device", device("c")).want(204)
	rita.do("POST", "/auth/logout", nil).want(204)
	h.announce("Flood", true)
	if shown() != 2 {
		t.Error("a device shows messages after signing out")
	}
	must(t, h.db.SystemTx(t.Context(), func(q queries) error { return h.jobs.Sweep(t.Context(), q) }))
	if n := scalar[int](h.env, `SELECT count(*) FROM communications.push_devices`); n != 1 {
		t.Errorf("%d devices are left, want that of the other person", n)
	}
	stranger.do("DELETE", "/push-device", nil).want(204)
	if n := scalar[int](h.env, `SELECT count(*) FROM communications.push_devices`); n != 0 {
		t.Error("the device is still there")
	}
}
