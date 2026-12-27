package push

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// The apps make these two on the phone, so that people can choose a sound for each. See frontend/apps/mobile.
const channelUrgent, channelUsual = "urgent", "usual"

// pass keeps what proves to a service who we are until shortly before it ends.
type pass struct {
	sync.Mutex
	value string
	until time.Time
}

func (p *pass) get(make func() (string, time.Time, error)) (string, error) {
	p.Lock()
	defer p.Unlock()
	if time.Now().Before(p.until) {
		return p.value, nil
	}
	value, until, err := make()
	if err != nil {
		return "", err
	}
	p.value, p.until = value, until
	return value, nil
}

func (p *pass) forget() {
	p.Lock()
	defer p.Unlock()
	p.until = time.Time{}
}

// post sends JSON and returns the status with the start of the answer.
func post(ctx context.Context, address string, header http.Header, body any) (int, []byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, errors.New("not an address")
	}
	request.Header = header
	request.Header.Set("Content-Type", "application/json")
	return do(request)
}

func do(request *http.Request) (int, []byte, error) {
	answer, err := client.Do(request)
	if err != nil {
		// The error of the client holds the address, and with Apple the token is part of it.
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return 0, nil, fmt.Errorf("push service: %w", err)
	}
	defer func() { _ = answer.Body.Close() }()
	said, err := io.ReadAll(io.LimitReader(answer.Body, 1<<16))
	return answer.StatusCode, said, err
}

// FCM brings messages to the Android apps.
type FCM struct {
	project, email string
	key            *rsa.PrivateKey
	pass           *pass
	// Tests replace the two addresses. The file with the key names one too, but then the file could send our
	// signature elsewhere.
	tokens, api string
}

var projectID = regexp.MustCompile(`^[a-z0-9-]{4,40}$`)

// NewFCM reads the file of a service account, as Google gives it out.
func NewFCM(file []byte) (FCM, error) {
	var in struct {
		Project string `json:"project_id"`
		Email   string `json:"client_email"`
		Key     string `json:"private_key"`
	}
	if err := json.Unmarshal(file, &in); err != nil || !projectID.MatchString(in.Project) || in.Email == "" {
		return FCM{}, errors.New("not the file of a service account")
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(in.Key))
	if err != nil {
		return FCM{}, errors.New("the file holds no private key")
	}
	return FCM{project: in.Project, email: in.Email, key: key, pass: new(pass), tokens: "https://oauth2.googleapis.com/token", api: "https://fcm.googleapis.com"}, nil //nolint:gosec // Addresses, no secrets.
}

func (f FCM) signIn(ctx context.Context) (string, error) {
	return f.pass.get(func() (string, time.Time, error) {
		now := time.Now()
		claim, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": f.email, "scope": "https://www.googleapis.com/auth/firebase.messaging", "aud": f.tokens, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		}).SignedString(f.key)
		if err != nil {
			return "", now, err
		}
		form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {claim}}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, f.tokens, strings.NewReader(form.Encode()))
		if err != nil {
			return "", now, err
		}
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		status, said, err := do(request)
		if err != nil {
			return "", now, err
		}
		var out struct {
			Token   string `json:"access_token"`
			Seconds int    `json:"expires_in"`
		}
		if status != http.StatusOK || json.Unmarshal(said, &out) != nil || out.Token == "" {
			return "", now, fmt.Errorf("google refused the sign-in with %d", status)
		}
		return out.Token, now.Add(time.Duration(out.Seconds)*time.Second - 5*time.Minute), nil
	})
}

type object = map[string]any

func (f FCM) Send(ctx context.Context, d Device, m Message) error {
	if err := d.Check(); err != nil {
		return fmt.Errorf("%w: %w", ErrGone, err)
	}
	token, err := f.signIn(ctx)
	if err != nil {
		return err
	}
	priority, channel, ttl := "NORMAL", channelUsual, keep
	if m.Urgent {
		priority, channel, ttl = "HIGH", channelUrgent, keepUrgent
	}
	status, said, err := post(ctx, f.api+"/v1/projects/"+f.project+"/messages:send", http.Header{"Authorization": {"Bearer " + token}}, object{"message": object{
		"token": d.Endpoint, "notification": object{"title": m.Title, "body": m.Text}, "data": object{"path": m.Path},
		"android": object{"priority": priority, "ttl": strconv.Itoa(int(ttl.Seconds())) + "s", "notification": object{"channel_id": channel, "tag": m.Tag}},
	}})
	if err != nil {
		return err
	}
	if status == http.StatusOK {
		return nil
	}
	var out struct {
		Error struct {
			Details []struct {
				Code       string `json:"errorCode"`
				Violations []struct {
					Field string `json:"field"`
				} `json:"fieldViolations"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(said, &out)
	for _, x := range out.Error.Details {
		// Gone, or of an app that belongs to someone else.
		if x.Code == "UNREGISTERED" || x.Code == "SENDER_ID_MISMATCH" {
			return ErrGone
		}
		for _, v := range x.Violations {
			if v.Field == "message.token" {
				return ErrGone
			}
		}
	}
	if status == http.StatusUnauthorized {
		f.pass.forget()
	}
	return fmt.Errorf("google answered %d", status)
}

// APNsConfig is a key for messages from the account at Apple, and the app that it is for.
type APNsConfig struct {
	Key                  []byte
	KeyID, TeamID, AppID string
}

// APNs brings messages to the iPhone app.
type APNs struct {
	APNsConfig
	key  *ecdsa.PrivateKey
	pass *pass
	api  string
}

func NewAPNs(c APNsConfig) (APNs, error) {
	key, err := jwt.ParseECPrivateKeyFromPEM(c.Key)
	if err != nil {
		return APNs{}, errors.New("not a key for messages from Apple")
	}
	return APNs{c, key, new(pass), "https://api.push.apple.com"}, nil
}

func (a APNs) Send(ctx context.Context, d Device, m Message) error {
	if err := d.Check(); err != nil {
		return fmt.Errorf("%w: %w", ErrGone, err)
	}
	token, err := a.pass.get(func() (string, time.Time, error) {
		// Apple refuses one that is older than an hour, and those who make a new one more often than every 20 minutes.
		now := time.Now()
		claim := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"iss": a.TeamID, "iat": now.Unix()})
		claim.Header["kid"] = a.KeyID
		value, err := claim.SignedString(a.key)
		return value, now.Add(45 * time.Minute), err
	})
	if err != nil {
		return err
	}
	priority, ttl := "5", keep
	alert := object{"alert": object{"title": m.Title, "body": m.Text}}
	if m.Urgent {
		priority, ttl = "10", keepUrgent
		alert["sound"] = "default"
	}
	header := http.Header{}
	for name, value := range map[string]string{
		"Authorization": "bearer " + token, "apns-topic": a.AppID, "apns-push-type": "alert", "apns-priority": priority,
		"apns-expiration": strconv.FormatInt(time.Now().Add(ttl).Unix(), 10), "apns-collapse-id": m.Tag,
	} {
		header.Set(name, value)
	}
	// The part "body" is where the app looks for what belongs to a message.
	status, said, err := post(ctx, a.api+"/3/device/"+d.Endpoint, header, object{"aps": alert, "body": object{"path": m.Path}})
	if err != nil {
		return err
	}
	var out struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(said, &out)
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusGone, out.Reason == "BadDeviceToken", out.Reason == "DeviceTokenNotForTopic":
		return ErrGone
	default:
		return fmt.Errorf("apple answered %d", status)
	}
}
