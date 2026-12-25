// Package config reads settings from the environment.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	Env            string
	LogLevel       string
	DatabaseURL    string
	RedisURL       string
	HTTPAddr       string
	OpsAddr        string
	PublicURL      *url.URL
	EncryptionKey  []byte
	TrustedProxies []netip.Prefix
	SMTPAddr       string
	SMTPUser       string
	SMTPPassword   string
	MailFrom       string
	Storage        Storage
}

// Storage is the bucket for uploaded files, in anything that speaks the S3 protocol.
type Storage struct {
	Endpoint, PublicEndpoint *url.URL
	Region, Bucket           string
	AccessKey, SecretKey     string
}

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
	return c, errors.Join(errs...)
}
