package config

import (
	"log/slog"
	"strings"
	"testing"
)

const (
	testID     = "test-client-id"
	testSecret = "test-client-secret-value"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func base() map[string]string {
	return map[string]string{
		"BLIZZARD_CLIENT_ID":     testID,
		"BLIZZARD_CLIENT_SECRET": testSecret,
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, warnings, err := Load(env(base()))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
	if cfg.ClientID != testID || cfg.ClientSecret.Reveal() != testSecret {
		t.Errorf("credentials not loaded")
	}
	if cfg.Region != "us" {
		t.Errorf("region = %q, want us", cfg.Region)
	}
	if cfg.DefaultHouse != 0 {
		t.Errorf("default house = %d, want 0", cfg.DefaultHouse)
	}
	if cfg.MaxPerSecond != 5 || cfg.MaxPerHour != 3000 {
		t.Errorf("limits = %d/s %d/h, want 5/s 3000/h", cfg.MaxPerSecond, cfg.MaxPerHour)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("log level = %v, want info", cfg.LogLevel)
	}
}

func TestLoadAll(t *testing.T) {
	m := base()
	m["WOW_REGION"] = " EU "
	m["WOW_DEFAULT_HOUSE"] = "117"
	m["WOW_MAX_REQUESTS_PER_SECOND"] = "10"
	m["WOW_MAX_REQUESTS_PER_HOUR"] = "20000"
	m["WOW_LOG_LEVEL"] = "DEBUG"
	cfg, _, err := Load(env(m))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Region != "eu" || cfg.DefaultHouse != 117 || cfg.MaxPerSecond != 10 ||
		cfg.MaxPerHour != 20000 || cfg.LogLevel != slog.LevelDebug {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestLoadClamps(t *testing.T) {
	m := base()
	m["WOW_MAX_REQUESTS_PER_SECOND"] = "500"
	m["WOW_MAX_REQUESTS_PER_HOUR"] = "0"
	cfg, warnings, err := Load(env(m))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.MaxPerSecond != 50 || cfg.MaxPerHour != 1 {
		t.Errorf("limits = %d/s %d/h, want 50/s 1/h", cfg.MaxPerSecond, cfg.MaxPerHour)
	}
	if len(warnings) != 2 {
		t.Errorf("want 2 clamp warnings, got %v", warnings)
	}
	m["WOW_MAX_REQUESTS_PER_HOUR"] = "99999"
	cfg, _, _ = Load(env(m))
	if cfg.MaxPerHour != 30000 {
		t.Errorf("hour cap = %d, want 30000", cfg.MaxPerHour)
	}
}

func TestLoadErrors(t *testing.T) {
	cases := []struct {
		name, key, value, want string
	}{
		{"missing id", "BLIZZARD_CLIENT_ID", "", "BLIZZARD_CLIENT_ID"},
		{"missing secret", "BLIZZARD_CLIENT_SECRET", "  ", "BLIZZARD_CLIENT_SECRET"},
		{"bad region", "WOW_REGION", "kr", "WOW_REGION"},
		{"bad house", "WOW_DEFAULT_HOUSE", "abc", "WOW_DEFAULT_HOUSE"},
		{"zero house", "WOW_DEFAULT_HOUSE", "0", "WOW_DEFAULT_HOUSE"},
		{"huge house", "WOW_DEFAULT_HOUSE", "3000000000", "WOW_DEFAULT_HOUSE"},
		{"bad rps", "WOW_MAX_REQUESTS_PER_SECOND", "fast", "WOW_MAX_REQUESTS_PER_SECOND"},
		{"bad hourly", "WOW_MAX_REQUESTS_PER_HOUR", "1.5", "WOW_MAX_REQUESTS_PER_HOUR"},
		{"bad level", "WOW_LOG_LEVEL", "loud", "WOW_LOG_LEVEL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := base()
			m[tc.key] = tc.value
			_, _, err := Load(env(m))
			if err == nil {
				t.Fatalf("want error mentioning %s", tc.want)
			}
			msg := err.Error()
			if !strings.Contains(msg, tc.want) {
				t.Errorf("error %q does not name %s", msg, tc.want)
			}
			if strings.Contains(msg, testSecret) || strings.Contains(msg, testID) {
				t.Errorf("error echoes a credential: %q", msg)
			}
		})
	}
}

func TestMissingBothNamesBoth(t *testing.T) {
	_, _, err := Load(env(map[string]string{}))
	if err == nil {
		t.Fatal("want error")
	}
	for _, k := range []string{"BLIZZARD_CLIENT_ID", "BLIZZARD_CLIENT_SECRET"} {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("error %q does not name %s", err, k)
		}
	}
}

func TestSecretNeverPrints(t *testing.T) {
	cfg, _, err := Load(env(base()))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	slog.New(slog.NewTextHandler(&b, nil)).Info("cfg", "secret", cfg.ClientSecret, "cfg", cfg)
	for _, s := range []string{b.String(), cfg.ClientSecret.String(), cfg.ClientSecret.GoString()} {
		if strings.Contains(s, testSecret) {
			t.Errorf("secret leaked: %q", s)
		}
	}
}
