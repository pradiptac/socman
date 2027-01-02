// Package config reads settings from the environment.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
)

type Config struct {
	Env string
	// Trial marks an installation that holds invented people only. It may then be filled with them.
	Trial          bool
	LogLevel       string
	DatabaseURL    string
	RedisURL       string
	HTTPAddr       string
	OpsAddr        string
	PublicURL      *url.URL
	EncryptionKey  []byte
	TrustedProxies []netip.Prefix
	// PersonLimit and AddressLimit are how many requests a minute one person and one network address can send. 0 is no limit.
	PersonLimit, AddressLimit int
	SMTPAddr                  string
	SMTPUser                  string
	SMTPPassword              string
	MailFrom                  string
	Storage                   Storage
	AuditStorage              AuditStorage
	// ClamAVAddr is the virus scanner. Without one only the text for testing scanners is found.
	ClamAVAddr string
	// SMSProvider and WhatsAppProvider are empty until a company was chosen, or "simulator".
	SMSProvider, WhatsAppProvider string
	// PushProvider is "webpush" or "simulator".
	PushProvider string
	// FCMKey is the service account of Google that sends to the Android apps. Nil means not connected.
	FCMKey []byte
	APNs   APNs
	// LeakedPasswordsURL is the list of stolen passwords. Empty turns the check off.
	LeakedPasswordsURL string
}

const Simulator = "simulator"

// Storage is the bucket for uploaded files, in anything that speaks the S3 protocol.
type Storage struct {
	Endpoint, PublicEndpoint *url.URL
	Region, Bucket           string
	AccessKey, SecretKey     string
}

// APNs is what Apple needs before it brings messages to the iPhone app. Without a key it is not connected.
type APNs struct {
	Key                  []byte
	KeyID, TeamID, AppID string
}

// PushApps lists the services for the apps from the stores that can be used.
func (c Config) PushApps() []string {
	out := []string{}
	if c.FCMKey != nil || c.PushProvider == Simulator {
		out = append(out, "fcm")
	}
	if c.APNs.Key != nil || c.PushProvider == Simulator {
		out = append(out, "apns")
	}
	return out
}

// AuditStorage is the bucket with object lock for copies of the audit trail. It should belong to another account
// than the rest, whose key can neither shorten a lock nor delete.
type AuditStorage struct {
	Endpoint             *url.URL
	Region, Bucket       string
	AccessKey, SecretKey string
	KeepDays             int
}

func (a AuditStorage) On() bool { return a.Endpoint != nil && a.Endpoint.Host != "" }

func (c Config) Production() bool { return c.Env == "production" }

