package push

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
)

// answering keeps what was sent and gives the next answer.
type answering struct {
	*httptest.Server
	path   string
	header http.Header
	body   map[string]any
	status int
	says   string
	signIn int
}

func newService(t *testing.T, key any) *answering {
	a := &answering{status: http.StatusOK}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/token" {
			a.signIn++
			_, claim, _ := strings.Cut(string(raw), "assertion=")
			claim, _, _ = strings.Cut(claim, "&")
			if _, err := jwt.Parse(claim, func(*jwt.Token) (any, error) { return key, nil }, jwt.WithAudience(a.URL+"/token"), jwt.WithIssuer("sender@x.test")); err != nil {
				t.Errorf("the sign-in: %v", err)
			}
			_, _ = io.WriteString(w, `{"access_token":"pass","expires_in":3599}`)
			return
		}
		a.path, a.header, a.body = r.URL.Path, r.Header, nil
		if err := json.Unmarshal(raw, &a.body); err != nil {
			t.Error(err)
		}
		w.WriteHeader(a.status)
		_, _ = io.WriteString(w, a.says)
	}))
	t.Cleanup(a.Close)
	return a
}

func inPEM(t *testing.T, key any) []byte {
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})
}

func at(body map[string]any, path string) any {
	var v any = body
	for part := range strings.SplitSeq(path, " ") {
		inside, _ := v.(map[string]any)
		v = inside[part]
	}
	return v
}

func (a *answering) expect(t *testing.T, want map[string]any) {
	t.Helper()
	for path, v := range want {
		if got := at(a.body, path); got != v {
			t.Errorf("%s is %v, want %v", path, got, v)
		}
	}
}

type outcome struct {
	status int
	says   string
	gone   bool
}

func (a *answering) try(t *testing.T, s Sender, d Device, cases []outcome) {
	t.Helper()
	for _, tc := range cases {
		a.status, a.says = tc.status, tc.says
		err := s.Send(t.Context(), d, Message{Title: "x"})
		if err == nil || errors.Is(err, ErrGone) != tc.gone {
			t.Errorf("%d %s: %v", tc.status, tc.says, err)
		}
		if err != nil && strings.Contains(err.Error(), d.Endpoint) {
			t.Errorf("the error tells the token: %v", err)
		}
	}
}

func TestFCM(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := json.Marshal(map[string]string{"project_id": "homes-1", "client_email": "sender@x.test", "private_key": string(inPEM(t, key)), "token_uri": "https://evil.test"})
	f, err := NewFCM(file)
	if err != nil || f.tokens != "https://oauth2.googleapis.com/token" {
		t.Fatal(f.tokens, err)
	}
	a := newService(t, &key.PublicKey)
	f.tokens, f.api = a.URL+"/token", a.URL
	d := Device{Service: FCMService, Endpoint: "abc:" + strings.Repeat("x", 140)}
	if err := (Services{FCMService: f}).Send(t.Context(), d, Message{Tag: "t1", Title: "Lakeview", Text: "A visitor waits", Path: "/visitors", Urgent: true}); err != nil {
		t.Fatal(err)
	}
	if a.path != "/v1/projects/homes-1/messages:send" || a.header.Get("Authorization") != "Bearer pass" {
		t.Error(a.path, a.header)
	}
	a.expect(t, map[string]any{
		"message token": d.Endpoint, "message notification title": "Lakeview", "message notification body": "A visitor waits", "message data path": "/visitors",
		"message android priority": "HIGH", "message android ttl": "3600s", "message android notification channel_id": "urgent", "message android notification tag": "t1",
	})
	if err := f.Send(t.Context(), d, Message{Title: "x"}); err != nil {
		t.Fatal(err)
	}
	a.expect(t, map[string]any{"message android priority": "NORMAL", "message android notification channel_id": "usual"})
	if a.signIn != 1 {
		t.Errorf("it signed in %d times", a.signIn)
	}
	a.try(t, f, d, []outcome{
		{404, `{"error":{"details":[{"errorCode":"UNREGISTERED"}]}}`, true},
		{403, `{"error":{"details":[{"errorCode":"SENDER_ID_MISMATCH"}]}}`, true},
		{400, `{"error":{"details":[{"errorCode":"INVALID_ARGUMENT"},{"fieldViolations":[{"field":"message.token"}]}]}}`, true},
		// Our own mistake or a project that is gone must not make everyone lose their messages.
		{400, `{"error":{"details":[{"errorCode":"INVALID_ARGUMENT"}]}}`, false},
		{404, `{"error":{"status":"NOT_FOUND"}}`, false},
		{503, `busy`, false},
		{401, `{}`, false},
	})
	if a.status = http.StatusOK; f.Send(t.Context(), d, Message{Title: "x"}) != nil || a.signIn != 2 {
		t.Errorf("after a refusal it signed in %d times", a.signIn)
	}
	for _, bad := range []string{"", "{}", `{"project_id":"a/b/c/d","client_email":"x"}`, `{"project_id":"homes-1","client_email":"x","private_key":"x"}`} {
		if _, err := NewFCM([]byte(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if (Services{}).Send(t.Context(), d, Message{}) == nil {
		t.Error("a service that is not connected took a message")
	}
}

func TestAPNs(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewAPNs(APNsConfig{Key: inPEM(t, key), KeyID: "KEY", TeamID: "TEAM", AppID: "test.homes"})
	if err != nil {
		t.Fatal(err)
	}
	a := newService(t, nil)
	s.api = a.URL
	d := Device{Service: APNsService, Endpoint: strings.Repeat("0f", 32)}
	if err := s.Send(t.Context(), d, Message{Tag: "t1", Title: "Lakeview", Text: "A visitor waits", Path: "/visitors", Urgent: true}); err != nil {
		t.Fatal(err)
	}
	claim, err := jwt.Parse(strings.TrimPrefix(a.header.Get("Authorization"), "bearer "), func(*jwt.Token) (any, error) { return &key.PublicKey, nil }, jwt.WithIssuer("TEAM"))
	if err != nil || claim.Header["kid"] != "KEY" {
		t.Error(claim, err)
	}
	if a.path != "/3/device/"+d.Endpoint || a.header.Get("Apns-Topic") != "test.homes" || a.header.Get("Apns-Priority") != "10" || a.header.Get("Apns-Collapse-Id") != "t1" {
		t.Error(a.path, a.header)
	}
	a.expect(t, map[string]any{"aps alert title": "Lakeview", "aps alert body": "A visitor waits", "aps sound": "default", "body path": "/visitors"})
	a.try(t, s, d, []outcome{
		{410, `{"reason":"Unregistered"}`, true},
		{400, `{"reason":"BadDeviceToken"}`, true},
		{400, `{"reason":"PayloadEmpty"}`, false},
		{403, `{"reason":"InvalidProviderToken"}`, false},
		{503, ``, false},
	})
	if _, err := NewAPNs(APNsConfig{Key: []byte("x")}); err == nil {
		t.Error("a key that is none was accepted")
	}
}
