package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"personae-fasti/configs"
)

func TestHealthEndpoints(t *testing.T) {
	server := ConfigServer(&configs.Main{App: &configs.APIConfig{}}, nil, nil, nil)

	health := httptest.NewRecorder()
	server.Server.Handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d, want %d", health.Code, http.StatusOK)
	}

	ready := httptest.NewRecorder()
	server.Server.Handler.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != http.StatusOK {
		t.Fatalf("ready status = %d, want %d", ready.Code, http.StatusOK)
	}
}

func TestReadinessFailure(t *testing.T) {
	server := ConfigServer(&configs.Main{App: &configs.APIConfig{}}, nil, nil, func(_ context.Context) error {
		return errors.New("database unavailable")
	})

	response := httptest.NewRecorder()
	server.Server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("ready status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestProductionCORSAndUploadTimeout(t *testing.T) {
	server := ConfigServer(&configs.Main{App: &configs.APIConfig{
		Environment:        "production",
		AllowedOrigins:     []string{"https://app.storyshard.ru"},
		AllowCredentials:   true,
		ReadTimeout:        10,
		WriteTimeout:       10,
		ImageUploadTimeout: 90,
	}}, nil, nil, nil)

	if server.Server.ReadTimeout != 90*time.Second || server.Server.WriteTimeout != 90*time.Second {
		t.Fatalf("server timeouts = %s/%s, want at least upload timeout", server.Server.ReadTimeout, server.Server.WriteTimeout)
	}

	request := httptest.NewRequest(http.MethodOptions, "/healthz", nil)
	request.Header.Set("Origin", "https://app.storyshard.ru")
	request.Header.Set("Access-Control-Request-Method", http.MethodGet)
	response := httptest.NewRecorder()
	server.Server.Handler.ServeHTTP(response, request)

	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "https://app.storyshard.ru" {
		t.Fatalf("allow origin = %q", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("allow credentials = %q", got)
	}
}

func TestDefaultOriginsByEnvironment(t *testing.T) {
	for _, tc := range []struct {
		environment string
		origin      string
	}{
		{"development", "https://localhost:5173"},
		{"production", "https://app.storyshard.ru"},
	} {
		t.Run(tc.environment, func(t *testing.T) {
			server := ConfigServer(&configs.Main{App: &configs.APIConfig{Environment: tc.environment}}, nil, nil, nil)
			request := httptest.NewRequest(http.MethodOptions, "/healthz", nil)
			request.Header.Set("Origin", tc.origin)
			request.Header.Set("Access-Control-Request-Method", http.MethodGet)
			response := httptest.NewRecorder()
			server.Server.Handler.ServeHTTP(response, request)
			if got := response.Header().Get("Access-Control-Allow-Origin"); got != tc.origin {
				t.Fatalf("allow origin = %q, want %q", got, tc.origin)
			}
		})
	}
}

func TestWildcardCORSDisablesCredentials(t *testing.T) {
	server := ConfigServer(&configs.Main{App: &configs.APIConfig{
		Environment:      "development",
		AllowCredentials: true,
		AllowedOrigins:   []string{"*"},
	}}, nil, nil, nil)

	request := httptest.NewRequest(http.MethodOptions, "/healthz", nil)
	request.Header.Set("Origin", "http://localhost:5173")
	request.Header.Set("Access-Control-Request-Method", http.MethodGet)
	response := httptest.NewRecorder()
	server.Server.Handler.ServeHTTP(response, request)

	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("allow origin = %q", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("allow credentials must be empty for wildcard origin, got %q", got)
	}
}

func TestCookieEndpointsRequireTrustedOrigin(t *testing.T) {
	server := ConfigServer(&configs.Main{App: &configs.APIConfig{
		Environment: "production", AllowedOrigins: []string{"https://app.storyshard.ru"}, AllowCredentials: true,
	}}, nil, nil, nil)
	called := false
	handler := server.cookieOrigin(func(w http.ResponseWriter, _ *http.Request) { called = true; w.WriteHeader(http.StatusNoContent) })
	for _, tc := range []struct {
		origin  string
		allowed bool
	}{
		{"https://app.storyshard.ru", true},
		{"https://evil.example", false},
		{"", false},
	} {
		called = false
		request := httptest.NewRequest(http.MethodPost, "/refresh", nil)
		if tc.origin != "" {
			request.Header.Set("Origin", tc.origin)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if called != tc.allowed {
			t.Fatalf("origin %q: handler called = %v", tc.origin, called)
		}
	}
}

func TestCookieEndpointsRejectDisabledCredentials(t *testing.T) {
	server := ConfigServer(&configs.Main{App: &configs.APIConfig{
		Environment: "production", AllowedOrigins: []string{"https://app.storyshard.ru"},
	}}, nil, nil, nil)
	called := false
	handler := server.cookieOrigin(func(http.ResponseWriter, *http.Request) { called = true })
	request := httptest.NewRequest(http.MethodPost, "/refresh", nil)
	request.Header.Set("Origin", "https://app.storyshard.ru")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if called || response.Code != http.StatusServiceUnavailable {
		t.Fatalf("handler called = %v, status = %d", called, response.Code)
	}
}

func TestPanicsReturnCORSResponse(t *testing.T) {
	server := ConfigServer(&configs.Main{App: &configs.APIConfig{
		Environment:    "production",
		AllowedOrigins: []string{"https://app.storyshard.ru"},
	}}, nil, nil, nil)
	server.router.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) {
		panic("test panic")
	})

	request := httptest.NewRequest(http.MethodGet, "/panic", nil)
	request.Header.Set("Origin", "https://app.storyshard.ru")
	response := httptest.NewRecorder()
	server.Server.Handler.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "https://app.storyshard.ru" {
		t.Fatalf("allow origin = %q", got)
	}
}