// Load reports every problem at once instead of one per restart.
func Load() (Config, error) {
	var errs []error
	get := func(name, fallback string) string {
		if v, ok := os.LookupEnv(name); ok && v != "" {
			return v
		}
		return fallback
	}
	need := func(name string) string {
		v := get(name, "")
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is not set", name))
		}
		return v
	}

	c := Config{
		Env:          get("APP_ENV", "development"),
		Trial:        get("TRIAL", "") == "yes",
		LogLevel:     get("LOG_LEVEL", "info"),
		DatabaseURL:  need("DATABASE_URL"),
		RedisURL:     get("REDIS_URL", "redis://localhost:6379/0"),
		HTTPAddr:     get("HTTP_ADDR", ":8080"),
		OpsAddr:      get("OPS_ADDR", ":9090"),
		SMTPAddr:     get("SMTP_ADDR", "localhost:1025"),
		SMTPUser:     get("SMTP_USER", ""),
		SMTPPassword: get("SMTP_PASSWORD", ""),
		MailFrom:     get("MAIL_FROM", "CommunityOS <no-reply@localhost>"),
	}
	c.ClamAVAddr = get("CLAMAV_ADDR", "")
	if c.Production() && c.ClamAVAddr == "" {
		errs = append(errs, errors.New("CLAMAV_ADDR is not set; files stay closed until they were checked for viruses"))
	}
	provider := func(name, fallback string, known ...string) string {
		v := get(name, fallback)
		if v != "" && !slices.Contains(known, v) {
			errs = append(errs, fmt.Errorf("%s must be one of: %s", name, strings.Join(known, ", ")))
		}
		if v == Simulator && c.Production() {
			errs = append(errs, fmt.Errorf("%s must not be a simulator in production", name))
		}
		return v
	}
	c.SMSProvider, c.WhatsAppProvider = provider("SMS_PROVIDER", "", Simulator), provider("WHATSAPP_PROVIDER", "", Simulator)
	c.PushProvider = provider("PUSH_PROVIDER", "webpush", "webpush", Simulator)
	secretFile := func(name string) []byte {
		v := get(name, "")
		if v == "" {
			return nil
		}
		raw, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s must be the file in base64; create it with: base64 -w0 FILE", name))
		}
		return raw
	}
	c.FCMKey = secretFile("FCM_KEY")
	if c.APNs.Key = secretFile("APNS_KEY"); c.APNs.Key != nil {
		c.APNs.KeyID, c.APNs.TeamID, c.APNs.AppID = need("APNS_KEY_ID"), need("APNS_TEAM_ID"), need("APNS_APP_ID")
	}
	if c.LeakedPasswordsURL = get("LEAKED_PASSWORDS_URL", "https://api.pwnedpasswords.com"); c.LeakedPasswordsURL == "off" {
		c.LeakedPasswordsURL = ""
	} else if u, err := url.Parse(c.LeakedPasswordsURL); err != nil || u.Host == "" || u.Scheme != "https" && c.Production() {
		errs = append(errs, errors.New("LEAKED_PASSWORDS_URL must be an https address, or off"))
	}
	switch c.Env {
	case "development", "test", "production":
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be development, test or production, not %q", c.Env))
	}

	u, err := url.Parse(need("PUBLIC_URL"))
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("PUBLIC_URL: %w", err))
	case u.Scheme != "http" && u.Scheme != "https", u.Host == "":
		errs = append(errs, errors.New("PUBLIC_URL must be an absolute http or https address"))
	case c.Production() && u.Scheme != "https":
		errs = append(errs, errors.New("PUBLIC_URL must use https in production"))
	}
	c.PublicURL = u

	c.EncryptionKey, err = base64.StdEncoding.DecodeString(need("ENCRYPTION_KEY"))
	if err != nil || len(c.EncryptionKey) != 32 {
		// The value itself must never reach the log.
		errs = append(errs, errors.New("ENCRYPTION_KEY must be 32 bytes in base64; create one with: openssl rand -base64 32"))
	}

	address := func(name, value string) *url.URL {
		u, err := url.Parse(value)
		switch {
		case value == "":
		case err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || strings.Trim(u.Path, "/") != "":
			errs = append(errs, fmt.Errorf("%s must be an http or https address without a path", name))
		}
		return u
	}
	c.Storage = Storage{
		Endpoint: address("S3_ENDPOINT", need("S3_ENDPOINT")), PublicEndpoint: address("S3_PUBLIC_ENDPOINT", get("S3_PUBLIC_ENDPOINT", get("S3_ENDPOINT", ""))),
		Region: get("S3_REGION", "us-east-1"), Bucket: need("S3_BUCKET"), AccessKey: need("S3_ACCESS_KEY"), SecretKey: need("S3_SECRET_KEY"),
	}
	if c.Production() && c.Storage.PublicEndpoint != nil && c.Storage.PublicEndpoint.Scheme != "https" {
		errs = append(errs, errors.New("S3_PUBLIC_ENDPOINT must use https in production"))
	}

	if endpoint := get("AUDIT_S3_ENDPOINT", ""); endpoint != "" {
		c.AuditStorage = AuditStorage{
			Endpoint: address("AUDIT_S3_ENDPOINT", endpoint), Region: get("AUDIT_S3_REGION", "us-east-1"),
			Bucket: need("AUDIT_S3_BUCKET"), AccessKey: need("AUDIT_S3_ACCESS_KEY"), SecretKey: need("AUDIT_S3_SECRET_KEY"),
		}
		if c.AuditStorage.KeepDays, err = strconv.Atoi(get("AUDIT_KEEP_DAYS", "365")); err != nil || c.AuditStorage.KeepDays < 1 {
			errs = append(errs, errors.New("AUDIT_KEEP_DAYS must be a number of days"))
		}
		if c.Production() && c.AuditStorage.On() && c.AuditStorage.Endpoint.Scheme != "https" {
			errs = append(errs, errors.New("AUDIT_S3_ENDPOINT must use https in production"))
		}
	}

	for s := range strings.SplitSeq(get("TRUSTED_PROXIES", ""), ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %w", err))
			continue
		}
		c.TrustedProxies = append(c.TrustedProxies, p)
	}
	limit := func(name, fallback string) int {
		n, err := strconv.Atoi(get(name, fallback))
		if err != nil || n < 0 {
			errs = append(errs, fmt.Errorf("%s must be a number of requests a minute, or 0 for no limit", name))
		}
		return n
	}
	c.PersonLimit, c.AddressLimit = limit("REQUESTS_PER_PERSON", "600"), limit("REQUESTS_PER_ADDRESS", "6000")
	return c, errors.Join(errs...)
}
