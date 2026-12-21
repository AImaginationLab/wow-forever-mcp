// Package config reads the server's settings from the environment only.
// There are no config files and no flags for secrets (flags show in ps).
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"

	"github.com/AImaginationLab/wow-forever-mcp/internal/secret"
)

// Environment variable names.
const (
	EnvClientID     = "BLIZZARD_CLIENT_ID"
	EnvClientSecret = "BLIZZARD_CLIENT_SECRET"
	EnvRegion       = "WOW_REGION"
	EnvDefaultHouse = "WOW_DEFAULT_HOUSE"
	EnvPerSecond    = "WOW_MAX_REQUESTS_PER_SECOND"
	EnvPerHour      = "WOW_MAX_REQUESTS_PER_HOUR"
	EnvLogLevel     = "WOW_LOG_LEVEL"
)

// Defaults and bounds.
const (
	DefaultPerSecond = 5
	MinPerSecond     = 1
	MaxPerSecond     = 50
	DefaultPerHour   = 3000
	MinPerHour       = 1
	MaxPerHour       = 30000
)

// Config is the validated configuration.
type Config struct {
	ClientID     string
	ClientSecret secret.Secret
	Region       string // "us" or "eu"
	DefaultHouse int64  // 0 when unset
	MaxPerSecond int
	MaxPerHour   int
	LogLevel     slog.Level
}

// Load reads the configuration through getenv (os.Getenv in production).
// Warnings report values that were clamped into range. Errors name the
// offending variable but never echo credential values.
func Load(getenv func(string) string) (Config, []string, error) {
	get := func(k string) string { return strings.TrimSpace(getenv(k)) }
	cfg := Config{Region: "us", MaxPerSecond: DefaultPerSecond, MaxPerHour: DefaultPerHour, LogLevel: slog.LevelInfo}
	var errs []error
	var warnings []string

	var missing []string
	if cfg.ClientID = get(EnvClientID); cfg.ClientID == "" {
		missing = append(missing, EnvClientID)
	}
	if s := get(EnvClientSecret); s == "" {
		missing = append(missing, EnvClientSecret)
	} else {
		cfg.ClientSecret = secret.New(s)
	}
	if len(missing) > 0 {
		errs = append(errs, fmt.Errorf("missing required environment variable(s): %s (create API credentials at https://develop.battle.net/access/clients)", strings.Join(missing, ", ")))
	}

	if v := strings.ToLower(get(EnvRegion)); v != "" {
		if v != "us" && v != "eu" {
			errs = append(errs, fmt.Errorf("%s must be \"us\" or \"eu\"", EnvRegion))
		} else {
			cfg.Region = v
		}
	}

	if v := get(EnvDefaultHouse); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 || n > math.MaxInt32 {
			errs = append(errs, fmt.Errorf("%s must be a positive auction house id (see the wow_list_auction_houses tool)", EnvDefaultHouse))
		} else {
			cfg.DefaultHouse = n
		}
	}

	var err error
	if cfg.MaxPerSecond, err = clamped(get(EnvPerSecond), EnvPerSecond, DefaultPerSecond, MinPerSecond, MaxPerSecond, &warnings); err != nil {
		errs = append(errs, err)
	}
	if cfg.MaxPerHour, err = clamped(get(EnvPerHour), EnvPerHour, DefaultPerHour, MinPerHour, MaxPerHour, &warnings); err != nil {
		errs = append(errs, err)
	}

	if v := get(EnvLogLevel); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			errs = append(errs, fmt.Errorf("%s must be debug, info, warn or error", EnvLogLevel))
		}
	}
	return cfg, warnings, errors.Join(errs...)
}

func clamped(v, name string, def, lo, hi int, warnings *[]string) (int, error) {
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def, fmt.Errorf("%s must be a whole number between %d and %d", name, lo, hi)
	}
	if n < lo || n > hi {
		c := min(max(n, lo), hi)
		*warnings = append(*warnings, fmt.Sprintf("%s=%d is out of range; using %d", name, n, c))
		return c, nil
	}
	return n, nil
}
