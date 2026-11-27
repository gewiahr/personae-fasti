package configs

import (
	"math"
	"testing"
	"time"
)

func TestNormalizeEnvironment(t *testing.T) {
	for _, tc := range []struct {
		input   string
		want    string
		invalid bool
	}{
		{"", EnvironmentDevelopment, false},
		{"development", EnvironmentDevelopment, false},
		{" Production ", EnvironmentProduction, false},
		{"prodution", "", true},
	} {
		got, err := NormalizeEnvironment(tc.input)
		if got != tc.want || (err != nil) != tc.invalid {
			t.Errorf("NormalizeEnvironment(%q) = %q, %v", tc.input, got, err)
		}
	}
}

func TestTokenLifetimes(t *testing.T) {
	cases := []struct {
		name    string
		config  *AuthConfig
		access  time.Duration
		session time.Duration
		invalid bool
	}{
		{"defaults", nil, 15 * time.Minute, 30 * 24 * time.Hour, false},
		{"configured", &AuthConfig{AccessTokenLifetimeMinutes: 5, SessionLifetimeDays: 7}, 5 * time.Minute, 7 * 24 * time.Hour, false},
		{"negative access", &AuthConfig{AccessTokenLifetimeMinutes: -1}, 0, 0, true},
		{"negative session", &AuthConfig{SessionLifetimeDays: -1}, 0, 0, true},
		{"overflow", &AuthConfig{SessionLifetimeDays: math.MaxInt64}, 0, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			access, session, err := tc.config.TokenLifetimes()
			if access != tc.access || session != tc.session || (err != nil) != tc.invalid {
				t.Fatalf("TokenLifetimes() = %v, %v, %v", access, session, err)
			}
		})
	}
}
