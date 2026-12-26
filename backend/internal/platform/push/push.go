// Package push shows messages on phones and computers through the push service of the browser there. See
// ADR-0026.
package push

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SherClockHolmes/webpush-go"

	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// ErrGone means that the person turned messages off in the browser, or that the browser is gone.
var ErrGone = errors.New("this device takes no more messages")

// Device is what a browser gives to those who may send messages to it.
type Device struct{ Endpoint, P256dh, Auth string }

// Message is shown by the service worker of the web client. See public/sw.js there.
type Message struct {
	// Tag makes a message that arrives twice replace the first one.
	Tag   string `json:"tag"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Path  string `json:"path"`

	Urgent bool `json:"-"`
}

// Sender is the port.
type Sender interface {
	Send(ctx context.Context, d Device, m Message) error
}

// The push services of the browsers. We send to addresses that a browser told us, so anything else would let
// people make this server call where they like.
var services = []string{"fcm.googleapis.com", "jmt17.google.com", ".push.services.mozilla.com", ".notify.windows.com", ".push.apple.com"}

// Check refuses a device that is not at a known push service or whose keys are not keys.
func (d Device) Check() error {
	u, err := url.Parse(d.Endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || len(d.Endpoint) > 2000 {
		return errors.New("not an address of a push service")
	}
	for _, service := range services {
		if host := strings.ToLower(u.Hostname()); host == service || service[0] == '.' && strings.HasSuffix(host, service) {
			if len(d.P256dh) > 200 || len(d.Auth) > 100 {
				return errors.New("keys are too long")
			}
			raw, err := decode(d.P256dh)
			if err != nil {
				return err
			}
			if auth, err := decode(d.Auth); err != nil || len(auth) != 16 {
				return errors.New("not a secret of a browser")
			}
			return secure.CheckPublicKey(raw)
		}
	}
	return errors.New("unknown push service")
}

func decode(key string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(key, "="))
}

// Web talks to push services.
type Web struct {
	Keys secure.PushKeys
	// About is the address of the installation, at which the services may look who sends.
	About string
}

const (
	timeout = 15 * time.Second
	// A visitor does not wait for a day, and other messages are in the app anyway.
	keepUrgent, keep = time.Hour, 24 * time.Hour
)

var client = &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (w Web) Send(ctx context.Context, d Device, m Message) error {
	if err := d.Check(); err != nil {
		return fmt.Errorf("%w: %w", ErrGone, err)
	}
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	options := webpush.Options{
		HTTPClient: client, Subscriber: w.About, VAPIDPublicKey: w.Keys.Public, VAPIDPrivateKey: w.Keys.Private,
		TTL: int(keep.Seconds()), Urgency: webpush.UrgencyNormal,
	}
	if m.Urgent {
		options.TTL, options.Urgency = int(keepUrgent.Seconds()), webpush.UrgencyHigh
	}
	answer, err := webpush.SendNotificationWithContext(ctx, body, &webpush.Subscription{Endpoint: d.Endpoint, Keys: webpush.Keys{Auth: d.Auth, P256dh: d.P256dh}}, &options)
	if err != nil {
		// The error of the client holds the address, which works like a password.
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return fmt.Errorf("push service: %w", err)
	}
	defer func() { _ = answer.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(answer.Body, 1<<16))
	switch {
	case answer.StatusCode < 300:
		return nil
	case answer.StatusCode == http.StatusNotFound || answer.StatusCode == http.StatusGone:
		return ErrGone
	default:
		return fmt.Errorf("push service answered %d", answer.StatusCode)
	}
}

// Simulator puts messages into the mailbox for tests instead of sending them.
type Simulator struct{ Mail mail.Sender }

func (s Simulator) Send(ctx context.Context, _ Device, m Message) error {
	return s.Mail.Send(ctx, mail.Message{To: "device@push.example.com", Subject: "push: " + m.Title, Text: m.Text + "\n" + m.Path})
}
