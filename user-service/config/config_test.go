package config

import (
	"net/url"
	"strings"
	"testing"
)

func TestAppconfigValidate(t *testing.T) {
	valid := Appconfig{
		Port:              8001,
		JwtSecretKey:      "super-secret-key",
		JwtExpirationTime: 60,
		SignatureKey:      "sig-key",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid config to pass, got %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Appconfig)
	}{
		{"zero port", func(c *Appconfig) { c.Port = 0 }},
		{"empty jwt secret", func(c *Appconfig) { c.JwtSecretKey = "" }},
		{"zero jwt expiration", func(c *Appconfig) { c.JwtExpirationTime = 0 }},
		{"negative jwt expiration", func(c *Appconfig) { c.JwtExpirationTime = -5 }},
		{"empty signature key", func(c *Appconfig) { c.SignatureKey = "  " }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := valid
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected Validate() error for %s", tc.name)
			}
		})
	}
}

func TestBuildPostgresURIEncodingAndSSLMode(t *testing.T) {
	cfg := Appconfig{
		AppEnv: "local",
		Database: Database{
			Host:     "localhost",
			Port:     5432,
			Name:     "user_service",
			Username: "dev@user",
			Password: "p@ss word:#/1",
			SSLMode:  "require",
		},
	}

	rawURI := buildPostgresURI(cfg)
	if strings.Contains(rawURI, "p@ss+word") {
		t.Fatalf("password space must be percent-encoded (%%20), not '+': %s", rawURI)
	}

	parsed, err := url.Parse(rawURI)
	if err != nil {
		t.Fatalf("failed to parse generated URI %q: %v", rawURI, err)
	}
	if parsed.User.Username() != cfg.Database.Username {
		t.Fatalf("username = %q, want %q", parsed.User.Username(), cfg.Database.Username)
	}
	pw, _ := parsed.User.Password()
	if pw != cfg.Database.Password {
		t.Fatalf("password = %q, want %q", pw, cfg.Database.Password)
	}
	if got := parsed.Query().Get("sslmode"); got != "require" {
		t.Fatalf("sslmode = %q, want %q", got, "require")
	}
}
