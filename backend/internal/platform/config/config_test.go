package config

import (
	"strings"
	"testing"
)

func TestProductionNeedsAScannerAndNoSimulators(t *testing.T) {
	for name, value := range map[string]string{
		"APP_ENV": "production", "DATABASE_URL": "postgres://x", "PUBLIC_URL": "https://app.test", "ENCRYPTION_KEY": strings.Repeat("A", 43) + "=",
		"S3_ENDPOINT": "https://s3.test", "S3_BUCKET": "b", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "s", "CLAMAV_ADDR": "scanner:3310",
		"SMS_PROVIDER": "", "WHATSAPP_PROVIDER": "", "PUSH_PROVIDER": "",
	} {
		t.Setenv(name, value)
	}
	c, err := Load()
	if err != nil || c.PushProvider != "webpush" || c.SMSProvider != "" {
		t.Fatalf("%+v, %v", c, err)
	}
	for _, tc := range []struct{ name, value, says string }{
		{"CLAMAV_ADDR", "", "CLAMAV_ADDR is not set"},
		{"SMS_PROVIDER", Simulator, "SMS_PROVIDER must not be a simulator"},
		{"WHATSAPP_PROVIDER", Simulator, "WHATSAPP_PROVIDER must not be a simulator"},
		{"PUSH_PROVIDER", Simulator, "PUSH_PROVIDER must not be a simulator"},
		{"AUDIT_S3_ENDPOINT", "https://audit.test", "AUDIT_S3_BUCKET is not set"},
		{"AUDIT_S3_ENDPOINT", "http://audit.test", "AUDIT_S3_ENDPOINT must use https"},
		{"LEAKED_PASSWORDS_URL", "http://list.test", "LEAKED_PASSWORDS_URL must be an https address"},
		{"FCM_KEY", "{}", "FCM_KEY must be the file in base64"},
		{"APNS_KEY", "e30=", "APNS_TEAM_ID is not set"},
		{"SMS_PROVIDER", "carrier-pigeon", "SMS_PROVIDER must be one of"},
	} {
		t.Run(tc.name+"="+tc.value, func(t *testing.T) {
			t.Setenv(tc.name, tc.value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("got %v", err)
			}
		})
	}
}
